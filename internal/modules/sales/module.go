package sales

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/modules/checks"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
)

//go:embed schema.sql
var schema string

//go:embed remove_supplier.sql
var removeSupplier string

//go:embed payments.sql
var payments string

//go:embed initial_payment.sql
var initialPayment string

//go:embed details.sql
var details string

const extraFields = `ALTER TABLE sales.contracts ADD COLUMN extra jsonb NOT NULL DEFAULT '{}';
ALTER TABLE sales.payments ADD COLUMN extra jsonb NOT NULL DEFAULT '{}';`

//go:embed remove_delivery.sql
var removeDelivery string

var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$").MatchString

type module struct{ host *sdk.Context }

func New() sdk.Module { return &module{} }
func (*module) Manifest() sdk.Manifest {
	return sdk.Manifest{Name: "sales", Version: "1.0.0", DependsOn: []string{"people", "workspace"}, Permissions: []sdk.Permission{
		{Key: "sales.read", Description: "Рассрочки, цены закупки и графики"},
		{Key: "sales.create", Description: "Оформление рассрочки"},
		{Key: "sales.settings", Description: "Настройка нумерации договоров"},
		{Key: "sales.terminate", Description: "Расторжение договоров рассрочки"},
		{Key: "sales.pay", Description: "Регистрация оплат по рассрочкам"},
	}}
}
func (m *module) Register(c *sdk.Context) error {
	m.host = c
	if err := c.Migrations.Register(
		sdk.Migration{Version: 1, Name: "sales", After: []string{"people/2", "workspace/1"}, UpSQL: schema},
		sdk.Migration{Version: 2, Name: "remove_supplier", UpSQL: removeSupplier},
		sdk.Migration{Version: 3, Name: "payments", UpSQL: payments},
		sdk.Migration{Version: 4, Name: "remove_delivery", UpSQL: removeDelivery},
		sdk.Migration{Version: 5, Name: "lifecycle", UpSQL: lifecycle},
		sdk.Migration{Version: 6, Name: "initial_payment", UpSQL: initialPayment},
		sdk.Migration{Version: 7, Name: "details", UpSQL: details},
		sdk.Migration{Version: 8, Name: "extension_fields", UpSQL: extraFields},
	); err != nil {
		return err
	}
	for _, op := range []struct{ name, permission string }{
		{"Schedule", "sales.create"}, {"CheckContract", "sales.create"}, {"CheckPayment", "sales.pay"}, {"CheckTermination", "sales.terminate"},
	} {
		if err := c.DeclareOperation("sales.v1."+op.name, op.permission); err != nil {
			return err
		}
	}
	for _, a := range []struct {
		method, path string
		rules        []string
		fn           http.HandlerFunc
	}{
		{"GET", "/sales/settings/numbering", nil, m.numbering},
		{"PUT", "/sales/settings/numbering", []string{"sales.settings"}, m.setNumbering},
		{"GET", "/sales", nil, m.list}, {"GET", "/sales/{id}", nil, m.detail},
		{"POST", "/sales/preview", []string{"sales.create", "people.read"}, m.sale},
		{"POST", "/sales", []string{"sales.create", "people.read"}, m.sale},
		{"PUT", "/sales/{id}/favorite", nil, m.favorite},
		{"POST", "/sales/{id}/terminate", []string{"sales.terminate"}, m.terminate},
		{"PUT", "/sales/{id}/schedule-note", []string{"sales.pay"}, m.scheduleNote},
		{"POST", "/sales/{id}/payments", []string{"sales.pay"}, m.payment},
	} {
		if err := c.RegisterRoute(sdk.Route{Method: a.method, Path: a.path, Policy: &sdk.Policy{Rules: append([]string{"sales.read"}, a.rules...)}, Handler: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			a.fn(w, r)
		}}); err != nil {
			return err
		}
	}
	return nil
}
func fail(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, sql.ErrNoRows):
		httpapi.WriteError(w, 404, "Запись не найдена или недоступна")
	case errors.As(err, &pg) && pg.Code == "23505":
		httpapi.WriteError(w, 409, "Запись уже существует. Обновите страницу")
	case pg != nil && (strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23")):
		httpapi.WriteError(w, 422, "Проверьте реквизиты рассрочки")
	default:
		httpapi.WriteError(w, 500, "Не удалось подтвердить операцию. Обновите список рассрочек")
	}
}
func (m *module) query(w http.ResponseWriter, r *http.Request, q string, args ...any) {
	var raw json.RawMessage
	if err := m.host.DB.QueryRowContext(r.Context(), q, args...).Scan(&raw); err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 200, raw)
}
func (m *module) list(w http.ResponseWriter, r *http.Request) {
	p := httpapi.ParsePage(r, 30, 100)
	q := r.URL.Query()
	filter := q.Get("filter")
	switch filter {
	case "", "all", "mine", "overdue", "archive", "terminated":
	default:
		httpapi.WriteError(w, 400, "Неизвестный фильтр рассрочек")
		return
	}
	actor := r.Context().Value(rbac.UserKey).(rbac.User).ID
	m.query(w, r, `WITH matches AS (
 SELECT * FROM sales.registry WHERE
 CASE $5::text
 WHEN 'terminated' THEN terminated_at IS NOT NULL
 WHEN 'archive' THEN terminated_at IS NULL AND balance=0
 WHEN 'mine' THEN terminated_at IS NULL AND balance>0 AND author=$6
 WHEN 'overdue' THEN terminated_at IS NULL AND overdue>0
 ELSE terminated_at IS NULL AND balance>0 END
 AND (NOT $7::boolean OR favorite)
 AND strpos(lower(customer||' '||goods||' '||number::text),lower($1))>0
 AND ($2='' OR client_id=nullif($2,'')::uuid))
 SELECT json_build_object('total',(SELECT count(*) FROM matches),'items',coalesce(json_agg(t ORDER BY number DESC),'[]'))
 FROM (SELECT * FROM matches ORDER BY number DESC LIMIT $3 OFFSET $4)t`, strings.TrimSpace(q.Get("search")), q.Get("client"), p.Limit, p.Offset, filter, actor, q.Get("favorite") == "true")
}
func (m *module) detail(w http.ResponseWriter, r *http.Request) {
	m.query(w, r, `SELECT to_jsonb(s)||jsonb_build_object(
 'extra',(SELECT extra FROM sales.contracts WHERE id=s.id),
 'person_id',(SELECT person_id FROM people.clients WHERE id=s.client_id),
 'related',coalesce((SELECT json_agg(json_build_object('id',r.id,'number',r.number,'signed',r.signed,'balance',r.balance,'overdue',r.overdue) ORDER BY r.number DESC) FROM sales.summary r WHERE r.client_id=s.client_id AND r.id<>s.id),'[]'),
 'payments',coalesce((SELECT json_agg(json_build_object('extra',extra,'method',method,'note',note,'is_initial',is_initial,'paid_on',paid_on,'amount',amount,'author',author,'recorded_at',recorded_at) ORDER BY paid_on DESC,recorded_at DESC) FROM sales.payments WHERE contract_id=s.id),'[]'),
 'items',(SELECT json_agg(i ORDER BY position) FROM sales.items i WHERE contract_id=s.id),
 'lines',(SELECT json_agg(to_jsonb(l)||jsonb_build_object('note',coalesce(n.note,'')) ORDER BY l.num)
 FROM sales.schedule l LEFT JOIN sales.schedule_notes n USING(contract_id,num) WHERE l.contract_id=s.id),
 'guarantors',coalesce((SELECT json_agg(g ORDER BY name) FROM sales.guarantors g WHERE contract_id=s.id),'[]'))
 FROM sales.registry s WHERE id=$1 AND (terminated_at IS NOT NULL)=$2`, r.PathValue("id"), r.URL.Query().Get("filter") == "terminated")
}
func (m *module) calculate(ctx context.Context, t terms) (plan, error) {
	var disabled []string
	if err := m.host.DB.QueryRowContext(ctx, "SELECT ARRAY(SELECT module FROM workspace_plugins WHERE NOT enabled)").Scan(pq.Array(&disabled)); err != nil {
		return plan{}, errors.New("Не удалось загрузить настройки расширений")
	}
	body, _ := json.Marshal(t)
	raw, err := m.host.Execute(ctx, "sales.v1.Schedule", sdk.Operation{Body: body, Disabled: disabled}, func(data json.RawMessage) (json.RawMessage, error) {
		var adjusted terms
		if json.Unmarshal(data, &adjusted) != nil || adjusted != t {
			return nil, errors.New("terms changed")
		}
		return json.Marshal(t.standard())
	})
	if err != nil {
		return plan{}, errors.New("Расширение не смогло рассчитать график")
	}
	return t.checked(raw)
}
func (m *module) sale(w http.ResponseWriter, r *http.Request) {
	var s sale
	if httpapi.DecodeJSON(w, r, &s) != nil {
		httpapi.WriteError(w, 400, "Проверьте данные рассрочки")
		return
	}
	if len(s.New) > 0 && !m.host.Authorize(r.Context(), sdk.Policy{Rules: []string{"people.manage"}}, sdk.Attributes{}) {
		httpapi.WriteError(w, 403, "Нет прав на создание поручителя")
		return
	}
	extra, err := s.Extra.JSON()
	if err != nil {
		httpapi.WriteError(w, 422, "Проверьте поля расширений")
		return
	}
	cost, err := s.validate()
	if err != nil {
		httpapi.WriteError(w, 422, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 14*time.Second)
	defer cancel()
	actor := ctx.Value(rbac.UserKey).(rbac.User).ID
	preview := r.URL.Path == "/sales/preview"
	key := r.Header.Get("Idempotency-Key")
	data, _ := json.Marshal(s)
	hash := sha256.Sum256(data)
	var id string
	if !preview {
		if !uuid(key) {
			httpapi.WriteError(w, 400, "Нет ключа запроса")
			return
		}
		var digest []byte
		err = m.host.DB.QueryRowContext(ctx, "SELECT id,fingerprint FROM sales.contracts WHERE request_key=$1 AND author=$2", key, actor).Scan(&id, &digest)
		if err == nil {
			if !bytes.Equal(digest, hash[:]) {
				httpapi.WriteError(w, 409, "Запрос уже использован для другой рассрочки")
				return
			}
			httpapi.WriteJSON(w, 200, map[string]string{"id": id})
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			fail(w, err)
			return
		}
	}
	p, err := m.calculate(ctx, s.terms)
	if err != nil {
		httpapi.WriteError(w, 422, err.Error())
		return
	}
	if !preview && !slices.Equal(s.Lines, p.Lines) {
		httpapi.WriteError(w, 409, "График изменился. Рассчитайте его ещё раз")
		return
	}
	s.Lines = p.Lines
	if !checks.Allow(ctx, w, m.host, "sales.v1.CheckContract", "", key, s) {
		return
	}
	tx, err := m.host.DB.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	var customer, person string
	err = tx.QueryRowContext(ctx, `SELECT concat_ws(' ',last_name,first_name,nullif(middle_name,'')),p.id FROM people.clients c JOIN people.persons p ON p.id=c.person_id WHERE c.id=$1 AND c.state='active' AND NOT p.archived FOR SHARE OF c,p`, s.Client).Scan(&customer, &person)
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, 422, "Выберите активного клиента")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	names := make([]string, len(s.Guarantors))
	for i, g := range s.Guarantors {
		if g == person {
			httpapi.WriteError(w, 422, "Клиент не может поручиться за себя")
			return
		}
		err = tx.QueryRowContext(ctx, "SELECT concat_ws(' ',last_name,first_name,nullif(middle_name,'')) FROM people.persons WHERE id=$1 AND NOT archived FOR NO KEY UPDATE", g).Scan(&names[i])
		if err != nil {
			fail(w, err)
			return
		}
	}
	for _, g := range s.New {
		var exists bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM people.contacts WHERE kind='phone' AND value=$1)", g.Phone).Scan(&exists); err != nil {
			fail(w, err)
			return
		}
		if exists {
			httpapi.WriteError(w, 409, "Телефон уже есть в базе. Найдите поручителя по номеру")
			return
		}
		names = append(names, g.Name())
		if !preview {
			gid, e := g.Insert(ctx, tx)
			if e != nil {
				fail(w, e)
				return
			}
			s.Guarantors = append(s.Guarantors, gid)
		}
	}
	if preview {
		httpapi.WriteJSON(w, 200, map[string]any{"cost": cost, "total": s.Total, "lines": p.Lines, "customer": customer, "guarantors": names})
		return
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO sales.contracts(request_key,fingerprint,client_id,customer,signed,first_payment,months,cost,total,initial,author,extra)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, key, hash[:], s.Client, customer, s.Signed, s.First, s.Months, cost, s.Total, s.Initial, actor, extra).Scan(&id)
	exec := func(q string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, q, args...)
		}
	}
	for i, v := range s.Items {
		exec("INSERT INTO sales.items VALUES($1,$2,$3,$4,$5,$6)", id, i+1, v.Name, v.Quantity, v.Buy, v.Sell)
	}
	for _, l := range p.Lines {
		exec("INSERT INTO sales.schedule VALUES($1,$2,$3,$4)", id, l.Num, l.Due, l.Amount)
	}
	for i, g := range s.Guarantors {
		exec("INSERT INTO sales.guarantors VALUES($1,$2,$3)", id, g, names[i])
		exec(`WITH added AS (
 INSERT INTO people.person_roles(person_id,role) VALUES($1,'guarantor') ON CONFLICT DO NOTHING RETURNING person_id
 ) UPDATE people.persons SET revision=revision+1,updated_at=now() FROM added WHERE id=added.person_id`, g)
	}
	var paymentID string
	if err == nil && s.Initial > 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO sales.payments(request_key,contract_id,amount,paid_on,author,is_initial)
 VALUES(gen_random_uuid(),$1,$2,$3,$4,true) RETURNING request_key`, id, s.Initial, s.Signed, actor).Scan(&paymentID)
	}
	if err == nil {
		err = m.host.PublishEvent(ctx, tx, "sales.created.v1", map[string]string{"id": id})
	}
	if err == nil && s.Initial > 0 {
		err = m.host.PublishEvent(ctx, tx, "sales.payment.v1", map[string]string{"id": id, "payment_id": paymentID})
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 201, map[string]string{"id": id})
}
func (m *module) payment(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Extra  sdk.ExtraFields `json:"extra,omitempty"`
		Amount int64           `json:"amount"`
		PaidOn string          `json:"paid_on"`
		Method string          `json:"method"`
		Note   string          `json:"note"`
	}
	id, key := r.PathValue("id"), r.Header.Get("Idempotency-Key")
	if !uuid(id) || !uuid(key) || httpapi.DecodeJSON(w, r, &p) != nil || p.Amount <= 0 || day(p.PaidOn).IsZero() {
		httpapi.WriteError(w, 422, "Проверьте сумму и дату оплаты")
		return
	}
	extra, err := p.Extra.JSON()
	if err != nil {
		httpapi.WriteError(w, 422, "Проверьте поля расширений")
		return
	}
	p.Note = strings.TrimSpace(p.Note)
	if !slices.Contains([]string{"cash", "transfer"}, p.Method) || len([]rune(p.Note)) > 1000 {
		httpapi.WriteError(w, 422, "Проверьте способ оплаты и заметку")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	actor := ctx.Value(rbac.UserKey).(rbac.User).ID
	// Retry a committed receipt without depending on the current plugin state.
	// Repeat under the row lock to cover concurrent first submissions.
	replayed := func(q interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}) bool { var same bool; err := q.QueryRowContext(ctx, "SELECT contract_id=$2 AND amount=$3 AND paid_on=$4 AND author=$5 AND method=$6 AND note=$7 AND extra=$8::jsonb FROM sales.payments WHERE request_key=$1", key, id, p.Amount, p.PaidOn, actor, p.Method, p.Note, extra).Scan(&same); switch {
	case errors.Is(err, sql.ErrNoRows):
		return false
	case err != nil:
		fail(w, err)
	case !same:
		httpapi.WriteError(w, 409, "Ключ уже использован для другой оплаты")
	default:
		w.WriteHeader(204)
	}; return true }
	if m.host.HasHooks != nil && m.host.HasHooks("sales.v1.CheckPayment") && replayed(m.host.DB) {
		return
	}
	if !checks.Allow(ctx, w, m.host, "sales.v1.CheckPayment", id, key, p) {
		return
	}
	tx, err := m.host.DB.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	// Serialize receipts before reading the balance in a fresh statement.
	var signed time.Time
	var total, paid int64
	if err = tx.QueryRowContext(ctx, "SELECT signed,total FROM sales.contracts WHERE id=$1 FOR UPDATE", id).Scan(&signed, &total); err != nil {
		fail(w, err)
		return
	}
	if err = activeContract(ctx, tx, id); err != nil {
		fail(w, err)
		return
	}
	if replayed(tx) {
		return
	}
	if err = tx.QueryRowContext(ctx, "SELECT coalesce(sum(amount),0) FROM sales.payments WHERE contract_id=$1", id).Scan(&paid); err != nil {
		fail(w, err)
		return
	}
	if p.PaidOn < signed.Format(time.DateOnly) || p.Amount > total-paid {
		httpapi.WriteError(w, 422, "Дата оплаты раньше рассрочки или сумма превышает остаток долга")
		return
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO sales.payments(request_key,contract_id,amount,paid_on,author,method,note,extra) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", key, id, p.Amount, p.PaidOn, actor, p.Method, p.Note, extra)
	if err == nil {
		err = m.host.PublishEvent(ctx, tx, "sales.payment.v1", map[string]string{"id": id, "payment_id": key})
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}

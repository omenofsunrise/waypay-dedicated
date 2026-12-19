package installments

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

const schema = `
CREATE TABLE installment_contracts (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 request_id uuid NOT NULL UNIQUE,
 actor text NOT NULL,
 person_id uuid NOT NULL REFERENCES persons(id),
 title text NOT NULL CHECK(length(btrim(title)) BETWEEN 1 AND 180),
 amount bigint NOT NULL CHECK(amount BETWEEN 1 AND 999999999999),
 initial bigint NOT NULL CHECK(initial>=0 AND initial<amount),
 months integer NOT NULL CHECK(months BETWEEN 1 AND 120 AND months<=amount-initial),
 first_due date NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX installment_contracts_person ON installment_contracts(person_id);
CREATE TABLE installment_schedule (
 contract_id uuid NOT NULL REFERENCES installment_contracts(id),
 number integer NOT NULL,
 due date NOT NULL,
 amount bigint NOT NULL CHECK(amount>0),
 PRIMARY KEY(contract_id,number)
);
CREATE TABLE installment_receipts (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 contract_id uuid NOT NULL REFERENCES installment_contracts(id),
 request_id uuid NOT NULL,
 amount bigint NOT NULL CHECK(amount>0),
 actor text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(contract_id,request_id)
);
CREATE VIEW installment_balances AS
 SELECT c.id,c.title,c.person_id,p.full_name,c.amount,c.initial,c.months,c.first_due,c.created_at,
 c.initial+r.paid AS paid,c.amount-c.initial-r.paid AS balance,
 s.next_due,greatest(0,s.due_total-r.paid) AS overdue
 FROM installment_contracts c JOIN persons p ON p.id=c.person_id
 CROSS JOIN LATERAL (SELECT coalesce(sum(amount),0)::bigint AS paid FROM installment_receipts WHERE contract_id=c.id) r
 CROSS JOIN LATERAL (
 SELECT min(due) FILTER(WHERE accumulated>r.paid) AS next_due,
 coalesce(max(accumulated) FILTER(WHERE due < (now() AT TIME ZONE 'UTC')::date),0)::bigint AS due_total
 FROM (SELECT due,sum(amount) OVER(ORDER BY number) AS accumulated FROM installment_schedule WHERE contract_id=c.id) lines
 ) s;`

type module struct {
	db      *sql.DB
	publish sdk.PublishEvent
}

func New() sdk.Module { return &module{} }
func (*module) Manifest() sdk.Manifest {
	return sdk.Manifest{Name: "installments", Version: "1.0.0", DependsOn: []string{"persons"}, Permissions: []sdk.Permission{
		{Key: "installments.read", Description: "Просмотр договоров, графиков и оплат"},
		{Key: "installments.create", Description: "Оформление рассрочек"},
		{Key: "installments.pay", Description: "Регистрация оплат по рассрочкам"},
	}}
}
func (m *module) Register(c *sdk.Context) error {
	m.db, m.publish = c.DB, c.PublishEvent
	if err := c.Migrations.Register(sdk.Migration{Version: 1, Name: "installment_contracts", After: []string{"persons/1"}, UpSQL: schema}); err != nil {
		return err
	}
	for _, route := range []sdk.Route{
		{Method: "GET", Path: "/installments", RequiredPerm: "installments.read", Handler: m.list},
		{Method: "GET", Path: "/installments/{id}", RequiredPerm: "installments.read", Handler: m.detail},
		{Method: "POST", Path: "/installments", RequiredPerm: "installments.create", Handler: m.create},
		{Method: "POST", Path: "/installments/{id}/payments", RequiredPerm: "installments.pay", Handler: m.pay},
	} {
		if err := c.RegisterRoute(route); err != nil {
			return err
		}
	}
	return nil
}

var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`).MatchString

type contract struct {
	Person  string `json:"person_id"`
	Title   string `json:"title"`
	Amount  int64  `json:"amount"`
	Initial int64  `json:"initial"`
	Months  int    `json:"months"`
	First   string `json:"first_due"`
}

func (c *contract) valid() bool {
	c.Title = strings.TrimSpace(c.Title)
	t, err := time.Parse(time.DateOnly, c.First)
	return err == nil && t.Year() >= 1900 && t.Year() <= 9900 && uuid(c.Person) && c.Title != "" && len([]rune(c.Title)) <= 180 && c.Amount > 0 && c.Amount <= 999999999999 && c.Initial >= 0 && c.Months > 0 && c.Months <= 120 && c.Amount-c.Initial >= int64(c.Months)
}
func respond(w http.ResponseWriter, data json.RawMessage, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, 404, "Запись не найдена")
		return
	}
	if err != nil {
		httpapi.WriteError(w, 500, "Не удалось получить данные")
		return
	}
	httpapi.WriteJSON(w, 200, data)
}
func (m *module) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := httpapi.ParsePage(r, 30, 100)
	state := q.Get("status")
	if len(q.Get("search")) > 400 || (state != "" && state != "active" && state != "overdue" && state != "closed") {
		httpapi.WriteError(w, 400, "Проверьте фильтр")
		return
	}
	var out json.RawMessage
	err := m.db.QueryRowContext(r.Context(), `WITH balances AS MATERIALIZED (SELECT *, CASE WHEN balance=0 THEN 'closed' WHEN overdue>0 THEN 'overdue' ELSE 'active' END AS status FROM installment_balances),
 matches AS (SELECT * FROM balances WHERE ($1='' OR status=$1) AND strpos(lower(full_name||' '||title||' '||id::text),lower($2))>0)
 SELECT json_build_object('total',(SELECT count(*) FROM matches),'items',coalesce((SELECT json_agg(t) FROM (SELECT * FROM matches ORDER BY created_at DESC,id LIMIT $3 OFFSET $4)t),'[]'),
 'open',count(*) FILTER(WHERE balance>0),'late',count(*) FILTER(WHERE overdue>0),'balance',coalesce(sum(balance),0)::text,'overdue',coalesce(sum(overdue),0)::text,'paid',coalesce(sum(paid),0)::text)
 FROM balances`, state, strings.TrimSpace(q.Get("search")), p.Limit, p.Offset).Scan(&out)
	respond(w, out, err)
}
func (m *module) detail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuid(id) {
		httpapi.WriteError(w, 400, "Проверьте номер договора")
		return
	}
	var out json.RawMessage
	err := m.db.QueryRowContext(r.Context(), `SELECT json_build_object('contract',b,
 'schedule',(SELECT json_agg(t ORDER BY number) FROM (
 SELECT number,due,amount,least(amount,greatest(0,b.paid-b.initial+amount-sum(amount) OVER(ORDER BY number))) AS paid
 FROM installment_schedule WHERE contract_id=b.id)t),
 'payments',coalesce((SELECT json_agg(t ORDER BY created_at DESC) FROM (SELECT id,amount,created_at,actor FROM installment_receipts WHERE contract_id=b.id)t),'[]'))
 FROM installment_balances b WHERE id=$1`, id).Scan(&out)
	respond(w, out, err)
}
func (m *module) write(w http.ResponseWriter, r *http.Request, event string, do func(context.Context, *sql.Tx, string, string) (string, bool, error)) {
	actor, _ := r.Context().Value(rbac.UserKey).(rbac.User)
	key := r.Header.Get("Idempotency-Key")
	if !uuid(key) || actor.ID == "" {
		httpapi.WriteError(w, 400, "Укажите Idempotency-Key в формате UUID")
		return
	}
	ctx := r.Context()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		httpapi.WriteError(w, 503, "База недоступна")
		return
	}
	defer tx.Rollback()
	id, fresh, err := do(ctx, tx, actor.ID, key)
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, 409, "Проверьте запись, остаток долга и номер операции")
		return
	}
	payload := map[string]string{"id": id}
	if event == "payment" {
		payload["contract_id"] = r.PathValue("id")
	}
	if err == nil && fresh {
		err = m.publish(ctx, tx, "installments."+event+".v1", payload)
	}
	if err != nil || tx.Commit() != nil {
		httpapi.WriteError(w, 500, "Проверьте состояние операции перед повтором")
		return
	}
	httpapi.WriteJSON(w, 200, payload)
}
func (m *module) create(w http.ResponseWriter, r *http.Request) {
	var c contract
	if httpapi.DecodeJSON(w, r, &c) != nil || !c.valid() {
		httpapi.WriteError(w, 400, "Проверьте условия рассрочки")
		return
	}
	m.write(w, r, "created", func(ctx context.Context, tx *sql.Tx, actor, key string) (string, bool, error) {
		var id string
		args := []any{key, actor, c.Person, c.Title, c.Amount, c.Initial, c.Months, c.First}
		err := tx.QueryRowContext(ctx, `INSERT INTO installment_contracts(request_id,actor,person_id,title,amount,initial,months,first_due)
 SELECT $1,$2,id,$4,$5,$6,$7,$8 FROM persons WHERE id=$3 AND NOT is_deleted
 ON CONFLICT(request_id) DO NOTHING RETURNING id`, args...).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			err = tx.QueryRowContext(ctx, `SELECT id FROM installment_contracts WHERE request_id=$1 AND actor=$2 AND person_id=$3 AND title=$4 AND amount=$5 AND initial=$6 AND months=$7 AND first_due=$8`, args...).Scan(&id)
			return id, false, err
		}
		if err != nil {
			return "", false, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO installment_schedule SELECT id,n,(first_due+make_interval(months=>n-1))::date,(amount-initial)/months+CASE WHEN n<=(amount-initial)%months THEN 1 ELSE 0 END FROM installment_contracts CROSS JOIN LATERAL generate_series(1,months)n WHERE id=$1`, id)
		return id, true, err
	})
}
func (m *module) pay(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Amount int64 `json:"amount"`
	}
	cid := r.PathValue("id")
	if !uuid(cid) || httpapi.DecodeJSON(w, r, &input) != nil || input.Amount <= 0 || input.Amount > 999999999999 {
		httpapi.WriteError(w, 400, "Проверьте сумму платежа")
		return
	}
	m.write(w, r, "payment", func(ctx context.Context, tx *sql.Tx, actor, key string) (string, bool, error) {
		var id string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM installment_contracts WHERE id=$1 FOR UPDATE`, cid).Scan(&id); err != nil {
			return "", false, err
		}
		args := []any{cid, key, input.Amount, actor}
		err := tx.QueryRowContext(ctx, `INSERT INTO installment_receipts(contract_id,request_id,amount,actor)
 SELECT id,$2,$3,$4 FROM installment_balances WHERE id=$1 AND balance>=$3
 ON CONFLICT(contract_id,request_id) DO NOTHING RETURNING id`, args...).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			err = tx.QueryRowContext(ctx, `SELECT id FROM installment_receipts WHERE contract_id=$1 AND request_id=$2 AND amount=$3 AND actor=$4`, args...).Scan(&id)
			return id, false, err
		}
		return id, true, err
	})
}

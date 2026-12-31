package people

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
	"waypay_dedicated/internal/comments"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/modules/checks"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

//go:embed schema.sql
var schema string

//go:embed links.sql
var links string

type module struct {
	db   *sql.DB
	host *sdk.Context
}

func New() sdk.Module { return &module{} }
func (*module) Manifest() sdk.Manifest {
	return sdk.Manifest{Name: "people", Version: "1.0.0", DependsOn: []string{"employees"}, Permissions: []sdk.Permission{
		{Key: "people.comment", Description: "Добавление комментариев к клиентам"},
		{Key: "people.read", Description: "Просмотр людей, контактов и клиентов"},
		{Key: "people.manage", Description: "Изменение людей, контактов и клиентов"},
		{Key: "documents.read", Description: "Просмотр документов и скачивание файлов"},
		{Key: "documents.manage", Description: "Добавление и архивирование документов"},
	}}
}

const extraFields = `ALTER TABLE people.persons ADD COLUMN extra jsonb NOT NULL DEFAULT '{}' CHECK (octet_length(extra::text)<=131072);`

const attachments = `
ALTER TABLE people.documents DROP CONSTRAINT documents_number_check;
ALTER TABLE people.documents ADD CONSTRAINT documents_number_check
 CHECK (kind <> 'Паспорт' OR btrim(number)<>'');
DROP INDEX people.active_document;
CREATE UNIQUE INDEX active_document ON people.documents(kind,series,number)
 WHERE NOT archived AND btrim(number)<>'';
`

func (m *module) Register(c *sdk.Context) error {
	m.db = c.DB
	m.host = c
	if err := c.DeclareOperation("people.v1.NormalizePerson", "people.manage"); err != nil {
		return err
	}
	if err := c.DeclareOperation("people.v1.CheckPerson", "people.manage"); err != nil {
		return err
	}
	if err := c.Migrations.Register(sdk.Migration{Version: 1, Name: "people", After: []string{"employees/2"}, UpSQL: schema}, sdk.Migration{Version: 2, Name: "employee_person", UpSQL: links}, sdk.Migration{Version: 3, Name: "extension_fields", UpSQL: extraFields}); err != nil {
		return err
	}
	if err := comments.Clients(c); err != nil {
		return err
	}
	if err := c.Migrations.Register(sdk.Migration{Version: 5, Name: "document_attachments", UpSQL: attachments}); err != nil {
		return err
	}
	for _, a := range []struct {
		method, path, perm string
		fn                 http.HandlerFunc
	}{
		{"GET", "/people", "people.read", m.list}, {"GET", "/clients", "people.read", m.list},
		{"GET", "/clients/{id}/actions", "people.manage", m.clientActions}, {"POST", "/clients/{id}/actions", "people.manage", m.clientActions},
		{"GET", "/people/{id}", "people.read", m.get}, {"POST", "/people", "people.manage", m.save}, {"PUT", "/people/{id}", "people.manage", m.save},
		{"GET", "/people/{id}/documents", "documents.read", m.documents}, {"POST", "/people/{id}/documents", "documents.manage", m.upload},
		{"PATCH", "/documents/{id}", "documents.manage", m.archive}, {"GET", "/files/{id}", "documents.read", m.download},
	} {
		if err := c.RegisterRoute(sdk.Route{Method: a.method, Path: a.path, RequiredPerm: a.perm, Handler: func(w http.ResponseWriter, r *http.Request) {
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
		httpapi.WriteError(w, 404, "Запись не найдена")
	case errors.As(err, &pg) && pg.Code == "23505":
		msg := map[string]string{"one_phone": "Телефон уже указан в другой карточке", "one_primary": "Выберите один основной контакт каждого типа", "active_document": "Такой документ уже зарегистрирован", "employees_person_id_key": "Сотрудник уже связан с другим человеком"}[pg.ConstraintName]
		if msg == "" {
			msg = "Проверьте повторяющиеся контакты и роли"
		}
		httpapi.WriteError(w, 409, msg)
	case pg != nil && (strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23")):
		httpapi.WriteError(w, 422, "Проверьте значения полей и связанные записи")
	default:
		httpapi.WriteError(w, 500, "Не удалось обработать запись")
	}
}
func (m *module) query(w http.ResponseWriter, r *http.Request, q string, args ...any) {
	var result json.RawMessage
	if err := m.db.QueryRowContext(r.Context(), q, args...).Scan(&result); err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 200, result)
}
func (m *module) get(w http.ResponseWriter, r *http.Request) {
	m.query(w, r, "SELECT to_jsonb(p)||jsonb_build_object('extra',s.extra) FROM people.cards p JOIN people.persons s USING(id) WHERE id=$1", r.PathValue("id"))
}

var separators = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", "+", "")

func digits(s string) string {
	d := separators.Replace(s)
	if len(d) == 11 && d[0] == '8' {
		d = "7" + d[1:]
	}
	return d
}
func (m *module) list(w http.ResponseWriter, r *http.Request) {
	p := httpapi.ParsePage(r, 30, 100)
	v := r.URL.Query()
	search := strings.TrimSpace(v.Get("search"))
	m.query(w, r, `WITH matches AS (
 SELECT p.id,p.updated_at FROM people.persons p LEFT JOIN people.clients c ON c.person_id=p.id
 WHERE (NOT $1 OR c.id IS NOT NULL) AND 
 CASE WHEN $2='archived' THEN p.archived OR ($1 AND c.state='archived')
 ELSE NOT p.archived AND (NOT $1 OR c.state<>'archived') AND ($2='' OR c.state=$2) END
 AND ($3='' OR strpos(lower(concat_ws(' ',last_name,first_name,middle_name)),lower($3))>0 OR EXISTS(
 SELECT FROM people.contacts WHERE person_id=p.id AND (strpos(value,lower($3))>0 OR (kind='phone' AND $4<>'' AND strpos(value,$4)>0))))
 ) SELECT json_build_object('total',(SELECT count(*) FROM matches),'items',coalesce(json_agg(to_jsonb(p)||jsonb_build_object('extra',s.extra) ORDER BY p.updated_at DESC,p.id),'[]'))
 FROM (SELECT id FROM matches ORDER BY updated_at DESC,id LIMIT $5 OFFSET $6) ids JOIN people.cards p USING(id) JOIN people.persons s USING(id)`, r.URL.Path == "/clients", v.Get("status"), search, digits(search), p.Limit, p.Offset)
}

type contact struct {
	Kind    string `json:"kind"`
	Value   string `json:"value"`
	Primary bool   `json:"primary"`
}
type card struct {
	Extra        sdk.ExtraFields `json:"extra,omitempty"`
	Last         string          `json:"last_name"`
	First        string          `json:"first_name"`
	Middle       string          `json:"middle_name"`
	Birth        string          `json:"birth_date"`
	Registration string          `json:"registration_address"`
	Actual       string          `json:"actual_address"`
	Employee     string          `json:"employee_id"`
	Client       string          `json:"client"`
	Archived     bool            `json:"archived"`
	Contacts     []contact       `json:"contacts"`
	Roles        []string        `json:"roles"`
	Revision     int64           `json:"revision"`
}

var phone = regexp.MustCompile("^[+]?[0-9 ()-]+$")
var number = regexp.MustCompile("^[1-9][0-9]{9,14}$")

func validDate(s string) bool {
	if s == "" {
		return true
	}
	d, e := time.Parse(time.DateOnly, s)
	return e == nil && d.Year() > 0 && !d.After(time.Now())
}

var personName = regexp.MustCompile(`^\p{L}[\p{L}\p{M}]*(?:[ '’-]\p{L}[\p{L}\p{M}]*)*$`)

func (c *card) validate() string {
	c.First = strings.TrimSpace(c.First)
	c.Last = strings.TrimSpace(c.Last)
	c.Middle = strings.TrimSpace(c.Middle)
	if !personName.MatchString(c.First) || !personName.MatchString(c.Last) || (c.Middle != "" && !personName.MatchString(c.Middle)) {
		return "Проверьте ФИО. Допустимы буквы, пробелы, дефисы и апострофы"
	}
	if !validDate(c.Birth) || len(c.Contacts) > 30 {
		return "Проверьте дату рождения и количество контактов"
	}
	primary := map[string]int{}
	for i := range c.Contacts {
		a := &c.Contacts[i]
		a.Value = strings.TrimSpace(a.Value)
		switch a.Kind {
		case "phone":
			d := digits(a.Value)
			if len(d) == 10 && !strings.HasPrefix(a.Value, "+") {
				d = "7" + d
			}
			if !phone.MatchString(a.Value) || !number.MatchString(d) {
				return "Проверьте номер телефона"
			}
			a.Value = "+" + d
		case "email":
			a.Value = strings.ToLower(a.Value)
			addr, err := mail.ParseAddress(a.Value)
			if err != nil || addr.Address != a.Value {
				return "Проверьте адрес электронной почты"
			}
		default:
			return "Неизвестный тип контакта"
		}
		primary[a.Kind] += 0
		if a.Primary {
			primary[a.Kind]++
		}
	}
	for _, n := range primary {
		if n != 1 {
			return "Выберите основной контакт каждого типа"
		}
	}
	return ""
}
func (m *module) save(w http.ResponseWriter, r *http.Request) {
	var c card
	documentCount := 0
	input := r
	if typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); typ == "multipart/form-data" {
		u, _ := r.Context().Value(rbac.UserKey).(rbac.User)
		if r.Method != http.MethodPost || !rbac.NewEngine().Can(u, "documents.manage") {
			httpapi.WriteError(w, 403, "Недостаточно прав")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 21<<20)
		if r.ParseMultipartForm(5<<20) != nil {
			httpapi.WriteError(w, 400, "Проверьте файлы и размер запроса")
			return
		}
		defer r.MultipartForm.RemoveAll()
		count, err := strconv.Atoi(r.PostForm.Get("document_count"))
		if err != nil || count < 1 || count > 10 {
			httpapi.WriteError(w, 400, "Проверьте количество документов")
			return
		}
		documentCount = count
		// Keep attachments and passport details outside the person hook payload.
		input = r.WithContext(r.Context())
		input.Body = io.NopCloser(strings.NewReader(r.PostForm.Get("person")))
	}
	if httpapi.DecodeJSON(w, input, &c) != nil {
		httpapi.WriteError(w, 400, "Некорректная карточка")
		return
	}
	normalized, err := checks.Transform(r.Context(), m.host, "people.v1.NormalizePerson", r.PathValue("id"), c)
	if err != nil {
		httpapi.WriteError(w, 422, "Расширение не смогло обработать карточку клиента")
		return
	}
	c.First, c.Last, c.Middle = normalized.First, normalized.Last, normalized.Middle
	c.Registration, c.Actual, c.Contacts = normalized.Registration, normalized.Actual, normalized.Contacts
	extra, err := c.Extra.JSON()
	if err != nil {
		httpapi.WriteError(w, 422, "Проверьте поля расширений")
		return
	}
	if msg := c.validate(); msg != "" {
		httpapi.WriteError(w, 422, msg)
		return
	}
	ctx := r.Context()
	if !checks.Allow(ctx, w, m.host, "people.v1.CheckPerson", r.PathValue("id"), "", c) {
		return
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	id := r.PathValue("id")
	args := []any{c.Last, c.First, c.Middle, c.Birth, c.Registration, c.Actual, c.Archived, extra}
	var rev int64
	if id == "" {
		err = tx.QueryRowContext(ctx, `INSERT INTO people.persons(last_name,first_name,middle_name,birth_date,registration_address,actual_address,archived,extra)
 VALUES($1,$2,$3,nullif($4,'')::date,$5,$6,$7,$8) RETURNING id,revision`, args...).Scan(&id, &rev)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE people.persons SET last_name=$1,first_name=$2,middle_name=$3,birth_date=nullif($4,'')::date,
 registration_address=$5,actual_address=$6,archived=$7,extra=extra||$8::jsonb,updated_at=now(),revision=revision+1 WHERE id=$9 AND revision=$10 RETURNING revision`, append(args, id, c.Revision)...).Scan(&rev)
		if errors.Is(err, sql.ErrNoRows) {
			httpapi.WriteError(w, 409, "Карточка изменилась. Обновите страницу")
			return
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	var old string
	err = tx.QueryRowContext(ctx, "SELECT coalesce((SELECT id::text FROM employees WHERE person_id=$1),'')", id).Scan(&old)
	if err != nil {
		fail(w, err)
		return
	}
	exec := func(q string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, q, args...)
		}
	}
	if old != c.Employee {
		u := ctx.Value(rbac.UserKey).(rbac.User)
		if !rbac.NewEngine().Can(u, "employees.manage") {
			httpapi.WriteError(w, 403, "Недостаточно прав")
			return
		}
		exec("UPDATE employees SET person_id=NULL WHERE person_id=$1", id)
		if c.Employee != "" {
			if err == nil {
				var linked string
				err = tx.QueryRowContext(ctx, "UPDATE employees SET person_id=$1 WHERE id=$2 AND person_id IS NULL RETURNING id", id, c.Employee).Scan(&linked)
				if errors.Is(err, sql.ErrNoRows) {
					httpapi.WriteError(w, 409, "Сотрудник не найден или уже связан с другой карточкой")
					return
				}
			}
		}
	}
	exec("DELETE FROM people.contacts WHERE person_id=$1", id)
	for _, a := range c.Contacts {
		exec("INSERT INTO people.contacts VALUES($1,$2,$3,$4)", id, a.Kind, a.Value, a.Primary)
	}
	exec("DELETE FROM people.person_roles WHERE person_id=$1", id)
	exec("INSERT INTO people.person_roles SELECT $1,unnest($2::text[])", id, pq.Array(c.Roles))
	if c.Client != "" {
		exec(`INSERT INTO people.clients(person_id,state) VALUES($1,$2) ON CONFLICT(person_id) DO UPDATE SET state=excluded.state`, id, c.Client)
	} else {
		exec("UPDATE people.clients SET state='archived' WHERE person_id=$1", id)
	}
	if err == nil {
		for i := range documentCount {
			if _, ok := insertDocument(w, r, tx, id, "doc:"+strconv.Itoa(i)+":"); !ok {
				return
			}
		}
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 200, map[string]any{"id": id, "revision": rev})
}

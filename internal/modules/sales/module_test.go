package sales

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestSchedule(t *testing.T) {
	v := terms{Total: 1001, Initial: 100, Signed: "2024-01-01", First: "2024-01-31", Months: 3}
	p := v.standard()
	if p.Lines[1].Amount != 301 || p.Lines[2].Due != "2024-02-29" || p.Lines[3].Due != "2024-03-31" {
		t.Fatal(p)
	}
	for i, change := range []func([]line){
		func(l []line) { l[1].Amount++ },
		func(l []line) { l[1].Amount = 0; l[2].Amount += 301 },
		func(l []line) { l[0].Amount--; l[1].Amount++ },
		func(l []line) { l[2].Num = 3 },
		func(l []line) { l[2].Due = l[1].Due },
		func(l []line) { l[2].Due = "2024-02-30" },
		func(l []line) { l[3].Due = "2030-01-01" },
	} {
		p := v.standard()
		change(p.Lines)
		raw, _ := json.Marshal(p)
		if _, err := v.checked(raw); err == nil {
			t.Fatalf("invalid result %d", i)
		}
	}
	full, _ := json.Marshal(v.standard())
	if _, err := v.checked([]byte(strings.Replace(string(full), `"num":0,`, "", 1))); err == nil {
		t.Fatal("missing initial line number")
	}
	v.Initial = 0
	p = v.standard()
	p.Lines[0].Due = "2024-02-01"
	raw, _ := json.Marshal(p)
	if _, err := v.checked(raw); err != nil || p.Lines[0].Num != 1 {
		t.Fatal(p, err)
	}
}

func TestSalePostgres(t *testing.T) {
	url := os.Getenv("WAYPAY_SALES_TEST_URL")
	if url == "" {
		t.Skip("requires disposable database with no people or sales schema")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	read := func(name string) string {
		b, e := os.ReadFile("../people/" + name + ".sql")
		if e != nil {
			t.Fatal(e)
		}
		return strings.ReplaceAll(string(b), "public.employees", "people.employees")
	}
	if _, err = db.Exec("CREATE SCHEMA people;CREATE TABLE people.employees(id uuid PRIMARY KEY);" + strings.TrimPrefix(read("schema"), "CREATE SCHEMA people;") + read("links") + schema + removeSupplier + payments + removeDelivery); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA sales,people CASCADE")
	var removed bool
	if err = db.QueryRow(`SELECT to_regclass('sales.deliveries') IS NULL AND NOT EXISTS (
 SELECT FROM information_schema.columns WHERE table_schema='sales' AND table_name='contracts' AND column_name='purchased')`).Scan(&removed); err != nil || !removed {
		t.Fatalf("obsolete sales schema remains or check failed: %v", err)
	}
	_, err = db.Exec(`CREATE TEMP TABLE workspace_plugins(module text,enabled bool);
 INSERT INTO people.persons(last_name,first_name,middle_name,registration_address,actual_address) VALUES('Тест','Клиент','','',''),('Тест','Поручитель','','','');
 INSERT INTO people.clients(person_id,state) SELECT id,'active' FROM people.persons WHERE first_name='Клиент';`)
	if err != nil {
		t.Fatal(err)
	}
	var client, g string
	if err = db.QueryRow("SELECT c.id,p.id FROM people.clients c JOIN people.persons p ON p.id<>c.person_id").Scan(&client, &g); err != nil {
		t.Fatal(err)
	}
	var after func(plan)
	publish := true
	m := module{&sdk.Context{DB: db, Authorize: func(context.Context, sdk.Policy, sdk.Attributes) bool { return true },
		Execute: func(ctx context.Context, name string, op sdk.Operation, core func(json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
			data, e := core(op.Body)
			if after == nil || e != nil {
				return data, e
			}
			var p plan
			json.Unmarshal(data, &p)
			after(p)
			return json.Marshal(p)
		}, PublishEvent: func(context.Context, *sql.Tx, string, any) error {
			if !publish {
				return context.Canceled
			}
			return nil
		}}}
	var id string
	key := "00000000-0000-4000-8000-000000000003"
	call := func(h http.HandlerFunc, path, body string, status int) string {
		method := "POST"
		if path == "/sales/settings/numbering" {
			method = "PUT"
		}
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = r.WithContext(context.WithValue(t.Context(), rbac.UserKey, rbac.User{ID: "test"}))
		r.SetPathValue("id", id)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	const settings = "/sales/settings/numbering"
	checkNumber := func(current, minimum int64) {
		var actual numbering
		if err := json.Unmarshal([]byte(call(m.numbering, settings, "", 200)), &actual); err != nil || actual != (numbering{current, minimum}) {
			t.Fatal(actual, err)
		}
	}
	checkNumber(0, 0)
	call(m.setNumbering, settings, `{"current":-1,"expected":0}`, 422)
	call(m.setNumbering, settings, `{"current":500,"expected":0}`, 200)
	checkNumber(500, 0)
	call(m.setNumbering, settings, `{"current":1,"expected":0}`, 409)
	body := `{"client_id":"` + client + `","signed":"2024-01-02","first":"2024-02-01","months":2,"initial":100,"items":[{"name":"Товар","quantity":2,"buy":200,"sell":301}],"guarantors":["` + g + `"],"new_guarantors":[{"first_name":"Имя","last_name":"Фамилия","phone":"89001112233"}]}`
	after = func(p plan) { p.Lines[1].Amount++ }
	call(m.sale, "/sales/preview", body, 422)
	after = nil
	var p plan
	json.Unmarshal([]byte(call(m.sale, "/sales/preview", body, 200)), &p)
	lines, _ := json.Marshal(p.Lines)
	body = body[:len(body)-1] + `,"lines":` + string(lines) + "}"
	after = func(p plan) { p.Lines[1].Amount++; p.Lines[2].Amount-- }
	call(m.sale, "/sales", body, 409)
	after = nil
	publish = false
	call(m.sale, "/sales", body, 500)
	publish = true
	checkNumber(501, 0)
	call(m.setNumbering, settings, `{"current":500,"expected":501}`, 200)
	var result struct{ ID string }
	json.Unmarshal([]byte(call(m.sale, "/sales", body, 201)), &result)
	id = result.ID
	call(m.sale, "/sales", body, 200)
	checkNumber(501, 501)
	call(m.setNumbering, settings, `{"current":499,"expected":501}`, 422)
	checkNumber(501, 501)
	call(m.list, "/sales?client="+client, "", 200)
	path := "/sales/" + id + "/payments"
	receipt := `{"paid_on":"2024-01-02","amount":100}`
	call(m.payment, path, strings.Replace(receipt, "01-02", "01-01", 1), 422)
	publish = false
	call(m.payment, path, receipt, 500)
	publish = true
	call(m.payment, path, receipt, 204)
	call(m.payment, path, receipt, 204)
	call(m.payment, path, strings.Replace(receipt, "100", "200", 1), 409)
	key = "00000000-0000-4000-8000-000000000004"
	call(m.payment, path, strings.Replace(receipt, "100", "503", 1), 422)
	var detail struct {
		Total         int
		Guarantors    []any
		Signed        string
		Created       string `json:"created_at"`
		Paid, Balance int
		Payments      []any
	}
	json.Unmarshal([]byte(call(m.detail, "/sales/"+id, "", 200)), &detail)
	if detail.Total != 602 || len(detail.Guarantors) != 2 || detail.Signed != "2024-01-02" || detail.Created == "" || detail.Paid != 100 || detail.Balance != 502 || len(detail.Payments) != 1 {
		t.Fatal(detail)
	}
	call(m.payment, path, strings.Replace(receipt, "100", "502", 1), 204)
	json.Unmarshal([]byte(call(m.detail, "/sales/"+id, "", 200)), &detail)
	if detail.Balance != 0 || detail.Paid != 602 || len(detail.Payments) != 2 {
		t.Fatal(detail)
	}
	if _, err = db.Exec("UPDATE sales.schedule SET amount=1"); err == nil {
		t.Fatal("mutable schedule")
	}
}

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
	"waypay_dedicated/internal/modules/checks"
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
	if _, err = db.Exec("CREATE SCHEMA people;CREATE TABLE people.employees(id uuid PRIMARY KEY);" + strings.TrimPrefix(read("schema"), "CREATE SCHEMA people;") + read("links") + schema + removeSupplier + payments + removeDelivery + lifecycle + initialPayment + details + extraFields + methodsSQL); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA sales,people CASCADE")
	var removed bool
	if err = db.QueryRow(`SELECT to_regclass('sales.deliveries') IS NULL AND NOT EXISTS (
 SELECT FROM information_schema.columns WHERE table_schema='sales' AND table_name='contracts' AND column_name='purchased')`).Scan(&removed); err != nil || !removed {
		t.Fatalf("obsolete sales schema remains or check failed: %v", err)
	}
	_, err = db.Exec(`CREATE TABLE sales.workspace_plugins(module text,enabled bool);SET search_path=sales,public;` + stagesSQL + deferSQL + ledgerSQL + cashSQL + investorAccountsSQL + budgetSQL + `
 INSERT INTO people.persons(last_name,first_name,middle_name,registration_address,actual_address) VALUES('Тест','Клиент','','',''),('Тест','Поручитель','','','');
 INSERT INTO people.clients(person_id,state) SELECT id,'blacklisted' FROM people.persons WHERE first_name='Клиент';`)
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
			if name != "sales.v1.Schedule" || after == nil || e != nil {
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
	actor := "test"
	call := func(h http.HandlerFunc, path, body string, status int) string {
		method := "POST"
		if path == "/sales/settings/numbering" || strings.HasSuffix(path, "/favorite") || strings.HasSuffix(path, "/schedule-note") {
			method = "PUT"
		}
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = r.WithContext(context.WithValue(t.Context(), rbac.UserKey, rbac.User{ID: actor}))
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
	body := `{"extra":{"wp:demo:ref":"ABC"},"investor_id":"00000000-0000-4000-8000-000000000001","client_id":"` + client + `","signed":"2024-01-02","first":"2024-02-01","months":2,"initial":100,"items":[{"name":"Товар","quantity":2,"buy":200,"sell":301}],"guarantors":["` + g + `"],"new_guarantors":[{"first_name":"Имя","last_name":"Фамилия","phone":"89001112233"}]}`
	base := m.host.Execute
	m.host.HasHooks = func(name string) bool { return name == "sales.v1.Pricing" }
	m.host.Execute = func(ctx context.Context, name string, op sdk.Operation, core func(json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
		if name != "sales.v1.Pricing" {
			return base(ctx, name, op, core)
		}
		var adjusted pricing
		if err := json.Unmarshal(op.Body, &adjusted); err != nil {
			return nil, err
		}
		adjusted.Items[0].Sell = 280
		return json.Marshal(adjusted)
	}
	var offer struct {
		Quote      string
		Total      int
		Conditions pricing
	}
	if err := json.Unmarshal([]byte(call(m.sale, "/sales/preview", body, 200)), &offer); err != nil || offer.Total != 560 || offer.Quote == "" || offer.Conditions.Items[0].Sell != 280 {
		t.Fatal("invalid preview", offer, err)
	}
	call(m.sale, "/sales", body, 409)
	discount := m.host.Execute
	m.host.Execute = base
	m.host.HasHooks = nil
	call(m.sale, "/sales", strings.Replace(body, "{", `{"quote":"`+offer.Quote+`",`, 1), 409)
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
	var home struct {
		Balance int
		Latest  *struct{ ID string }
	}
	json.Unmarshal([]byte(call(m.overview, "/sales/overview", "", 200)), &home)
	if home.Balance != 502 || home.Latest == nil || home.Latest.ID != id {
		t.Fatal(home)
	}
	actor = "other"
	json.Unmarshal([]byte(call(m.overview, "/sales/overview", "", 200)), &home)
	if home.Latest != nil {
		t.Fatal("another user's contract")
	}
	actor = "test"
	call(m.overviewCash, "/sales/overview-cash", "", 200)
	call(m.dueToday, "/sales/due-today", "", 200)
	if !strings.Contains(call(m.paymentSearch, "/sales/payment-search?search=501", "", 200), id) {
		t.Fatal("missing payment")
	}
	if _, err = db.Exec(`
CREATE TABLE people.comments(id uuid default gen_random_uuid(),subject_id uuid,body text,author_name text,created_at timestamptz default now());
CREATE TABLE sales.comments(LIKE people.comments INCLUDING DEFAULTS);
INSERT INTO people.comments(subject_id,body) SELECT id,'example note' FROM people.clients;
INSERT INTO sales.comments(subject_id,body) SELECT id,'example note' FROM sales.contracts;
INSERT INTO sales.investors(investor_kind,person_id,nickname) SELECT 'person',person_id,'Demo investor' FROM people.clients;
INSERT INTO people.documents(person_id,kind,series,number,author,issuer) SELECT person_id,'Паспорт','11 22','678912','test','' FROM people.clients;`); err != nil {
		t.Fatal(err)
	}
	search := func(body string, status int) string {
		return call(m.globalSearch, "/sales/global-search", body, status)
	}
	for term, kind := range map[string]string{
		"501": "contracts", "Товар": "contracts", "1122 678912": "documents",
		"example": "clientComments", "note": "contractComments", "Клиент": "payments",
		"Поручитель": "guarantors", "№501": "cash", "investor": "investors", "Тест Клиент": "clients",
	} {
		raw := search(`{"search":"`+term+`"}`, 200)
		if !strings.Contains(raw, `"kind":"`+kind+`"`) || strings.Contains(raw, "678912") {
			t.Fatal(term, raw)
		}
	}
	auth := m.host.Authorize
	m.host.Authorize = func(_ context.Context, policy sdk.Policy, _ sdk.Attributes) bool {
		return len(policy.Rules) == 1 && policy.Rules[0] == "people.read"
	}
	search(`{"search":"1122","kind":"documents"}`, 403)
	if raw := search(`{"search":"example"}`, 200); strings.Contains(raw, "contractComments") || !strings.Contains(raw, "clientComments") {
		t.Fatal(raw)
	}
	m.host.Authorize = auth
	var advance struct {
		Extra         sdk.ExtraFields
		Paid, Balance int
		Payments      []struct {
			Initial bool   `json:"is_initial"`
			Date    string `json:"paid_on"`
			Amount  int
		}
	}
	if e := json.Unmarshal([]byte(call(m.detail, "/sales/"+id, "", 200)), &advance); e != nil || advance.Extra["wp:demo:ref"] != "ABC" || advance.Paid != 100 || advance.Balance != 502 || len(advance.Payments) != 1 || !advance.Payments[0].Initial || advance.Payments[0].Date != "2024-01-02" || advance.Payments[0].Amount != 100 {
		t.Fatal(e, advance)
	}
	call(m.setNumbering, settings, `{"current":499,"expected":501}`, 422)
	checkNumber(501, 501)
	checkList := func(filter string, count int) {
		t.Helper()
		var list struct {
			Total int
			Items []struct{ Overdue int }
		}
		raw := call(m.list, "/sales?client="+client+"&"+filter, "", 200)
		if err := json.Unmarshal([]byte(raw), &list); err != nil || list.Total != count || len(list.Items) != count {
			t.Fatal(filter, err, raw)
		}
		if count == 1 && filter == "filter=overdue" && list.Items[0].Overdue != 402 {
			t.Fatal(list)
		}
	}
	checkList("filter=mine", 1)
	call(m.favorite, "/sales/"+id+"/favorite", `{"favorite":true}`, 204)
	actor = "other"
	checkList("filter=mine", 0)
	checkList("favorite=true", 1)
	actor = "test"
	path := "/sales/" + id + "/payments"
	receipt := `{"extra":{"wp:demo:transaction":"123"},"method":"cash","note":"Тест","paid_on":"2024-01-02","amount":100}`
	call(m.payment, path, strings.Replace(receipt, "01-02", "01-01", 1), 422)
	publish = false
	call(m.payment, path, receipt, 500)
	publish = true
	call(m.payment, path, receipt, 204)
	call(m.payment, path, receipt, 204)
	call(m.payment, path, strings.Replace(receipt, "100", "200", 1), 409)
	call(m.payment, path, strings.Replace(receipt, "123", "124", 1), 409)
	key = "00000000-0000-4000-8000-000000000004"
	call(m.payment, path, strings.Replace(receipt, "100", "403", 1), 422)
	var detail struct {
		Total         int
		Guarantors    []any
		Signed        string
		Created       string `json:"created_at"`
		Paid, Balance int
		Payments      []any
	}
	json.Unmarshal([]byte(call(m.detail, "/sales/"+id, "", 200)), &detail)
	if detail.Total != 602 || len(detail.Guarantors) != 2 || detail.Signed != "2024-01-02" || detail.Created == "" || detail.Paid != 200 || detail.Balance != 402 || len(detail.Payments) != 2 {
		t.Fatal(detail)
	}
	for _, method := range []string{"", "card", "other", "invalid"} {
		call(m.payment, path, strings.Replace(receipt, "cash", method, 1), 422)
	}
	call(m.scheduleNote, "/sales/"+id+"/schedule-note", `{"num":1,"note":"Позвонить"}`, 204)
	var card struct {
		PersonID string `json:"person_id"`
		Lines    []struct{ Note string }
		Payments []struct{ Method, Note string }
	}
	if e := json.Unmarshal([]byte(call(m.detail, "/sales/"+id, "", 200)), &card); e != nil || card.PersonID == "" || card.Lines[1].Note != "Позвонить" || card.Payments[0].Method != "cash" || card.Payments[0].Note != "Тест" {
		t.Fatal(e, card)
	}
	checkList("filter=overdue", 1)
	call(m.payment, path, `{"method":"transfer","paid_on":"2099-12-31","amount":402}`, 204)
	json.Unmarshal([]byte(call(m.detail, "/sales/"+id, "", 200)), &detail)
	if detail.Balance != 0 || detail.Paid != 602 || len(detail.Payments) != 3 {
		t.Fatal(detail)
	}
	checkList("", 0)
	checkList("filter=archive&favorite=true", 1)
	checkList("filter=overdue", 0)
	key = "00000000-0000-4000-8000-000000000005"
	json.Unmarshal([]byte(call(m.sale, "/sales", strings.Replace(body, "89001112233", "89001112234", 1), 201)), &result)
	id = result.ID
	path = "/sales/" + id
	call(m.payment, path+"/payments", receipt, 204)
	call(m.favorite, path+"/favorite", `{"favorite":true}`, 204)
	publish = false
	call(m.terminate, path+"/terminate", "{}", 500)
	checkList("favorite=true", 1)
	publish = true
	call(m.terminate, path+"/terminate", "{}", 204)
	for _, filter := range []string{"", "filter=mine", "filter=overdue", "favorite=true"} {
		checkList(filter, 0)
	}
	checkList("filter=terminated", 1)
	checkList("filter=archive", 1)
	call(m.detail, path, "", 404)
	call(m.detail, path+"?filter=terminated", "", 200)
	key = "00000000-0000-4000-8000-000000000006"
	call(m.payment, path+"/payments", receipt, 404)
	call(m.favorite, path+"/favorite", `{"favorite":true}`, 404)
	var total int
	if err = db.QueryRow("SELECT sum(total) FROM sales.summary").Scan(&total); err != nil || total != 602 {
		t.Fatal(err, total)
	}
	key = "00000000-0000-4000-8000-000000000007"
	zero := strings.Split(body, `,"lines":`)[0] + "}"
	zero = strings.Replace(strings.Replace(zero, "89001112233", "89001112235", 1), `"initial":100`, `"initial":0`, 1)
	json.Unmarshal([]byte(call(m.sale, "/sales/preview", zero, 200)), &p)
	lines, _ = json.Marshal(p.Lines)
	zero = zero[:len(zero)-1] + `,"lines":` + string(lines) + "}"
	json.Unmarshal([]byte(call(m.sale, "/sales", zero, 201)), &result)
	id = result.ID
	if e := json.Unmarshal([]byte(call(m.detail, "/sales/"+id, "", 200)), &advance); e != nil || advance.Paid != 0 || advance.Balance != 602 || len(advance.Payments) != 0 {
		t.Fatal(e, advance)
	}
	key = "00000000-0000-4000-8000-000000000008"
	m.host.HasHooks = func(name string) bool { return name == "sales.v1.Pricing" }
	m.host.Execute = discount
	draft := strings.Replace(strings.Split(body, `,"lines":`)[0]+"}", "89001112233", "89001112236", 1)
	var priced struct {
		Quote string
		Lines []line
	}
	if err = json.Unmarshal([]byte(call(m.sale, "/sales/preview", draft, 200)), &priced); err != nil {
		t.Fatal(err)
	}
	lines, _ = json.Marshal(priced.Lines)
	confirmed := draft[:len(draft)-1] + `,"lines":` + string(lines) + `,"quote":"` + priced.Quote + `"}`
	if err = json.Unmarshal([]byte(call(m.sale, "/sales", confirmed, 201)), &result); err != nil {
		t.Fatal(err)
	}
	m.host.HasHooks = nil
	m.host.Execute = base
	call(m.sale, "/sales", confirmed, 200)
	id = result.ID
	if err = json.Unmarshal([]byte(call(m.detail, "/sales/"+id, "", 200)), &detail); err != nil || detail.Total != 560 || detail.Balance != 460 {
		t.Fatal(detail, err)
	}
	if _, err = db.Exec("UPDATE sales.schedule SET amount=1"); err == nil {
		t.Fatal("mutable schedule")
	}
	const ownID = "00000000-0000-4000-8000-000000000001"
	var partner string
	if err = db.QueryRow("SELECT id FROM sales.investors WHERE investor_kind='person'").Scan(&partner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO sales.investor_share_history(investor_id,effective_on,share,recorded_by)
 VALUES ($1,'2024-01-02',0.60,'test'),($1,'2024-01-03',0.80,'test')`, partner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO sales.cash_operations(id,kind,to_account_id,investor_id,amount,occurred_on,author)
 SELECT gen_random_uuid(),'investment',account_id,id,10000,'2024-01-01','test' FROM sales.investors WHERE id=$1`, partner); err != nil {
		t.Fatal(err)
	}
	key = "00000000-0000-4000-8000-000000000009"
	external := strings.Replace(strings.Replace(body, "89001112233", "89001112237", 1), ownID, partner, 1)
	if err = json.Unmarshal([]byte(call(m.sale, "/sales", external, 201)), &result); err != nil {
		t.Fatal(err)
	}
	id = result.ID
	key = "00000000-0000-4000-8000-000000000010"
	call(m.payment, "/sales/"+id+"/payments", `{"method":"cash","paid_on":"2024-01-04","amount":251}`, 204)
	if _, err = db.Exec(`INSERT INTO sales.cash_operations(id,kind,from_account_id,to_account_id,investor_id,amount,occurred_on,author)
 SELECT gen_random_uuid(),k,account_id,dest,id,a,'2024-01-05','test' FROM sales.investors CROSS JOIN
 (VALUES ('profit_payout',NULL::uuid,11),('profit_to_budget',(SELECT id FROM sales.company_budget),10)) x(k,dest,a)
 WHERE id=$1`, partner); err != nil {
		t.Fatal(err)
	}
	checkReport := func(owner string, want map[string]float64) {
		t.Helper()
		id = owner
		var got map[string]any
		if err = json.Unmarshal([]byte(call(m.investorReport, "/sales/investors/"+owner+"/report", "", 200)), &got); err != nil {
			t.Fatal(err)
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s got %v want %v", k, got[k], v)
			}
		}
	}
	checkReport(partner, map[string]float64{"percent": 80, "capital": 10000, "open_count": 1, "overdue": 251, "balance": 9930, "investor_expected": 121, "investor_current": 50, "company_expected": 81, "company_current": 30})
	checkReport(ownID, map[string]float64{"partners_expected": 81, "partners_current": 30, "company_expected": 564, "company_current": 202, "open_count": 2, "overdue": 1062})
	if list := call(m.list, "/sales?filter=investor_history&investor="+partner+"&limit=1", "", 200); !strings.Contains(list, result.ID) || !strings.Contains(list, `"total":1`) {
		t.Fatal(list)
	}

	// First insert while the validation hook is running must invalidate an unrestricted preview.
	if _, err = db.Exec("CREATE TEMP TABLE workspace_records(module text,entity text,id text,revision bigint,body jsonb)"); err != nil {
		t.Fatal(err)
	}
	m.host.HasHooks = func(name string) bool { return name == "sales.v1.CheckContract" }
	m.host.Execute = func(ctx context.Context, name string, op sdk.Operation, core func(json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
		if name != "sales.v1.CheckContract" {
			return base(ctx, name, op, core)
		}
		values, e := checks.InvestorValues(ctx, db, "investorterm", "agreements")
		if e != nil || string(values) != "null" {
			t.Fatal(e, string(values))
		}
		if _, e = db.Exec(`INSERT INTO workspace_records VALUES('investorterm','agreements',$1,1,'{"values":{"until":"2024-02-29"}}')`, partner); e != nil {
			t.Fatal(e)
		}
		return core(op.Body)
	}
	call(m.sale, "/sales/preview", strings.Replace(external, "89001112237", "89001112238", 1), 409)

}

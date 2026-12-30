package modules_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func testCash(t *testing.T, db *sql.DB, routes []sdk.Route, draft string) {
	mux := http.NewServeMux()
	for _, r := range routes {
		if strings.HasPrefix(r.Path, "/sales") {
			mux.HandleFunc(r.Method+" "+r.Path, r.Handler)
		}
	}
	ctx := context.WithValue(t.Context(), rbac.UserKey, rbac.User{ID: "operator", Local: true, Roles: []string{"admin"}})
	key := func(n int) string { return fmt.Sprintf("10000000-0000-4000-8000-%012d", n) }
	send := func(path, body string, n int) *httptest.ResponseRecorder {
		method := "POST"
		if body == "" {
			method = "GET"
		} else if strings.HasSuffix(path, "/archive") {
			method = "PUT"
		}
		r := httptest.NewRequest(method, "/sales"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Idempotency-Key", key(n))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	call := func(path, body string, n, status int) string {
		t.Helper()
		w := send(path, body, n)
		if w.Code != status {
			t.Fatalf("%s %d expected %d: %s", path, w.Code, status, w.Body.String())
		}
		return w.Body.String()
	}
	getID := func(raw string) string {
		var x struct{ ID string }
		if json.Unmarshal([]byte(raw), &x) != nil || x.ID == "" {
			t.Fatal(raw)
		}
		return x.ID
	}
	if strings.Count(call("/investor-options", "", 0, 200), "own_company") != 1 {
		t.Fatal("missing company")
	}
	call("/investors", `{"kind":"own_company","nickname":"Компания","investment":1000,"date":"2024-01-01","percent":"72.5"}`, 2, 422)
	investor := getID(call("/investors", `{"nickname":"Тест","investment":1000,"person":{"first_name":"Иван","last_name":"Иванов","phone":"89995551133"},"date":"2024-01-01","percent":"65"}`, 3, 201))
	var bank string
	if err := db.QueryRow("SELECT account_id FROM sales.investors WHERE id=$1", investor).Scan(&bank); err != nil {
		t.Fatal(err)
	}
	call("/investors/"+investor+"/shares", `{"date":"2024-01-02","percent":"80"}`, 4, 200)
	call("/investors/"+investor+"/shares", `{"date":"2024-01-02","percent":"70"}`, 4, 409)
	call("/investors/"+investor+"/shares", `{"date":"2024-01-03","percent":"101"}`, 4, 422)
	if _, err := db.Exec(`INSERT INTO sales.investor_share_history(investor_id,effective_on,share,recorded_by)
 SELECT $1,date '2023-12-01'+n,0.5,'operator' FROM generate_series(0,28) n`, investor); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int{0, 30, 31} {
		var page struct {
			Total int
			Items []struct{ Date string }
		}
		raw := call(fmt.Sprintf("/investors/%s/shares?limit=30&offset=%d", investor, offset), "", 0, 200)
		if json.Unmarshal([]byte(raw), &page) != nil || page.Total != 31 || len(page.Items) != min(30, 31-offset) || (offset == 30 && page.Items[0].Date != "2023-12-01") {
			t.Fatal(raw)
		}
	}
	move := `{"kind":"investment","to":"` + bank + `","date":"2024-01-01","amount":4500,"investor_id":"` + investor + `"}`
	call("/cash", move, 5, 204)
	call("/cash", move, 5, 204)
	call("/cash", strings.Replace(move, "4500", "6000", 1), 5, 409)
	call("/cash", `{"kind":"transfer","from":"`+bank+`","to":"00000000-0000-4000-8000-000000000001","amount":250,"date":"2024-01-02"}`, 6, 204)
	checkBank := func(want int) {
		t.Helper()
		var n int
		if err := db.QueryRow("SELECT balance FROM sales.cash_balances WHERE id=$1", bank).Scan(&n); err != nil || n != want {
			t.Fatal(n, want, err)
		}
	}
	checkBank(5250)
	if !strings.Contains(call("/investors", "", 0, 200), `"capital":5500`) {
		t.Fatal("missing investor balance")
	}
	call("/investors/"+investor+"/archive", `{"archived":true}`, 0, 200)
	call("/cash", move, 7, 422)
	call("/cash/"+key(6)+"/reverse", `{"memo":"Ошибка","date":"2024-01-03"}`, 8, 204)
	checkBank(5500)
	call("/cash/"+key(8)+"/reverse", `{"memo":"Ошибка","date":"2024-01-03"}`, 9, 404)
	call("/cash/"+key(5)+"/reverse", `{"memo":"Ошибка","date":"2023-12-01"}`, 9, 422)
	call("/cash/"+key(5)+"/reverse", `{"memo":" ","date":"2024-01-03"}`, 9, 422)
	draft = strings.Replace(draft, `"initial":100`, `"initial":100,"initial_received":false`, 1)
	draft = strings.Replace(draft, `"investor_id":"00000000-0000-4000-8000-000000000001"`, `"investor_id":"`+investor+`"`, 1)
	call("", draft, 10, 422)
	call("/investors/"+investor+"/archive", `{"archived":false}`, 0, 200)
	path := "/" + getID(call("", draft, 10, 201))
	call("", draft, 10, 200)
	checkBank(5100)
	check := func(paid, balance, initial, receipts int, terminated bool) {
		t.Helper()
		var info struct {
			Paid, Balance int
			Initial       int `json:"initial_paid"`
			Payments      []struct{ Reversed *struct{ Memo string } }
		}
		suffix := ""
		if terminated {
			suffix = "?filter=terminated"
		}
		raw := call(path+suffix, "", 0, 200)
		if err := json.Unmarshal([]byte(raw), &info); err != nil || info.Paid != paid || info.Balance != balance || info.Initial != initial || len(info.Payments) != receipts {
			t.Fatal(info, err)
		}
		if terminated && !strings.Contains(raw, "Ошибка") {
			t.Fatal("lost reversal")
		}
	}
	check(0, 602, 0, 0, false)
	advance := `{"is_initial":true,"amount":100,"paid_on":"2024-01-02","method":"transfer","account_id":"` + bank + `"}`
	pay := path + "/payments"
	call(pay, strings.Replace(advance, bank, "00000000-0000-4000-8000-000000000001", 1), 11, 422)
	same := make(chan int, 2)
	for range 2 {
		go func() { same <- send(pay, advance, 11).Code }()
	}
	for range 2 {
		if status := <-same; status != 204 {
			t.Fatal("concurrent retry", status)
		}
	}
	call(pay, advance, 11, 204)
	call(pay, strings.Replace(advance, "100,", "99,", 1), 11, 409)
	check(100, 502, 100, 1, false)
	for _, query := range []string{"/investors?limit=1&search=Тест", "/investors?limit=1&offset=1&search=Тест", "/investors?limit=1&companyOnly=true"} {
		var batch struct {
			Company struct{ ID string }
			Items   []struct{ ID string }
			Total   int
		}
		raw := call(query, "", 0, 200)
		if json.Unmarshal([]byte(raw), &batch) != nil || batch.Company.ID == "" || (strings.Contains(query, "search") && batch.Total != 1) {
			t.Fatal(query, raw)
		}
		if strings.Contains(query, "offset") || strings.Contains(query, "companyOnly") {
			if len(batch.Items) != 0 {
				t.Fatal(query, raw)
			}
		} else if len(batch.Items) != 1 || batch.Items[0].ID != investor {
			t.Fatal(query, raw)
		}
	}
	checkBank(5200)
	receipt := `{"amount":502,"paid_on":"2024-02-01","method":"transfer","account_id":"` + bank + `"}`
	results := make(chan int, 2)
	start := make(chan struct{})
	for _, n := range []int{12, 13} {
		go func() { <-start; results <- send(pay, receipt, n).Code }()
	}
	close(start)
	a, b := <-results, <-results
	if min(a, b) != 204 || max(a, b) != 422 {
		t.Fatal(a, b)
	}
	check(602, 0, 100, 2, false)
	for offset := range 2 {
		var batch struct {
			Items []struct{ ID string }
			Total int
		}
		raw := call(fmt.Sprintf("%s?collection=payments&limit=1&offset=%d", path, offset), "", 0, 200)
		if json.Unmarshal([]byte(raw), &batch) != nil || batch.Total != 2 || len(batch.Items) != 1 || (batch.Items[0].ID == key(11)) != (offset == 1) {
			t.Fatal(raw)
		}
	}
	call(path+"?collection=related&limit=1", "", 0, 200)
	call(path+"?limit=1", "", 0, 200)
	checkBank(5702)
	rev := "/cash/" + key(11) + "/reverse"
	call(rev, `{"memo":"Ошибка","date":"2024-01-03"}`, 14, 409)
	reversal := `{"memo":"Ошибка","date":"2024-01-03","reopen":true}`
	call(rev, reversal, 14, 204)
	call(rev, reversal, 14, 204)
	call(rev, reversal, 15, 409)
	check(502, 100, 0, 2, false)
	checkBank(5602)
	call(pay, advance, 16, 204)
	check(602, 0, 100, 3, false)
	call(path+"/terminate", "{}", 0, 204)
	call(pay, advance, 17, 404)
	call(pay, advance, 16, 204)
	check(602, 0, 100, 3, true)
	checkBank(5702)
	if !strings.Contains(call("/cash?account="+bank, "", 0, 200), `"terminated":true`) {
		t.Fatal("lost terminated contract")
	}

	const budget = "00000000-0000-4000-8000-000000000003"
	post := func(kind, from, to, owner string, n, status int) {
		t.Helper()
		call("/cash", fmt.Sprintf(`{"kind":%q,"from":%q,"to":%q,"investor_id":%q,"amount":50,"date":"2024-01-04"}`, kind, from, to, owner), n, status)
	}
	post("capital_to_budget", bank, budget, investor, 20, 204)
	post("profit_to_budget", bank, budget, investor, 21, 204)
	post("budget_withdrawal", budget, "", "", 22, 204)
	post("profit_payout", bank, "", investor, 23, 204)
	post("capital_return", bank, "", investor, 24, 204)
	post("budget_withdrawal", bank, "", "", 25, 422)
	post("transfer", bank, budget, "", 26, 422)
	post("capital_to_budget", bank, "00000000-0000-4000-8000-000000000001", investor, 27, 422)
	checkBank(5502)
	checkBudget := func(income, expenses, capital, profit int) {
		t.Helper()
		var rows []struct {
			ID              string
			Capital, Profit int
			Budget          *struct{ Balance, Income, Expenses int }
		}
		if err := json.Unmarshal([]byte(call("/investors", "", 0, 200)), &rows); err != nil {
			t.Fatal(err)
		}
		var ok, found bool
		for _, row := range rows {
			if row.Budget != nil {
				ok = row.Budget.Balance == income-expenses && row.Budget.Income == income && row.Budget.Expenses == expenses
			}
			if row.ID == investor {
				found = row.Capital == capital && row.Profit == profit
			}
		}
		if !ok || !found {
			t.Fatal("incorrect budget or investor totals", rows)
		}
	}
	checkBudget(100, 50, 5400, 50)
	for n := 24; n >= 20; n-- {
		call("/cash/"+key(n)+"/reverse", `{"memo":"Ошибка","date":"2024-01-05"}`, n+10, 204)
	}
	checkBank(5702)
	checkBudget(0, 0, 5500, 0)
}

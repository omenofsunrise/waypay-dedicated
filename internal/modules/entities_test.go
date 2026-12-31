package modules_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestPreviewEntities(t *testing.T) {
	root, err := os.OpenRoot("../../examples/warehouse")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	m, err := extensions.ReadSource(root)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err = extensions.Preview(mux, extensions.Package{Manifest: m, SHA256: "preview"}, extensions.Integration{}); err != nil {
		t.Fatal(err)
	}
	entityFlow(t, mux)
}
func testEntities(t *testing.T, routes []sdk.Route, db *sql.DB) {
	mux := http.NewServeMux()
	for _, r := range routes {
		if strings.HasPrefix(r.Path, "/workspace/entities/") {
			mux.HandleFunc(r.Method+" "+r.Path, r.Handler)
		}
	}
	entityFlow(t, mux)
	var n int
	if err := db.QueryRow("SELECT count(*) FROM event_outbox WHERE event_type='warehouse.record.v1'").Scan(&n); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if _, err := db.Exec("INSERT INTO workspace_plugins(module,enabled,settings,updated_by) VALUES ('warehouse',false,'{}','operator')"); err != nil {
		t.Fatal(err)
	}
	entityCall(t, mux, "GET", "products", "", 404)
}
func entityCall(t *testing.T, mux *http.ServeMux, method, path, body string, want int) string {
	t.Helper()
	ctx := context.WithValue(t.Context(), rbac.UserKey, rbac.User{ID: "operator", Local: true, Roles: []string{"admin"}})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, "/workspace/entities/warehouse/"+path, strings.NewReader(body)).WithContext(ctx))
	if w.Code != want {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
	}
	return w.Body.String()
}
func entityFlow(t *testing.T, mux *http.ServeMux) {
	call := func(method, path, body string, want int) string {
		t.Helper()
		return entityCall(t, mux, method, path, body, want)
	}
	id := func(raw string) string {
		var v struct{ ID string }
		if err := json.Unmarshal([]byte(raw), &v); err != nil || v.ID == "" {
			t.Fatal(raw)
		}
		return v.ID
	}
	product := id(call("POST", "products", `{"values":{"title":"Телефон"}}`, 201))
	for _, term := range []string{"ЕЛЕФ", product} {
		result := call("GET", "products?search="+term+"&limit=1", "", 200)
		if !strings.Contains(result, product) || !strings.Contains(result, `"total":1`) {
			t.Fatal(result)
		}
	}
	for _, term := range []string{"%25", "title", "absent"} {
		result := call("GET", "products?search="+term, "", 200)
		if !strings.Contains(result, `"total":0`) {
			t.Fatal(result)
		}
	}
	page := call("GET", "products?search=тел&offset=1&limit=1", "", 200)
	if !strings.Contains(page, `"items":[]`) || !strings.Contains(page, `"total":1`) {
		t.Fatal(page)
	}
	call("GET", "products?search="+strings.Repeat("x", 257), "", 400)
	body := `{"state":"new","values":{"product":"` + product + `","quantity":"2"}}`
	call("HEAD", "requests", body, 405)
	call("POST", "requests", strings.Replace(body, product, "missing", 1), 422)
	call("POST", "requests", strings.Replace(body, `"2"`, `"0"`, 1), 422)
	call("POST", "requests", strings.Replace(body, "new", "issued", 1), 422)
	request := id(call("POST", "requests", body, 201))
	change := `{"id":"` + request + `","revision":1,` + strings.Replace(body[1:], "new", "issued", 1)
	call("PUT", "requests", strings.Replace(change, `"2"`, `"3"`, 1), 422)
	call("PUT", "requests", change, 200)
	call("PUT", "requests", change, 409)
	call("PUT", "requests", strings.Replace(strings.Replace(change, "issued", "cancelled", 1), "revision\":1", "revision\":2", 1), 422)
	list := call("GET", "requests?state=new", "", 200)
	if !strings.Contains(list, `"issued":1`) || !strings.Contains(list, `"total":0`) {
		t.Fatal(list)
	}
}

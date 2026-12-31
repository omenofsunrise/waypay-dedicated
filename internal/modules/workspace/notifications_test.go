package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/rbac"
)

func TestNoticeValidation(t *testing.T) {
	for _, body := range []string{
		`{"title":"Test","key":"1","href":"https://example.org"}`,
		`{"title":"Test","key":"1","actions":[{"label":"X","href":"javascript:alert()"}]}`,
		`{"title":"Test","key":"1","actions":[{"label":"X","command":"other:run"}]}`,
		`{"title":"Test","key":"1","actions":[{"label":"X"}]}`,
	} {
		var d delivery
		if json.Unmarshal([]byte(body), &d) != nil || validDelivery(d) {
			t.Fatal(body)
		}
	}
}

func TestInbox(t *testing.T) {
	url := os.Getenv("WAYPAY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires WAYPAY_TEST_DATABASE_URL")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec(strings.ReplaceAll(notificationSchema, "CREATE TABLE", "CREATE TEMP TABLE"))
	exec(`CREATE TEMP TABLE workspace_plugins(module text,enabled boolean);
 CREATE TEMP TABLE employees(id text,active boolean); INSERT INTO employees VALUES ('member',true);
 CREATE TEMP TABLE roles(name text,active boolean); INSERT INTO roles VALUES ('sales',true)`)
	p := extensions.Package{Manifest: extensions.Manifest{ID: "test", UI: &extensions.UI{Permission: "sales.read"}}, SHA256: "v1"}
	m := New([]extensions.Package{p}).(*module)
	m.db = db
	m.authorize = rbac.NewEngine().Authorize
	owner := rbac.User{ID: "owner", Owner: true}
	employee := rbac.User{ID: "user", MembershipID: "member", Roles: []string{"sales"}, Permissions: []string{"sales.read"}}
	request := func(u rbac.User, method, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/workspace/notifications?limit=1", strings.NewReader(body))
		r.SetPathValue("id", "test")
		r.SetPathValue("sha", "v1")
		r = r.WithContext(context.WithValue(r.Context(), rbac.UserKey, u))
		w := httptest.NewRecorder()
		if method == "POST" {
			m.notify(w, r)
		} else {
			m.inbox(w, r)
		}
		if w.Code != status {
			t.Fatalf("%s %d: %s", method, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	check := func(u rbac.User, total, unread int) string {
		t.Helper()
		raw := request(u, "GET", "", 200)
		var data struct {
			Total, Unread int
			Items         []struct{ ID string }
		}
		if json.Unmarshal([]byte(raw), &data) != nil || data.Total != total || data.Unread != unread || len(data.Items) != min(total, 1) {
			t.Fatal(raw)
		}
		if total > 0 {
			return data.Items[0].ID
		}
		return ""
	}
	group := `{"key":"a","title":"Shared","roles":["sales"],"actions":[{"label":"Open","href":"#sales/list"}]}`
	request(employee, "POST", group, 403)
	request(owner, "POST", group, 204)
	request(owner, "POST", group, 204)
	request(owner, "POST", `{"key":"b","title":"Private","employees":["member"]}`, 204)
	request(owner, "POST", `{"key":"c","title":"Later","roles":["sales"],"at":"2100-01-01T10:00:00Z"}`, 204)
	request(owner, "POST", `{"key":"d","title":"Self"}`, 204)
	id := check(employee, 2, 2)
	check(owner, 1, 1)
	other := employee
	other.ID = "other"
	other.MembershipID = "second"
	check(other, 1, 1)
	request(other, "PUT", `{"id":"`+id+`"}`, 204)
	check(employee, 2, 2)
	request(employee, "PUT", `{"id":"`+id+`"}`, 204)
	check(employee, 2, 1)
	request(employee, "PUT", `{"all":true}`, 204)
	check(employee, 2, 0)
	check(other, 1, 1)
	exec("UPDATE workspace_notifications SET due=now() WHERE event_key='c'")
	check(employee, 3, 1)
	other.Roles = nil
	check(other, 0, 0)
	employee.Permissions = nil
	check(employee, 0, 0)
	exec("INSERT INTO workspace_plugins VALUES ('test',false)")
	check(owner, 0, 0)
	request(owner, "POST", group, 403)
}

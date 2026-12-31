package workspace

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"waypay_dedicated/internal/rbac"
)

func TestDashboard(t *testing.T) {
	m := &module{}
	request := func(t *testing.T, user, method, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/workspace/dashboard", strings.NewReader(body))
		if user != "" {
			r = r.WithContext(context.WithValue(r.Context(), rbac.UserKey, rbac.User{ID: user}))
		}
		w := httptest.NewRecorder()
		m.dashboard(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d: %s", method, w.Code, w.Body.String())
		}
		return strings.TrimSpace(w.Body.String())
	}
	request(t, "", "GET", "", 401)
	for _, body := range []string{"null", `[{"id":"a","size":"bad"}]`, `[{"id":"a","size":"half"},{"id":"a","size":"full"}]`, `[{"id":"a","size":"small","user_id":"b"}]`} {
		request(t, "a", "PUT", body, 400)
	}
	t.Run("isolation", func(t *testing.T) {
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
		if _, err = db.Exec(strings.Replace(dashboardSchema, "CREATE TABLE", "CREATE TEMP TABLE", 1)); err != nil {
			t.Fatal(err)
		}
		m.db = db
		request(t, "a", "PUT", `[{"id":"warehouse:pending","size":"medium","hidden":true}]`, 204)
		if request(t, "b", "GET", "", 200) != "[]" || !strings.Contains(request(t, "a", "GET", "", 200), "warehouse:pending") {
			t.Fatal("unexpected saved layout")
		}
		request(t, "a", "PUT", "[]", 204)
		if request(t, "a", "GET", "", 200) != "[]" {
			t.Fatal("reset failed")
		}
	})
}

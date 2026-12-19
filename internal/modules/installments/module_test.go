package installments

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"waypay_dedicated/internal/rbac"
)

func TestLedger(t *testing.T) {
	raw := os.Getenv("WAYPAY_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("requires WAYPAY_TEST_DATABASE_URL")
	}
	cfg, err := pgx.ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*cfg.Copy())
	defer admin.Close()
	namespace := fmt.Sprintf("inst_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + namespace); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP SCHEMA " + namespace + " CASCADE")
	cfg.RuntimeParams["search_path"] = namespace
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE persons(id uuid PRIMARY KEY,full_name text,is_deleted boolean); INSERT INTO persons VALUES('10000000-0000-4000-8000-000000000001','Test',false);CREATE TABLE events(kind text);` + schema); err != nil {
		t.Fatal(err)
	}
	m := module{db: db, publish: func(ctx context.Context, tx *sql.Tx, event string, payload any) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO events VALUES ($1)", event)
		return err
	}}
	call := func(handler http.HandlerFunc, id, body string, key int) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Idempotency-Key", fmt.Sprintf("10000000-0000-4000-8000-%012d", key))
		r.SetPathValue("id", id)
		r = r.WithContext(context.WithValue(r.Context(), rbac.UserKey, rbac.User{ID: "staff"}))
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	order := `{"person_id":"10000000-0000-4000-8000-000000000001","amount":1010,"initial":10,"title":"Test","months":3,"first_due":"2024-01-31"}`
	a := call(m.create, "", order, 1)
	if a.Code != 200 || a.Body.String() != call(m.create, "", order, 1).Body.String() {
		t.Fatal(a.Body.String())
	}
	var result struct{ ID string }
	if err = json.Unmarshal(a.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	id := result.ID
	var dates string
	if err = db.QueryRow("SELECT string_agg(due::text||'='||amount::text,',' ORDER BY number) FROM installment_schedule").Scan(&dates); err != nil || dates != "2024-01-31=334,2024-02-29=333,2024-03-31=333" {
		t.Fatal(dates, err)
	}
	w := call(m.pay, id, `{"amount":400}`, 2)
	if w.Code != 200 || w.Body.String() != call(m.pay, id, `{"amount":400}`, 2).Body.String() || call(m.pay, id, `{"amount":404}`, 2).Code != 409 {
		t.Fatal(w.Body.String())
	}
	status := make(chan int, 2)
	for i := range 2 {
		go func() { status <- call(m.pay, id, `{"amount":600}`, 3+i).Code }()
	}
	if a, b := <-status, <-status; a+b != 609 {
		t.Fatal(a, b)
	}
	if response := call(m.list, "", "", 0); response.Code != 200 || !strings.Contains(response.Body.String(), `"balance": 0`) && !strings.Contains(response.Body.String(), `"balance":0`) {
		t.Fatal(response.Body.String())
	}
	if w = call(m.detail, id, "", 0); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM events").Scan(&n); err != nil || n != 3 {
		t.Fatal(err, n)
	}
}

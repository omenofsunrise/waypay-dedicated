package modules_test

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/kernel"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/modules"
	"waypay_dedicated/internal/rbac"
)

// Requires an empty disposable database. Applies the entire core and till schema.
func TestTill(t *testing.T) {
	url := os.Getenv("WAYPAY_TILL_TEST_URL")
	if url == "" {
		t.Skip("requires separate empty PostgreSQL database")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.WithValue(t.Context(), rbac.UserKey, rbac.User{ID: "operator", Local: true, Roles: []string{"admin"}})
	var empty bool
	if err = db.QueryRow("SELECT NOT EXISTS(SELECT FROM pg_tables WHERE schemaname IN ('public','sales','people','ext_till'))").Scan(&empty); err != nil || !empty {
		t.Fatal("requires empty database", err)
	}
	root, err := os.OpenRoot("../../examples/till")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := extensions.PackNative(root, exe, priv)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := extensions.CheckPackage(archive, pub, extensions.HostPolicy(modules.Builtin()))
	if err != nil {
		t.Fatal(err)
	}
	reviewRoot, err := os.OpenRoot("../../examples/review")
	if err != nil {
		t.Fatal(err)
	}
	defer reviewRoot.Close()
	review, err := extensions.ReadSource(reviewRoot)
	if err != nil {
		t.Fatal(err)
	}
	pkgs := []extensions.Package{pkg, {Manifest: review}}
	policy := map[string]extensions.Integration{"till": {MigrationApprovals: map[int]migrator.MigrationApproval{1: {SHA256: pkg.Manifest.Files["migrations/001_till.sql"], Owners: []string{"till", "sales", "database-owner"}}}}}
	for _, name := range []string{"holiday", "finance"} {
		holidayRoot, err := os.OpenRoot("../../examples/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer holidayRoot.Close()
		archive, err = extensions.PackNative(holidayRoot, exe, priv)
		if err != nil {
			t.Fatal(err)
		}
		holiday, err := extensions.CheckPackage(archive, pub, extensions.HostPolicy(modules.Builtin()))
		if err != nil {
			t.Fatal(err)
		}
		pkgs = append(pkgs, holiday)
		policy[name] = extensions.Integration{MigrationApprovals: map[int]migrator.MigrationApproval{1: {SHA256: holiday.Manifest.Files["migrations/001_"+name+".sql"], Owners: []string{name, "sales", "database-owner"}}}}
	}
	warehouseRoot, err := os.OpenRoot("../../examples/warehouse")
	if err != nil {
		t.Fatal(err)
	}
	defer warehouseRoot.Close()
	warehouse, err := extensions.ReadSource(warehouseRoot)
	if err != nil {
		t.Fatal(err)
	}
	dispatchRoot, err := os.OpenRoot("../../examples/dispatch")
	if err != nil {
		t.Fatal(err)
	}
	defer dispatchRoot.Close()
	dispatch, err := extensions.ReadSource(dispatchRoot)
	if err != nil {
		t.Fatal(err)
	}
	pkgs = append(pkgs, extensions.Package{Manifest: dispatch}, extensions.Package{Manifest: warehouse})
	consumer := extensions.Manifest{ID: "inbox", Version: "1.0.0", Requires: map[string]string{"dispatch": "*", "workspace": "*"}, Automations: map[string]extensions.Automation{
		"receive": {Event: "dispatch.assigned.v1", Steps: []extensions.FlowStep{{Emit: "inbox.received.v1", Values: map[string]string{"task": "$event.task"}}}},
	}}
	pkgs = append(pkgs, extensions.Package{Manifest: consumer})
	linked, batch, access, err := extensions.PrepareIntegrations(pkgs, policy)
	if err != nil {
		t.Fatal(err)
	}
	mig := migrator.New(db)
	k := kernel.New(rbac.NewEngine(), mig, db, t.Logf, nil)
	if err = k.LoadAll(append(modules.ForInstance("", "", pkgs...), linked...)); err != nil {
		t.Fatal(err)
	}
	if err = mig.RegisterBatch(batch); err != nil {
		t.Fatal(err)
	}
	if err = mig.ApplyWithAccess(ctx, access); err != nil {
		t.Fatal(err)
	}
	if err = k.PrepareBackground(ctx); err != nil {
		t.Fatal(err)
	}
	t.Run("entities", func(t *testing.T) { testEntities(t, k.Routes(), db) })
	execSQL := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	execSQL(`WITH p AS (INSERT INTO people.persons(first_name,last_name,middle_name,registration_address,actual_address) VALUES('Анна','Иванова','','','') RETURNING id)
 INSERT INTO people.clients(id,person_id,state) SELECT '00000000-0000-4000-8000-000000000001',id,'active' FROM p`)
	var id string
	key := "00000000-0000-4000-8000-000000000002"
	call := func(path, body string, status int) string {
		t.Helper()
		for _, r := range k.Routes() {
			if r.Path != strings.Split(path, "?")[0] || (r.Method == "GET") != (body == "") {
				continue
			}
			req := httptest.NewRequest(r.Method, path, strings.NewReader(body)).WithContext(ctx)
			req.SetPathValue("id", id)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", key)
			w := httptest.NewRecorder()
			r.Handler(w, req)
			if w.Code != status {
				t.Fatalf("%s: expected %d got %d %s", path, status, w.Code, w.Body.String())
			}
			return w.Body.String()
		}
		t.Fatal("missing route", path)
		return ""
	}
	draft := `{"investor_id":"00000000-0000-4000-8000-000000000001","client_id":"00000000-0000-4000-8000-000000000001","signed":"2024-01-02","first":"2024-02-01","months":2,"initial":100,"items":[{"name":"Товар","quantity":2,"buy":200,"sell":301}]}`
	first := time.Now().UTC().Add(3*time.Hour).AddDate(0, 0, -2)
	draft = strings.Replace(draft, "2024-02-01", first.Format(time.DateOnly), 1)
	var offer struct{ Lines json.RawMessage }
	if err = json.Unmarshal([]byte(call("/sales/preview", draft, 200)), &offer); err != nil {
		t.Fatal(err)
	}
	var result struct{ ID string }
	if err = json.Unmarshal([]byte(call("/sales", draft[:len(draft)-1]+`,"lines":`+string(offer.Lines)+"}", 201)), &result); err != nil {
		t.Fatal(err)
	}
	id = result.ID
	t.Run("comments", func(t *testing.T) {
		const clientID = "00000000-0000-4000-8000-000000000001"
		if !strings.Contains(call("/sales?filter=client_history&client="+clientID, "", 200), result.ID) {
			t.Fatal("missing client contract")
		}
		defer func() { id = result.ID }()
		for _, thread := range []struct{ path, id, body string }{{"/sales/{id}/comments", result.ID, "Договор"}, {"/clients/{id}/comments", clientID, "Клиент"}} {
			id = thread.id
			call(thread.path, `{"body":" "}`, 422)
			body := `{"body":"` + thread.body + `"}`
			call(thread.path, body, 204)
			call(thread.path, body, 204)
			call(thread.path, `{"body":"Другое"}`, 409)
			var page struct {
				Total int
				Items []struct {
					Body string
					Mine bool
				}
			}
			raw := call(thread.path+"?limit=1", "", 200)
			if json.Unmarshal([]byte(raw), &page) != nil || page.Total != 1 || len(page.Items) != 1 || !page.Items[0].Mine || page.Items[0].Body != thread.body {
				t.Fatal(raw)
			}
			if err := json.Unmarshal([]byte(call(thread.path+"?offset=1", "", 200)), &page); err != nil || len(page.Items) != 0 {
				t.Fatal(page, err)
			}
		}
	})
	const stage = "/sales/{id}/stage"
	const pending = `{"module":"review","code":"pending","revision":0}`
	const approved = `{"module":"review","code":"approved","revision":1}`
	call(stage, strings.Replace(approved, "1", "0", 1), 422)
	call(stage, pending, 204)
	call(stage, pending, 409)
	if !strings.Contains(call("/sales?stage=review:pending", "", 200), id) {
		t.Fatal("stage filter missed contract")
	}
	call(stage, approved, 204)
	if strings.Contains(call("/sales?stage=review:pending", "", 200), id) {
		t.Fatal("old stage matched")
	}
	if !strings.Contains(call("/sales/{id}", "", 200), "Проверен") {
		t.Fatal("missing stage")
	}
	execSQL(`INSERT INTO workspace_plugins(module,enabled,settings,updated_by) VALUES ('review',false,'{}','operator')`)
	if strings.Contains(call("/sales/stages", "", 200), "review:approved") || strings.Contains(call("/sales/{id}", "", 200), "Проверен") {
		t.Fatal("disabled stage visible")
	}
	call(stage, strings.Replace(pending, "0", "2", 1), 422)
	execSQL(`UPDATE workspace_plugins SET enabled=true WHERE module='review'`)
	call(stage, strings.Replace(pending, "0", "2", 1), 204)
	const methods = "/sales/payment-methods"
	const pay = "/sales/{id}/payments"
	if !strings.Contains(call(methods, "", 200), "till:terminal") {
		t.Fatal("missing method")
	}
	key = "00000000-0000-4000-8000-000000000003"
	receipt := `{"paid_on":"2024-01-02","amount":100,"method":"till:terminal","extra":{"wp:till:receipt":"A-1"}}`
	check := func(expected int) {
		t.Helper()
		var n, entries, events int
		err := db.QueryRow(`SELECT (SELECT count(*) FROM sales.payments WHERE NOT is_initial),(SELECT count(*) FROM ext_till.receipts WHERE actor='operator'),(SELECT count(*) FROM event_outbox WHERE event_type='sales.payment.v1')`).Scan(&n, &entries, &events)
		if err != nil || n != expected || entries != expected || events != expected+1 {
			t.Fatal(n, entries, events, err)
		}
	}
	call(pay, strings.Replace(receipt, "A-1", "", 1), 422)
	check(0)
	// Force a failure after the extension wrote the ledger but before commit.
	execSQL("ALTER TABLE event_outbox ADD CONSTRAINT stop_outbox CHECK (false) NOT VALID")
	call(pay, receipt, 422)
	const grant = `{"module":"holiday","code":"granted","revision":0}`
	call(stage, grant, 422)
	check(0)
	execSQL("ALTER TABLE event_outbox DROP CONSTRAINT stop_outbox")
	call(pay, receipt, 204)
	call(pay, receipt, 204)
	check(1)
	key = "00000000-0000-4000-8000-000000000004"
	call(pay, receipt, 422)
	check(1)
	execSQL(`INSERT INTO workspace_plugins(module,enabled,settings,updated_by) VALUES ('till',false,'{}','operator')`)
	if strings.Contains(call(methods, "", 200), "till:terminal") {
		t.Fatal("disabled method visible")
	}
	call(pay, strings.Replace(receipt, "A-1", "A-2", 1), 422)
	if !strings.Contains(call("/sales/{id}", "", 200), "Через терминал") {
		t.Fatal("missing historical label")
	}
	key = "00000000-0000-4000-8000-000000000003"
	call(pay, receipt, 204)
	check(1)
	if !strings.Contains(call("/sales?filter=overdue", "", 200), id) {
		t.Fatal("missing overdue contract")
	}
	call(stage, grant, 204)
	call(stage, grant, 409)
	execSQL(`INSERT INTO workspace_plugins(module,enabled,settings,updated_by) VALUES ('holiday',false,'{}','operator')`)
	var detail struct {
		Balance, Paid, Overdue int
		Lines                  []struct {
			Due      string
			Original string `json:"original_due"`
		}
	}
	if err = json.Unmarshal([]byte(call("/sales/{id}", "", 200)), &detail); err != nil || detail.Balance != 402 || detail.Paid != 200 || detail.Overdue != 0 || len(detail.Lines) != 3 || detail.Lines[0].Due != "2024-01-02" || detail.Lines[1].Original != first.Format(time.DateOnly) || detail.Lines[1].Due != first.AddDate(0, 0, 30).Format(time.DateOnly) {
		t.Fatal(detail, err)
	}
	if strings.Contains(call("/sales?filter=overdue", "", 200), id) {
		t.Fatal("still overdue")
	}
	finance := func(code string, revision string, status int) {
		call(stage, `{"module":"finance","code":"`+code+`","revision":`+revision+`}`, status)
	}
	verify := func(total, paid, balance int) {
		t.Helper()
		var info struct {
			Total, Paid, Balance int
			Lines                []struct{ Amount, Covered int }
		}
		if err := json.Unmarshal([]byte(call("/sales/{id}", "", 200)), &info); err != nil || info.Total != total || info.Paid != paid || info.Balance != balance || info.Lines[2].Covered != 50 {
			t.Fatal(info, err)
		}
	}
	key = "00000000-0000-4000-8000-000000000005"
	call(pay, `{"paid_on":"2024-01-03","amount":50,"method":"finance:reverse"}`, 204)
	verify(602, 250, 352)
	execSQL("ALTER TABLE event_outbox ADD CONSTRAINT stop_outbox CHECK (false) NOT VALID")
	finance("fee", "0", 422)
	verify(602, 250, 352)
	execSQL("ALTER TABLE event_outbox DROP CONSTRAINT stop_outbox")
	finance("fee", "0", 204)
	verify(637, 250, 387)
	finance("discount", "1", 204)
	verify(598, 250, 348)
	key = "00000000-0000-4000-8000-000000000006"
	call(pay, `{"paid_on":"2024-01-03","amount":349,"method":"cash"}`, 422)
	finance("writeoff", "2", 204)
	verify(250, 250, 0)
	var full, firstPage struct {
		Adjustments []struct{ ID string }
		Total       int `json:"adjustments_total"`
	}
	if json.Unmarshal([]byte(call("/sales/{id}", "", 200)), &full) != nil || len(full.Adjustments) < 2 ||
		json.Unmarshal([]byte(call("/sales/{id}?limit=1", "", 200)), &firstPage) != nil || firstPage.Total != len(full.Adjustments) || len(firstPage.Adjustments) != 1 || firstPage.Adjustments[0] != full.Adjustments[0] {
		t.Fatal(full, firstPage)
	}
	var second struct {
		Items []struct{ ID string }
		Total int
	}
	raw := call("/sales/{id}?collection=adjustments&limit=1&offset=1", "", 200)
	if json.Unmarshal([]byte(raw), &second) != nil || second.Total != firstPage.Total || len(second.Items) != 1 || second.Items[0] != full.Adjustments[1] || second.Items[0] == firstPage.Adjustments[0] {
		t.Fatal(raw)
	}

	if !strings.Contains(call("/sales?filter=archive", "", 200), id) {
		t.Fatal("writeoff not archived")
	}
	t.Run("automations", func(t *testing.T) { testFlows(t, k, db) })
	t.Run("cash", func(t *testing.T) {
		testCash(t, db, k.Routes(), draft[:len(draft)-1]+`,"lines":`+string(offer.Lines)+"}")
	})
	call("/sales/{id}/terminate", "{}", 204)
	call(stage, strings.Replace(approved, "1", "3", 1), 404)
	var active int
	if err = db.QueryRow("SELECT count(*) FROM ext_till.active_receipts").Scan(&active); err != nil || active != 0 {
		t.Fatal(active, err)
	}
}

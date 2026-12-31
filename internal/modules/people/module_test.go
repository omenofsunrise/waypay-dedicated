package people

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestContactRules(t *testing.T) {
	c := card{First: "Имя", Last: "Фамилия", Contacts: []contact{{"phone", "8 (900) 111-22-33", true}, {"email", "User@Example.com", true}}}
	if c.validate() != "" || c.Contacts[0].Value != "+79001112233" || c.Contacts[1].Value != "user@example.com" {
		t.Fatal(c)
	}
	c.Contacts = append(c.Contacts, contact{"phone", "9003334455", true})
	if c.validate() == "" {
		t.Fatal("two primary phones")
	}
}

// Only run on a disposable empty database. Never reuse an existing schema.
func TestPeoplePostgres(t *testing.T) {
	url := os.Getenv("WAYPAY_PEOPLE_TEST_URL")
	if url == "" {
		t.Skip("set WAYPAY_PEOPLE_TEST_URL to an empty database")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if _, err = db.ExecContext(ctx, "CREATE SCHEMA people;CREATE TABLE people.employees(id uuid PRIMARY KEY);"+strings.ReplaceAll(strings.TrimPrefix(schema, "CREATE SCHEMA people;"), "public.employees", "people.employees")); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA people CASCADE")
	if _, err = db.ExecContext(ctx, `SET search_path=people,public;
INSERT INTO employees VALUES ('00000000-0000-4000-8000-000000000001');
INSERT INTO persons(last_name,first_name,middle_name,registration_address,actual_address) VALUES ('Test','Name','','','');
INSERT INTO staff SELECT p.id,e.id FROM persons p CROSS JOIN employees e;
INSERT INTO roles SELECT id,'investor' FROM persons;
`+strings.ReplaceAll(links, "public.employees", "people.employees")+extraFields+attachments); err != nil {
		t.Fatal(err)
	}
	var linked bool
	if err = db.QueryRowContext(ctx, `SELECT employee_id='00000000-0000-4000-8000-000000000001' AND roles=ARRAY['investor'] FROM people.cards`).Scan(&linked); err != nil || !linked {
		t.Fatal("missing migrated employee or role", err)
	}
	m := module{db: db}
	actor := rbac.User{ID: "test"}
	call := func(h http.HandlerFunc, method, path, id, body, typ string, code int) string {
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(context.WithValue(ctx, rbac.UserKey, actor))
		r.SetPathValue("id", id)
		r.Header.Set("Content-Type", typ)
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	body := `{"first_name":"Иван","last_name":"Иванов","client":"active","roles":["guarantor","investor"],"contacts":[{"kind":"phone","value":"8 900 111 22 33","primary":true}]}`
	var result struct{ ID string }
	json.Unmarshal([]byte(call(m.save, "POST", "/people", "", strings.Replace(body, "{", `{"extra":{"wp:demo:ref":"test-ref"},`, 1), "application/json", 200)), &result)
	id := result.ID
	call(m.save, "POST", "/people", "", strings.Replace(body, "8 900 111 22 33", "+79001112233", 1), "application/json", 409)
	var list struct {
		Total int
		Items []struct {
			Client string `json:"client_id"`
			Roles  []string
		}
	}
	json.Unmarshal([]byte(call(m.list, "GET", "/clients?search=900", "", "", "", 200)), &list)
	if list.Total != 1 || len(list.Items[0].Roles) != 2 {
		t.Fatal(list)
	}
	updated := strings.Replace(body, "{", `{"revision":1,`, 1)
	call(m.save, "PUT", "/people/"+id, id, strings.Replace(updated, "active", "blacklisted", 1), "application/json", 200)
	call(m.save, "PUT", "/people/"+id, id, updated, "application/json", 409)
	got := call(m.get, "GET", "/people/"+id, id, "", "", 200)
	if !strings.Contains(got, "test-ref") || !strings.Contains(got, list.Items[0].Client) || !strings.Contains(got, "blacklisted") {
		t.Fatal(got)
	}
	actions := func(id, body string, code int) string {
		method := "POST"
		if body == "" {
			method = "GET"
		}
		return call(m.clientActions, method, "/clients/"+id+"/actions", id, body, "application/json", code)
	}
	if !strings.Contains(actions(id, "", 200), `"can_delete":false`) {
		t.Fatal("linked client removable")
	}
	actions(id, `{"action":"delete","revision":2}`, 409)
	var free struct{ ID string }
	json.Unmarshal([]byte(call(m.save, "POST", "/people", "", `{"first_name":"Анна","last_name":"Тест","client":"active","contacts":[{"kind":"phone","value":"9002223344","primary":true}]}`, "application/json", 200)), &free)
	if !strings.Contains(actions(free.ID, "", 200), `"can_delete":true`) {
		t.Fatal("unlinked client not removable")
	}
	actions(free.ID, `{"action":"blacklist","revision":1}`, 204)
	actions(free.ID, `{"action":"delete","revision":1}`, 409)
	actions(free.ID, `{"action":"unblacklist","revision":2}`, 204)
	actions(free.ID, `{"action":"archive","revision":3}`, 204)
	actions(free.ID, `{"action":"restore","revision":3}`, 409)
	actions(free.ID, `{"action":"restore","revision":4}`, 204)
	if !strings.Contains(call(m.list, "GET", "/clients?status=active", "", "", "", 200), free.ID) {
		t.Fatal("restored client missing from active list")
	}
	actions(free.ID, `{"action":"delete","revision":5}`, 204)
	call(m.get, "GET", "/people/"+free.ID, free.ID, "", "", 404)
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	writer.WriteField("kind", "Паспорт")
	writer.WriteField("number", "001234")
	f, _ := writer.CreateFormFile("files", "scan.pdf")
	fmt.Fprint(f, "%PDF-1.4")
	writer.Close()
	call(m.upload, "POST", "/people/"+id+"/documents", id, b.String(), writer.FormDataContentType(), 201)
	var docs struct {
		Items []struct {
			ID    string
			Files []struct{ ID string }
		}
	}
	json.Unmarshal([]byte(call(m.documents, "GET", "/documents", id, "", "", 200)), &docs)
	doc := docs.Items[0]
	if call(m.download, "GET", "/files", doc.Files[0].ID, "", "", 200) != "%PDF-1.4" {
		t.Fatal("wrong download")
	}
	call(m.archive, "PATCH", "/documents", doc.ID, `{"archived":true}`, "application/json", 200)
	createWithDocs := func(content string, code int) string {
		t.Helper()
		var buf bytes.Buffer
		multipartWriter := multipart.NewWriter(&buf)
		multipartWriter.WriteField("person", strings.Replace(body, "8 900 111 22 33", "89000003333", 1))
		multipartWriter.WriteField("document_count", "2")
		for i, kind := range []string{"Паспорт", "Паспорт — страница регистрации"} {
			prefix := fmt.Sprintf("doc:%d:", i)
			multipartWriter.WriteField(prefix+"kind", kind)
			if i == 0 {
				multipartWriter.WriteField(prefix+"number", "001234")
				multipartWriter.WriteField(prefix+"series", "0022")
			}
		}
		file, _ := multipartWriter.CreateFormFile("doc:1:files", "page.pdf")
		fmt.Fprint(file, content)
		multipartWriter.Close()
		return call(m.save, "POST", "/people", "", buf.String(), multipartWriter.FormDataContentType(), code)
	}
	createWithDocs("%PDF-1.4", 403)
	actor.Permissions = []string{"documents.manage"}
	createWithDocs("bad file", 422)
	// Reusing the phone and document number verifies rollback of both inserts.
	var created struct{ ID string }
	json.Unmarshal([]byte(createWithDocs("%PDF-1.4", 200)), &created)
	savedDocs := call(m.documents, "GET", "/documents", created.ID, "", "", 200)
	if strings.Count(savedDocs, "001234") != 1 || !strings.Contains(savedDocs, "страница регистрации") || !strings.Contains(savedDocs, "page.pdf") {
		t.Fatal(savedDocs)
	}
	// Unnumbered attachments on two clients must not collide.
	b.Reset()
	writer = multipart.NewWriter(&b)
	writer.WriteField("kind", "Паспорт — страница регистрации")
	f, _ = writer.CreateFormFile("files", "second.pdf")
	fmt.Fprint(f, "%PDF-1.4")
	writer.Close()
	call(m.upload, "POST", "/people/"+id+"/documents", id, b.String(), writer.FormDataContentType(), 201)
	actor.Permissions = nil
	if _, err = db.Exec("CREATE TEMP TABLE workspace_plugins(module text,enabled bool)"); err != nil {
		t.Fatal(err)
	}
	m.host = &sdk.Context{DB: db, HasHooks: func(op string) bool { return op == "people.v1.NormalizePerson" }, Execute: func(ctx context.Context, name string, op sdk.Operation, core func(json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
		var c card
		if err := json.Unmarshal(op.Body, &c); err != nil {
			return nil, err
		}
		c.First = "Алексей"
		c.Archived = true
		return json.Marshal(c)
	}}
	if err = json.Unmarshal([]byte(call(m.save, "POST", "/people", "", `{"first_name":"Имя","last_name":"Иванов","client":"active","contacts":[{"kind":"phone","value":"89001112237","primary":true}]}`, "application/json", 200)), &result); err != nil {
		t.Fatal(err)
	}
	got = call(m.get, "GET", "/people/"+result.ID, result.ID, "", "", 200)
	var normalized card
	if err = json.Unmarshal([]byte(got), &normalized); err != nil || normalized.First != "Алексей" || normalized.Archived {
		t.Fatal(got, err)
	}
}

func TestClientNames(t *testing.T) {
	c := card{First: "Муса-Али", Last: "О’Коннор", Middle: "Саид оглы"}
	if msg := c.validate(); msg != "" {
		t.Fatal(msg)
	}
	for _, bad := range []string{"Али2", "-", "Али-", "Али@Муса"} {
		c.Middle = bad
		if c.validate() == "" {
			t.Errorf("accepted %q", bad)
		}
	}
}

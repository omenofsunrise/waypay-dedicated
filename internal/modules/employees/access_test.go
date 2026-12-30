package employees

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/kernel"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/modules/workspace"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestEmployeeAccess(t *testing.T) {
	raw := os.Getenv("WAYPAY_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("WAYPAY_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cfg, err := pgx.ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*cfg.Copy())
	defer admin.Close()
	namespace := fmt.Sprintf("employee_test_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+namespace); err != nil {
		t.Fatal(err)
	}
	defer admin.ExecContext(ctx, "DROP SCHEMA "+namespace+" CASCADE")
	cfg.RuntimeParams["search_path"] = namespace
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	if _, err := db.ExecContext(ctx, schema+rules+`
 INSERT INTO employees(id,full_name) VALUES ('00000000-0000-4000-8000-000000000001','Test');
 INSERT INTO local_roles VALUES ('legacy');
 INSERT INTO role_permissions VALUES ('legacy','employees.read');
 INSERT INTO employee_rules(employee_id,permission_code,effect,added_by)
 SELECT id,'employees.read','deny','owner' FROM employees;
 `+unifyPermissions+accessSchema); err != nil {
		t.Fatal(err)
	}

	var migrated bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM role_rules WHERE role_name='legacy' AND rule_code='employees.read') AND
 EXISTS(SELECT FROM employee_rules WHERE effect='deny' AND added_by='owner' AND rule_code='employees.read')`).Scan(&migrated); err != nil || !migrated {
		t.Fatal("missing migrated permissions", err)
	}
	const ownerID = "ffffffff-0000-4000-8000-000000000001"
	const employeeID = "ffffffff-0000-4000-8000-000000000002"
	const membership = "ffffffff-0000-4000-8000-000000000003"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	public := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&key.PublicKey)})
	v, err := auth.NewVerifier(public, "platform", "instance")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.UseEmployees(db, ownerID); err != nil {
		t.Fatal(err)
	}
	k := kernel.New(rbac.NewEngine(), migrator.New(db), db, t.Logf, v)
	packages := []extensions.Package{{Manifest: extensions.Manifest{ID: "sales", Roles: []string{"sales.agent"}, Rules: []sdk.Permission{{Key: "sales.read", Description: "Рассрочки"}}}}}
	plugins, _, _, err := extensions.PrepareIntegrations(packages, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.LoadAll(append([]sdk.Module{workspace.New(nil), New("", "")}, plugins...)); err != nil {
		t.Fatal(err)
	}
	if err := k.SyncAccess(ctx); err != nil {
		t.Fatal(err)
	}
	var active bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM roles WHERE active AND name='sales.agent' AND source='plugin:sales') AND EXISTS(SELECT FROM rules WHERE active AND code='sales.read' AND source='plugin:sales')`).Scan(&active); err != nil || !active {
		t.Fatal("missing plugin declarations", err)
	}
	sign := func(user, member, audience string) string {
		token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": "platform", "aud": audience, "token_use": "instance", "sub": user, "membership_id": member,
			"organization_id": "ffffffff-0000-4000-8000-000000000004", "exp": time.Now().Add(time.Minute).Unix(),
			"roles": []string{"admin"}, "permissions": []string{"employees.read"},
		}).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	owner := sign(ownerID, ownerID, "instance")
	employee := sign(employeeID, membership, "instance")
	call := func(method, path, token, body string, want int) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		k.BuildMux().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d %s", method, path, w.Code, want, w.Body)
		}
	}
	call("GET", "/roles", owner, "", 200)
	call("GET", "/rules", owner, "", 200)
	call("POST", "/roles", owner, `{"name":"worker","permissions":[]}`, 400)
	call("DELETE", "/roles/sales.agent", owner, "", 404)
	call("GET", "/roles", sign(ownerID, ownerID, "other"), "", 401)
	call("GET", "/employees/me", employee, "", 403)
	call("POST", "/roles", owner, `{"name":"bad","permissions":["extensions.manage"]}`, 400)
	call("POST", "/roles", owner, `{"name":"bad","permissions":["employees.manage"]}`, 400)
	call("POST", "/roles", owner, `{"name":"viewer","permissions":["employees.read"]}`, 201)
	call("POST", "/employees", owner, `{"membership_id":"`+membership+`","full_name":"Test","roles":["viewer"]}`, 405)
	if _, err := db.ExecContext(ctx, "INSERT INTO employees(id,full_name) VALUES($1,'Test')", membership); err != nil {
		t.Fatal(err)
	}
	call("PUT", "/employees/"+membership, owner, `{"full_name":"Test","roles":["viewer"]}`, 204)
	call("PUT", "/employees/"+membership, owner, `{"full_name":"Test","roles":["owner"]}`, 403)
	call("GET", "/employees", employee, "", 200)
	call("GET", "/employees?offset=1&limit=1", employee, "", 200)
	call("PUT", "/employees/"+membership+"/rule", owner, `{"permission":"employees.read","effect":"deny"}`, 204)
	call("GET", "/employees", employee, "", 403)
	call("PUT", "/employees/"+membership+"/rule", owner, `{"permission":"employees.read","effect":"inherit"}`, 204)
	call("GET", "/employees", employee, "", 200)
	call("GET", "/roles", employee, "", 403)
	call("PUT", "/workspace/plugins/sample", employee, "{}", 403)
	call("PUT", "/roles/viewer", owner, `{"permissions":["unknown.read"]}`, 400)
	call("POST", "/employees", employee, "{}", 405)
	call("DELETE", "/roles/viewer", owner, "", 409)
	call("PUT", "/roles/viewer", owner, `{"permissions":[]}`, 200)
	call("GET", "/employees", employee, "", 403)
	call("GET", "/employees/me", employee, "", 200)
	call("GET", "/employees/me", sign(employeeID, employeeID, "instance"), "", 403)
	call("PATCH", "/employees/"+membership+"/status", owner, `{"active":false}`, 204)
	call("GET", "/employees/me", employee, "", 403)
}

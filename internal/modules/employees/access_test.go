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
	"waypay_dedicated/internal/kernel"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/modules/installments"
	"waypay_dedicated/internal/modules/persons"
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
	if _, err := db.ExecContext(ctx, "CREATE TABLE persons(id uuid PRIMARY KEY);"+schema); err != nil {
		t.Fatal(err)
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
	if err := k.LoadAll([]sdk.Module{persons.New(), installments.New(), workspace.New(nil), New("", "")}); err != nil {
		t.Fatal(err)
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
	call("GET", "/roles", sign(ownerID, ownerID, "other"), "", 401)
	call("GET", "/employees/me", employee, "", 403)
	call("POST", "/roles", owner, `{"name":"bad","permissions":["extensions.manage"]}`, 400)
	call("POST", "/roles", owner, `{"name":"bad","permissions":["employees.manage"]}`, 400)
	call("POST", "/roles", owner, `{"name":"viewer","permissions":["employees.read"]}`, 201)
	call("POST", "/employees", owner, `{"membership_id":"`+membership+`","full_name":"Test","roles":["viewer"]}`, 201)
	call("GET", "/employees", employee, "", 200)
	call("GET", "/roles", employee, "", 403)
	call("GET", "/installments", employee, "", 403)
	call("POST", "/installments", employee, "{}", 403)
	call("POST", "/installments/"+membership+"/payments", employee, "{}", 403)
	call("PUT", "/workspace/plugins/portfolio", employee, "{}", 403)
	call("PUT", "/roles/viewer", owner, `{"permissions":["installments.read"]}`, 200)
	call("GET", "/installments/invalid", employee, "", 400)
	call("POST", "/installments/"+membership+"/payments", employee, "{}", 403)
	call("DELETE", "/roles/viewer", owner, "", 409)
	call("PUT", "/roles/viewer", owner, `{"permissions":[]}`, 200)
	call("GET", "/employees", employee, "", 403)
	call("GET", "/employees/me", employee, "", 200)
	call("GET", "/employees/me", sign(employeeID, employeeID, "instance"), "", 403)
	call("PATCH", "/employees/"+membership+"/status", owner, `{"active":false}`, 204)
	call("GET", "/employees/me", employee, "", 403)
}

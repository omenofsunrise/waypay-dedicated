package modules_test

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/kernel"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/modules"
	"waypay_dedicated/internal/rbac"
)

func TestReferencePackage(t *testing.T) {
	url := os.Getenv("WAYPAY_EXTENSION_TEST_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL and a local Go toolchain")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("CREATE TEMP TABLE workspace_plugins(module text,enabled bool)"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := "../../examples/reference"
	data, err := os.ReadFile(src + "/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest extensions.Manifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Platform = extensions.HostPlatform()
	data, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dir+"/manifest.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(dir+"/ui", 0700); err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(src + "/ui/index.js")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dir+"/ui/index.js", js, 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "module")
	if output, err := exec.Command("go", "build", "-o", binary, src).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	archive, err := extensions.Pack(root, binary, priv)
	if err != nil {
		t.Fatal(err)
	}
	path := dir + "/reference.wpmod"
	if err = os.WriteFile(path, archive, 0600); err != nil {
		t.Fatal(err)
	}
	policy := extensions.HostPolicy(modules.Builtin())
	instance := t.TempDir()
	if _, err = extensions.Store(instance, []string{path}, pub, policy); err != nil {
		t.Fatal(err)
	}
	_, pkgs, err := extensions.LoadForStartup(instance, pub, policy)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	runtime, settings, err := extensions.RuntimePolicy(ctx, pkgs, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	if err = runtime.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	linked, _, _, err := extensions.PrepareIntegrations(pkgs, settings)
	if err != nil {
		t.Fatal(err)
	}
	k := kernel.New(rbac.NewEngine(), migrator.New(db), db, t.Logf, nil)
	if err = k.LoadAll(append(modules.ForInstance("", "", pkgs...), linked...)); err != nil {
		t.Fatal(err)
	}
	ctx = context.WithValue(ctx, rbac.UserKey, rbac.User{ID: "owner", Local: true, Roles: []string{"admin"}})
	call := func(route, method, sha, body string, status int, want string) {
		t.Helper()
		for _, r := range k.Routes() {
			if r.Path != route {
				continue
			}
			req := httptest.NewRequest("POST", route, strings.NewReader(body)).WithContext(ctx)
			req.SetPathValue("id", "reference")
			req.SetPathValue("sha", sha)
			req.SetPathValue("method", method)
			w := httptest.NewRecorder()
			r.Handler(w, req)
			if w.Code != status || !strings.Contains(w.Body.String(), want) {
				t.Fatalf("%s: %d %s", route, w.Code, w.Body.String())
			}
			return
		}
		t.Fatal("missing route", route)
	}
	const rpc = "/workspace/plugins/{id}/{sha}/rpc/{method}"
	sha := pkgs[0].SHA256
	call(rpc, "normalize", sha, `{"code":" crm-12 "}`, 200, "CRM-12")
	const httpPath = "/workspace/http/reference/normalize"
	call(httpPath, "", "", `{"code":"abc"}`, 200, `"actor":"owner"`)
	admin := ctx
	ctx = context.WithValue(ctx, rbac.UserKey, rbac.User{ID: "limited"})
	call(rpc, "normalize", sha, "{}", 404, "")
	ctx = admin
	call(rpc, "unknown", sha, "{}", 403, "")
	call(rpc, "normalize", "stale", "{}", 404, "")
	const invalid = `{"investor_id":"00000000-0000-4000-8000-000000000001","client_id":"00000000-0000-4000-8000-000000000003","signed":"2024-01-02","first":"2024-02-01","months":2,"initial":100,"items":[{"name":"Товар","quantity":2,"buy":200,"sell":301}],"extra":{"wp:reference:code":"!"}}`
	call("/sales/preview", "", "", invalid, 422, "Во внешнем номере")
	discounted := strings.Replace(strings.Replace(invalid, "!", "DEMO-10", 1), `"initial":100`, `"initial":550`, 1)
	call("/sales/preview", "", "", discounted, 422, "взнос")
	if _, err = db.Exec("INSERT INTO workspace_plugins VALUES('reference',false)"); err != nil {
		t.Fatal(err)
	}
	call(rpc, "normalize", sha, "{}", 404, "")
	call(httpPath, "", "", "{}", 404, "")
}

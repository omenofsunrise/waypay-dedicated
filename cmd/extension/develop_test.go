package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/modules"
)

func TestDeveloperWorkflow(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a standalone extension")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("requires Node.js")
	}
	dir := t.TempDir()
	src, keys, output := filepath.Join(dir, "hello"), filepath.Join(dir, "keys"), filepath.Join(dir, "hello.wpmod")
	commands := [][]string{
		{"init", "-id", "hello", "-core", "../..", "-out", src},
		{"keygen", "-out", keys},
		{"check", "-source", src},
		{"build", "-source", src, "-key", keys + "/private.pem", "-out", output},
		{"dev", "-source", src, "-once"},
	}
	for _, args := range commands {
		if err := run(args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if run(commands[0]) == nil || run(commands[1]) == nil {
		t.Fatal("overwriting a project or keys must fail")
	}
	raw, err := os.ReadFile(keys + "/public.pem")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := extensions.PublicKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	p, err := extensions.CheckPackage(archive, pub, extensions.HostPolicy(modules.Builtin()))
	if err != nil {
		t.Fatal(err)
	}
	pkgs := []extensions.Package{p}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	runtime, settings, err := extensions.RuntimePolicy(ctx, pkgs, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	if _, _, _, err = extensions.PrepareIntegrations(pkgs, settings); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err = extensions.Preview(mux, pkgs[0], settings["hello"]); err != nil {
		t.Fatal(err)
	}
	get := func(path string, status int) string {
		t.Helper()
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if res.Code != status {
			t.Fatalf("%s: %d %s", path, res.Code, res.Body.String())
		}
		return res.Body.String()
	}
	var result map[string]string
	if json.Unmarshal([]byte(get("/workspace/http/hello/hello/WayPay", 200)), &result) != nil || result["actor"] != "dev" || !strings.Contains(result["message"], "WayPay") {
		t.Fatal(result)
	}
	get("/workspace/http/hello/missing", 404)
	get("/workspace/http/hello/hello/%2e%2e", 400)
	if !strings.Contains(get("/workspace/plugins/hello/"+p.SHA256, 200), "ctx.http") {
		t.Fatal("missing UI")
	}
}

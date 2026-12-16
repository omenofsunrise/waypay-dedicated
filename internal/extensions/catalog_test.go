package extensions

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDependencyResolutionKeepsInstalledVersions(t *testing.T) {
	platform := HostPlatform()
	pkg := func(id, version string) Package {
		return Package{Manifest: Manifest{ID: id, Version: version, Platform: platform, KernelAPI: "1.0.0"}, SHA256: checksum([]byte(id + version))}
	}
	notes := pkg("notes", "1.0.0")
	notes.Manifest.Requires = map[string]string{"search": "*", "index": "*"}
	index := pkg("index", "1.0.0")
	index.Manifest.Conflicts = map[string]string{"search": ">=2.0.0"}
	old, latest := pkg("search", "1.1.0"), pkg("search", "2.0.0")
	r := dependencyResolver{
		catalog: Catalog{Policy: Policy{Platform: platform, KernelAPI: "1.0.0"}},
		cache:   make(map[string]Package), remaining: 32,
	}
	for _, entry := range []Package{latest, index, old} {
		r.releases = append(r.releases, Release{LockedExtension: lockedExtension(entry)})
		r.cache[entry.SHA256] = entry
	}
	selected, err := r.resolve(t.Context(), map[string]Package{"notes": notes})
	if err != nil || len(selected) != 3 || selected["search"].SHA256 != old.SHA256 {
		t.Fatalf("resolution = %v, %v", selected, err)
	}
	if _, err := r.resolve(t.Context(), map[string]Package{"notes": notes, "search": latest}); err == nil {
		t.Fatal("resolver silently replaced an installed version")
	}
	index.Manifest.Requires = map[string]string{"notes": "*"}
	r.cache[index.SHA256] = index
	if _, err := r.resolve(t.Context(), map[string]Package{"notes": notes}); err == nil {
		t.Fatal("resolver accepted a cycle")
	}
}

func TestStoreRefusesUntrustedLocations(t *testing.T) {
	for _, raw := range []string{"http://example.org/catalog.json", "file:///tmp/catalog.json", "https://user@example.org/catalog.json"} {
		if _, err := (Catalog{URL: raw}).List(context.Background()); err == nil {
			t.Fatalf("accepted catalog URL %q", raw)
		}
	}
	for _, name := range []string{"../module.wpmod", "//other/module.wpmod", "module.wpmod?x=1", "module.zip"} {
		if artifactName.MatchString(name) {
			t.Fatalf("accepted artifact %q", name)
		}
	}
}

func TestStoreActionContract(t *testing.T) {
	for _, v := range []string{"", "1.2.3"} {
		if err := (Change{Action: "rollback", Module: "notes", Version: v}).Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, change := range []Change{
		{Action: "install", Module: "notes"},
		{Action: "update", Module: "notes", Version: "*"},
		{Action: "rollback", Module: "notes", Version: "latest"},
		{Action: "disable", Module: "notes", Version: "2.0.0"},
		{Action: "disable", Module: "../notes"},
		{Action: "delete", Module: "notes"},
	} {
		if change.Validate() == nil {
			t.Fatalf("accepted invalid request %+v", change)
		}
	}
}

func TestPlatformCatalogCredentials(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	key := "wpr_" + strings.Repeat("x", 43)
	if err := os.WriteFile(file, []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/static/catalog.json" {
			if r.Header.Get("Authorization") != "" {
				t.Error("credential sent to static catalog")
			}
		} else if r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("X-Waypay-Platform") != HostPlatform().String() || !strings.HasPrefix(r.URL.Path, "/api/v1/instances/demo/store/") {
			t.Error("missing or misplaced authentication")
		}
		io.WriteString(w, `{"releases":[]}`)
	}))
	defer srv.Close()
	c := Catalog{URL: "platform", PlatformURL: srv.URL, Instance: "demo", ReportingKeyFile: file, Policy: Policy{Platform: HostPlatform()}}
	if _, err := c.List(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.fetch(t.Context(), "notes.wpmod", 1000); err != nil {
		t.Fatal(err)
	}
	c.URL = srv.URL + "/static/catalog.json"
	if _, err := c.List(t.Context()); err != nil {
		t.Fatal(err)
	}
}

package extensions

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifiedPackageAndInstanceLock(t *testing.T) {
	platform := HostPlatform()
	if !platform.supported() {
		t.Skipf("extension packages do not support %s", platform)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		Format: 1, ID: "person-notes", Version: "1.1.0", KernelAPI: ">=1.0.0 <2.0.0",
		Platform: platform, Requires: map[string]string{"persons": ">=1.0.0 <2.0.0"},
		Permissions: []string{"persons.read"},
		Migrations:  []Migration{{Version: 1, Path: "migrations/001_notes.sql", After: []string{"persons/1"}}},
	}
	source := t.TempDir()
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(source, manifestName), data)
	writeTestFile(t, filepath.Join(source, manifest.Migrations[0].Path), []byte("SELECT 1;"))
	root, err := os.OpenRoot(source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := Pack(root, binary, private)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := Verify(archive, public)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Manifest.ID != manifest.ID || len(pkg.Manifest.Files) != 2 {
		t.Fatalf("unexpected verified manifest: %#v", pkg.Manifest)
	}

	policy := Policy{Platform: platform, KernelAPI: "1.0.0", Builtins: map[string]string{"persons": "1.0.0"}}
	path := filepath.Join(t.TempDir(), "notes.wpmod")
	writeTestFile(t, path, archive)
	instance := t.TempDir()
	lock, err := Store(instance, []string{path}, public, policy)
	if err != nil {
		t.Fatal(err)
	}
	if len(lock.Extensions) != 1 || lock.Extensions[0] != lockedExtension(pkg) {
		t.Fatalf("unexpected lock: %#v", lock)
	}

	if _, err := Store(instance, []string{path, path}, public, policy); err == nil {
		t.Fatal("duplicate module changed the lock")
	}
	if loaded, err := Load(instance, public, policy); err != nil || len(loaded.Extensions) != 1 || loaded.Extensions[0] != lock.Extensions[0] {
		t.Fatalf("previous lock was not preserved: %#v, %v", loaded, err)
	}
	_, packages, err := LoadForStartup(instance, public, policy)
	if err != nil {
		t.Fatal(err)
	}
	_, batch, _, err := PrepareIntegrations(packages, nil)
	if err != nil || len(batch) != 1 || batch[0].Module != "person-notes" || len(batch[0].Migrations) != 1 {
		t.Fatalf("startup migration batch = %#v, %v", batch, err)
	}
	migration := batch[0].Migrations[0]
	if migration.UpSQL != "SELECT 1;" || len(migration.After) != 1 || migration.After[0] != "persons/1" {
		t.Fatalf("unexpected verified startup migration: %#v", migration)
	}

	tampered := replaceEntry(t, archive, manifest.Migrations[0].Path, []byte("SELECT 2;"))
	writeTestFile(t, filepath.Join(instance, packageFilename(pkg.SHA256)), tampered)
	if _, batch, err := LoadForStartup(instance, public, policy); err == nil || !strings.Contains(err.Error(), "checksum mismatch") || batch != nil {
		t.Fatalf("load after SQL changed = %#v, %v, want checksum mismatch and no migrations", batch, err)
	}

	manifest.Version = "2.0.0"
	data, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(replaceEntry(t, archive, manifestName, data), public); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("verify after manifest changed = %v, want signature error", err)
	}
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func replaceEntry(t *testing.T, archive []byte, name string, replacement []byte) []byte {
	t.Helper()
	source, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	destination := zip.NewWriter(&out)
	for _, entry := range source.File {
		if entry.Name != name {
			if err := destination.Copy(entry); err != nil {
				t.Fatal(err)
			}
			continue
		}
		file, err := destination.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(file, bytes.NewReader(replacement)); err != nil {
			t.Fatal(err)
		}
	}
	if err := destination.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestSignedUI(t *testing.T) {
	if !HostPlatform().supported() {
		t.Skip()
	}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manifest := Manifest{Format: 1, ID: "summary", Version: "1.0.0", KernelAPI: "*", Platform: HostPlatform(), Permissions: []string{"installments.read"}, UI: &UI{API: 1, Title: "Summary", Permission: "installments.read", CSS: true}}
	data, _ := json.Marshal(manifest)
	writeTestFile(t, filepath.Join(dir, manifestName), data)
	source, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	binary, _ := os.Executable()
	for _, file := range manifest.uiFiles() {
		writeTestFile(t, filepath.Join(dir, file), []byte("original"))
	}
	body, err := Pack(source, binary, key)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := verify(body, pub, true)
	if err != nil || pkg.UIAssets["ui/index.js"] != "original" {
		t.Fatal(err)
	}
	for _, name := range manifest.uiFiles() {
		if _, err := Verify(replaceEntry(t, body, name, []byte("tampered")), pub); err == nil {
			t.Fatal(name)
		}
	}
	manifest.UI.API = 3
	if manifest.validate() == nil {
		t.Fatal("incompatible UI API accepted")
	}
}

func TestRPCManifest(t *testing.T) {
	m := Manifest{Format: 1, ID: "demo", Version: "1.0.0", Platform: HostPlatform(), KernelAPI: "*", Permissions: []string{"sales.read"}, UI: &UI{API: 2, Title: "Demo", Permission: "sales.read"}}
	for name, perm := range map[string]string{"get.v1": "sales.read", "../get": "sales.read", "set": "sales.pay"} {
		m.UI.RPC = map[string]string{name: perm}
		if (m.validate() == nil) != (name == "get.v1") {
			t.Fatalf("invalid result for %q", name)
		}
	}
	m.UI.API = 1
	m.UI.RPC = map[string]string{"get.v1": "sales.read"}
	if m.validate() == nil {
		t.Fatal("v1 cannot declare RPC")
	}
}

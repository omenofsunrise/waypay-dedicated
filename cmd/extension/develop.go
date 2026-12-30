package main

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"embed"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/kernel"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/modules"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

const usage = `extension init -id demo -out ./demo
extension kit -out ./kit [-core .]
extension keygen -out ./keys
extension check -source ./demo
extension dev -source ./demo [-core .] [-port 0] [-once]
extension build -source ./demo -key ./keys/private.pem -out ./demo.wpmod
extension pack -source dir -binary file -key private.pem -out file.wpmod
extension lock|verify -dir state -key public.pem [file.wpmod ...]`

//go:embed starter/*
var starter embed.FS

func create(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func keygen(out string) error {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	sk, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}
	pk, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return err
	}
	if err = os.Mkdir(out, 0700); err != nil {
		return err
	}
	if err = create(filepath.Join(out, ".gitignore"), []byte("private.pem\n")); err != nil {
		return err
	}
	if err = create(filepath.Join(out, "private.pem"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: sk})); err != nil {
		return err
	}
	return create(filepath.Join(out, "public.pem"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pk}))
}

func scaffold(id, out string) error {
	m := extensions.Manifest{Format: 1, ID: id, Version: "0.1.0", KernelAPI: ">=1.0.0 <2.0.0", Platform: extensions.HostPlatform(), Requires: map[string]string{"workspace": "*", "sales": "*"}, Permissions: []string{"sales.read"}, UI: &extensions.UI{API: 2, Title: id, Permission: "sales.read"}, Routes: []extensions.HTTPRoute{{Method: "GET", Path: "/hello/{name}", Permission: "sales.read"}}}
	if err := m.Validate(); err != nil {
		return err
	}
	if err := os.Mkdir(out, 0755); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(out, "ui"), 0755); err != nil {
		return err
	}
	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err = writeSDK(id, out); err != nil {
		return err
	}
	for name, data := range map[string][]byte{"manifest.json": append(manifest, '\n'), ".gitignore": []byte("*.wpmod\n*.pem\n")} {
		if err = create(filepath.Join(out, name), data); err != nil {
			return err
		}
	}
	for src, dst := range map[string]string{"main.go.txt": "main.go", "main_test.go.txt": "main_test.go", "index.js": "ui/index.js"} {
		data, err := starter.ReadFile("starter/" + src)
		if err != nil {
			return err
		}
		if err = create(filepath.Join(out, dst), data); err != nil {
			return err
		}
	}
	fmt.Println("Created", out)
	return nil
}

func execute(dir, command string, args ...string) error {
	c := exec.Command(command, args...)
	c.Dir = dir
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

func develop(args []string) error {
	action := args[0]
	f := flag.NewFlagSet(action, flag.ContinueOnError)
	source := f.String("source", ".", "extension directory")
	out := f.String("out", "", "new destination")
	key := f.String("key", "", "Ed25519 private key")
	id := f.String("id", "", "extension ID")
	coreDir := f.String("core", ".", "WayPay source tree")
	port := f.Int("port", 0, "preview port on 127.0.0.1")
	once := f.Bool("once", false, "stop after readiness probe")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New(usage)
	}
	core, err := filepath.Abs(*coreDir)
	if err != nil {
		return err
	}
	switch action {
	case "init", "keygen", "build", "kit":
		if *out == "" {
			return errors.New(usage)
		}
	}
	switch action {
	case "init":
		return scaffold(*id, *out)
	case "kit":
		return kit(core, *out)
	case "keygen":
		return keygen(*out)
	}
	root, err := os.OpenRoot(*source)
	if err != nil {
		return err
	}
	defer root.Close()
	manifest, err := extensions.ReadSource(root)
	if err != nil {
		return err
	}
	target := extensions.HostPlatform()
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	if action == "build" {
		if *key == "" {
			return errors.New(usage)
		}
		data, err := os.ReadFile(*key)
		if err != nil {
			return err
		}
		priv, err = extensions.PrivateKey(data)
		if err != nil {
			return err
		}
		target = manifest.Platform
	}
	tmp, err := os.MkdirTemp("", "waypay-dev-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if manifest.UI != nil {
		file, err := root.Open("ui/index.js")
		if err != nil {
			return err
		}
		cmd := exec.Command("node", "--input-type=module", "--check")
		cmd.Stdin, cmd.Stderr = file, os.Stderr
		err = cmd.Run()
		file.Close()
		if err != nil {
			return fmt.Errorf("ui/index.js: %w", err)
		}
	}
	if action == "check" {
		if err = execute(*source, "go", "test", "./..."); err != nil {
			return err
		}
	}
	binary := filepath.Join(tmp, "module")
	cmd := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	cmd.Dir = *source
	cmd.Env = append(os.Environ(), "GOOS="+target.OS, "GOARCH="+target.Arch, "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		return err
	}
	pack := extensions.PackNative
	if action == "build" {
		pack = extensions.Pack
	}
	archive, err := pack(root, binary, priv)
	if err != nil {
		return err
	}
	policy := extensions.HostPolicy(modules.Builtin())
	policy.Platform = target
	pkg, err := extensions.CheckPackage(archive, priv.Public().(ed25519.PublicKey), policy)
	if err != nil {
		return err
	}
	packages := []extensions.Package{pkg}
	_, settings, err := extensions.RuntimePolicy(context.Background(), packages, nil, false)
	if err != nil {
		return err
	}
	linked, _, _, err := extensions.PrepareIntegrations(packages, settings)
	if err != nil {
		return err
	}
	k := kernel.New(rbac.NewEngine(), migrator.New(nil), nil, func(string, ...any) {}, nil)
	if err = k.LoadAll(append(modules.ForInstance("", "", packages...), linked...)); err != nil {
		return err
	}
	fmt.Printf("OK %s %s %s · %d routes · %d hooks · %s\n", manifest.ID, manifest.Version, target, len(manifest.Routes), len(manifest.Hooks), pkg.SHA256)
	switch action {
	case "build":
		return create(*out, archive)
	case "dev":
		return preview(core, tmp, packages, *port, *once)
	}
	return nil
}

func writeSDK(id, out string) error {
	if err := os.MkdirAll(filepath.Join(out, "waypay", "sdk"), 0755); err != nil {
		return err
	}
	if err := create(filepath.Join(out, "waypay", "go.mod"), []byte("module waypay_dedicated\n\ngo 1.26.5\n")); err != nil {
		return err
	}
	files, err := sdk.StarterFiles.ReadDir(".")
	if err != nil {
		return err
	}
	for _, f := range files {
		data, err := sdk.StarterFiles.ReadFile(f.Name())
		if err != nil {
			return err
		}
		if err = create(filepath.Join(out, "waypay", "sdk", f.Name()), data); err != nil {
			return err
		}
	}
	mod := fmt.Sprintf("module example.com/%s\n\ngo 1.26.5\n\nrequire waypay_dedicated v0.0.0\nreplace waypay_dedicated => ./waypay\n", id)
	return create(filepath.Join(out, "go.mod"), []byte(mod))
}

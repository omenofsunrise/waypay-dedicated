//go:build demo

// The demo binary never reads .env, issuer keys or production connection strings.
package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/config"
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/modules"
)

const demoOwner = "00000000-0000-4000-8000-000000000001"

func main() {
	if err := demo(); err != nil {
		log.Fatal(err)
	}
}
func demo() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	const addr = "127.0.0.1:8097"
	cfg := &config.Config{HTTPAddr: addr, AuthAudience: "waypay-demo", AuthIssuer: "localhost", AuthOwnerID: demoOwner, ExtensionsDir: ".local/plugins"}
	password, err := os.ReadFile(".local/db-password")
	if err != nil {
		return err
	}
	db, err := sql.Open("pgx", "postgres://postgres:"+url.PathEscape(strings.TrimSpace(string(password)))+"@127.0.0.1:55497/waypay_demo?sslmode=disable")
	if err != nil {
		return err
	}
	defer db.Close()
	signer, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	verifier, err := auth.NewVerifier(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&signer.PublicKey)}), cfg.AuthIssuer, cfg.AuthAudience)
	if err != nil {
		return err
	}
	if err = verifier.UseEmployees(db, demoOwner); err != nil {
		return err
	}
	app := application{cfg: cfg, auth: verifier, db: db}
	app.home = func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr && r.Host != "localhost:8097" {
			http.Error(w, "local demo", 403)
			return
		}
		token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"sub": demoOwner, "iss": cfg.AuthIssuer, "aud": cfg.AuthAudience, "exp": time.Now().Add(2 * time.Hour).Unix(), "token_use": "instance", "organization_id": demoOwner, "membership_id": demoOwner}).SignedString(signer)
		if err != nil {
			http.Error(w, "demo", 500)
			return
		}
		form := url.Values{"access_token": {token}}
		req, _ := http.NewRequestWithContext(r.Context(), "POST", "/connect", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		app.connect(w, req)
	}
	var packages []extensions.Package
	if _, err := os.Stat(cfg.ExtensionsDir + "/" + extensions.LockFilename); err == nil {
		raw, err := os.ReadFile(".local/plugins.pub")
		if err != nil {
			return err
		}
		key, err := extensions.PublicKey(raw)
		if err != nil {
			return err
		}
		_, packages, err = extensions.LoadForStartup(cfg.ExtensionsDir, key, extensions.HostPolicy(modules.Builtin()))
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err = app.prepare(ctx, packages, true); err != nil {
		return fmt.Errorf("demo migration: %w", err)
	}
	startup, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	runtime, settings, err := extensions.RuntimePolicy(startup, packages, nil, true)
	if err != nil {
		return err
	}
	defer runtime.Close()
	runtime.Watch(ctx, cancel)
	if err = runtime.Ready(startup); err != nil {
		return err
	}
	k, _, _, err := app.build(packages, settings)
	if err != nil {
		return err
	}
	if err = k.PrepareBackground(ctx); err != nil {
		return err
	}
	version = "demo"
	return app.serve(ctx, cancel, k, runtime, nil)
}

package main

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/config"
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/kernel"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/modules"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/internal/reporting"
	"waypay_dedicated/internal/store"
)

var version = "dev"

type application struct {
	home     http.HandlerFunc
	reporter *reporting.Reporter
	db       *sql.DB
	auth     *auth.Verifier
	cfg      *config.Config
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		return releaseInfo()
	}
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}
		res, err := client.Get("http://127.0.0.1:8080/readyz")
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusNoContent || res.Header.Get("X-Waypay-Instance") != os.Getenv("AUTH_AUDIENCE") {
			return errors.New("instance is not ready")
		}
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	managed := len(os.Args) == 3 && os.Args[1] == "--managed-server"
	if managed {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			stop()
		}()
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := checkUI(); err != nil {
		return fmt.Errorf("dedicated frontend: %w", err)
	}
	publicKey, err := os.ReadFile(cfg.AuthPublicKeyFile)
	if err != nil {
		return fmt.Errorf("read AUTH_PUBLIC_KEY_FILE: %w", err)
	}
	verifier, err := auth.NewVerifier(publicKey, cfg.AuthIssuer, cfg.AuthAudience)
	if err != nil {
		return err
	}

	var key ed25519.PublicKey
	if cfg.ExtensionsDir != "" {
		data, err := os.ReadFile(cfg.ExtensionsPublicKeyFile)
		if err != nil {
			return fmt.Errorf("read EXTENSIONS_PUBLIC_KEY_FILE: %w", err)
		}
		key, err = extensions.PublicKey(data)
		if err != nil {
			return fmt.Errorf("extension verification key: %w", err)
		}
	}

	if len(os.Args) == 2 && os.Args[1] == "preflight" {
		if cfg.ExtensionsDir != "" {
			if _, err := extensions.Load(cfg.ExtensionsDir, key, extensions.HostPolicy(modules.Builtin())); err != nil {
				return err
			}
		}
		return releaseInfo()
	}
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if cfg.AuthOwnerID != "" {
		if err := verifier.UseEmployees(db, cfg.AuthOwnerID); err != nil {
			return err
		}
	}
	app := application{db: db, auth: verifier, cfg: cfg}
	if !managed {
		app.reporter = reporting.New(cfg.PlatformURL, cfg.AuthAudience, cfg.ReportingKeyFile, version)
		if app.reporter == nil && os.Getenv("WAYPAY_LOCAL_MONITOR") == "true" {
			app.reporter = reporting.Local(cfg.AuthAudience, version)
		}
	}
	policy := extensions.HostPolicy(modules.Builtin())
	if len(os.Args) > 1 && !managed {
		if len(os.Args) != 6 || os.Args[1] != "extension-update" || cfg.CatalogURL != "platform" {
			return errors.New("invalid command")
		}
		control := store.Supervisor{DB: db, Instance: cfg.AuthAudience, Catalog: extensions.Catalog{Directory: cfg.ExtensionsDir, Key: key, Policy: policy}}
		check, finish := context.WithTimeout(ctx, 30*time.Second)
		defer finish()
		state, err := control.RequestVersion(check, os.Args[2], os.Args[3], os.Args[4], os.Args[5])
		if err != nil {
			return err
		}
		fmt.Println(state)
		return nil
	}
	if cfg.CatalogURL != "" && !managed {
		manager := store.Supervisor{
			Reporter: app.reporter,
			DB:       db, Instance: cfg.AuthAudience, Auth: verifier,
			Catalog: extensions.Catalog{Directory: cfg.ExtensionsDir, Key: key, Policy: policy, URL: cfg.CatalogURL,
				PlatformURL: cfg.PlatformURL, Instance: cfg.AuthAudience, ReportingKeyFile: cfg.ReportingKeyFile},
			Migrate: func(ctx context.Context, packages []extensions.Package) error {
				_, err := app.prepare(ctx, packages, true)
				return err
			},
		}
		return manager.Run(ctx, cfg.HTTPAddr)
	}

	db.SetMaxOpenConns(cfg.DBMaxOpenConns)
	db.SetMaxIdleConns(cfg.DBMaxIdleConns)
	db.SetConnMaxLifetime(cfg.DBConnMaxLifetime)
	var packages []extensions.Package
	if cfg.ExtensionsDir != "" {
		var lock extensions.Lock
		lock, packages, err = extensions.LoadForStartup(cfg.ExtensionsDir, key, policy)
		if err != nil {
			return fmt.Errorf("verify instance extensions: %w", err)
		}
		if managed && lock.Digest() != os.Args[2] {
			return errors.New("extension set differs from planned versions")
		}
		log.Printf("verified %d extensions for %s", len(packages), policy.Platform)
	}
	k, err := app.prepare(ctx, packages, managed)
	if err != nil {
		return err
	}
	var runtime *extensions.Runtime
	if managed {
		settings, err := extensions.LoadIntegrationPolicy(cfg.ExtensionPolicyFile)
		if err != nil {
			return err
		}
		start, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		running, settings, err := extensions.RuntimePolicy(start, packages, settings, true)
		if err != nil {
			return err
		}
		defer running.Close()
		runtime = running
		runtime.Watch(ctx, stop)
		k, _, _, err = app.build(packages, settings)
		if err != nil {
			return err
		}
		if err := runtime.Ready(start); err != nil {
			return err
		}
		cancel()
		cfg.HTTPAddr = "127.0.0.1:0"
	}
	if err := k.PrepareBackground(ctx); err != nil {
		return fmt.Errorf("prepare events and workers: %w", err)
	}
	versions := make(map[string]string, len(packages))
	for _, p := range packages {
		versions[p.Manifest.ID] = p.Manifest.Version
	}
	return app.serve(ctx, stop, k, runtime, versions)
}

func (app application) build(packages []extensions.Package, settings map[string]extensions.Integration) (*kernel.Kernel, *migrator.Migrator, migrator.ExtensionAccess, error) {
	linked, batch, access, err := extensions.PrepareIntegrations(packages, settings)
	if err != nil {
		return nil, nil, access, err
	}
	mig := migrator.New(app.db)
	k := kernel.New(rbac.NewEngine(), mig, app.db, func(msg string, args ...any) {
		log.Println(append([]any{msg}, args...)...)
	}, app.auth)
	if err := k.LoadAll(append(modules.ForInstance(app.cfg.PlatformURL, app.cfg.AuthAudience, packages...), linked...)); err != nil {
		return nil, nil, access, err
	}
	if err := mig.RegisterBatch(batch); err != nil {
		return nil, nil, access, err
	}
	return k, mig, access, nil
}

func (app application) prepare(ctx context.Context, packages []extensions.Package, managed bool) (*kernel.Kernel, error) {
	var settings map[string]extensions.Integration
	if app.cfg.ExtensionsDir != "" {
		var err error
		settings, err = extensions.LoadIntegrationPolicy(app.cfg.ExtensionPolicyFile)
		if err != nil {
			return nil, err
		}
	}
	if managed {
		var err error
		_, settings, err = extensions.RuntimePolicy(ctx, packages, settings, false)
		if err != nil {
			return nil, err
		}
	}
	k, mig, access, err := app.build(packages, settings)
	if err != nil {
		return nil, err
	}
	if err := mig.ApplyWithAccess(ctx, access); err != nil {
		return nil, err
	}
	if _, err := app.db.ExecContext(ctx, "SELECT sales.ensure_company()"); err != nil {
		return nil, err
	}
	if err := k.SyncAccess(ctx); err != nil {
		return nil, err
	}
	return k, nil
}

func (app application) serve(ctx context.Context, stop context.CancelFunc, k *kernel.Kernel, runtime *extensions.Runtime, versions map[string]string) error {
	mux := k.BuildMux()
	mux.HandleFunc("GET /assets/{asset}", uiAsset)
	if app.home == nil {
		app.home = app.connect
	}
	mux.HandleFunc("GET /{$}", app.home)
	if runtime != nil {
		mux.HandleFunc("GET /_waypay/ready", func(w http.ResponseWriter, r *http.Request) {
			if ctx.Err() != nil || app.db.PingContext(r.Context()) != nil || runtime.Ready(r.Context()) != nil {
				http.Error(w, "not ready", 503)
				return
			}
			w.WriteHeader(200)
		})
	}
	listener, err := net.Listen("tcp", app.cfg.HTTPAddr)
	if err != nil {
		return err
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/connect" && app.cfg.AuthOwnerID != "" {
			app.connect(w, r)
			return
		}
		if r.URL.Path != "/readyz" || r.Method != http.MethodGet {
			mux.ServeHTTP(w, r)
			return
		}
		check, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		if ctx.Err() != nil || app.db.PingContext(check) != nil || (runtime != nil && runtime.Ready(check) != nil) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("X-Waypay-Instance", app.cfg.AuthAudience)
		w.Header().Set("X-Waypay-Version", version)
		w.Header().Set("X-Waypay-Platform", extensions.HostPlatform().String())
		w.WriteHeader(http.StatusNoContent)
	})
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	workersDone := make(chan struct{})
	go func() {
		defer close(workersDone)
		k.RunWorkers(ctx)
	}()
	httpErr := make(chan error, 1)
	go func() { httpErr <- srv.Serve(listener) }()
	log.Println("listening on", listener.Addr())
	stopReporting := app.reporter.StartService(ctx, listener.Addr(), app.db.PingContext, func() map[string]string { return versions })
	defer stopReporting()
	if runtime != nil {
		fmt.Println(listener.Addr())
	}

	select {
	case err = <-httpErr:
		stop()
	case <-ctx.Done():
		log.Println("shutdown signal received")
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if shutdownErr := srv.Shutdown(shutCtx); shutdownErr != nil {
		log.Printf("http shutdown: %v", shutdownErr)
		_ = srv.Close()
	}
	select {
	case <-workersDone:
	case <-shutCtx.Done():
		return errors.New("worker shutdown deadline exceeded")
	}
	log.Println("shutdown complete")
	return err
}

func releaseInfo() error {
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"version": version, "kernel_api": extensions.HostPolicy(modules.Builtin()).KernelAPI, "platform": extensions.HostPlatform().String()})
}

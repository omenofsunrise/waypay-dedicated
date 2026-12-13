package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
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
)

func main() {
	logger := func(msg string, args ...any) {
		log.Println(append([]any{msg}, args...)...)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	publicKey, err := os.ReadFile(cfg.AuthPublicKeyFile)
	if err != nil {
		log.Fatalf("read AUTH_PUBLIC_KEY_FILE: %v", err)
	}
	authVerifier, err := auth.NewVerifier(publicKey, cfg.AuthIssuer, cfg.AuthAudience)
	if err != nil {
		log.Fatal(err)
	}
	builtin := modules.Builtin()
	active := builtin
	var extensionMigrations []migrator.ModuleMigrations
	var extensionAccess migrator.ExtensionAccess
	if cfg.ExtensionsDir != "" {
		keyData, err := os.ReadFile(cfg.ExtensionsPublicKeyFile)
		if err != nil {
			log.Fatalf("read EXTENSIONS_PUBLIC_KEY_FILE: %v", err)
		}
		key, err := extensions.PublicKey(keyData)
		if err != nil {
			log.Fatalf("extension verification key: %v", err)
		}
		lock, packages, err := extensions.LoadForStartup(cfg.ExtensionsDir, key, extensions.HostPolicy(builtin))
		if err != nil {
			log.Fatalf("verify instance extensions: %v", err)
		}
		policy, err := extensions.LoadIntegrationPolicy(cfg.ExtensionPolicyFile)
		if err != nil {
			log.Fatalf("load extension policy: %v", err)
		}
		linked, batch, access, err := extensions.PrepareIntegrations(packages, policy)
		if err != nil {
			log.Fatalf("prepare extension integrations: %v", err)
		}
		active = append(active, linked...)
		extensionMigrations, extensionAccess = batch, access
		log.Printf("verified %d extensions for %s", len(lock.Extensions), lock.Platform)
	}

	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(cfg.DBMaxOpenConns)
	db.SetMaxIdleConns(cfg.DBMaxIdleConns)
	db.SetConnMaxLifetime(cfg.DBConnMaxLifetime)

	if err := db.PingContext(ctx); err != nil {
		log.Fatal(err)
	}

	rbacEngine := rbac.NewEngine()
	mig := migrator.New(db)
	k := kernel.New(rbacEngine, mig, db, logger, authVerifier)

	if err := k.LoadAll(active); err != nil {
		log.Fatal(err)
	}
	if err := mig.RegisterBatch(extensionMigrations); err != nil {
		log.Fatal(err)
	}
	if err := mig.ApplyWithAccess(ctx, extensionAccess); err != nil {
		log.Fatal(err)
	}
	if err := k.PrepareBackground(ctx); err != nil {
		log.Fatalf("prepare events and workers: %v", err)
	}

	srv := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: k.BuildMux(),
	}

	workersDone := make(chan struct{})
	go func() {
		defer close(workersDone)
		k.RunWorkers(ctx)
	}()

	httpErr := make(chan error, 1)
	go func() {
		log.Println("listening on", cfg.HTTPAddr)
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			httpErr <- err
		}
	}()

	select {
	case err := <-httpErr:
		log.Printf("http server error: %v", err)
		stop()
	case <-ctx.Done():
		log.Println("shutdown signal received")
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Printf("http shutdown: %v", err)
		_ = srv.Close()
	}

	select {
	case <-workersDone:
	case <-shutCtx.Done():
		log.Fatal("worker shutdown deadline exceeded")
	}
	log.Println("shutdown complete")
}

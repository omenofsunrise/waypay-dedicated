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
	var extensionMigrations []migrator.ModuleMigrations
	if cfg.ExtensionsDir != "" {
		keyData, err := os.ReadFile(cfg.ExtensionsPublicKeyFile)
		if err != nil {
			log.Fatalf("read EXTENSIONS_PUBLIC_KEY_FILE: %v", err)
		}
		key, err := extensions.PublicKey(keyData)
		if err != nil {
			log.Fatalf("extension verification key: %v", err)
		}
		lock, batch, err := extensions.LoadForStartup(cfg.ExtensionsDir, key, extensions.HostPolicy(builtin))
		if err != nil {
			log.Fatalf("verify instance extensions: %v", err)
		}
		extensionMigrations = batch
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

	if err := k.LoadAll(builtin); err != nil {
		log.Fatal(err)
	}
	if err := mig.RegisterBatch(extensionMigrations); err != nil {
		log.Fatal(err)
	}
	if err := mig.ApplyAll(ctx); err != nil {
		log.Fatal(err)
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
	}

	<-workersDone
	log.Println("shutdown complete")
}

package kernel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

type Kernel struct {
	mux         *http.ServeMux
	rbac        *rbac.Engine
	log         func(string, ...any)
	routes      []sdk.Route
	workers     []sdk.Worker
	hooks       map[string][]sdk.Hook
	permissions map[string]sdk.Permission
	modules     map[string]bool
	db          *sql.DB
	migrator    *migrator.Migrator
	auth        *auth.Verifier
}

func New(
	rbacEngine *rbac.Engine,
	mig *migrator.Migrator,
	db *sql.DB,
	log func(msg string, args ...any),
	authVerifier *auth.Verifier,
) *Kernel {
	return &Kernel{
		rbac:     rbacEngine,
		migrator: mig,
		db:       db,
		log:      log,
		mux:      http.NewServeMux(),
		modules:  map[string]bool{},
		hooks:    map[string][]sdk.Hook{},
		auth:     authVerifier,
		permissions: map[string]sdk.Permission{
			rbac.ManageExtensions: {
				Key: rbac.ManageExtensions, Description: "Manage extensions for this instance",
			},
		},
	}
}

func (k *Kernel) BuildMux() *http.ServeMux {
	return k.mux
}

func (k *Kernel) RunWorkers(ctx context.Context) {
	if len(k.workers) == 0 {
		<-ctx.Done()
		return
	}
	var wg sync.WaitGroup
	for _, w := range k.workers {
		w := w
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					k.log("worker panic", "name", w.Name, "panic", fmt.Sprint(r))
				}
			}()
			k.log("worker started", "name", w.Name)
			err := w.Run(ctx)
			switch {
			case err == nil, errors.Is(err, context.Canceled):
				k.log("worker stopped", "name", w.Name)
			default:
				k.log("worker error", "name", w.Name, "err", err.Error())
			}
		}()
	}
	<-ctx.Done()
	wg.Wait()
}

func (k *Kernel) Routes() []sdk.Route   { return slices.Clone(k.routes) }
func (k *Kernel) Workers() []sdk.Worker { return slices.Clone(k.workers) }
func (k *Kernel) RBAC() *rbac.Engine    { return k.rbac }

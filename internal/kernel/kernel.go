package kernel

import (
	"database/sql"
	"net/http"
	"slices"

	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

type Kernel struct {
	mux           *http.ServeMux
	rbac          *rbac.Engine
	log           func(string, ...any)
	routes        []sdk.Route
	workers       []sdk.Worker
	subscriptions []sdk.Subscription
	operations    map[string]string
	hooks         map[string][]sdk.Hook
	permissions   map[string]sdk.Permission
	modules       map[string]bool
	extensions    []sdk.Manifest
	db            *sql.DB
	migrator      *migrator.Migrator
	auth          *auth.Verifier
}

func New(
	rbacEngine *rbac.Engine,
	mig *migrator.Migrator,
	db *sql.DB,
	log func(msg string, args ...any),
	authVerifier *auth.Verifier,
) *Kernel {
	return &Kernel{
		rbac:       rbacEngine,
		migrator:   mig,
		db:         db,
		log:        log,
		mux:        http.NewServeMux(),
		modules:    map[string]bool{},
		operations: map[string]string{},
		hooks:      map[string][]sdk.Hook{},
		auth:       authVerifier,
		permissions: map[string]sdk.Permission{
			rbac.ManageExtensions: {
				Key: rbac.ManageExtensions, Description: "Управление расширениями",
			},
		},
	}
}

func (k *Kernel) BuildMux() *http.ServeMux {
	return k.mux
}

func (k *Kernel) Routes() []sdk.Route   { return slices.Clone(k.routes) }
func (k *Kernel) Workers() []sdk.Worker { return slices.Clone(k.workers) }
func (k *Kernel) RBAC() *rbac.Engine    { return k.rbac }

package sdk

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
)

const ExtensionAPIVersion = "1.0.0"

type Module interface {
	Manifest() Manifest
	Register(ctx *Context) error
}

var ErrTransactionRejected = errors.New("extension rejected transaction")

type PaymentMethod struct {
	Module string `json:"-"`
	Value  string `json:"value"`
	Label  string `json:"label"`
}

type ContractStage struct {
	Permission string   `json:"permission,omitempty"`
	Label      string   `json:"label"`
	From       []string `json:"from"`
}
type Manifest struct {
	ContractStages map[string]ContractStage
	PaymentMethods map[string]string
	Transactions   map[string]string
	Name           string
	Version        string
	DependsOn      []string
	Requested      []string // non-nil for signed extension manifests
	Permissions    []Permission
	Roles          []Role
}

type Permission struct {
	Key         string `json:"key"`
	Description string `json:"description"`
}

type Role struct {
	Name        string
	Permissions []string
}

type Context struct {
	ContractStages func() map[string]map[string]ContractStage
	PaymentMethods func() []PaymentMethod
	DB             *sql.DB
	Authorize      Authorize
	Log            func(msg string, args ...any)
	Migrations     MigrationRunner

	Permissions          func() []Permission
	RegisterSubscription func(Subscription) error
	PublishEvent         PublishEvent
	RegisterRoute        func(Route) error
	RegisterWorker       func(Worker) error
	RegisterCommand      func(Command) error
	DeclareHook          func(string) error
	HasHooks             func(operation string) bool
	DeclareOperation     func(name, permission string) error
	Execute              Execute
	RegisterHook         func(Hook) error
	RunHooks             func(context.Context, string, json.RawMessage, func(json.RawMessage) error) (json.RawMessage, error)
}

type Route struct {
	Method       string
	Path         string
	RequiredPerm string
	Policy       *Policy
	Handler      http.HandlerFunc
}

type Worker struct {
	Name      string
	Singleton bool
	Run       func(ctx context.Context) error
}

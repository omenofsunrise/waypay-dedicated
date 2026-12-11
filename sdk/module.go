package sdk

import (
	"context"
	"database/sql"
	"net/http"
)

const ExtensionAPIVersion = "1.0.0"

type Module interface {
	Manifest() Manifest
	Register(ctx *Context) error
}

type Manifest struct {
	Name        string
	Version     string
	DependsOn   []string
	Permissions []Permission
	Roles       []Role
}

type Permission struct {
	Key         string
	Description string
}

type Role struct {
	Name        string
	Permissions []string
}

type Context struct {
	DB         *sql.DB
	Log        func(msg string, args ...any)
	Migrations MigrationRunner

	RegisterRoute  func(Route) error
	RegisterWorker func(Worker) error
}

type Route struct {
	Method       string
	Path         string
	RequiredPerm string
	Handler      http.HandlerFunc
}

type Worker struct {
	Name string
	Run  func(ctx context.Context) error
}

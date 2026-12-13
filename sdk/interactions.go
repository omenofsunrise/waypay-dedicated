package sdk

import (
	"context"
	"encoding/json"
	"net/http"
)

type Command struct {
	Name         string
	RequiredPerm string
	Handler      http.HandlerFunc
}

type Hook struct {
	Point   string
	Name    string
	Order   int
	OnError HookErrorPolicy
	Handle  func(context.Context, json.RawMessage) (json.RawMessage, error)
}

type HookErrorPolicy string

const (
	AbortOnHookError    HookErrorPolicy = "abort"
	ContinueOnHookError HookErrorPolicy = "continue"
)

func (policy HookErrorPolicy) Valid() bool {
	return policy == AbortOnHookError || policy == ContinueOnHookError
}

package sdk

import (
	"context"
	"encoding/json"
	"net/http"
)

type Command struct {
	Name         string
	RequiredPerm string
	Policy       *Policy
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

// Operation keeps the authenticated principal, target and retry key outside the
// mutable request body. Only a replacement receives the complete envelope.
type Operation struct {
	Policy     *Policy         `json:"-"`
	Attributes Attributes      `json:"-"`
	Body       json.RawMessage `json:"body"`
	Target     string          `json:"target,omitempty"`
	Actor      string          `json:"actor"`
	RequestKey string          `json:"request_key,omitempty"`
	Disabled   []string        `json:"-"`
}
type Execute func(context.Context, string, Operation, func(json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error)

package sdk

import (
	"context"
	"fmt"
	"strings"
)

// Policy combines restrictions with AND. Roles accepts any listed role.
// A matching deny always wins, including for administrators.
type Policy struct {
	Roles      []string    `json:"roles,omitempty"`
	DenyRoles  []string    `json:"deny_roles,omitempty"`
	Rules      []string    `json:"rules,omitempty"`
	DenyRules  []string    `json:"deny_rules,omitempty"`
	Conditions []Condition `json:"conditions,omitempty"`
}
type Condition struct {
	Attribute string `json:"attribute"`
	Op        string `json:"op"`
	Value     string `json:"value,omitempty"`
	Other     string `json:"other,omitempty"`
}
type Attributes struct {
	Resource    map[string]string
	Environment map[string]string
}
type Authorize func(context.Context, Policy, Attributes) bool

func (p Policy) Validate() error {
	if len(p.Roles)+len(p.DenyRoles)+len(p.Rules)+len(p.DenyRules)+len(p.Conditions) == 0 {
		return fmt.Errorf("empty policy")
	}
	for _, keys := range [][]string{p.Roles, p.DenyRoles, p.Rules, p.DenyRules} {
		for _, k := range keys {
			if strings.TrimSpace(k) == "" {
				return fmt.Errorf("empty access key")
			}
		}
	}
	valid := func(s string) bool {
		prefix, key, ok := strings.Cut(s, ".")
		return ok && key != "" && (prefix == "subject" || prefix == "resource" || prefix == "environment")
	}
	for _, c := range p.Conditions {
		if !valid(c.Attribute) || (c.Op != "eq" && c.Op != "ne") || (c.Other == "") == (c.Value == "") || c.Other != "" && !valid(c.Other) {
			return fmt.Errorf("invalid access condition on %q", c.Attribute)
		}
	}
	return nil
}

// Fields is an allowlist for a flat DTO. Missing keys are private.
// Check writes before changing data. Never use client input as trusted attributes.
type Fields map[string]Policy

func (a Authorize) ReadFields(ctx context.Context, fields Fields, attrs Attributes, data map[string]any) map[string]any {
	result := map[string]any{}
	for k, v := range data {
		if p, ok := fields[k]; ok && a(ctx, p, attrs) {
			result[k] = v
		}
	}
	return result
}
func (a Authorize) CanWrite(ctx context.Context, fields Fields, attrs Attributes, keys ...string) bool {
	for _, k := range keys {
		if p, ok := fields[k]; !ok || !a(ctx, p, attrs) {
			return false
		}
	}
	return true
}

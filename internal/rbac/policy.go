package rbac

import (
	"context"
	"strings"
	"waypay_dedicated/sdk"
)

func (e *Engine) Authorize(ctx context.Context, p sdk.Policy, a sdk.Attributes) bool {
	u, ok := ctx.Value(UserKey).(User)
	if !ok || u.ID == "" || p.Validate() != nil {
		return false
	}
	role := func(name string) bool {
		if name == "owner" {
			return u.Owner
		}
		return contains(u.Roles, name)
	}
	for _, name := range p.DenyRoles {
		if role(name) {
			return false
		}
	}
	for _, code := range p.DenyRules {
		if e.Can(u, code) {
			return false
		}
	}
	matched := len(p.Roles) == 0
	for _, name := range p.Roles {
		matched = matched || role(name)
	}
	if !matched {
		return false
	}
	for _, code := range p.Rules {
		if !e.Can(u, code) {
			return false
		}
	}
	subject := map[string]string{"id": u.ID, "membership_id": u.MembershipID, "department": u.Department, "position": u.Position}
	lookup := func(path string) string {
		group, k, _ := strings.Cut(path, ".")
		switch group {
		case "subject":
			return subject[k]
		case "resource":
			return a.Resource[k]
		case "environment":
			return a.Environment[k]
		}
		return ""
	}
	for _, c := range p.Conditions {
		left, right := lookup(c.Attribute), c.Value
		if c.Other != "" {
			right = lookup(c.Other)
		}
		if left == "" || right == "" || (left == right) != (c.Op == "eq") {
			return false
		}
	}
	return true
}

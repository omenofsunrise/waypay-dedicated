package rbac

import (
	"context"
	"testing"
	"waypay_dedicated/sdk"
)

func TestPoliciesAndFields(t *testing.T) {
	e := NewEngine()
	var auth sdk.Authorize = e.Authorize
	u := User{Local: true, ID: "user", Roles: []string{"worker"}, Permissions: []string{"sales.read"}, Department: "east"}
	ctx := context.WithValue(context.Background(), UserKey, u)
	attrs := sdk.Attributes{Resource: map[string]string{"department": "east"}, Environment: map[string]string{"method": "GET"}}
	p := sdk.Policy{Roles: []string{"worker", "admin"}, Rules: []string{"sales.read"}, Conditions: []sdk.Condition{
		{Attribute: "resource.department", Op: "eq", Other: "subject.department"},
		{Attribute: "environment.method", Op: "eq", Value: "GET"},
	}}
	if !auth(ctx, p, attrs) {
		t.Fatal("matching attributes rejected")
	}
	if auth(ctx, p, sdk.Attributes{}) || auth(context.Background(), p, attrs) || auth(ctx, sdk.Policy{}, attrs) {
		t.Fatal("missing data allowed")
	}
	attrs.Resource["department"] = "west"
	if auth(ctx, p, attrs) {
		t.Fatal("foreign department")
	}
	attrs.Resource["department"] = "east"
	for _, deny := range []sdk.Policy{{DenyRoles: []string{"worker"}}, {DenyRules: []string{"sales.read"}}, {Roles: []string{"owner"}}, {Rules: []string{"sales.post"}}, {Conditions: []sdk.Condition{{Attribute: "subject.unknown", Op: "ne", Value: "x"}}}} {
		if auth(ctx, deny, attrs) {
			t.Fatal(deny)
		}
	}
	fields := sdk.Fields{"name": p, "private": {Roles: []string{"owner"}}}
	visible := auth.ReadFields(ctx, fields, attrs, map[string]any{"name": "Test", "private": "hidden", "unknown": 1})
	if len(visible) != 1 || visible["name"] != "Test" || !auth.CanWrite(ctx, fields, attrs, "name") || auth.CanWrite(ctx, fields, attrs, "name", "private") || auth.CanWrite(ctx, fields, attrs, "unknown") {
		t.Fatal("field policy")
	}
	u.Denied = []string{"sales.read"}
	if auth(context.WithValue(ctx, UserKey, u), p, attrs) {
		t.Fatal("personal deny ignored")
	}
	u.Roles = []string{"owner"}
	if auth(context.WithValue(ctx, UserKey, u), sdk.Policy{Roles: []string{"owner"}}, attrs) {
		t.Fatal("forged owner")
	}
}

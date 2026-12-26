package kernel

import (
	"context"
	"encoding/json"
	"testing"
	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestOperationChecksBeforeExecution(t *testing.T) {
	k := New(rbac.NewEngine(), migrator.New(nil), nil, t.Logf, nil)
	var execute sdk.Execute
	const action = "sales.v1.Approve"
	if err := k.Register(testModule{manifest: sdk.Manifest{Name: "sales", Permissions: []sdk.Permission{{Key: "sales.approve"}}}, register: func(c *sdk.Context) error {
		execute = c.Execute
		return c.DeclareOperation(action, "sales.approve")
	}}); err != nil {
		t.Fatal(err)
	}
	called := 0
	core := func(json.RawMessage) (json.RawMessage, error) { called++; return json.RawMessage("{}"), nil }
	op := sdk.Operation{Policy: &sdk.Policy{Roles: []string{"worker"}, Conditions: []sdk.Condition{{Attribute: "subject.department", Op: "eq", Other: "resource.department"}}}, Attributes: sdk.Attributes{Resource: map[string]string{"department": "east"}}}
	user := rbac.User{ID: "one", Roles: []string{"worker"}, Department: "east"}
	run := func(want bool) {
		t.Helper()
		_, err := execute(context.WithValue(context.Background(), rbac.UserKey, user), action, op, core)
		if (err == nil) != want {
			t.Fatal(err)
		}
	}
	run(false)
	user.Permissions = []string{"sales.approve"}
	run(true)
	user.Department = "west"
	run(false)
	if called != 1 {
		t.Fatal(called)
	}
}

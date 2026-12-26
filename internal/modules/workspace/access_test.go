package workspace

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestExtensionSettingsPolicy(t *testing.T) {
	p := extensions.Package{Manifest: extensions.Manifest{ID: "sales", UI: &extensions.UI{
		Permission: "sales.view", Settings: map[string]string{"limit": "Limit"},
		Fields: sdk.Fields{"limit": {Roles: []string{"owner"}}},
	}}}
	m := New([]extensions.Package{p}).(*module)
	m.authorize = rbac.NewEngine().Authorize
	r := httptest.NewRequest("PUT", "/workspace/plugins/sales", strings.NewReader(`{"enabled":true,"settings":{"limit":"10"}}`))
	r.SetPathValue("id", "sales")
	r = r.WithContext(context.WithValue(r.Context(), rbac.UserKey, rbac.User{Local: true, ID: "admin-id", Roles: []string{"admin"}}))
	if !m.allowed(r, p) || m.fieldAllowed(r, p, "limit") {
		t.Fatal("field should require owner")
	}
	w := httptest.NewRecorder()
	m.save(w, r)
	if w.Code != 403 {
		t.Fatalf("write status %d", w.Code)
	}
}

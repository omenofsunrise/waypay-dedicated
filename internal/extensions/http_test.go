package extensions

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"waypay_dedicated/sdk"
)

func TestDeclaredHTTP(t *testing.T) {
	route := HTTPRoute{"POST", "/orders/{id}", "sales.read"}
	perms := map[string]bool{"sales.read": true}
	if err := validateRoutes([]HTTPRoute{route}, perms); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []HTTPRoute{route, {"POST", "/orders/{num}", "sales.read"}, {"GET", "/../file", "sales.read"}, {"TRACE", "/orders", "sales.read"}, {"GET", "/orders", "other"}} {
		if validateRoutes([]HTTPRoute{route, bad}, perms) == nil {
			t.Fatal("accepted", bad)
		}
	}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer service" || r.Header.Get("X-WayPay-Actor") != "real" || r.Header.Get("Cookie") != "" || string(body) != "request" || r.URL.RequestURI() != "/http/orders/42?test=1" || r.Method != "POST" {
			t.Errorf("bad request %v", r)
		}
		w.Header().Set("Set-Cookie", "foo=bar")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		io.WriteString(w, `{"ok":true}`)
	}))
	defer up.Close()
	cb, err := httpCallback(Integration{HTTPURL: up.URL + "/http", processToken: "service"})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/workspace/http/demo/orders/42?test=1", strings.NewReader("request"))
	r.Header.Set("X-WayPay-Actor", "fake")
	r.Header.Set("Authorization", "Bearer user")
	r.Header.Set("Cookie", "foo=baz")
	w := httptest.NewRecorder()
	cb.forward(w, r, "/workspace/http/demo", "real")
	if w.Code != 201 || w.Header().Get("Set-Cookie") != "" || w.Body.String() != `{"ok":true}` {
		t.Fatal(w)
	}
}

func TestPaymentDeclarations(t *testing.T) {
	m := Manifest{Format: 1, ID: "till", Version: "1.0.0", KernelAPI: "*", Platform: HostPlatform(), Requires: map[string]string{"sales": "*"}, Permissions: []string{"sales.pay"}, PaymentMethods: map[string]string{"terminal": "Терминал"}, Transactions: map[string]string{"sales.payment.v1": "record"}, Migrations: []Migration{{Version: 1, Path: "migrations/a.sql"}}}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Manifest){
		func(m *Manifest) { m.Permissions = nil },
		func(m *Manifest) { m.Migrations = nil },
		func(m *Manifest) { m.Requires = nil },
		func(m *Manifest) { m.Transactions = map[string]string{"sales.payment.v1": "sales.other"} },
		func(m *Manifest) { m.Transactions = map[string]string{"sales.unknown.v1": "record"} },
		func(m *Manifest) { m.PaymentMethods = map[string]string{"bad:code": "X"} },
		func(m *Manifest) { m.PaymentMethods = map[string]string{"card": " "} },
	} {
		invalid := m
		change(&invalid)
		if invalid.Validate() == nil {
			t.Fatal("invalid declaration accepted", invalid)
		}
	}
}

func TestPreviewStages(t *testing.T) {
	m := Manifest{Format: 1, ID: "review", Version: "1.0.0", KernelAPI: "*", Platform: HostPlatform(), Requires: map[string]string{"sales": "*"}, Permissions: []string{"sales.create"}, ContractStages: map[string]sdk.ContractStage{
		"pending":  {Label: "Pending", From: []string{"approved"}},
		"approved": {Label: "Approved", From: []string{"pending"}},
	}}
	if m.Validate() == nil {
		t.Fatal("accepted unreachable cycle")
	}
	m.ContractStages["pending"] = sdk.ContractStage{Label: "Pending", From: []string{"", "approved"}}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	previewStages(mux, m)
	for _, tc := range []struct {
		body string
		want int
	}{
		{`{"module":"review","code":"approved","revision":0}`, 422},
		{`{"module":"review","code":"pending","revision":0}`, 204},
		{`{"module":"review","code":"approved","revision":0}`, 409},
		{`{"module":"review","code":"approved","revision":1}`, 204},
	} {
		r := httptest.NewRequest("PUT", "/sales/demo/stage", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s: %d %s", tc.body, w.Code, w.Body.String())
		}
	}
}

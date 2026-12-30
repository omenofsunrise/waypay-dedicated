package extensions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAutomationPreview(t *testing.T) {
	root, err := os.OpenRoot("../../examples/dispatch")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	m, err := ReadSource(root)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	m.previewFlows(mux)
	call := func(payload string, status int) []flowResult {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/dev/automations/pending", strings.NewReader(payload)))
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
		var out struct{ Steps []flowResult }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Steps
	}
	if len(call(`{"module":"review","code":"approved"}`, 200)) != 0 {
		t.Fatal("ignored condition")
	}
	call(`{"module":"review","code":"pending"}`, 422)
	result := call(`{"module":"review","code":"pending","id":"abc","actor":"tester"}`, 200)
	if len(result) != 2 || result[0].Record.Values["contract"] != "abc" || result[1].Values["task"] != result[0].Record.ID {
		t.Fatal(result)
	}
	rule := m.Automations["pending"]
	for _, bad := range []Automation{
		{Event: "dispatch.assigned.v1", Steps: rule.Steps},
		{Event: "dispatch.record.v1", When: map[string]string{"entity": "tasks"}, Steps: rule.Steps},
		{Event: "sales.created.v1", Steps: []FlowStep{rule.Steps[1]}},
		{Interval: 1, Steps: []FlowStep{{Emit: "dispatch.tick.v1"}}},
		{Interval: 60, Steps: []FlowStep{{Emit: "sales.created.v1"}}},
	} {
		m.Automations["bad"] = bad
		if m.Validate() == nil {
			t.Fatal("accepted", bad)
		}
	}
}

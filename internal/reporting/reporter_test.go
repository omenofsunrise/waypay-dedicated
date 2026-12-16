package reporting

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestReporting(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	setKey := func(char string) string {
		token := "wpr_" + strings.Repeat(char, 43)
		if err := os.WriteFile(file, []byte(token+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return "Bearer " + token
	}
	first := setKey("a")
	reporter := New("https://platform.example", "demo", file, "1.0.0")
	type received struct {
		message report
		auth    string
	}
	sent := make(chan received, 2)
	reporter.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method != "POST" || req.URL.Path != "/api/v1/instances/demo/heartbeat" {
			t.Error("wrong endpoint")
		}
		var data report
		if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
			t.Error(err)
		}
		sent <- received{data, req.Header.Get("Authorization")}
		return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
	})
	read := func() received {
		select {
		case message := <-sent:
			return message
		case <-time.After(3 * time.Second):
			t.Fatal("no heartbeat")
			return received{}
		}
	}
	stop := reporter.start(t.Context(), func(context.Context) (map[string]string, bool, *metrics) {
		return map[string]string{"notes": "2.0.0"}, false, nil
	})
	if got := read(); got.auth != first || got.message.State != "degraded" || got.message.Version != "1.0.0" || got.message.Extensions["notes"] != "2.0.0" {
		t.Error("bad initial heartbeat")
	}
	next := setKey("b")
	stop()
	if got := read(); got.auth != next || got.message.State != "stopped" {
		t.Error("bad final heartbeat")
	}
}

func TestDisabledReporting(t *testing.T) {
	stop := New("", "", "", "").StartService(t.Context(), nil, nil, nil)
	stop()
}

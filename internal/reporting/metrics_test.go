package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResources(t *testing.T) {
	old := cpuCounters("cpu  50 0 40 400 10 0 0 0 0 0\ncpu0 100")
	next := cpuCounters("cpu  65 0 45 465 20 1 4 0 8 0")
	if n := next.percent(old); n == nil || *n != 25 {
		t.Fatal("incorrect CPU sample")
	}
	if old.percent(next) != nil || old.percent(old) != nil || old.percent(counters{}) != nil {
		t.Fatal("invalid baseline")
	}
	m := memory("MemTotal: 1024 kB\nMemFree: 1 kB\nMemAvailable: 512 kB\n")
	if m == nil || m.Used != 512*1024 || m.Total != 1024*1024 {
		t.Fatal("bad RAM")
	}
	if memory("MemTotal: 1024 kB") != nil || memory("MemTotal: 1024 kB\nMemAvailable: 1025 kB") != nil {
		t.Fatal("bad memory accepted")
	}
}

func TestService(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			t.Error("wrong URL")
		}
		w.Header().Set("X-Waypay-Instance", "one")
		w.WriteHeader(204)
	}))
	defer service.Close()
	packets := make(chan report, 4)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data report
		if json.NewDecoder(r.Body).Decode(&data) != nil {
			t.Error("bad heartbeat")
		}
		packets <- data
		if data.Metrics != nil {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(204)
	}))
	defer api.Close()
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte("wpr_"+strings.Repeat("a", 43)), 0600); err != nil {
		t.Fatal(err)
	}
	stop := New(api.URL, "one", file, "1").StartService(t.Context(), service.Listener.Addr(), func(context.Context) error { return errors.New("db down") }, func() map[string]string { return nil })
	defer stop()
	for i := range 2 {
		select {
		case p := <-packets:
			if p.State != "degraded" || i == 0 && (p.Metrics == nil || p.Metrics.Postgres.OK || !p.Metrics.Ready.OK) || i == 1 && p.Metrics != nil {
				t.Fatal("wrong readiness or fallback")
			}
		case <-time.After(4 * time.Second):
			t.Fatal("missing heartbeat")
		}
	}
}

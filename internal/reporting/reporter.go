package reporting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type Reporter struct {
	endpoint string
	instance string
	local    bool
	file     string
	version  string
	client   *http.Client
}

type snapshot func(context.Context) (map[string]string, bool, *metrics)

type report struct {
	Metrics    *metrics          `json:"metrics,omitempty"`
	State      string            `json:"state"`
	Version    string            `json:"core_version"`
	Platform   string            `json:"platform"`
	Extensions map[string]string `json:"extensions"`
}

var validKey = regexp.MustCompile(`^wpr_[A-Za-z0-9_-]{43}$`)

func New(base, instance, file, version string) *Reporter {
	if file == "" {
		return nil
	}
	return &Reporter{
		instance: instance, endpoint: base + "/api/v1/instances/" + url.PathEscape(instance) + "/heartbeat",
		file: file, version: version,
		client: &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

func Local(instance, version string) *Reporter {
	return &Reporter{local: true, instance: instance, version: version}
}

func (r *Reporter) send(ctx context.Context, data report) error {
	if r.local {
		f, err := os.OpenFile("/run/waypay-metrics.json", os.O_WRONLY|os.O_TRUNC, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		return json.NewEncoder(f).Encode(data.Metrics)
	}
	key, err := os.ReadFile(r.file)
	if err != nil {
		return errors.New("cannot read INSTANCE_REPORTING_KEY_FILE")
	}
	token := strings.TrimSpace(string(key))
	if !validKey.MatchString(token) {
		return errors.New("invalid reporting key format")
	}
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid heartbeat URL")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	response, err := r.client.Do(req)
	if err != nil {
		return errors.New("platform unreachable")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusBadRequest && data.Metrics != nil {
		data.Metrics = nil
		return r.send(ctx, data)
	}
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("heartbeat returned HTTP %d", response.StatusCode)
	}
	return nil
}

func (r *Reporter) start(ctx context.Context, snapshot snapshot) func() {
	if r == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		data := report{Version: r.version, Platform: runtime.GOOS + "/" + runtime.GOARCH}
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			check, finish := context.WithTimeout(ctx, 3*time.Second)
			versions, ready, observed := snapshot(check)
			data.Metrics = observed
			finish()
			data.Extensions = versions
			data.State = "running"
			if !ready {
				data.State = "degraded"
			}
			if err := r.send(ctx, data); err != nil && ctx.Err() == nil {
				log.Printf("instance report: %v", err)
			}
			select {
			case <-ticker.C:
			case <-ctx.Done():
				stop, finish := context.WithTimeout(context.Background(), 2*time.Second)
				defer finish()
				data.State = "stopped"
				data.Metrics = nil
				if err := r.send(stop, data); err != nil {
					log.Printf("final instance report: %v", err)
				}
				return
			}
		}
	}()
	return func() { cancel(); <-done }
}

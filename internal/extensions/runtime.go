package extensions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"waypay_dedicated/internal/process"
)

type Runtime struct {
	children  []*process.Child
	checks    map[string]func(context.Context) error
	directory string
}

func (r *Runtime) Close() {
	for i := len(r.children) - 1; i >= 0; i-- {
		r.children[i].Stop()
	}
	if r.directory != "" {
		_ = os.RemoveAll(r.directory)
	}
}

func (r *Runtime) Watch(ctx context.Context, stop func()) {
	for _, child := range r.children {
		go func() {
			select {
			case <-ctx.Done():
			case <-child.Done():
				stop()
			}
		}()
	}
}

func (r *Runtime) Ready(ctx context.Context) error {
	for id, probe := range r.checks {
		if err := probe(ctx); err != nil {
			return fmt.Errorf("extension %s readiness: %w", id, err)
		}
	}
	return nil
}

func configureLocal(settings Integration, base, token string) Integration {
	settings.HTTPURL = base + "/http"
	settings.RPCURL = base + "/rpc"
	settings.HookURL = base + "/hooks"
	settings.EventURL = base + "/events"
	settings.WorkerURL = base + "/workers"
	settings.ReadyURL = base + "/readyz"
	settings.processToken = token
	return settings
}

func configureRuntime(ctx context.Context, packages []Package, policy map[string]Integration, launch bool) (*Runtime, error) {
	r := &Runtime{checks: make(map[string]func(context.Context) error)}
	for _, pkg := range packages {
		id, version := pkg.Manifest.ID, pkg.Manifest.Version
		settings := policy[id]
		if settings.ReadyURL == "" {
			if settings.HTTPURL != "" || settings.RPCURL != "" || settings.HookURL != "" || settings.EventURL != "" || settings.WorkerURL != "" {
				r.Close()
				return nil, fmt.Errorf("external service %s needs ready_url", id)
			}
			base, token := "http://127.0.0.1:1", ""
			if launch {
				var err error
				base, token, err = r.launch(ctx, pkg)
				if err != nil {
					r.Close()
					return nil, fmt.Errorf("start %s: %w", id, err)
				}
			}
			settings = configureLocal(settings, base, token)
			policy[id] = settings
		}
		check, err := newCallback(settings.ReadyURL, settings.BackgroundTokenFile, 2*time.Second)
		if err != nil {
			r.Close()
			return nil, fmt.Errorf("ready_url for %s: %w", id, err)
		}
		if settings.processToken != "" {
			check.token = settings.processToken
		}
		r.checks[id] = func(ctx context.Context) error {
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, check.endpoint, nil)
			if err != nil {
				return err
			}
			if check.token != "" {
				request.Header.Set("Authorization", "Bearer "+check.token)
			}
			resp, err := check.client.Do(request)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			data, err := readLimited(resp.Body, 4096)
			if err != nil {
				return err
			}
			var identity struct {
				ID      string `json:"id"`
				Version string `json:"version"`
			}
			if err := decode(data, &identity); err != nil {
				return err
			}
			if identity.ID != id || identity.Version != version {
				return errors.New("unexpected module ID or version")
			}
			return nil
		}
	}
	return r, nil
}

func (r *Runtime) launch(ctx context.Context, pkg Package) (string, string, error) {
	if r.directory == "" {
		dir, err := os.MkdirTemp("", "waypay-modules-*")
		if err != nil {
			return "", "", err
		}
		r.directory = dir
	}
	dir, err := os.MkdirTemp(r.directory, "module-*")
	if err != nil {
		return "", "", err
	}
	path := filepath.Join(dir, "module")
	if pkg.Manifest.Platform.OS == "windows" {
		path += ".exe"
	}
	if err := os.WriteFile(path, pkg.binary, 0700); err != nil {
		return "", "", err
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", "", err
	}
	token := hex.EncodeToString(secret[:])
	cmd := exec.Command(path)
	cmd.Dir = dir
	cmd.Env = []string{"WAYPAY_TOKEN=" + token, "WAYPAY_MODULE_ID=" + pkg.Manifest.ID, "WAYPAY_MODULE_VERSION=" + pkg.Manifest.Version}
	child, err := process.Start(ctx, cmd)
	if err != nil {
		return "", "", err
	}
	r.children = append(r.children, child)
	return child.URL, token, nil
}

func RuntimePolicy(ctx context.Context, packages []Package, policy map[string]Integration, launch bool) (*Runtime, map[string]Integration, error) {
	if policy == nil {
		policy = make(map[string]Integration)
	}
	r, err := configureRuntime(ctx, packages, policy, launch)
	return r, policy, err
}

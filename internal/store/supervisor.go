package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"

	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/process"
	"waypay_dedicated/internal/reporting"
)

type upstream struct {
	*httputil.ReverseProxy
	url string
}

type Supervisor struct {
	Reporter *reporting.Reporter
	DB       *sql.DB
	Instance string
	Auth     *auth.Verifier
	Catalog  extensions.Catalog
	Migrate  func(context.Context, []extensions.Package) error
	active   atomic.Pointer[extensions.Lock]
	proxy    atomic.Pointer[upstream]
	child    *process.Child
}

func (s *Supervisor) Run(ctx context.Context, addr string) error {
	control, err := s.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer control.Close()
	var acquired bool
	if err := control.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, "waypay-store/"+s.Instance).Scan(&acquired); err != nil {
		return err
	}
	if !acquired {
		return errors.New("instance already has an extension supervisor")
	}
	defer func() {
		release, done := context.WithTimeout(context.Background(), 4*time.Second)
		defer done()
		_, _ = control.ExecContext(release, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, "waypay-store/"+s.Instance)
	}()
	ctx, cancel := context.WithCancel(ctx)
	heartbeatDone := make(chan struct{})
	defer func() { cancel(); <-heartbeatDone }()
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				check, stop := context.WithTimeout(ctx, 4*time.Second)
				err := control.PingContext(check)
				stop()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()
	if err := s.init(ctx); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	defer s.stopServer()
	if err := s.bootstrap(ctx); err != nil {
		return err
	}
	server := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	defer server.Close()
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.Serve(listener) }()
	log.Printf("extension store listening on %s/extensions", listener.Addr())
	stopReporting := s.Reporter.StartService(ctx, listener.Addr(), s.DB.PingContext, s.activeVersions)
	defer stopReporting()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		var exited <-chan struct{}
		if s.child != nil {
			exited = s.child.Done()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-serverErrors:
			return err
		case <-exited:
			log.Print("server exited, restarting current extension set")
			s.startCurrent(ctx, *s.active.Load())
		case <-ticker.C:
			op, err := s.current(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if err := s.perform(ctx, op); err != nil {
				return err
			}
		}
	}
}

func (s *Supervisor) bootstrap(ctx context.Context) error {
	op, err := s.current(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if op.Previous != nil {
		return s.restore(ctx, op.ID, *op.Previous, "interrupted activation")
	}
	if err := os.MkdirAll(s.Catalog.Directory, 0750); err != nil {
		return err
	}
	lock, err := s.loadSet(ctx)
	if err != nil {
		return err
	}
	s.startCurrent(ctx, lock)
	return ctx.Err()
}

func (s *Supervisor) loadSet(ctx context.Context) (extensions.Lock, error) {
	c := s.Catalog
	if _, err := os.Stat(filepath.Join(c.Directory, extensions.LockFilename)); !errors.Is(err, os.ErrNotExist) {
		return extensions.Load(c.Directory, c.Key, c.Policy)
	}
	lock, err := s.lastSet(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return extensions.Store(c.Directory, nil, c.Key, c.Policy)
	}
	if err != nil {
		return extensions.Lock{}, err
	}
	if _, err := extensions.ReadSet(c.Directory, lock, c.Key, c.Policy); err != nil {
		return extensions.Lock{}, err
	}
	return lock, extensions.SaveLock(c.Directory, lock)
}

func (s *Supervisor) startCurrent(ctx context.Context, lock extensions.Lock) {
	s.active.Store(&lock)
	if err := s.restart(ctx, lock); err != nil {
		log.Printf("server unavailable, extension manager remains online: %v", err)
	}
}

func (s *Supervisor) perform(ctx context.Context, op operation) error {
	if err := s.record(ctx, op.ID, "planning", ""); err != nil {
		return err
	}
	current := *s.active.Load()
	var prior *extensions.LockedExtension
	if op.Action == "rollback" {
		history, err := s.history(ctx, current)
		if err != nil {
			return err
		}
		if entry, ok := history[op.Module]; ok {
			prior = &entry
		}
	}
	planCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	target, err := s.Catalog.Plan(planCtx, current, op.Change, prior)
	cancel()
	if err != nil {
		return s.record(ctx, op.ID, "failed", err.Error())
	}
	packages, err := extensions.ReadSet(s.Catalog.Directory, target, s.Catalog.Key, s.Catalog.Policy)
	if err != nil {
		return s.record(ctx, op.ID, "failed", err.Error())
	}
	if err := s.snapshot(ctx, op.ID, current, target); err != nil {
		return err
	}
	s.stopServer()
	migrationCtx, finish := context.WithTimeout(ctx, 5*time.Minute)
	err = s.Migrate(migrationCtx, packages)
	finish()
	if err != nil {
		return s.restore(ctx, op.ID, current, err.Error())
	}
	if err := s.record(ctx, op.ID, "restarting", ""); err != nil {
		return err
	}
	if err := extensions.SaveLock(s.Catalog.Directory, target); err != nil {
		return s.restore(ctx, op.ID, current, err.Error())
	}
	if err := s.restart(ctx, target); err != nil {
		return s.restore(ctx, op.ID, current, err.Error())
	}
	return s.record(ctx, op.ID, "succeeded", "")
}

func (s *Supervisor) restore(ctx context.Context, id string, previous extensions.Lock, reason string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := s.record(ctx, id, "recovering", reason); err != nil {
		return err
	}
	if _, err := extensions.ReadSet(s.Catalog.Directory, previous, s.Catalog.Key, s.Catalog.Policy); err != nil {
		return err
	}
	if err := extensions.SaveLock(s.Catalog.Directory, previous); err != nil {
		return err
	}
	s.active.Store(&previous)
	if err := s.restart(ctx, previous); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Printf("recovery failed: %v", err)
		return s.record(ctx, id, "recovery_failed", reason+"; recovery: "+err.Error())
	}
	return s.record(ctx, id, "reverted", reason)
}

func (s *Supervisor) stopServer() {
	s.proxy.Store(nil)
	if s.child != nil {
		s.child.Stop()
		s.child = nil
	}
}

func (s *Supervisor) restart(ctx context.Context, lock extensions.Lock) error {
	s.stopServer()
	path, err := os.Executable()
	if err != nil {
		return err
	}
	start, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	child, err := process.Start(start, exec.Command(path, "--managed-server", lock.Digest()))
	if err != nil {
		return fmt.Errorf("server startup failed: %w", err)
	}
	defer func() {
		if s.child == nil {
			child.Stop()
		}
	}()
	target, err := url.Parse(child.URL)
	if err != nil {
		return err
	}
	if err := probeReady(start, child.URL); err != nil {
		return err
	}
	select {
	case <-child.Done():
		return errors.New("server exited during activation")
	default:
	}
	s.child = child
	s.active.Store(&lock)
	s.proxy.Store(&upstream{ReverseProxy: httputil.NewSingleHostReverseProxy(target), url: child.URL})
	return nil
}

func probeReady(ctx context.Context, base string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/_waypay/ready", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("server readiness: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server or extension not ready: HTTP %d", resp.StatusCode)
	}

	return nil
}

func (s *Supervisor) activeVersions() map[string]string {
	active := s.active.Load()
	versions := make(map[string]string, len(active.Extensions))
	for _, entry := range active.Extensions {
		versions[entry.ID] = entry.Version
	}
	return versions
}

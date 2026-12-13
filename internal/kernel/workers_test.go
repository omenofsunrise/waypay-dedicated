package kernel

import (
	"context"
	"testing"
	"time"

	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestWorkerNamesAndRestart(t *testing.T) {
	k := New(rbac.NewEngine(), migrator.New(nil), nil, func(string, ...any) {}, nil)
	runs := make(chan time.Time, 2)
	makeModule := func(name string, run func(context.Context) error) sdk.Module {
		return testModule{
			manifest: sdk.Manifest{Name: name},
			register: func(ctx *sdk.Context) error {
				return ctx.RegisterWorker(sdk.Worker{Name: "index", Run: run})
			},
		}
	}
	attempts := 0
	if err := k.LoadAll([]sdk.Module{
		makeModule("reports", func(context.Context) error { return nil }),
		makeModule("persons", func(ctx context.Context) error {
			attempts++
			runs <- time.Now()
			if attempts == 1 {
				panic("restart this worker")
			}
			<-ctx.Done()
			return ctx.Err()
		}),
	}); err != nil {
		t.Fatal(err)
	}
	workers := k.Workers()
	if len(workers) != 2 || workers[0].Name != "persons/index" || workers[1].Name != "reports/index" {
		t.Fatalf("unexpected workers: %+v", workers)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		k.RunWorkers(ctx)
		close(done)
	}()
	timestamps := make([]time.Time, 0, 2)
	for range 2 {
		select {
		case start := <-runs:
			timestamps = append(timestamps, start)
		case <-ctx.Done():
			t.Fatal("worker did not restart")
		}
	}
	if timestamps[1].Sub(timestamps[0]) < time.Second {
		t.Fatal("worker restarted without waiting")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}

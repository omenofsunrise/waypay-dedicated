package kernel

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"waypay_dedicated/internal/background"
	"waypay_dedicated/sdk"
)

func backgroundName(name string) bool {
	return name != "" && !strings.ContainsAny(name, "/ \t\r\n")
}

func (k *Kernel) PrepareBackground(ctx context.Context) error {
	return background.Prepare(ctx, k.db, k.subscriptions)
}

func (k *Kernel) RunWorkers(ctx context.Context) {
	var wg sync.WaitGroup
	for _, worker := range k.workers {
		wg.Go(func() { k.supervise(ctx, "worker", worker) })
	}
	for _, sub := range k.subscriptions {
		wg.Go(func() {
			k.supervise(ctx, "subscription", sdk.Worker{
				Name: sub.Name,
				Run: func(ctx context.Context) error {
					return background.Deliver(ctx, k.db, sub, k.log)
				},
			})
		})
	}
	wg.Wait()
}

func (k *Kernel) supervise(ctx context.Context, kind string, worker sdk.Worker) {
	for attempt := int64(1); ctx.Err() == nil; attempt++ {
		run := func(ctx context.Context) error { return invokeWorker(ctx, worker.Run) }
		var err error
		if worker.Singleton {
			err = background.WithLease(ctx, k.db, worker.Name, run)
		} else {
			err = run(ctx)
		}
		if err == nil || ctx.Err() != nil {
			return
		}
		delay := background.RetryDelay(attempt)
		k.log("background task failed", "kind", kind, "id", worker.Name, "retry_in", delay, "error", err)
		if background.Wait(ctx, delay) != nil {
			return
		}
	}
}

func invokeWorker(ctx context.Context, run func(context.Context) error) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("worker panicked: %v", failure)
		}
	}()
	return run(ctx)
}

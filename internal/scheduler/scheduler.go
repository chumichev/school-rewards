// Package scheduler runs the app's periodic jobs (weekly backup, weekly digest,
// cleanup) inside the process, so no external cron is needed (ТЗ §8.3).
package scheduler

import (
	"context"
	"log/slog"
	"time"
)

type Job struct {
	Name string
	// Run is called on every tick; it decides itself whether it is due.
	Run func(ctx context.Context) error
}

// Start ticks every interval until ctx is cancelled. Jobs run one after another,
// so a long backup delays but never overlaps the next check.
func Start(ctx context.Context, interval time.Duration, jobs ...Job) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		tick(ctx, jobs)
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				tick(ctx, jobs)
			}
		}
	}()
}

func tick(ctx context.Context, jobs []Job) {
	for _, j := range jobs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					slog.Error("job panicked", "job", j.Name, "panic", r)
				}
			}()
			if err := j.Run(ctx); err != nil && ctx.Err() == nil {
				slog.Error("job failed", "job", j.Name, "err", err)
			}
		}()
	}
}

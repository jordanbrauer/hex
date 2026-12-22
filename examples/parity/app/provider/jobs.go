package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/cache"
	configpkg "github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/queue"
	"github.com/jordanbrauer/hex/queue/jobs"
)

// JobsBinding is the container key for the app job runner.
const JobsBinding = "jobs"

// ReportPayload identifies the project a report job targets.
type ReportPayload struct {
	ProjectID string `json:"project_id"`
}

// ReportResult is what a generated project report stores in cache.
type ReportResult struct {
	ProjectID   string    `json:"project_id"`
	GeneratedAt time.Time `json:"generated_at"`
}

// ReportsProvider binds and starts the jobs runner with the report.generate
// handler.
type ReportsProvider struct {
	provider.Base

	runner *jobs.Runner
	ttl    time.Duration
}

// Register loads report_cache_ttl and binds the runner eagerly enough for
// handlers to resolve it.
func (p *ReportsProvider) Register(app provider.Application) error {
	store, err := container.Make[*configpkg.Store](app, "config")
	if err != nil {
		return err
	}

	p.ttl = store.Duration("app.report_cache_ttl")
	if p.ttl <= 0 {
		p.ttl = time.Hour
	}

	app.Singleton(JobsBinding, func(c *container.Container) (any, error) {
		if p.runner != nil {
			return p.runner, nil
		}

		q, err := container.Make[queue.Queue](c, QueueBinding)
		if err != nil {
			return nil, err
		}

		runner := jobs.NewRunner(q, jobs.Options{Topic: "parity.jobs"})

		runner.Register("report.generate", func(ctx context.Context, raw json.RawMessage) error {
			var payload ReportPayload
			if err := json.Unmarshal(raw, &payload); err != nil {
				return err
			}

			cacheStore, err := container.Make[cache.Cache](c, CacheBinding)
			if err != nil {
				return err
			}

			result := ReportResult{ProjectID: payload.ProjectID, GeneratedAt: time.Now().UTC()}
			if err := cache.Set(ctx, cacheStore, "report:"+payload.ProjectID, result, p.ttl); err != nil {
				return err
			}

			if err := app.Emit("report.generated", payload.ProjectID); err != nil {
				return fmt.Errorf("parity: emit report.generated: %w", err)
			}

			return nil
		})

		p.runner = runner

		return runner, nil
	})

	return nil
}

// Boot starts the runner subscription.
func (p *ReportsProvider) Boot(ctx context.Context, app provider.Application) error {
	runner, err := container.Make[*jobs.Runner](app, JobsBinding)
	if err != nil {
		return err
	}

	return runner.Start(ctx)
}

// Shutdown stops the runner.
func (p *ReportsProvider) Shutdown(ctx context.Context, app provider.Application) error {
	runner, err := container.Make[*jobs.Runner](app, JobsBinding)
	if err != nil {
		return nil
	}

	return runner.Stop(ctx)
}

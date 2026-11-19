package sync

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/plaid"
)

var backoffs = []time.Duration{
	time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	time.Hour,
	6 * time.Hour,
}

// Worker runs Plaid sync jobs. The job queue and the Plaid calls are separate
// dependencies: the store owns the queue, the service owns the sync.
type Worker struct {
	Service  *plaid.Service
	Store    *db.Store
	interval time.Duration
	wake     chan struct{}
	logf     func(string, ...any)
}

// NewWorker creates a sync worker.
func NewWorker(service *plaid.Service, store *db.Store, interval time.Duration) *Worker {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	return &Worker{
		Service:  service,
		Store:    store,
		interval: interval,
		wake:     make(chan struct{}, 1),
		logf:     log.Printf,
	}
}

// Wake signals the worker to check for jobs.
func (w *Worker) Wake() {
	if w == nil {
		return
	}
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run processes sync jobs until the context is done.
func (w *Worker) Run(ctx context.Context) {
	if w == nil || w.Service == nil || w.Store == nil {
		return
	}
	if err := w.Store.MarkRunningPlaidJobsFailed(ctx); err != nil && w.logf != nil {
		w.logf("plaid startup: mark running jobs failed: %v", err)
	}
	if _, err := w.Store.QueueStalePlaidItems(ctx); err != nil && w.logf != nil {
		w.logf("plaid startup: queue stale items: %v", err)
	}

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		w.drain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.wake:
		}
	}
}

func (w *Worker) drain(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		job, err := w.Store.ClaimPlaidJob(ctx)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return
			}
			if w.logf != nil {
				w.logf("plaid worker: claim job: %v", err)
			}
			return
		}
		w.runJob(ctx, job)
	}
}

func (w *Worker) runJob(ctx context.Context, job domain.PlaidSyncJob) {
	added, modified, removed, skipped, err := w.Service.SyncItem(ctx, job.ItemID)
	if err == nil {
		if ferr := w.Store.FinishPlaidJob(ctx, job.ID, added, modified, removed, skipped, ""); ferr != nil &&
			w.logf != nil {
			w.logf("plaid worker: finish job %d: %v", job.ID, ferr)
		}
		return
	}

	lastError := err.Error()
	if plaid.IsRetryableSyncError(err) && !plaid.IsNoRetrySyncError(err) {
		retryAfter := time.Now().UTC().Add(backoffForAttempt(job.Attempts))
		if ferr := w.Store.FailPlaidJob(ctx, job.ID, lastError, retryAfter); ferr != nil &&
			w.logf != nil {
			w.logf("plaid worker: fail job %d: %v", job.ID, ferr)
		}
		if _, qerr := w.Store.QueuePlaidJob(ctx, job.ItemID, retryAfter, false); qerr != nil &&
			w.logf != nil {
			w.logf("plaid worker: queue retry for item %d: %v", job.ItemID, qerr)
		}
		return
	}

	if ferr := w.Store.FailPlaidJob(ctx, job.ID, lastError, time.Time{}); ferr != nil &&
		w.logf != nil {
		w.logf("plaid worker: fail job %d: %v", job.ID, ferr)
	}
}

func backoffForAttempt(attempts int) time.Duration {
	if attempts <= 0 {
		attempts = 1
	}
	idx := attempts - 1
	if idx >= len(backoffs) {
		return backoffs[len(backoffs)-1]
	}
	return backoffs[idx]
}

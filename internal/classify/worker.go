package classify

import (
	"context"
	"errors"
)

// ErrQueueFull reports that the worker has no slot for a new job.
var ErrQueueFull = errors.New("classify queue is full")

// Job is one request to label a set of transactions for one user.
type Job struct {
	UserID int64
	IDs    []int64
}

// Worker drains an in-memory job channel. Jobs are not persisted, so a restart
// drops pending work and the user can request it again.
type Worker struct {
	svc  *Service
	jobs chan Job
	logf func(string, ...any)
}

// NewWorker returns a worker with a buffered job channel.
func NewWorker(svc *Service, buffer int, logf func(string, ...any)) *Worker {
	if buffer <= 0 {
		buffer = 64
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Worker{svc: svc, jobs: make(chan Job, buffer), logf: logf}
}

// Enqueue adds a job without blocking the caller. It skips an empty job.
func (w *Worker) Enqueue(job Job) error {
	if len(job.IDs) == 0 {
		return nil
	}
	select {
	case w.jobs <- job:
		return nil
	default:
		return ErrQueueFull
	}
}

// Run drains jobs until the context ends. A failed job is logged and the next
// job still runs.
func (w *Worker) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-w.jobs:
			if err := w.svc.Process(ctx, job); err != nil {
				if ctx.Err() != nil {
					return
				}
				w.logf("classify job failed: user=%d err=%v", job.UserID, err)
			}
		}
	}
}

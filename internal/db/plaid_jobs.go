package db

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func scanPlaidJob(row rowScanner) (domain.PlaidSyncJob, error) {
	var (
		j                     domain.PlaidSyncJob
		state                 string
		runAfter, createdAt   string
		startedAt, finishedAt sql.NullString
	)
	err := row.Scan(
		&j.ID,
		&j.ItemID,
		&state,
		&j.Attempts,
		&runAfter,
		&startedAt,
		&finishedAt,
		&j.AddedCount,
		&j.ModifiedCount,
		&j.RemovedCount,
		&j.SkippedCount,
		&j.LastError,
		&createdAt,
	)
	if err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	j.State = domain.PlaidJobState(state)
	var e error
	j.RunAfter, e = parseTime(runAfter)
	if e != nil {
		return domain.PlaidSyncJob{}, e
	}
	j.CreatedAt, e = parseTime(createdAt)
	if e != nil {
		return domain.PlaidSyncJob{}, e
	}
	if startedAt.Valid {
		t, err := parseTime(startedAt.String)
		if err != nil {
			return domain.PlaidSyncJob{}, err
		}
		j.StartedAt = &t
	}
	if finishedAt.Valid {
		t, err := parseTime(finishedAt.String)
		if err != nil {
			return domain.PlaidSyncJob{}, err
		}
		j.FinishedAt = &t
	}
	return j, nil
}

const plaidJobSelect = `
	SELECT id, item_id, state, attempts, run_after, started_at, finished_at,
		added_count, modified_count, removed_count, skipped_count, last_error, created_at
	FROM plaid_sync_jobs`

func (s *Store) newestPlaidJobSummary(
	ctx context.Context,
	itemID int64,
) (*domain.PlaidJobSummary, error) {
	row := s.DB.QueryRowContext(
		ctx,
		plaidJobSelect+` WHERE item_id = ? ORDER BY id DESC LIMIT 1`,
		itemID,
	)
	j, err := scanPlaidJob(row)
	if err != nil {
		if err == domain.ErrNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &domain.PlaidJobSummary{
		ID:            j.ID,
		State:         j.State,
		AddedCount:    j.AddedCount,
		ModifiedCount: j.ModifiedCount,
		RemovedCount:  j.RemovedCount,
		SkippedCount:  j.SkippedCount,
		LastError:     j.LastError,
		FinishedAt:    j.FinishedAt,
	}, nil
}

func (s *Store) LatestPlaidJobStart(ctx context.Context, itemID int64) (*time.Time, error) {
	var started sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT started_at FROM plaid_sync_jobs
		WHERE item_id = ? AND started_at IS NOT NULL
		ORDER BY id DESC LIMIT 1`, itemID).Scan(&started)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, mapErr(err)
	}
	if !started.Valid {
		return nil, nil
	}
	t, err := parseTime(started.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) QueuePlaidJob(
	ctx context.Context,
	itemID int64,
	runAfter time.Time,
	expedite bool,
) (domain.PlaidSyncJob, error) {
	now := parseNow()
	nowStr := now.UTC().Format(timeLayout)
	runAfterStr := runAfter.UTC().Format(timeLayout)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	defer tx.Rollback()

	// If running job exists, ensure one queued follow-up exists.
	var runningID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM plaid_sync_jobs WHERE item_id = ? AND state = 'running'`, itemID).
		Scan(&runningID)
	if err == nil {
		var queuedID int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM plaid_sync_jobs WHERE item_id = ? AND state = 'queued'`, itemID).
			Scan(&queuedID)
		if err == sql.ErrNoRows {
			res, err := tx.ExecContext(ctx, `
				INSERT INTO plaid_sync_jobs (item_id, state, attempts, run_after, created_at)
				VALUES (?, 'queued', 0, ?, ?)`, itemID, runAfterStr, nowStr)
			if err != nil {
				return domain.PlaidSyncJob{}, mapErr(err)
			}
			id, _ := res.LastInsertId()
			if err := tx.Commit(); err != nil {
				return domain.PlaidSyncJob{}, mapErr(err)
			}
			return s.getPlaidJob(ctx, id)
		}
		if err != nil {
			return domain.PlaidSyncJob{}, mapErr(err)
		}
		if expedite {
			_, err = tx.ExecContext(ctx, `
				UPDATE plaid_sync_jobs SET run_after = ? WHERE id = ? AND run_after > ?`,
				runAfterStr, queuedID, runAfterStr)
			if err != nil {
				return domain.PlaidSyncJob{}, mapErr(err)
			}
		}
		if err := tx.Commit(); err != nil {
			return domain.PlaidSyncJob{}, mapErr(err)
		}
		return s.getPlaidJob(ctx, queuedID)
	}
	if err != sql.ErrNoRows {
		return domain.PlaidSyncJob{}, mapErr(err)
	}

	// If queued job exists, return it and optionally expedite.
	var queuedID int64
	var queuedRunAfter string
	err = tx.QueryRowContext(ctx, `SELECT id, run_after FROM plaid_sync_jobs WHERE item_id = ? AND state = 'queued'`, itemID).
		Scan(&queuedID, &queuedRunAfter)
	if err == nil {
		if expedite {
			_, err = tx.ExecContext(ctx, `
				UPDATE plaid_sync_jobs SET run_after = ? WHERE id = ? AND run_after > ?`,
				runAfterStr, queuedID, runAfterStr)
			if err != nil {
				return domain.PlaidSyncJob{}, mapErr(err)
			}
		}
		if err := tx.Commit(); err != nil {
			return domain.PlaidSyncJob{}, mapErr(err)
		}
		return s.getPlaidJob(ctx, queuedID)
	}
	if err != sql.ErrNoRows {
		return domain.PlaidSyncJob{}, mapErr(err)
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO plaid_sync_jobs (item_id, state, attempts, run_after, created_at)
		VALUES (?, 'queued', 0, ?, ?)`, itemID, runAfterStr, nowStr)
	if err != nil {
		// Handle race with partial unique index.
		if isConflictErr(err) {
			_ = tx.Rollback()
			return s.findOrQueuePlaidJob(ctx, itemID, runAfter, expedite)
		}
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.PlaidSyncJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	return s.getPlaidJob(ctx, id)
}

func (s *Store) findOrQueuePlaidJob(
	ctx context.Context,
	itemID int64,
	runAfter time.Time,
	expedite bool,
) (domain.PlaidSyncJob, error) {
	// Retry read after conflict.
	row := s.DB.QueryRowContext(
		ctx,
		plaidJobSelect+` WHERE item_id = ? AND state IN ('queued','running') ORDER BY id DESC LIMIT 1`,
		itemID,
	)
	j, err := scanPlaidJob(row)
	if err == nil {
		if expedite && j.State == domain.PlaidJobQueued && j.RunAfter.After(runAfter) {
			_, _ = s.DB.ExecContext(
				ctx,
				`UPDATE plaid_sync_jobs SET run_after = ? WHERE id = ?`,
				runAfter.UTC().Format(timeLayout),
				j.ID,
			)
			return s.getPlaidJob(ctx, j.ID)
		}
		if j.State == domain.PlaidJobRunning {
			// Ensure queued follow-up.
			return s.QueuePlaidJob(ctx, itemID, runAfter, expedite)
		}
		return j, nil
	}
	return domain.PlaidSyncJob{}, err
}

func (s *Store) getPlaidJob(ctx context.Context, id int64) (domain.PlaidSyncJob, error) {
	return scanPlaidJob(s.DB.QueryRowContext(ctx, plaidJobSelect+` WHERE id = ?`, id))
}

// GetPlaidJob returns one sync job by id.
func (s *Store) GetPlaidJob(ctx context.Context, id int64) (domain.PlaidSyncJob, error) {
	return s.getPlaidJob(ctx, id)
}

func (s *Store) ClaimPlaidJob(ctx context.Context) (domain.PlaidSyncJob, error) {
	now := parseNow()
	nowStr := now.UTC().Format(timeLayout)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM plaid_sync_jobs
		WHERE state = 'queued' AND run_after <= ?
		ORDER BY run_after, id
		LIMIT 1`, nowStr).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return domain.PlaidSyncJob{}, domain.ErrNotFound
		}
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'running', started_at = ?, attempts = attempts + 1
		WHERE id = ? AND state = 'queued'`, nowStr, id)
	if err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	if err := tx.Commit(); err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	return s.getPlaidJob(ctx, id)
}

func (s *Store) FinishPlaidJob(
	ctx context.Context,
	jobID int64,
	added, modified, removed, skipped int,
	lastError string,
) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'done', added_count = ?, modified_count = ?, removed_count = ?, skipped_count = ?,
			last_error = ?, finished_at = ?
		WHERE id = ?`, added, modified, removed, skipped, lastError, now, jobID)
	return execOne(res, err)
}

func (s *Store) FailPlaidJob(
	ctx context.Context,
	jobID int64,
	lastError string,
	retryAfter time.Time,
) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'failed', last_error = ?, finished_at = ?
		WHERE id = ?`, lastError, now, jobID)
	_ = retryAfter
	return execOne(res, err)
}

// WaitPlaidJobStop waits until no running job exists for one Item.
// It returns nil when the timeout expires; the caller decides the next step.
func (s *Store) WaitPlaidJobStop(ctx context.Context, itemID int64, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		var running int
		err := s.DB.QueryRowContext(
			ctx,
			`SELECT COUNT(*) FROM plaid_sync_jobs WHERE item_id = ? AND state = 'running'`,
			itemID,
		).Scan(&running)
		if err != nil {
			return mapErr(err)
		}
		if running == 0 || time.Now().After(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (s *Store) MarkRunningPlaidJobsFailed(ctx context.Context) error {
	now := parseNow().Format(timeLayout)
	_, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'failed', last_error = 'server restarted', finished_at = ?
		WHERE state = 'running'`, now)
	return mapErr(err)
}

func (s *Store) QueueStalePlaidItems(ctx context.Context, olderThan time.Duration) (int, error) {
	// Queue a job for each active Item with a token and no queued or running
	// job when its last sync is older than olderThan.
	if olderThan <= 0 {
		olderThan = 24 * time.Hour
	}
	cutoff := parseNow().Add(-olderThan).UTC().Format(timeLayout)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id FROM plaid_items
		WHERE status = ? AND access_token_enc IS NOT NULL
			AND (last_synced_at IS NULL OR last_synced_at < ?)
			AND NOT EXISTS (
				SELECT 1 FROM plaid_sync_jobs j
				WHERE j.item_id = plaid_items.id AND j.state IN ('queued', 'running')
			)`, string(domain.PlaidItemActive), cutoff)
	if err != nil {
		return 0, mapErr(err)
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, mapErr(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, mapErr(err)
	}
	count := 0
	runAfter := parseNow()
	for _, id := range ids {
		if _, err := s.QueuePlaidJob(ctx, id, runAfter, false); err == nil {
			count++
		} else {
			return count, err
		}
	}
	return count, nil
}

func isConflictErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

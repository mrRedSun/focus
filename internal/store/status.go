package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// CollectorStatus returns the stored collector status.
func (s *Store) CollectorStatus(ctx context.Context) (domain.CollectorStatus, error) {
	var st domain.CollectorStatus
	var poll, success, routerNow, inode int64
	err := s.db.QueryRowContext(ctx, `
		SELECT last_poll_at, last_success_at, last_error, last_duration_ms, router_now, flows, new_flows,
			querylog_lines, querylog_bytes, skipped_bytes, parse_errors, unresolved_ips, attribution_size,
			cursor_inode, cursor_offset, pending_flows, backfilled_bytes, pending_dropped,
			shared_size, shared_dropped, shared_bytes
		FROM collector_status WHERE id = 1`).Scan(&poll, &success, &st.LastError, &st.LastDurationMS, &routerNow,
		&st.Flows, &st.NewFlows, &st.QuerylogLines, &st.QuerylogBytes, &st.SkippedBytes, &st.ParseErrors,
		&st.UnresolvedIPs, &st.AttributionSize, &inode, &st.CursorOffset,
		&st.PendingFlows, &st.BackfilledBytes, &st.PendingDropped,
		&st.SharedSize, &st.SharedDropped, &st.SharedBytes)
	if err != nil {
		return st, err
	}
	st.LastPollAt, st.LastSuccessAt, st.RouterNow = unixOrZero(poll), unixOrZero(success), unixOrZero(routerNow)
	st.CursorInode = uint64(inode)
	return st, nil
}

// RecordPollFailure stores a failed poll without touching the counters of
// the last success or the cursor.
func (s *Store) RecordPollFailure(ctx context.Context, at time.Time, duration time.Duration, msg string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE collector_status SET last_poll_at = ?, last_duration_ms = ?, last_error = ? WHERE id = 1`,
		at.Unix(), duration.Milliseconds(), msg)
	return err
}

func writeStatus(ctx context.Context, tx *sql.Tx, st domain.CollectorStatus) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE collector_status SET last_poll_at = ?, last_success_at = ?, last_error = ?, last_duration_ms = ?,
			router_now = ?, flows = ?, new_flows = ?, querylog_lines = ?, querylog_bytes = ?, skipped_bytes = ?,
			parse_errors = ?, unresolved_ips = ?, attribution_size = ?, cursor_inode = ?, cursor_offset = ?,
			pending_flows = ?, backfilled_bytes = ?, pending_dropped = ?,
			shared_size = ?, shared_dropped = ?, shared_bytes = ?
		WHERE id = 1`,
		unixOf(st.LastPollAt), unixOf(st.LastSuccessAt), st.LastError, st.LastDurationMS, unixOf(st.RouterNow),
		st.Flows, st.NewFlows, st.QuerylogLines, st.QuerylogBytes, st.SkippedBytes, st.ParseErrors,
		st.UnresolvedIPs, st.AttributionSize, int64(st.CursorInode), st.CursorOffset,
		st.PendingFlows, st.BackfilledBytes, st.PendingDropped,
		st.SharedSize, st.SharedDropped, st.SharedBytes)
	return err
}

func unixOf(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func unixOrZero(sec int64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

package control

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// A scheduled restart waits for an empty server for up to this long after the
// scheduled time; after that, the day is skipped.
const scheduledRestartWindow = 6 * time.Hour

// dueRestart is the most recent scheduled time at or before now.
func dueRestart(minute int, now time.Time) time.Time {
	now = now.UTC()
	due := time.Date(now.Year(), now.Month(), now.Day(), 0, minute, 0, 0, time.UTC)
	if due.After(now) {
		due = due.AddDate(0, 0, -1)
	}
	return due
}

// applyScheduledRestarts runs in the machine heartbeat transaction. A schedule
// restarts a running server once per day, only when it has been empty for the
// same idle period automatic updates use, through the ordinary restart gate.
func applyScheduledRestarts(ctx context.Context, tx pgx.Tx, machineID string, now time.Time) error {
	rows, err := tx.Query(ctx, `SELECT id FROM hosts WHERE machine_id=$1 AND removed_at IS NULL AND restart_daily_minute IS NOT NULL AND desired_state='running' ORDER BY id`, machineID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		h, err := lockHost(ctx, tx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if h.RestartDailyMinute == nil {
			continue
		}
		due := dueRestart(*h.RestartDailyMinute, now)
		if now.Sub(due) >= scheduledRestartWindow || (h.ScheduledRestartAt != nil && !h.ScheduledRestartAt.Before(due)) {
			continue
		}
		if !h.Actions.Restart || h.Players == nil || *h.Players != 0 || h.EmptySince == nil || now.Sub(*h.EmptySince) < autoUpdateIdle {
			continue
		}
		allowed, err := restartAllowed(ctx, tx, h)
		if err != nil {
			return err
		}
		if !allowed {
			continue
		}
		if err = beginRestart(ctx, tx, h.ID, h.Map); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE hosts SET scheduled_restart_at=$2 WHERE id=$1`, h.ID, now); err != nil {
			return err
		}
	}
	return nil
}

// setRestartSchedule sets or clears (minute null) a server's daily restart.
func (a *API) setRestartSchedule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision *int64 `json:"revision"`
		Minute   *int   `json:"minute"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Revision == nil || (in.Minute != nil && (*in.Minute < 0 || *in.Minute > 1439)) {
		fail(w, http.StatusBadRequest, "Server revision and a time of day are required")
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	h, err := lockHost(ctx, tx, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "Server not found")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if h.Revision != *in.Revision {
		fail(w, http.StatusConflict, "Server state changed; refresh and try again")
		return
	}
	if !h.Actions.ChangeRestartSchedule && in.Minute != nil {
		fail(w, http.StatusConflict, "Connect a restart-capable machine agent first")
		return
	}
	// A new time must not fire for a slot that already passed today.
	if _, err = tx.Exec(ctx, `UPDATE hosts SET restart_daily_minute=$2,scheduled_restart_at=CASE WHEN $2::int IS NULL THEN scheduled_restart_at ELSE now() END,revision=revision+1 WHERE id=$1`, h.ID, in.Minute); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

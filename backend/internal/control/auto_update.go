package control

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// A running server must have been empty this long before it is stopped.
	autoUpdateIdle = 5 * time.Minute
	// At most one automatic request per server in this window, so a failing
	// update or a stale build report cannot loop.
	autoUpdateRetry = time.Hour
	// A server stopped for an update is started only this soon after it.
	autoUpdateResume = 10 * time.Minute
)

// applyAutomaticUpdates runs in the machine heartbeat transaction after the
// reports are stored, so it decides on the state the agent just reported. It
// uses the same server actions an administrator would need.
func applyAutomaticUpdates(ctx context.Context, tx pgx.Tx, machineID string, now time.Time) error {
	rows, err := tx.Query(ctx, `SELECT id FROM hosts WHERE machine_id=$1 AND removed_at IS NULL
		AND (auto_update OR EXISTS(SELECT 1 FROM game_updates WHERE host_id=hosts.id AND restart_after)) ORDER BY id`, machineID)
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
		var status string
		var restartAfter, recent bool
		var updatedAt time.Time
		err = tx.QueryRow(ctx, `SELECT status,restart_after,updated_at,requested_at>now()-make_interval(secs=>$2) FROM game_updates WHERE host_id=$1 FOR UPDATE`, h.ID, autoUpdateRetry.Seconds()).Scan(&status, &restartAfter, &updatedAt, &recent)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if restartAfter && status != "pending" {
			// Start again only through the ordinary Start gate, and only soon after.
			// A cancelled update resumes too; a failed one stays stopped for review.
			resumable := (status == "complete" || status == "cancelled") && now.Sub(updatedAt) < autoUpdateResume
			if resumable && h.Actions.Start {
				if _, err = tx.Exec(ctx, `UPDATE hosts SET desired_state='running',revision=revision+1 WHERE id=$1`, h.ID); err != nil {
					return err
				}
			} else if resumable {
				continue // wait for the agent to report a startable server
			}
			if _, err = tx.Exec(ctx, `UPDATE game_updates SET restart_after=false WHERE host_id=$1`, h.ID); err != nil {
				return err
			}
			continue
		}
		if !h.AutoUpdate || h.GameBuildStatus != "outdated" || recent {
			continue
		}
		stop := false
		switch {
		case h.Actions.UpdateGame:
		case h.Actions.StopAndUpdate && h.Players != nil && *h.Players == 0 && h.EmptySince != nil && now.Sub(*h.EmptySince) >= autoUpdateIdle:
			var busy bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM match_rooms WHERE host_id=$1 AND (status='open' OR load_status='pending' OR cancel_status='pending'))
				OR EXISTS(SELECT 1 FROM server_restarts WHERE host_id=$1 AND phase IN ('stopping','starting','cancelling'))`, h.ID).Scan(&busy); err != nil {
				return err
			}
			if busy {
				continue
			}
			stop = true
		default:
			continue
		}
		if _, err = tx.Exec(ctx, `INSERT INTO game_updates(host_id,request_id,status,restart_after) VALUES($1,$2,'pending',$3)
			ON CONFLICT(host_id) DO UPDATE SET request_id=EXCLUDED.request_id,status='pending',error='',issued_at=NULL,restart_after=EXCLUDED.restart_after,requested_at=now(),updated_at=now()`, h.ID, rand.Text(), stop); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE hosts SET desired_state=CASE WHEN $2 THEN 'stopped' ELSE desired_state END,revision=revision+1 WHERE id=$1`, h.ID, stop); err != nil {
			return err
		}
	}
	return nil
}

func (a *API) setAutoUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision *int64 `json:"revision"`
		Enabled  *bool  `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Revision == nil || in.Enabled == nil {
		fail(w, http.StatusBadRequest, "Server revision and enabled are required")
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
	if !h.Actions.ChangeAutoUpdate {
		fail(w, http.StatusConflict, "Connect a managed agent that supports CS2 updates first")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE hosts SET auto_update=$2,revision=revision+1 WHERE id=$1`, h.ID, *in.Enabled); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

package control

import (
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"clutchbase/internal/protocol"

	"github.com/jackc/pgx/v5"
)

// maxDemoBytes bounds one uploaded demo, matching the agent's limit.
const maxDemoBytes = 4 << 30

var demoNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,119}\.dem$`)

// MatchDemo is a downloadable recording of one map.
type MatchDemo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// demoPath is where a demo lives; both parts are validated before use.
func (a *API) demoPath(matchID, name string) string {
	return filepath.Join(a.DemoDir, matchID, name)
}

// uploadDemo stores a demo the agent found for a match whose result this API
// accepted from the same server. Re-sending a stored demo changes nothing.
func (a *API) uploadDemo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var hash string
	err := a.DB.QueryRow(ctx, "SELECT token_hash FROM machines WHERE id=$1", r.PathValue("id")).Scan(&hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		internal(w, err)
		return
	}
	if err != nil || subtle.ConstantTimeCompare([]byte(digest(bearer(r))), []byte(hash)) != 1 {
		fail(w, 401, "Invalid machine credentials")
		return
	}
	setup, name := r.PathValue("setup"), r.PathValue("name")
	if !protocol.ValidCommandID(setup) || !demoNamePattern.MatchString(name) || r.ContentLength <= 0 || r.ContentLength > maxDemoBytes {
		fail(w, 400, "Invalid demo")
		return
	}
	if a.DemoDir == "" {
		fail(w, 503, "Demo storage is not configured; set CLUTCHBASE_DEMO_DIR")
		return
	}
	var matchID string
	var stored *int64
	err = a.DB.QueryRow(ctx, `SELECT m.id,(SELECT size FROM match_demos d WHERE d.match_id=m.id AND d.name=$4) FROM match_rooms m JOIN hosts h ON h.id=m.host_id
		WHERE h.id=$1 AND h.machine_id=$2 AND h.removed_at IS NULL AND m.load_command_id=$3 AND m.reported_ct IS NOT NULL`, r.PathValue("server"), r.PathValue("id"), setup, name).Scan(&matchID, &stored)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "No finished match on this server has that setup")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if stored != nil && *stored == r.ContentLength {
		if info, err := os.Stat(a.demoPath(matchID, name)); err == nil && info.Size() == *stored {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	// Demos take longer than the server's default request deadlines.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(2 * time.Hour))
	_ = rc.SetWriteDeadline(time.Now().Add(2*time.Hour + time.Minute))
	dir := filepath.Join(a.DemoDir, matchID)
	if err = os.MkdirAll(dir, 0o750); err != nil {
		internal(w, err)
		return
	}
	temp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		internal(w, err)
		return
	}
	defer os.Remove(temp.Name())
	written, err := io.Copy(temp, io.LimitReader(r.Body, r.ContentLength+1))
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil || written != r.ContentLength {
		fail(w, 400, "The demo upload was incomplete")
		return
	}
	if err = os.Rename(temp.Name(), a.demoPath(matchID, name)); err != nil {
		internal(w, err)
		return
	}
	if _, err = a.DB.Exec(ctx, `INSERT INTO match_demos(match_id,name,size) VALUES($1,$2,$3) ON CONFLICT(match_id,name) DO UPDATE SET size=EXCLUDED.size,uploaded_at=now()`, matchID, name, written); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// serveDemo sends a stored demo as a download.
func (a *API) serveDemo(w http.ResponseWriter, r *http.Request, matchID, name string) {
	file, err := os.Open(a.demoPath(matchID, name))
	if err != nil {
		fail(w, 404, "Demo not found")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fail(w, 404, "Demo not found")
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Hour))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	http.ServeContent(w, r, name, info.ModTime(), file)
}

func (a *API) adminDemo(w http.ResponseWriter, r *http.Request) {
	matchID, name := r.PathValue("id"), r.PathValue("name")
	var exists bool
	if !demoNamePattern.MatchString(name) || a.DemoDir == "" {
		fail(w, 404, "Demo not found")
		return
	}
	if err := a.DB.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM match_demos WHERE match_id=$1 AND name=$2)`, matchID, name).Scan(&exists); err != nil {
		internal(w, err)
		return
	}
	if !exists {
		fail(w, 404, "Demo not found")
		return
	}
	a.serveDemo(w, r, matchID, name)
}

// playerDemo serves demos of matches the player can see in match history.
func (a *API) playerDemo(w http.ResponseWriter, r *http.Request) {
	p, err := a.session(r.Context(), r)
	if errors.Is(err, errNoSession) {
		fail(w, 401, "Sign in with Steam")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	matchID, name := r.PathValue("id"), r.PathValue("name")
	if !demoNamePattern.MatchString(name) || a.DemoDir == "" {
		fail(w, 404, "Demo not found")
		return
	}
	var visible bool
	if err = a.DB.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM match_demos d JOIN match_rooms m ON m.id=d.match_id JOIN hosts h ON h.id=m.host_id
		WHERE d.match_id=$1 AND d.name=$2 AND m.status='closed' AND m.load_status='complete' AND h.removed_at IS NULL AND $3=ANY(h.whitelist))`, matchID, name, p.SteamID).Scan(&visible); err != nil {
		internal(w, err)
		return
	}
	if !visible {
		fail(w, 404, "Demo not found")
		return
	}
	a.serveDemo(w, r, matchID, name)
}

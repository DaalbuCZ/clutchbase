package control

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"

	"clutchbase/internal/protocol"
	"github.com/jackc/pgx/v5"
)

// lockForSettings locks a server and checks the revision the administrator edited.
func lockForSettings(ctx context.Context, w http.ResponseWriter, tx pgx.Tx, id string, revision *int64) (protocol.Host, bool) {
	if revision == nil {
		fail(w, 400, "Server revision is required")
		return protocol.Host{}, false
	}
	h, err := lockHost(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Server not found")
		return h, false
	}
	if err != nil {
		internal(w, err)
		return h, false
	}
	if h.Revision != *revision {
		fail(w, 409, "Server state changed; refresh and try again")
		return h, false
	}
	return h, true
}

func (a *API) changeServerSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision *int64 `json:"revision"`
		protocol.ServerSettings
	}
	if !decode(w, r, &in) {
		return
	}
	if !in.ServerSettings.Valid() {
		fail(w, 400, "Choose a supported game mode, 2–64 player slots and a numeric Workshop file ID")
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	h, ok := lockForSettings(ctx, w, tx, r.PathValue("id"), in.Revision)
	if !ok {
		return
	}
	if !h.Actions.ChangeSettings {
		fail(w, 409, "Stop the server and connect an updated agent to change game settings")
		return
	}
	if in.WorkshopMap != "" && !h.CanWorkshop {
		fail(w, 409, "Update the machine agent to start servers on Workshop maps")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE hosts SET game_mode=$2,max_players_setting=$3,workshop_map=$4,revision=revision+1 WHERE id=$1`, h.ID, in.GameMode, in.MaxPlayers, in.WorkshopMap); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal(w, err)
		return
	}
	respond(w, http.StatusAccepted, map[string]string{"status": "pending"})
}

// renameServer changes the dashboard name. It is also the in-game hostname,
// which the agent applies on the server's next start.
func (a *API) renameServer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision *int64 `json:"revision"`
		Name     string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 || protocol.Hostname(in.Name) == "" {
		fail(w, 400, "Provide a server name of up to 80 characters")
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	h, ok := lockForSettings(ctx, w, tx, r.PathValue("id"), in.Revision)
	if !ok {
		return
	}
	if h.Removing {
		fail(w, 409, "This server is being removed")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE hosts SET name=$2,revision=revision+1 WHERE id=$1`, h.ID, in.Name); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changeServerAddress sets the address players connect to, such as a LAN,
// VPN or DNS name. It only changes what the dashboards show.
func (a *API) changeServerAddress(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision *int64 `json:"revision"`
		Address  string `json:"address"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Address = strings.TrimSpace(in.Address)
	if !validAddress(in.Address) {
		fail(w, 400, "Provide a host name or IP address without a port")
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	h, ok := lockForSettings(ctx, w, tx, r.PathValue("id"), in.Revision)
	if !ok {
		return
	}
	if h.Removing {
		fail(w, 409, "This server is being removed")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE hosts SET address=$2,revision=revision+1 WHERE id=$1`, h.ID, in.Address); err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changeJoinPassword queues a password for the agent. The API keeps it only
// until the agent confirms it; afterwards it is readable through the reveal flow.
func (a *API) changeJoinPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision *int64 `json:"revision"`
		Password string `json:"password"`
		Generate bool   `json:"generate"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Generate {
		in.Password = rand.Text()[:12]
	}
	if !protocol.ValidJoinPassword(in.Password) {
		fail(w, 400, `Use 4–64 printable ASCII characters without quotes, backslashes or semicolons, or leave it empty for no password`)
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	h, ok := lockForSettings(ctx, w, tx, r.PathValue("id"), in.Revision)
	if !ok {
		return
	}
	if !h.Actions.ChangePassword {
		fail(w, 409, "Stop the server and wait for any earlier password change to finish")
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO server_password_changes(host_id,id,password) VALUES($1,$2,$3)`, h.ID, rand.Text(), in.Password); err != nil {
		internal(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE hosts SET revision=revision+1 WHERE id=$1`, h.ID); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal(w, err)
		return
	}
	a.rememberJoinPassword(h.ID, "")
	respond(w, http.StatusAccepted, map[string]string{"status": "pending"})
}

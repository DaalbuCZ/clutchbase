package control

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"

	"clutchbase/internal/protocol"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const maxServerProfiles = 50

func (a *API) serverProfiles(ctx context.Context) ([]protocol.ServerProfile, error) {
	rows, err := a.q(ctx).Query(ctx, `SELECT id,name,revision,game_mode,max_players,workshop_map FROM server_profiles ORDER BY lower(name), id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (protocol.ServerProfile, error) {
		var p protocol.ServerProfile
		err := row.Scan(&p.ID, &p.Name, &p.Revision, &p.Settings.GameMode, &p.Settings.MaxPlayers, &p.Settings.WorkshopMap)
		return p, err
	})
}

type profileInput struct {
	Revision *int64                  `json:"revision"`
	Name     string                  `json:"name"`
	Settings protocol.ServerSettings `json:"settings"`
}

func decodeProfile(w http.ResponseWriter, r *http.Request) (profileInput, bool) {
	var in profileInput
	if !decode(w, r, &in) {
		return in, false
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 64 {
		fail(w, 400, "Give the profile a name of up to 64 characters")
		return in, false
	}
	if !in.Settings.Valid() {
		fail(w, 400, "Choose a supported game mode, 2–64 player slots and a numeric Workshop file ID")
		return in, false
	}
	return in, true
}

func profileNameTaken(w http.ResponseWriter, err error) bool {
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" {
		fail(w, 409, "Another profile already uses this name")
		return true
	}
	return false
}

func (a *API) createServerProfile(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeProfile(w, r)
	if !ok {
		return
	}
	p := protocol.ServerProfile{ID: rand.Text(), Name: in.Name, Revision: 1, Settings: in.Settings}
	tag, err := a.DB.Exec(r.Context(), `INSERT INTO server_profiles(id,name,game_mode,max_players,workshop_map)
		SELECT $1,$2,$3,$4,$5 WHERE (SELECT count(*) FROM server_profiles) < $6`, p.ID, p.Name, p.Settings.GameMode, p.Settings.MaxPlayers, p.Settings.WorkshopMap, maxServerProfiles)
	if profileNameTaken(w, err) {
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 409, "Remove an unused profile before adding another")
		return
	}
	respond(w, 201, map[string]any{"profile": p})
}

// profileConflict explains why a revision-checked change matched no row.
func (a *API) profileConflict(ctx context.Context, w http.ResponseWriter, id string) {
	var exists bool
	if err := a.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM server_profiles WHERE id=$1)`, id).Scan(&exists); err != nil {
		internal(w, err)
		return
	}
	if !exists {
		fail(w, 404, "Profile not found")
		return
	}
	fail(w, 409, "The profile changed; review it and try again")
}

func (a *API) updateServerProfile(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeProfile(w, r)
	if !ok {
		return
	}
	if in.Revision == nil {
		fail(w, 400, "Profile revision is required")
		return
	}
	id := r.PathValue("id")
	tag, err := a.DB.Exec(r.Context(), `UPDATE server_profiles SET name=$3,game_mode=$4,max_players=$5,workshop_map=$6,revision=revision+1 WHERE id=$1 AND revision=$2`,
		id, *in.Revision, in.Name, in.Settings.GameMode, in.Settings.MaxPlayers, in.Settings.WorkshopMap)
	if profileNameTaken(w, err) {
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		a.profileConflict(r.Context(), w, id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) deleteServerProfile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision *int64 `json:"revision"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Revision == nil {
		fail(w, 400, "Profile revision is required")
		return
	}
	id := r.PathValue("id")
	tag, err := a.DB.Exec(r.Context(), `DELETE FROM server_profiles WHERE id=$1 AND revision=$2`, id, *in.Revision)
	if err != nil {
		internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		a.profileConflict(r.Context(), w, id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

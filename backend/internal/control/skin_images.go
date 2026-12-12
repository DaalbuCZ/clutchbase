package control

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"clutchbase/internal/protocol"
	"clutchbase/internal/skins"

	"github.com/jackc/pgx/v5"
)

// Item pictures come from Steam's economy image CDN at thumbnail size.
const steamImageEndpoint = "https://community.akamai.steamstatic.com/economy/image/"

const maxSkinImage = 512 << 10

var imageFetches = make(chan struct{}, 4)

// skinImage serves an item picture by its Steam image path.
func (a *API) skinImage(w http.ResponseWriter, r *http.Request) {
	a.serveSkinImage(w, r, r.PathValue("hash"), "public, max-age=2592000, immutable")
}

// skinImageByName serves the picture of a catalogue item, for lists that
// carry names only.
func (a *API) skinImageByName(w http.ResponseWriter, r *http.Request) {
	hash := skins.Image(r.URL.Query().Get("name"))
	if hash == "" {
		fail(w, 404, "Unknown item")
		return
	}
	a.serveSkinImage(w, r, hash, "public, max-age=86400")
}

// serveSkinImage answers from the cache, or fetches a picture once from Steam
// when it belongs to the catalogue or to an inventory stored here, so
// browsers never contact Steam and the endpoint cannot fetch arbitrary paths.
func (a *API) serveSkinImage(w http.ResponseWriter, r *http.Request, hash, cache string) {
	if !skins.ValidImage(hash) {
		fail(w, 404, "Unknown item image")
		return
	}
	ctx := r.Context()
	var contentType string
	var data []byte
	err := a.DB.QueryRow(ctx, `SELECT content_type,data FROM skin_images WHERE hash=$1`, hash).Scan(&contentType, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		known := skins.KnownImage(hash)
		if !known {
			stored, _ := json.Marshal([]map[string]string{{"image": hash}})
			if err = a.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_inventories WHERE items @> $1::jsonb)`, stored).Scan(&known); err != nil {
				internal(w, err)
				return
			}
		}
		if !known {
			fail(w, 404, "Unknown item image")
			return
		}
		if contentType, data, err = a.fetchSkinImage(ctx, hash); err != nil {
			fail(w, 502, "Steam did not return the item image")
			return
		}
		if _, err = a.DB.Exec(ctx, `INSERT INTO skin_images(hash,content_type,data) VALUES($1,$2,$3) ON CONFLICT(hash) DO NOTHING`, hash, contentType, data); err != nil {
			internal(w, err)
			return
		}
	} else if err != nil {
		internal(w, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

func (a *API) fetchSkinImage(ctx context.Context, hash string) (string, []byte, error) {
	select {
	case imageFetches <- struct{}{}:
		defer func() { <-imageFetches }()
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, steamImageEndpoint+hash+"/128fx128f", nil)
	if err != nil {
		return "", nil, err
	}
	client := a.SteamClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, errors.New("unexpected status")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSkinImage+1))
	if err != nil || len(data) == 0 || len(data) > maxSkinImage {
		return "", nil, errors.New("invalid image")
	}
	// The type comes from the bytes, not from the response header.
	switch contentType := http.DetectContentType(data); contentType {
	case "image/png", "image/jpeg", "image/webp":
		return contentType, data, nil
	}
	return "", nil, errors.New("not an image")
}

// newPlayerDrops counts the signed-in player's drops since they last looked.
func (a *API) newPlayerDrops(w http.ResponseWriter, r *http.Request) {
	p, err := a.session(r.Context(), r)
	if errors.Is(err, errNoSession) {
		fail(w, 401, "Sign in with Steam")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	var count int
	if err = a.DB.QueryRow(r.Context(), `SELECT count(*) FROM player_skin_drops d JOIN player_inventories i ON i.steam_id=d.steam_id
		WHERE d.steam_id=$1 AND d.dropped_at>i.drops_seen_at`, p.SteamID).Scan(&count); err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, map[string]int{"count": count})
}

// seePlayerDrops marks the signed-in player's drops as seen.
func (a *API) seePlayerDrops(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requirePlayerMutation(w, r)
	if !ok {
		return
	}
	if _, err := a.DB.Exec(r.Context(), `UPDATE player_inventories SET drops_seen_at=now() WHERE steam_id=$1`, p.SteamID); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// playerItems shows administrators a player's Steam items and drops.
func (a *API) playerItems(w http.ResponseWriter, r *http.Request) {
	steamID := r.PathValue("steamId")
	if protocol.ValidateWhitelist([]string{steamID}) != nil {
		fail(w, 404, "Player not found")
		return
	}
	inv, err := a.readInventory(r.Context(), steamID)
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, map[string]any{"status": inv.Status, "items": inv.Items, "drops": inv.Drops, "itemsAt": inv.ItemsAt})
}

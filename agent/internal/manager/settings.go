package manager

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"clutchbase/internal/protocol"
)

// Settings returns the stored game settings, defaulting instances created before settings existed.
func (in Instance) Settings() protocol.ServerSettings {
	if in.GameMode == "" && in.MaxPlayers == 0 {
		return protocol.ServerSettings{GameMode: protocol.DefaultSettings.GameMode, MaxPlayers: protocol.DefaultSettings.MaxPlayers, WorkshopMap: in.WorkshopMap}
	}
	return protocol.ServerSettings{GameMode: in.GameMode, MaxPlayers: in.MaxPlayers, WorkshopMap: in.WorkshopMap}
}

// SyncConfig stores dashboard game settings and an optional new join password.
// It changes nothing while the service runs; the next start writes them into
// the launch command and server.cfg. It reports whether the password was stored.
func (m *Manager) SyncConfig(ctx context.Context, name string, settings protocol.ServerSettings, password *string) (bool, error) {
	if !settings.Valid() || (password != nil && !protocol.ValidJoinPassword(*password)) {
		return false, errors.New("unsupported server settings")
	}
	release, err := m.access(name)
	if err != nil {
		return false, err
	}
	defer release()
	in, err := m.Load(name)
	if err != nil {
		return false, err
	}
	if in.Settings() == settings && (password == nil || in.Password == *password) {
		return password != nil, nil
	}
	dir, _ := m.Dir(name)
	unlock, err := lock(filepath.Join(dir, "operation.lock"))
	if err != nil {
		return false, err
	}
	defer unlock()
	state, err := serviceState(ctx, unit(name))
	if err != nil {
		return false, err
	}
	if state != "stopped" && state != "error" {
		return false, nil
	}
	in.GameMode, in.MaxPlayers, in.WorkshopMap = settings.GameMode, settings.MaxPlayers, settings.WorkshopMap
	if password != nil {
		in.Password = *password
	}
	data, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return false, err
	}
	if err = atomicWrite(filepath.Join(dir, "instance.json"), data); err != nil {
		return false, err
	}
	return password != nil, nil
}

// SyncHostname stores the in-game name. server.cfg is rewritten on every start,
// so a running server shows the new name after its next start.
func (m *Manager) SyncHostname(name, hostname string) error {
	if !protocol.ValidHostname(hostname) {
		return errors.New("unsupported hostname")
	}
	release, err := m.access(name)
	if err != nil {
		return err
	}
	defer release()
	in, err := m.Load(name)
	if err != nil || in.Hostname == hostname {
		return err
	}
	dir, _ := m.Dir(name)
	unlock, err := lock(filepath.Join(dir, "operation.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	// Reload under the operation lock so a concurrent settings write is not lost.
	if in, err = m.Load(name); err != nil {
		return err
	}
	in.Hostname = hostname
	data, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, "instance.json"), data)
}

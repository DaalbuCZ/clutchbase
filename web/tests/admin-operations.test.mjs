import test from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { createServer } from 'vite';

const vite = await createServer({ configFile: false, root: new URL('..', import.meta.url).pathname, server: { middlewareMode: true, hmr: false, ws: false }, appType: 'custom' });
const { AdminServerFleet } = await vite.ssrLoadModule('/src/AdminServerFleet.tsx');
test.after(() => vite.close());

test('fleet rows follow the snapshot and offer only server-supplied actions', () => {
  const actions = { start: false, stop: false };
  const host = { id: 'one', name: 'Friends', machineId: 'm', address: 'localhost', port: 27015, map: 'de_nuke', status: 'stopped', desiredState: 'stopped', observedState: 'stopped', online: true, preset: null, whitelist: null, gameBuildStatus: 'outdated', accessStatus: 'blocked', actions };
  const machine = { id: 'm', name: 'Host', online: true };
  const render = (server) => renderToStaticMarkup(React.createElement(AdminServerFleet, { hosts: [server], machines: [machine], disabled: false, busy: '', onSelect() {}, onToggle() {} }));
  const initial = render(host);
  assert.match(initial, /CS2 update available · Access verification blocked/);
  assert.match(initial, /Nuke/);
  assert.doesNotMatch(initial, />Start<|>Stop</);
  assert.match(render({ ...host, actions: { start: true, stop: false } }), />Start</);
  const running = render({ ...host, status: 'running', desiredState: 'running', observedState: 'running', players: 3, maxPlayers: 10, activeMap: 'de_mirage', canObserveMap: true, actions: { start: false, stop: true } });
  assert.match(running, />Stop</);
  assert.match(running, /3\/10/);
  assert.match(running, /Mirage/);
  const offline = render({ ...host, online: false, status: 'offline', gameBuildStatus: 'current', accessStatus: 'verified' });
  assert.match(offline, /Agent disconnected/);
  assert.doesNotMatch(offline, /CS2 update available/);
});

test('server settings render only what the snapshot allows', async () => {
  const { ServerSettings } = await vite.ssrLoadModule('/src/ServerSettings.tsx');
  const modes = [{ name: 'competitive', label: 'Competitive', maxPlayers: 10 }, { name: 'wingman', label: 'Wingman', maxPlayers: 4 }];
  const base = { id: 'one', name: 'Friends', revision: 3, settings: { gameMode: 'wingman', maxPlayers: 4 }, settingsApplied: true, passwordChangePending: false, actions: { changeSettings: true, changePassword: true } };
  const render = (host, disabled = false) => renderToStaticMarkup(React.createElement(ServerSettings, { host, gameModes: modes, disabled, onSave: async () => true, onPassword: async () => true }));
  const editable = render(base);
  assert.match(editable, /<option value="wingman" selected="">Wingman<\/option>/);
  assert.match(editable, /Applied on the agent/);
  assert.doesNotMatch(editable, /<select[^>]*disabled/);
  const waiting = render({ ...base, settingsApplied: false, passwordChangePending: true, actions: { changeSettings: true, changePassword: false } });
  assert.match(waiting, /Waiting for the agent to apply these settings · Start is blocked/);
  assert.match(waiting, /New password waiting for the agent · Start is blocked/);
  assert.match(waiting, /aria-label="New join password for Friends"[^>]*disabled/);
  const running = render({ ...base, actions: { changeSettings: false, changePassword: false } });
  assert.match(running, /Stop the server to change game settings/);
  assert.match(running, /<select[^>]*disabled/);
  assert.match(render(base, true), /<select[^>]*disabled/);
});

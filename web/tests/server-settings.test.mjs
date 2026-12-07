import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { createServer } from 'vite';
import React, { act } from 'react';

const bootstrap = new JSDOM('<!doctype html><html><body></body></html>');
Object.assign(globalThis, { window: bootstrap.window, document: bootstrap.window.document });
const { createRoot } = await import('react-dom/client');
bootstrap.window.close();
const vite = await createServer({ configFile: false, root: new URL('..', import.meta.url).pathname, server: { middlewareMode: true, hmr: false, ws: false }, appType: 'custom' });
const { ServerSettings } = await vite.ssrLoadModule('/src/ServerSettings.tsx');
test.after(() => vite.close());

const modes = [{ name: 'casual', label: 'Casual', maxPlayers: 20 }, { name: 'competitive', label: 'Competitive', maxPlayers: 10 }];
const host = (patch = {}) => ({ id: 'h', name: 'Aim', revision: 3, canWorkshop: true, settings: { gameMode: 'casual', maxPlayers: 20 }, settingsApplied: true, passwordChangePending: false, actions: { changeSettings: true, changePassword: true }, ...patch });

async function mount() {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost:5173/manage' });
  Object.assign(globalThis, { window: dom.window, document: dom.window.document, HTMLElement: dom.window.HTMLElement, IS_REACT_ACT_ENVIRONMENT: true });
  const saved = [];
  const root = createRoot(document.getElementById('root'));
  const render = (h) => act(async () => root.render(React.createElement(ServerSettings, { host: h, gameModes: modes, disabled: false, onSave: async (settings, revision) => { saved.push({ settings, revision }); return true; }, onPassword: async () => true })));
  const type = async (label, value) => {
    const input = document.querySelector(`input[aria-label="${label}"]`);
    Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(input, value);
    await act(async () => input.dispatchEvent(new dom.window.Event('input', { bubbles: true })));
    return input;
  };
  const save = () => [...document.querySelectorAll('button')].find((b) => b.textContent === 'Save game settings');
  return { dom, saved, render, type, save, finish: () => act(async () => root.unmount()) };
}

test('a Workshop link is reduced to its file ID and saved with the opened revision', async () => {
  const ui = await mount();
  try {
    await ui.render(host());
    const input = await ui.type('Workshop map for Aim', 'https://steamcommunity.com/sharedfiles/filedetails/?id=3070284539&searchtext=aim');
    assert.equal(input.value, '3070284539');
    await act(async () => ui.save().click());
    assert.deepEqual(ui.saved, [{ settings: { gameMode: 'casual', maxPlayers: 20, workshopMap: '3070284539' }, revision: 3 }]);
  } finally { await ui.finish(); }
});

test('invalid Workshop IDs and stale drafts cannot be saved; old agents hide the field', async () => {
  const ui = await mount();
  try {
    await ui.render(host());
    await ui.type('Workshop map for Aim', 'aim_map');
    assert.equal(ui.save().disabled, true);
    assert.match(document.body.textContent, /numeric file ID/);
    await ui.type('Workshop map for Aim', '123');
    assert.equal(ui.save().disabled, false);
    await ui.render(host({ revision: 4 }));
    assert.equal(ui.save().disabled, true);
    assert.match(document.body.textContent, /server changed while you were editing/);
    await ui.render(host({ canWorkshop: false, revision: 5 }));
    await act(async () => [...document.querySelectorAll('button')].find((b) => b.textContent === 'Discard').click());
    assert.equal(document.querySelector('input[aria-label="Workshop map for Aim"]'), null);
  } finally { await ui.finish(); }
});

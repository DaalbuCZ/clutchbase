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
const { ServerProfiles } = await vite.ssrLoadModule('/src/ServerProfiles.tsx');
const { ServerName } = await vite.ssrLoadModule('/src/ServerName.tsx');
test.after(() => vite.close());

const modes = [{ name: 'casual', label: 'Casual', maxPlayers: 20 }, { name: 'competitive', label: 'Competitive', maxPlayers: 10 }];
const host = (patch = {}) => ({ id: 'h', name: 'Aim', revision: 3, canWorkshop: true, settings: { gameMode: 'casual', maxPlayers: 20 }, settingsApplied: true, passwordChangePending: false, actions: { changeSettings: true, changePassword: true }, ...patch });

async function mount(profiles = []) {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost:5173/manage' });
  Object.assign(globalThis, { window: dom.window, document: dom.window.document, HTMLElement: dom.window.HTMLElement, IS_REACT_ACT_ENVIRONMENT: true });
  const saved = [];
  const root = createRoot(document.getElementById('root'));
  const render = (h) => act(async () => root.render(React.createElement(ServerSettings, { host: h, gameModes: modes, profiles, disabled: false, onSave: async (settings, revision) => { saved.push({ settings, revision }); return true; }, onPassword: async () => true })));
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

const aim = { id: 'p1', name: 'Aim night', revision: 1, settings: { gameMode: 'competitive', maxPlayers: 12, workshopMap: '3070284539' } };
const pub = { id: 'p2', name: 'Public', revision: 1, settings: { gameMode: 'casual', maxPlayers: 20 } };
const select = async (dom, label, value) => {
  const el = document.querySelector(`select[aria-label="${label}"]`);
  el.value = value;
  await act(async () => el.dispatchEvent(new dom.window.Event('change', { bubbles: true })));
  return el;
};

test('the profile select shows the matching profile and applying one fills the draft', async () => {
  const ui = await mount([aim, pub]);
  try {
    await ui.render(host());
    assert.equal(document.querySelector('select[aria-label="Profile for Aim"]').value, 'p2');
    await select(ui.dom, 'Profile for Aim', 'p1');
    assert.equal(document.querySelector('input[aria-label="Player slots for Aim"]').value, '12');
    assert.equal(document.querySelector('input[aria-label="Workshop map for Aim"]').value, '3070284539');
    await act(async () => ui.save().click());
    assert.deepEqual(ui.saved, [{ settings: aim.settings, revision: 3 }]);
  } finally { await ui.finish(); }
});

test('a Workshop profile cannot be saved to a server whose agent lacks Workshop support', async () => {
  const ui = await mount([aim, pub]);
  try {
    await ui.render(host({ canWorkshop: false }));
    await select(ui.dom, 'Profile for Aim', 'p1');
    assert.equal(ui.save().disabled, true);
    assert.match(document.body.textContent, /cannot load Workshop maps/);
  } finally { await ui.finish(); }
});

async function mountProfiles() {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost:5173/manage' });
  Object.assign(globalThis, { window: dom.window, document: dom.window.document, HTMLElement: dom.window.HTMLElement, IS_REACT_ACT_ENVIRONMENT: true });
  const calls = [];
  const root = createRoot(document.getElementById('root'));
  const render = (profiles) => act(async () => root.render(React.createElement(ServerProfiles, { profiles, gameModes: modes, disabled: false,
    onCreate: async (body) => { calls.push(['create', body]); return true; },
    onUpdate: async (id, body) => { calls.push(['update', id, body]); return true; },
    onDelete: async (id, revision) => { calls.push(['delete', id, revision]); return true; } })));
  const button = (text) => [...document.querySelectorAll('button')].find((b) => b.textContent === text || b.getAttribute('aria-label') === text);
  const type = async (label, value) => {
    const input = document.querySelector(`input[aria-label="${label}"]`);
    Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(input, value);
    await act(async () => input.dispatchEvent(new dom.window.Event('input', { bubbles: true })));
  };
  return { calls, render, button, type, finish: () => act(async () => root.unmount()) };
}

test('profiles are created, and edits and deletes are blocked once the profile changes', async () => {
  const ui = await mountProfiles();
  try {
    await ui.render([]);
    await act(async () => ui.button('New profile').click());
    assert.equal(ui.button('Add profile').disabled, true);
    await ui.type('Profile name', ' Retake ');
    await act(async () => ui.button('Add profile').click());
    assert.deepEqual(ui.calls.at(-1), ['create', { name: 'Retake', settings: { gameMode: 'casual', maxPlayers: 20 } }]);

    await ui.render([aim, pub]);
    await act(async () => ui.button('Edit Aim night').click());
    await ui.type('Profile player slots', '14');
    await ui.render([{ ...aim, revision: 2 }, pub]);
    assert.equal(ui.button('Save profile').disabled, true);
    assert.match(document.body.textContent, /This profile changed/);
    await ui.render([pub]);
    assert.match(document.body.textContent, /This profile was removed/);
    await act(async () => ui.button('Cancel').click());

    await act(async () => ui.button('Delete Public').click());
    await ui.render([{ ...pub, revision: 2 }]);
    assert.equal(ui.button('Confirm delete').disabled, true);
    await act(async () => ui.button('Keep').click());
    await act(async () => ui.button('Delete Public').click());
    await act(async () => ui.button('Confirm delete').click());
    assert.deepEqual(ui.calls.at(-1), ['delete', 'p2', 2]);
  } finally { await ui.finish(); }
});

test('renaming trims the name, sends the opened revision and blocks a stale draft', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost:5173/manage' });
  Object.assign(globalThis, { window: dom.window, document: dom.window.document, HTMLElement: dom.window.HTMLElement, IS_REACT_ACT_ENVIRONMENT: true });
  const calls = [];
  const root = createRoot(document.getElementById('root'));
  const render = (h) => act(async () => root.render(React.createElement(ServerName, { host: h, disabled: false, onRename: async (name, revision) => { calls.push({ name, revision }); return true; } })));
  const input = () => document.querySelector('input[aria-label="Name for Aim"]');
  const type = async (value) => {
    Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(input(), value);
    await act(async () => input().dispatchEvent(new dom.window.Event('input', { bubbles: true })));
  };
  const rename = () => [...document.querySelectorAll('button')].find((b) => b.textContent === 'Rename');
  try {
    await render(host({ machineId: 'm', removing: false }));
    assert.equal(rename().disabled, true);
    await type('  Aim night ');
    await render(host({ machineId: 'm', removing: false, revision: 4 }));
    assert.equal(rename().disabled, true);
    assert.match(document.body.textContent, /changed while you were editing/);
    await act(async () => [...document.querySelectorAll('button')].find((b) => b.textContent === 'Discard').click());
    await type('  Aim night ');
    await act(async () => rename().click());
    assert.deepEqual(calls, [{ name: 'Aim night', revision: 4 }]);
  } finally { await act(async () => root.unmount()); }
});

test('the current form settings can be saved as a new profile without applying them', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost:5173/manage' });
  Object.assign(globalThis, { window: dom.window, document: dom.window.document, HTMLElement: dom.window.HTMLElement, IS_REACT_ACT_ENVIRONMENT: true });
  const created = []; const saved = [];
  const root = createRoot(document.getElementById('root'));
  const render = (h, profiles = [pub]) => act(async () => root.render(React.createElement(ServerSettings, { host: h, gameModes: modes, profiles, disabled: false, onSave: async (...args) => { saved.push(args); return true; }, onPassword: async () => true, onCreateProfile: async (body) => { created.push(body); return true; } })));
  const button = (text) => [...document.querySelectorAll('button')].find((b) => b.textContent === text);
  const type = async (label, value) => {
    const input = document.querySelector(`input[aria-label="${label}"]`);
    Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(input, value);
    await act(async () => input.dispatchEvent(new dom.window.Event('input', { bubbles: true })));
  };
  try {
    await render(host());
    assert.equal(button('Save as profile'), undefined, 'settings that already match a profile do not offer a duplicate');
    await type('Player slots for Aim', '24');
    await act(async () => button('Save as profile').click());
    assert.equal(button('Save profile').disabled, true);
    await type('New profile name', ' Big casual ');
    await act(async () => button('Save profile').click());
    assert.deepEqual(created, [{ name: 'Big casual', settings: { gameMode: 'casual', maxPlayers: 24 } }]);
    assert.deepEqual(saved, []);
    assert.equal(document.querySelector('input[aria-label="New profile name"]'), null);
  } finally { await act(async () => root.unmount()); }
});

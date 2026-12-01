import './style.css';
import logoUrl from './drivex.svg';
import {openWizard} from './wizard';
import {AutostartEnabled, SetAutostart, Reconnect, CancelAuthorize} from '../wailsjs/go/main/App';
import {EventsOn} from '../wailsjs/runtime/runtime';
import {Clouds, OpenURL, MountStatuses, Mount, Unmount, FreeSpace, SetCacheLimit, OpenFolder} from '../wailsjs/go/main/App';

const app = document.querySelector('#app');

app.innerHTML = `
  <header class="top">
    <div class="brand"><img class="logo" src="${logoUrl}" alt=""><h1>DriveX</h1></div>
    <div class="row">
    <label class="switch" title="Abrir DriveX en la bandeja al iniciar sesión">
      <input type="checkbox" id="autostart" role="switch"><span class="track"></span>Iniciar con la sesión</label>
    <button class="btn" id="refresh">Actualizar</button>
    <button class="btn primary" id="add">Agregar nube</button></div>
  </header>
  <main>
    <section class="summary" id="summary"></section>
    <section class="grid" id="grid" aria-live="polite"></section>
  </main>
`;

const grid = document.getElementById('grid');
const summary = document.getElementById('summary');
const refreshBtn = document.getElementById('refresh');

function fmt(bytes) {
  if (bytes == null) return '—';
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
  let i = 0, n = bytes;
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i++; }
  return `${n.toFixed(n < 10 && i > 0 ? 1 : 0)} ${units[i]}`;
}

const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));

function quotaBlock(q) {
  if (!q) return '';
  if (q.total == null) {
    return `<div class="quota"><div class="nums"><strong>${fmt(q.used)}</strong> usados</div>
      <p class="muted">Este proveedor no reporta capacidad total.</p></div>`;
  }
  const pct = Math.min(100, Math.round((q.used / q.total) * 100));
  const level = pct >= 90 ? 'crit' : pct >= 75 ? 'warn' : 'ok';
  return `<div class="quota">
      <div class="nums"><strong>${fmt(q.used)}</strong> de ${fmt(q.total)} <span class="pct ${level}">${pct}%</span></div>
      <div class="bar" role="progressbar" aria-valuenow="${pct}" aria-valuemin="0" aria-valuemax="100"><span class="${level}" style="width:${pct}%"></span></div>
      <dl class="stats">
        <div><dt>Libre</dt><dd>${fmt(q.free)}</dd></div>
        <div><dt>Papelera</dt><dd>${fmt(q.trashed)}</dd></div>
      </dl>
    </div>`;
}

const CACHE_OPTS = [5, 10, 20, 50, 100];
const opErrors = {}; // per-remote last action error; survives poll re-renders

function mountBlock(c) {
  const m = c.mount;
  const n = esc(c.name);
  const cs = m.cache;
  const limit = m.cacheGB * 1024 ** 3;
  const pending = cs ? cs.uploadsQueued + cs.uploadsInProgress : 0;
  const opts = CACHE_OPTS.concat(CACHE_OPTS.includes(m.cacheGB) ? [] : [m.cacheGB]).sort((a, b) => a - b)
    .map(g => `<option value="${g}" ${g === m.cacheGB ? 'selected' : ''}>${g} GB</option>`).join('');
  const cache = m.mounted && cs ? `
      <div class="nums small"><span>Caché local</span><strong>${fmt(cs.bytesUsed)}</strong> de ${fmt(limit)}</div>
      <div class="bar thin"><span class="ok" style="width:${Math.min(100, Math.round(cs.bytesUsed / limit * 100))}%"></span></div>
      <p class="muted sync">${pending ? `<span class="spin"></span>Subiendo ${pending} archivo(s)…` : 'Todo sincronizado'}${cs.erroredFiles ? ` · <span class="bad">${cs.erroredFiles} con error</span>` : ''}${cs.outOfSpace ? ' · <span class="bad">disco lleno</span>' : ''}</p>` : '';
  return `<div class="mount" data-name="${n}">
      <div class="row">
        <span class="chip ${m.mounted ? 'ok' : 'off'}">${m.mounted ? 'Montada' : 'Sin montar'}</span>
        <code class="path" title="${esc(m.mountPoint)}">${esc(m.mountPoint)}</code>
      </div>
      ${cache}
      <div class="row actions">
        ${m.mounted
          ? `<button class="btn small" data-act="open">Abrir carpeta</button>
             <button class="btn small" data-act="free" ${pending ? 'disabled' : ''}>Liberar espacio</button>
             <button class="btn small ghost" data-act="unmount" ${pending ? 'disabled' : ''}>Desmontar</button>`
          : `<button class="btn small primary" data-act="mount">Montar</button>`}
        ${c.needsReconnect ? '' : '<button class="btn small ghost" data-act="reconnect">Reconectar</button>'}
        <label class="limit">Límite <select data-act="limit">${opts}</select></label>
      </div>
      ${opErrors[c.name] ? `<p class="op-error">${esc(opErrors[c.name])}</p>` : ''}
    </div>`;
}

function card(c) {
  const p = c.provider;
  const status = c.error ? '<span class="chip err">Error</span>' : '<span class="chip ok">Conectada</span>';
  const err = c.error ? `<div class="error"><p>${esc(c.error)}</p>
      ${c.helpUrl ? `<button class="btn small" data-url="${esc(c.helpUrl)}">Abrir consola de Google</button>` : ''}
      ${c.needsReconnect ? '<button class="btn small primary" data-act="reconnect">Reconectar</button>' : ''}</div>` : '';
  const limits = p.limits?.length ? `<details><summary>Límites y plan</summary><ul>${p.limits.map(l => `<li>${esc(l)}</li>`).join('')}</ul></details>` : '';
  return `<article class="card" data-name="${esc(c.name)}" style="--accent:${esc(p.color)}">
      <header><span class="dot"></span><div><h2>${esc(c.name)}</h2><p class="muted">${esc(p.label || c.type)}</p></div>${status}</header>
      ${quotaBlock(c.quota)}${err}${mountBlock(c)}${limits}
    </article>`;
}

function renderSummary(list) {
  const withTotal = list.filter(c => c.quota?.total != null);
  const used = withTotal.reduce((s, c) => s + c.quota.used, 0);
  const total = withTotal.reduce((s, c) => s + c.quota.total, 0);
  summary.innerHTML = `
    <div><span class="muted">Nubes</span><strong>${list.length}</strong></div>
    <div><span class="muted">Espacio usado</span><strong>${withTotal.length ? fmt(used) : '—'}</strong></div>
    <div><span class="muted">Capacidad total</span><strong>${total ? fmt(total) : '—'}</strong></div>`;
}

let clouds = [];

function renderGrid() {
  grid.innerHTML = clouds.length ? clouds.map(card).join('')
    : '<div class="empty"><h2>Sin nubes todavía</h2><p class="muted">Conecta tu primera nube con el botón <strong>Agregar nube</strong>.</p></div>';
}

// Cheap poll: only mount/cache state, never quota. Skips while an action runs.
let busy = false;
let armedUntil = 0; // "Liberar espacio" waiting for its confirm click
async function poll(force = false) {
  if (busy || Date.now() < armedUntil || !clouds.length) return;
  try {
    const st = await MountStatuses();
    const before = JSON.stringify(clouds.map(c => c.mount)) + JSON.stringify(opErrors);
    for (const c of clouds) {
      c.mount = st[c.name] ?? {...c.mount, mounted: false, cache: null};
    }
    // Re-render only on change: a rebuild closes any open <select>.
    if (JSON.stringify(clouds.map(c => c.mount)) + JSON.stringify(opErrors) !== before || force) renderGrid();
  } catch { /* daemon restarting; next tick retries */ }
}
setInterval(() => poll(), 4000);

async function load() {
  refreshBtn.disabled = true;
  grid.innerHTML = '<p class="muted">Consultando tus nubes…</p>';
  try {
    clouds = await Clouds();
    renderSummary(clouds);
    renderGrid();
  } catch (e) {
    summary.innerHTML = '';
    grid.innerHTML = `<div class="error"><p>${esc(e)}</p></div>`;
  } finally {
    refreshBtn.disabled = false;
  }
}

const ACTIONS = {
  mount: Mount,
  unmount: Unmount,
  free: FreeSpace,
  open: OpenFolder,
};

async function run(box, fn) {
  const name = box.dataset.name;
  busy = true;
  armedUntil = 0;
  box.querySelectorAll('button, select').forEach(b => b.disabled = true);
  try {
    await fn();
    delete opErrors[name];
  } catch (e) {
    opErrors[name] = String(e);
  }
  busy = false;
  await poll(true);
}

grid.addEventListener('click', e => {
  const url = e.target.closest('[data-url]')?.dataset.url;
  if (url) return OpenURL(url);
  const btn = e.target.closest('button[data-act]');
  if (!btn) return;
  const box = btn.closest('[data-name]');
  const name = box.dataset.name;
  if (btn.dataset.act === 'reconnect') return reconnect(btn.closest('.card'), btn, name);
  // Two-step confirm for the one action that deletes local data.
  if (btn.dataset.act === 'free' && !btn.dataset.armed) {
    btn.dataset.armed = '1';
    btn.textContent = '¿Borrar caché local? Confirmar';
    btn.classList.add('danger');
    armedUntil = Date.now() + 5000;
    setTimeout(() => poll(true), 5100); // disarm if not confirmed
    return;
  }
  if (btn.dataset.act === 'free') btn.textContent = 'Liberando…';
  run(box, () => ACTIONS[btn.dataset.act](name));
});

grid.addEventListener('change', e => {
  const sel = e.target.closest('select[data-act="limit"]');
  if (!sel) return;
  const box = sel.closest('.mount');
  const gb = Number(sel.value);
  const c = clouds.find(c => c.name === box.dataset.name);
  run(box, async () => { await SetCacheLimit(c.name, gb); c.mount.cacheGB = gb; });
});
// Reconnect: browser login for an existing cloud, then reload to refresh quota/errors.
let authLink = '';
EventsOn('auth:link', link => {
  authLink = link;
  document.querySelectorAll('.auth-wait .link[hidden]').forEach(b => b.hidden = false);
});

async function reconnect(cardEl, btn, name) {
  busy = true;
  authLink = '';
  cardEl.querySelectorAll('button, select').forEach(b => b.disabled = true);
  btn.textContent = 'Esperando inicio de sesión…';
  const wait = document.createElement('div');
  wait.className = 'auth-wait';
  wait.innerHTML = `<p class="sync"><span class="spin"></span>Completa el inicio de sesión en tu navegador.</p>
    <p class="muted small"><button type="button" class="link" hidden>Abrir enlace de inicio de sesión</button>
    <button type="button" class="link cancel">Cancelar</button></p>`;
  wait.querySelector('.link[hidden]').addEventListener('click', () => authLink && OpenURL(authLink));
  wait.querySelector('.cancel').addEventListener('click', () => CancelAuthorize());
  cardEl.appendChild(wait);
  try {
    await Reconnect(name);
    delete opErrors[name];
  } catch (e) {
    opErrors[name] = String(e);
  }
  busy = false;
  await load();
}

refreshBtn.addEventListener('click', load);
const autostart = document.getElementById('autostart');
AutostartEnabled().then(on => { autostart.checked = on; });
autostart.addEventListener('change', async () => {
  try {
    await SetAutostart(autostart.checked);
  } catch (e) {
    autostart.checked = !autostart.checked;
    alert(String(e));
  }
});
document.getElementById('add').addEventListener('click', () => openWizard(load));
load();

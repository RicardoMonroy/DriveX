import {WizardProviders, Authorize, CancelAuthorize, CheckName, CreateCloud, Mount, OpenURL} from '../wailsjs/go/main/App';
import {EventsOn} from '../wailsjs/runtime/runtime';

const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));

const dlg = document.createElement('dialog');
dlg.className = 'wizard';
document.body.appendChild(dlg);

let providers = [];
let onDone = () => {};
let running = false;
let authLink = '';

EventsOn('auth:link', link => {
  authLink = link;
  const el = dlg.querySelector('#auth-link');
  if (el) el.hidden = false;
});

dlg.addEventListener('close', () => { if (running) CancelAuthorize(); });
dlg.addEventListener('click', e => {
  const url = e.target.closest('[data-url]')?.dataset.url;
  if (url) OpenURL(url);
  if (e.target.closest('[data-close]')) dlg.close();
});

function stepProvider() {
  dlg.innerHTML = `
    <header><h2>Agregar nube</h2><button class="icon" data-close aria-label="Cerrar">✕</button></header>
    <p class="muted">Elige tu proveedor.</p>
    <div class="providers">
      ${providers.map(p => `<button class="provider" data-type="${esc(p.type)}" style="--accent:${esc(p.color)}">
          <span class="dot"></span>${esc(p.label)}</button>`).join('')}
    </div>`;
  dlg.querySelectorAll('.provider').forEach(b =>
    b.addEventListener('click', () => stepConfig(providers.find(p => p.type === b.dataset.type))));
}

// With a built-in client the own client_id is optional and tucked away.
function clientFields(p) {
  const req = p.hasDefaultClient ? '' : 'required';
  const fields = `
        <label>Client ID<input name="clientId" ${req} autocomplete="off" spellcheck="false" placeholder="….apps.googleusercontent.com"></label>
        <label>Client secret<input name="clientSecret" type="password" ${req} autocomplete="off"></label>`;
  if (p.hasDefaultClient) {
    return `<details class="advanced"><summary>Avanzado: usar mi propio client_id</summary>
        <p class="muted small">Opcional. Déjalo vacío para usar el de DriveX.</p>
        <button type="button" class="btn small" data-url="${esc(p.guideUrl)}">Cómo crear tu client_id</button>${fields}</details>
        <p class="muted small">Google mostrará «app no verificada»: elige <strong>Avanzado → Ir a DriveX</strong>.</p>`;
  }
  return `
        <div class="note"><p>${esc(p.note)}</p>
          <button type="button" class="btn small" data-url="${esc(p.guideUrl)}">Cómo crear tu client_id</button></div>${fields}`;
}

async function suggestName(type) {
  for (let i = 1; i < 20; i++) {
    const n = i === 1 ? type : `${type}${i}`;
    if (!(await CheckName(n))) return n;
  }
  return '';
}

async function stepConfig(p) {
  const name = await suggestName(p.type);
  dlg.innerHTML = `
    <header><button class="icon" data-back aria-label="Atrás">←</button><h2>${esc(p.label)}</h2><button class="icon" data-close aria-label="Cerrar">✕</button></header>
    <form class="form">
      <label>Nombre<input name="name" value="${esc(name)}" required autocomplete="off" spellcheck="false"></label>
      <p class="field-error" id="name-error" hidden></p>
      ${p.needsClientId ? clientFields(p) : ''}
      <label class="check"><input type="checkbox" name="mount" checked> Montar al terminar en <code>~/Nubes/<span id="mp">${esc(name)}</span></code></label>
      <div class="status" id="status" aria-live="polite"></div>
      <p class="muted small" id="auth-link" hidden>¿No se abrió el navegador? <button type="button" class="link" id="open-auth">Abrir enlace de inicio de sesión</button></p>
      <footer><button type="submit" class="btn primary" id="go">Iniciar sesión y conectar</button></footer>
    </form>`;

  const form = dlg.querySelector('form');
  const nameIn = form.elements.name;
  const nameErr = dlg.querySelector('#name-error');
  const status = dlg.querySelector('#status');
  const go = dlg.querySelector('#go');

  dlg.querySelector('[data-back]').addEventListener('click', () => { if (running) CancelAuthorize(); stepProvider(); });
  dlg.querySelector('#open-auth').addEventListener('click', () => authLink && OpenURL(authLink));

  let checkSeq = 0;
  nameIn.addEventListener('input', async () => {
    dlg.querySelector('#mp').textContent = nameIn.value;
    const seq = ++checkSeq;
    const msg = await CheckName(nameIn.value.trim());
    if (seq !== checkSeq) return;
    nameErr.textContent = msg;
    nameErr.hidden = !msg;
  });

  const setStatus = (text, spin = true) => {
    status.innerHTML = text ? `${spin ? '<span class="spin"></span>' : ''}${esc(text)}` : '';
  };

  form.addEventListener('submit', async e => {
    e.preventDefault();
    const n = nameIn.value.trim();
    const msg = await CheckName(n);
    if (msg) { nameErr.textContent = msg; nameErr.hidden = false; return; }
    const f = form.elements;
    running = true;
    authLink = '';
    go.disabled = true;
    status.classList.remove('err');
    try {
      setStatus('Completa el inicio de sesión en tu navegador…');
      await Authorize(p.type, f.clientId?.value ?? '', f.clientSecret?.value ?? '');
      running = false;
      dlg.querySelector('#auth-link').hidden = true;
      setStatus('Guardando configuración…');
      await CreateCloud(n);
      if (f.mount.checked) {
        setStatus('Montando…');
        try {
          await Mount(n);
        } catch (err) {
          // The cloud is added; mounting can be retried from its card.
          return stepDone(n, String(err));
        }
      }
      stepDone(n, '');
    } catch (err) {
      running = false;
      status.classList.add('err');
      setStatus(String(err), false);
      go.disabled = false;
    }
  });
  nameIn.focus();
}

function stepDone(name, mountError) {
  dlg.innerHTML = `
    <header><h2>Listo</h2><button class="icon" data-close aria-label="Cerrar">✕</button></header>
    <p><strong>${esc(name)}</strong> se agregó a DriveX.</p>
    ${mountError ? `<div class="error"><p>No se pudo montar: ${esc(mountError)}</p></div>` : ''}
    <footer><button class="btn primary" data-close>Terminar</button></footer>`;
  onDone();
}

export async function openWizard(done) {
  onDone = done;
  if (!providers.length) providers = await WizardProviders();
  stepProvider();
  dlg.showModal();
}

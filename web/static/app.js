// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
// Editor web a nodi: canvas, ispettore, anteprima, variabili, esecuzione live.
'use strict';

// ---------------------------------------------------------------- traduzioni

// Il catalogo arriva da /i18n.js (window.PNS_I18N, servito da pipenode serve).
const I18N = (() => {
  const cat = window.PNS_I18N || { langs: {}, forced: '' };
  let lang = cat.forced;
  if (!lang) {
    const nav = (navigator.languages && navigator.languages[0]) || navigator.language || 'en';
    lang = nav.toLowerCase().startsWith('it') ? 'it' : 'en';
  }
  if (!cat.langs[lang]) lang = 'en';
  return { lang, msgs: cat.langs[lang] || {}, fallback: cat.langs.en || {} };
})();

// t(chiave, ...argomenti): testo tradotto; %s %d %v %q e simili prendono gli argomenti in ordine.
function t(key, ...args) {
  let s = I18N.msgs[key] ?? I18N.fallback[key] ?? key;
  if (args.length) {
    let i = 0;
    s = s.replace(/%[-+# 0-9.]*([a-zA-Z%])/g, (m, v) => {
      if (v === '%') return '%';
      const a = args[i++];
      if (v === 'q') return JSON.stringify(String(a));
      if (v === 'd') return String(Math.trunc(Number(a)));
      return String(a);
    });
  }
  return s;
}

// Testi statici di index.html: data-i18n (testo), data-i18n-title (suggerimento).
// Icone dei pulsanti (Material Icons, Apache 2.0); nome e descrizione nel tooltip.
const ICONS = {
  new: 'M14 2H6c-1.1 0-1.99.9-1.99 2L4 20c0 1.1.89 2 1.99 2H18c1.1 0 2-.9 2-2V8l-6-6zm2 14h-3v3h-2v-3H8v-2h3v-3h2v3h3v2zm-3-7V3.5L18.5 9H13z',
  open: 'M20 6h-8l-2-2H4c-1.1 0-1.99.9-1.99 2L2 18c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V8c0-1.1-.9-2-2-2zm0 12H4V8h16v10z',
  save: 'M17 3H5c-1.11 0-2 .9-2 2v14c0 1.1.89 2 2 2h14c1.1 0 2-.9 2-2V7l-4-4zm-5 16c-1.66 0-3-1.34-3-3s1.34-3 3-3 3 1.34 3 3-1.34 3-3 3zm3-10H5V5h10v4z',
  save_as: 'M21 12.4V7l-4-4H5c-1.11 0-2 .9-2 2v14c0 1.1.89 2 2 2h7.4l2-2H5V5h11.17L19 7.83v6.57l2-2zM15 15c0 1.66-1.34 3-3 3s-3-1.34-3-3 1.34-3 3-3 3 1.34 3 3zM6 6h9v4H6V6zm13.99 10.25l1.77 1.77L16.77 23H15v-1.77l4.99-4.98zm3.26.26l-.85.85-1.77-1.77.85-.85c.2-.2.51-.2.71 0l1.06 1.06c.2.2.2.52 0 .71z',
  play: 'M8 5v14l11-7z',
  check: 'M20 3H4c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V5c0-1.1-.9-2-2-2zM10 17H5v-2h5v2zm0-4H5v-2h5v2zm0-4H5V7h5v2zm4.82 6L12 12.16l1.41-1.41 1.41 1.42L17.99 9l1.42 1.42L14.82 15z',
  export: 'M19 19H5V5h7V3H5c-1.11 0-2 .9-2 2v14c0 1.1.89 2 2 2h14c1.1 0 2-.9 2-2v-7h-2v7zM14 3v2h3.59l-9.83 9.83 1.41 1.41L19 6.41V10h2V3h-7z',
  help: 'M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm1 17h-2v-2h2v2zm2.07-7.75l-.9.92C13.45 12.9 13 13.5 13 15h-2v-.5c0-1.1.45-2.1 1.17-2.83l1.24-1.26c.37-.36.59-.86.59-1.41 0-1.1-.9-2-2-2s-2 .9-2 2H8c0-2.21 1.79-4 4-4s4 1.79 4 4c0 .88-.36 1.68-.93 2.25z',
  add: 'M19 13h-6v6h-2v-6H5v-2h6V5h2v6h6v2z',
  zoom_in: 'M15.5 14h-.79l-.28-.27C15.41 12.59 16 11.11 16 9.5 16 5.91 13.09 3 9.5 3S3 5.91 3 9.5 5.91 16 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14zm2.5-4h-2v2H9v-2H7V9h2V7h1v2h2v1z',
  zoom_out: 'M15.5 14h-.79l-.28-.27C15.41 12.59 16 11.11 16 9.5 16 5.91 13.09 3 9.5 3S3 5.91 3 9.5 5.91 16 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14zM7 9h5v1H7z',
  resume: 'M4 18l8.5-6L4 6v12zm9-12v12l8.5-6L13 6z',
  profile: 'M4 22H2V2h2v20zM22 7H6v3h16V7zm-6 7H6v3h10v-3z',
  tutorial: 'M5 13.18v4L12 21l7-3.82v-4L12 17l-7-3.82zM12 3L1 9l11 6 9-4.91V17h2V9L12 3z',
  example: 'M19.8 18.4L14 10.67V6.5l1.35-1.69c.26-.33.03-.81-.39-.81H9.04c-.42 0-.65.48-.39.81L10 6.5v4.17L4.2 18.4c-.49.66-.02 1.6.8 1.6h14c.82 0 1.29-.94.8-1.6z',
  fit: 'M17 4h3c1.1 0 2 .9 2 2v2h-2V6h-3V4zM4 8V6h3V4H4c-1.1 0-2 .9-2 2v2h2zm16 8v2h-3v2h3c1.1 0 2-.9 2-2v-2h-2zM7 18H4v-2H2v2c0 1.1.9 2 2 2h3v-2zM18 8H6v8h12V8z',
};

function iconButtons() {
  for (const b of document.querySelectorAll('button[data-icon]')) {
    const name = b.dataset.name ? t(b.dataset.name).replace(/^[▶■⚠\s]+/, '') : '';
    let tip = b.dataset.tip ? t(b.dataset.tip) : '';
    if (name && !tip.startsWith(name)) tip = tip ? name + ' — ' + tip : name;
    b.title = tip;
    b.setAttribute('aria-label', name || tip);
    b.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="' + ICONS[b.dataset.icon] + '"/></svg>';
  }
}

function translatePage() {
  document.documentElement.lang = I18N.lang;
  for (const e of document.querySelectorAll('[data-i18n]')) e.textContent = t(e.dataset.i18n);
  for (const e of document.querySelectorAll('[data-i18n-title]')) e.title = t(e.dataset.i18nTitle);
  for (const e of document.querySelectorAll('[data-i18n-html]')) {
    e.textContent = '';
    t(e.dataset.i18nHtml).split('\n').forEach((line, i) => {
      if (i) e.appendChild(document.createElement('br'));
      e.appendChild(document.createTextNode(line));
    });
  }  iconButtons();
}

// ---------------------------------------------------------------- costanti

const W = 220, HEAD = 30, SUM = 22, SNIP = 22, PROW = 22;

const TYPES = {
  input:     { name: t('node.type.input'),      ic: 'IN', color: 'var(--t-input)',     desc: t('node.type.input_desc') },
  command:   { name: t('node.type.command'),    ic: '$',  color: 'var(--t-command)',   desc: t('node.type.command_desc') },
  script:    { name: t('node.type.script'),     ic: 'λ',  color: 'var(--t-script)',    desc: t('web.type.script_desc') },
  condition: { name: t('node.type.condition'), ic: '?',  color: 'var(--t-condition)', desc: t('node.type.condition_desc') },
  merge:     { name: t('node.type.merge'),     ic: '⋈',  color: 'var(--t-merge)',     desc: t('node.type.merge_desc') },
  logic:     { name: t('node.type.logic'),     ic: '∩',  color: '#7fb2ff',            desc: t('node.type.logic_desc') },
  output:    { name: t('node.type.output'),     ic: '↧',  color: 'var(--t-output)',    desc: t('node.type.output_desc') },
  foreach:   { name: t('node.type.foreach'),   ic: '∀',  color: '#e07bb0',            desc: t('node.type.foreach_desc') },
  repeat:    { name: t('node.type.repeat'),    ic: '↻',  color: '#f08a7a',            desc: t('node.type.repeat_desc') },
  subpipeline: { name: t('node.type.sub'), ic: '▣', color: '#9fd36a',       desc: t('node.type.sub_desc') },
  nfcore:    { name: t('node.type.nfcore'),    ic: 'nf', color: '#3fbf8f',            desc: t('node.type.nfcore_desc') },
  galaxy:    { name: t('node.type.galaxy'),    ic: 'gx', color: '#f2c14e',            desc: t('node.type.galaxy_desc') },
};

// Icone dei tipi di nodo: gli stessi disegni della GUI nativa (gui/nodeicons.go).
const NODE_SVG = {
  input: '<path d="M13 4h5a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-5"/><path d="M3 12h11"/><path d="M10 8l4 4-4 4"/>',
  command: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3"/><path d="M12.5 15H17"/>',
  script: '<path d="M8 7l-5 5 5 5"/><path d="M16 7l5 5-5 5"/><path d="M13.5 4l-3 16"/>',
  condition: '<path d="M12 4l6 6-6 6-6-6z"/><path d="M6 10H3v9"/><path d="M18 10h3v9"/><path d="M1 17l2 2 2-2"/><path d="M19 17l2 2 2-2"/>',
  merge: '<path d="M6 3v3c0 4 6 4 6 8v7"/><path d="M18 3v3c0 4-6 4-6 8"/><path d="M8.5 17.5L12 21l3.5-3.5"/>',
  logic: '<circle cx="9" cy="12" r="6"/><circle cx="15" cy="12" r="6"/>',
  output: '<path d="M12 3v12"/><path d="M7 10l5 5 5-5"/><path d="M4 16v4h16v-4"/>',
  foreach: '<path d="M10 6h10"/><path d="M10 12h10"/><path d="M10 18h10"/><circle cx="5" cy="6" r="1.6" fill="C" stroke="none"/><circle cx="5" cy="12" r="1.6" fill="C" stroke="none"/><circle cx="5" cy="18" r="1.6" fill="C" stroke="none"/>',
  repeat: '<path d="M20 12a8 8 0 1 1-2.35-5.65"/><path d="M20 3.5v4h-4"/>',
  galaxy: '<rect x="3" y="3" width="18" height="18" rx="4"/><path d="M12 12c0-1.5 1.5-2.5 3-2 2 .7 2.4 3.6.6 5.3-2.2 2-6 1.6-7.6-1.1-1.8-3 .1-7 3.6-7.7 2.2-.4 4.3.4 5.6 1.9"/><circle cx="12" cy="12" r=".9"/>',
  nfcore: '<rect x="2.5" y="5" width="19" height="14" rx="3" stroke-dasharray="3 2"/><circle cx="7" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="17" cy="12" r="1.8"/><path d="M8.8 12h1.4"/><path d="M13.8 12h1.4"/>',
  subpipeline: '<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="2"/><circle cx="15.5" cy="15.5" r="2"/><path d="M10.5 8.5H13a2.5 2.5 0 0 1 2.5 2.5v2.5"/>',
};

// nodeIc è il riquadro colorato con l'icona del tipo.
function nodeIc(type, style) {
  const ty = TYPES[type] || {};
  const body = (NODE_SVG[type] || '<circle cx="12" cy="12" r="3" fill="C"/>').replaceAll('fill="C"', 'fill="currentColor"');
  const s = el('span', { class: 'ic', style: `background:${ty.color};` + (style || '') });
  s.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + body + '</svg>';
  return s;
}

const STATUS_IT = {
  ok: 'ok', error: t('status.error'), skipped: t('status.skipped'), blocked: t('status.blocked'),
  waiting: t('gui.status.waiting'), running: t('gui.status.running'), cancelled: t('status.cancelled'),
};

const PORT_IT = { out: 'stdout', err: 'stderr', true: t('common.true'), false: t('common.false'), in: 'in' };

const LANGS = [['bash', 'bash'], ['sh', 'sh (POSIX)'], ['python', 'python'], ['pwsh', 'PowerShell'],
  ['node', 'node'], ['perl', 'perl'], ['ruby', 'ruby'], ['custom', t('gui.lang.other')]];

// ---------------------------------------------------------------- stato

const S = {
  token: '',
  version: '',
  cwd: '',
  p: null,          // pipeline
  path: '',         // file salvato
  dirty: false,
  trusted: true,
  results: {},      // id nodo -> risultato
  stale: new Set(),
  sel: null,        // {kind:'node'|'edge', id}
  view: { x: 40, y: 40, k: 1 },
  tab: 'out',
  argsText: {},     // id nodo -> testo argomenti in modifica
  ctrl: null,       // AbortController dell'esecuzione in corso
  runTimer: 0,
  lastMode: 'sample',
};

const $ = (s) => document.querySelector(s);

function el(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'class') e.className = v;
    else if (k === 'style') e.style.cssText = v;
    else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'text') e.textContent = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  for (const k of kids.flat()) {
    if (k === null || k === undefined || k === false) continue;
    e.append(k instanceof Node ? k : document.createTextNode(String(k)));
  }
  return e;
}

// ---------------------------------------------------------------- API

async function api(path, opts = {}) {
  const headers = Object.assign({ 'X-PNS-Token': S.token, 'X-PNS-Lang': I18N.lang }, opts.headers || {});
  const res = await fetch(path, Object.assign({}, opts, { headers }));
  if (!res.ok) {
    let msg = res.statusText;
    try { msg = (await res.json()).error || msg; } catch (e) { /* testo non JSON */ }
    throw new Error(msg);
  }
  return res;
}

async function apiJSON(path, body) {
  const opts = body === undefined ? {} : {
    method: 'POST', body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' },
  };
  return (await api(path, opts)).json();
}

// ---------------------------------------------------------------- modello

function inPorts(n) {
  if (n.type === 'command' || n.type === 'script') {
    const k = Math.max(1, n.inputs || 1);
    return Array.from({ length: k }, (_, i) => (i === 0 ? 'in' : 'in' + (i + 1)));
  }
  if (n.type === 'merge' || n.type === 'logic') {
    const k = Math.max(2, n.inputs || 2);
    return Array.from({ length: k }, (_, i) => 'in' + (i + 1));
  }
  if (n.type === 'repeat') {
    const k = n.body === 'pipeline' ? 1 : Math.max(1, n.inputs || 1);
    return Array.from({ length: k }, (_, i) => (i === 0 ? 'in' : 'in' + (i + 1)));
  }
  if (n.type === 'condition' || n.type === 'output' || n.type === 'foreach' || n.type === 'subpipeline' || n.type === 'nfcore') return ['in'];
  if (n.type === 'galaxy') return (n.gx_inputs || []).map((_, i) => (i === 0 ? 'in' : 'in' + (i + 1)));
  return [];
}

function outPorts(n) {
  switch (n.type) {
    case 'input': case 'merge': case 'logic': return ['out'];
    case 'command': case 'script': case 'foreach': case 'subpipeline': case 'repeat': case 'nfcore': case 'galaxy': return ['out', 'err'];
    case 'condition': return ['true', 'false'];
  }
  return [];
}

function portLabel(p) { return PORT_IT[p] || p; }

const nodeById = (id) => S.p.nodes.find((n) => n.id === id);
const refNode = (r) => r.slice(0, r.lastIndexOf('.'));
const refPort = (r) => r.slice(r.lastIndexOf('.') + 1);

function newId(type) {
  const pre = { input: 'in', command: 'cmd', script: 'scr', condition: 'cond', merge: 'merge', logic: 'gate', output: 'out', foreach: 'each', subpipeline: 'sub', repeat: 'rep', nfcore: 'nf', galaxy: 'gx' }[type];
  let i = 1;
  while (nodeById(pre + i)) i++;
  return pre + i;
}

function defaults(type) {
  switch (type) {
    case 'input': return { source: 'text', text: t('gui.sample.text') };
    case 'command': return { program: 'cat', args: [], input: 'stdin', output: 'stdout' };
    case 'script': return { lang: 'bash', code: t('gui.script.default_code'), input: 'stdin', output: 'stdout' };
    case 'condition': return { test: 'regex', pattern: 'ERROR' };
    case 'merge': return { mode: 'first', inputs: 2 };
    case 'logic': return { logic_op: 'intersect', key: 'line', inputs: 2 };
    case 'output': return { path: 'output.txt' };
    case 'foreach': return { split: 'lines', body: 'command', program: 'echo', args: ['{index}: {item}'], input: 'none', output: 'stdout', workers: 4 };
    case 'subpipeline': return { pipeline: '' };
    case 'repeat': return { body: 'command', program: 'sed', args: ['s/  */ /g'], input: 'stdin', output: 'stdout', test: 'converged' };
    case 'nfcore': return { nf_pipeline: '' };
    case 'galaxy': return { gx_workflow: '' };
  }
  return {};
}

function emptyPipeline() {
  return {
    pipenode: 1, name: '', settings: {}, vars: [], dir: S.cwd,
    nodes: [
      Object.assign({ id: 'in1', type: 'input', label: t('gui.sample.label'), pos: [40, 60] }, defaults('input')),
      { id: 'cmd1', type: 'command', label: t('gui.sample.sort'), pos: [340, 60], program: 'sort', args: [], input: 'stdin', output: 'stdout' },
    ],
    edges: [{ from: 'in1.out', to: 'cmd1.in' }],
  };
}

function normalize(p) {
  p.vars = p.vars || [];
  p.nodes = p.nodes || [];
  p.edges = p.edges || [];
  p.settings = p.settings || {};
  for (const n of p.nodes) {
    n.pos = n.pos || [0, 0];
    if (n.args === undefined && (n.type === 'command' || n.type === 'script' || n.type === 'condition')) n.args = [];
  }
  return p;
}

function hasFlag(n, f) { return (n.flags || []).includes(f); }

function hasEffects(n) { return n.type === 'output' || hasFlag(n, 'effects'); }

// Rimuove gli archi verso porte non più esistenti.
function pruneEdges() {
  S.p.edges = S.p.edges.filter((e) => {
    const a = nodeById(refNode(e.from)), b = nodeById(refNode(e.to));
    return a && b && outPorts(a).includes(refPort(e.from)) && inPorts(b).includes(refPort(e.to));
  });
}

function createsCycle(fromId, toId) {
  // C'è già un percorso da toId a fromId?
  const seen = new Set();
  const stack = [toId];
  while (stack.length) {
    const id = stack.pop();
    if (id === fromId) return true;
    if (seen.has(id)) continue;
    seen.add(id);
    for (const e of S.p.edges) if (refNode(e.from) === id) stack.push(refNode(e.to));
  }
  return false;
}

// ---------------------------------------------------------------- argomenti

function splitArgs(s) {
  const out = [];
  let cur = '', q = null, has = false;
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (q) {
      if (c === q) q = null;
      else if (c === '\\' && q === '"' && i + 1 < s.length && /["\\$`]/.test(s[i + 1])) cur += s[++i];
      else cur += c;
    } else if (c === "'" || c === '"') { q = c; has = true; }
    else if (/\s/.test(c)) { if (cur || has) { out.push(cur); cur = ''; has = false; } }
    else if (c === '\\' && i + 1 < s.length) cur += s[++i];
    else cur += c;
  }
  if (cur || has) out.push(cur);
  return out;
}

function joinArgs(a) {
  return (a || []).map((x) => (x === '' ? "''" : /[\s'"\\$`]/.test(x) ? "'" + x.replace(/'/g, "'\\''") + "'" : x)).join(' ');
}

// ---------------------------------------------------------------- geometria

function nodeHeight(n) {
  const rows = Math.max(inPorts(n).length, outPorts(n).length, 1);
  return HEAD + SUM + SNIP + rows * PROW + 6;
}

function portPos(n, port, dir) {
  const list = dir === 'in' ? inPorts(n) : outPorts(n);
  const i = Math.max(0, list.indexOf(port));
  const y = n.pos[1] + HEAD + SUM + SNIP + i * PROW + PROW / 2 + 1.5;
  const x = dir === 'in' ? n.pos[0] - 1 : n.pos[0] + W + 1;
  return [x, y];
}

function curve(x1, y1, x2, y2, src) {
  if (src && x2 < x1) return elbow(x1, y1, x2, y2, src);
  const dx = Math.max(40, Math.abs(x2 - x1) * 0.5);
  return `M${x1} ${y1} C${x1 + dx} ${y1} ${x2 - dx} ${y2} ${x2} ${y2}`;
}

// Arco all'indietro: esce a destra, passa sotto (o sopra) il nodo sorgente, entra da sinistra.
function elbow(x1, y1, x2, y2, src) {
  const top = src.pos[1], bottom = src.pos[1] + nodeHeight(src);
  const my = y2 >= y1 ? bottom + 20 : top - 20;
  const a = x1 + 24, b = x2 - 24;
  return rounded([[x1, y1], [a, y1], [a, my], [b, my], [b, y2], [x2, y2]], 10);
}

function rounded(pts, r) {
  let d = `M${pts[0][0]} ${pts[0][1]}`;
  for (let i = 1; i < pts.length - 1; i++) {
    const [px, py] = pts[i - 1], [cx, cy] = pts[i], [nx, ny] = pts[i + 1];
    const l1 = Math.hypot(cx - px, cy - py), l2 = Math.hypot(nx - cx, ny - cy);
    const k = Math.min(r, l1 / 2, l2 / 2);
    if (!k) { d += ` L${cx} ${cy}`; continue; }
    d += ` L${cx - ((cx - px) / l1) * k} ${cy - ((cy - py) / l1) * k}`;
    d += ` Q${cx} ${cy} ${cx + ((nx - cx) / l2) * k} ${cy + ((ny - cy) / l2) * k}`;
  }
  const [lx, ly] = pts[pts.length - 1];
  return d + ` L${lx} ${ly}`;
}

function applyView() {
  const v = S.view;
  $('#world').style.transform = `translate(${v.x}px, ${v.y}px) scale(${v.k})`;
  const c = $('#canvas');
  const g = 22 * v.k;
  c.style.backgroundSize = `${g}px ${g}px`;
  c.style.backgroundPosition = `${v.x}px ${v.y}px`;
  $('#zoom-val').textContent = Math.round(v.k * 100) + '%';
}

function toWorld(cx, cy) {
  const r = $('#canvas').getBoundingClientRect();
  return [(cx - r.left - S.view.x) / S.view.k, (cy - r.top - S.view.y) / S.view.k];
}

function zoomAt(k, cx, cy) {
  k = Math.min(2, Math.max(0.3, k));
  const r = $('#canvas').getBoundingClientRect();
  const [wx, wy] = toWorld(cx, cy);
  S.view.k = k;
  S.view.x = cx - r.left - wx * k;
  S.view.y = cy - r.top - wy * k;
  applyView();
}

function fitView() {
  if (!S.p.nodes.length) { S.view = { x: 40, y: 40, k: 1 }; applyView(); return; }
  const xs = S.p.nodes.map((n) => n.pos[0]), ys = S.p.nodes.map((n) => n.pos[1]);
  const x0 = Math.min(...xs) - 30, y0 = Math.min(...ys) - 30;
  const x1 = Math.max(...S.p.nodes.map((n) => n.pos[0] + W)) + 30;
  const y1 = Math.max(...S.p.nodes.map((n) => n.pos[1] + nodeHeight(n))) + 30;
  const r = $('#canvas').getBoundingClientRect();
  const k = Math.min(1.2, Math.max(0.3, Math.min(r.width / (x1 - x0), r.height / (y1 - y0))));
  S.view = { k, x: (r.width - (x1 - x0) * k) / 2 - x0 * k, y: (r.height - (y1 - y0) * k) / 2 - y0 * k };
  applyView();
}

// ---------------------------------------------------------------- rendering nodi

function summary(n) {
  const s = baseSummary(n);
  if (n.host) return '@' + n.host + ': ' + s;
  if (n.container) return '[' + n.container.split('/').pop() + '] ' + s;
  return s;
}

function baseSummary(n) {
  switch (n.type) {
    case 'input':
      if (n.source === 'text') return t('gui.input.pasted');
      if (n.source === 'command') return '$ ' + ((n.program || '') + ' ' + (n.args || []).join(' ')).trim();
      if (n.source === 'stream') return '⇶ ' + (n.path || '');
      return n.path || t('gui.input.no_file');
    case 'logic': return logicSummary(n);
    case 'command': return [n.program || '?', joinArgs(n.args)].filter(Boolean).join(' ');
    case 'script': {
      const first = (n.code || '').split('\n').find((l) => l.trim() && !l.trim().startsWith('#')) || '';
      return (n.lang === 'custom' ? n.interpreter || '?' : n.lang) + ': ' + first.trim();
    }
    case 'condition':
      switch (n.test) {
        case 'regex': return '/' + (n.pattern || '') + '/';
        case 'exitcode': return t('gui.node.exitcode') + (n.op || '=') + ' ' + (n.value || '');
        case 'lines': return t('gui.node.lines') + (n.op || '=') + ' ' + (n.value || '');
        case 'empty': return t('gui.cond.empty');
        case 'command': return t('gui.node.test') + [n.program, joinArgs(n.args)].join(' ');
      }
      return '';
    case 'merge': return n.mode === 'lines' ? t('gui.merge.lines') : n.mode === 'concat' ? t('gui.merge.concat') : t('gui.node.first_branch');
    case 'output': return '→ ' + (n.path || '?');
    case 'foreach': return t('web.node.foreach') + ({ files: t('eng.prov.file') + (n.glob || ''), blocks: t('eng.prov.block'), samplesheet: t('eng.prov.sample'), groups: t('eng.prov.group') }[n.split] || t('eng.prov.line')) + ': ' +
      (n.body === 'pipeline' ? n.pipeline : n.body === 'script' ? n.lang + t('gui.node.script_suffix') : [n.program, joinArgs(n.args)].join(' '));
    case 'subpipeline': return '▣ ' + (n.pipeline || t('gui.node.no_pipeline'));
    case 'repeat': return '↻ ' + (n.body === 'pipeline' ? n.pipeline : n.body === 'script' ? n.lang + t('gui.node.script_suffix') : [n.program, joinArgs(n.args)].join(' '));
    case 'galaxy': return n.gx_workflow ? [n.gx_workflow.split('/').pop(), n.gx_engine === 'planemo' ? '· planemo' : '· ' + (n.gx_server || 'https://usegalaxy.it').replace(/^https?:\/\//, '')].join(' ') : t('eng.gx.no_workflow');
    case 'nfcore': return n.nf_pipeline ? [n.nf_pipeline, n.nf_revision, n.nf_profile ? '· ' + n.nf_profile : '', n.nf_offline ? '· offline' : ''].filter(Boolean).join(' ') : t('gui.node.no_pipeline');
  }
  return '';
}

// ---------------------------------------------------------------- gruppi
// Gruppi di nodi, solo grafici: cornice attorno ai nodi o riquadro compresso
// con le porte di confine (porte interne collegate a nodi esterni).

const GPAD = 18, GHEAD = 28, GW = 260;
const groups = () => S.p.groups || [];
const groupOf = (id) => groups().find((g) => (g.nodes || []).includes(id));
function hiddenIn(id) { const g = groupOf(id); return g && g.collapsed ? g : null; }

function groupBounds(g) {
  let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
  for (const id of g.nodes || []) {
    const n = nodeById(id);
    if (!n) continue;
    x0 = Math.min(x0, n.pos[0]); y0 = Math.min(y0, n.pos[1]);
    x1 = Math.max(x1, n.pos[0] + W); y1 = Math.max(y1, n.pos[1] + nodeHeight(n));
  }
  return x0 === Infinity ? null : [x0, y0, x1, y1];
}

function groupPorts(g) {
  const inG = new Set(g.nodes || []), seen = new Set(), ins = [], outs = [];
  for (const e of S.p.edges) {
    const fn = refNode(e.from), tn = refNode(e.to);
    if (inG.has(tn) && !inG.has(fn) && !seen.has('i' + e.to)) { seen.add('i' + e.to); ins.push([tn, refPort(e.to)]); }
    else if (inG.has(fn) && !inG.has(tn) && !seen.has('o' + e.from)) { seen.add('o' + e.from); outs.push([fn, refPort(e.from)]); }
  }
  return [ins, outs];
}

function groupBox(g) {
  const b = groupBounds(g);
  if (!b) return null;
  const [ins, outs] = groupPorts(g);
  return { x: b[0], y: b[1], w: GW, h: HEAD + SUM + Math.max(ins.length, outs.length, 1) * PROW + 6, ins, outs };
}

// posizione di una porta tenendo conto dei gruppi compressi
function portWorld(n, port, dir) {
  const g = hiddenIn(n.id);
  if (!g) return portPos(n, port, dir);
  const box = groupBox(g);
  const list = dir === 'in' ? box.ins : box.outs;
  const i = list.findIndex(([id, p]) => id === n.id && p === port);
  const y = i < 0 ? box.y + HEAD / 2 : box.y + HEAD + SUM + i * PROW + PROW / 2 + 1.5;
  return [dir === 'in' ? box.x - 1 : box.x + box.w + 1, y];
}

function groupLabel(id, port) {
  const n = nodeById(id);
  return (n ? (n.label || TYPES[n.type].name) : id) + ' · ' + portLabel(port);
}

function groupStatus(g) {
  const st = (g.nodes || []).map((id) => S.results[id] && S.results[id].status);
  if (st.includes('error') || st.includes('blocked')) return 'error';
  if (st.includes('running')) return 'running';
  if (st.includes('waiting')) return 'waiting';
  if (st.length && st.every((x) => x === 'ok' || x === 'skipped') && st.includes('ok')) return 'ok';
  return '';
}

function groupHead(g, w) {
  return el('div', { class: 'ghead', 'data-group': g.id, style: `background: ${g.color || '#4fd1c5'}38` },
    el('span', { class: 'gtog', 'data-group': g.id, title: t(g.collapsed ? 'gui.group.expand' : 'gui.group.collapse'), text: g.collapsed ? '▸' : '▾', style: `color: ${g.color || '#4fd1c5'}` }),
    el('span', { class: 'lbl', text: g.name || g.id, title: g.desc || '' }),
    el('span', { class: 'st', text: t('gui.group.count', (g.nodes || []).length) }),
    el('span', { class: 'gsep', 'data-group': g.id, title: t('gui.group.ungroup_tip'), text: '×' }));
}

// Cornici sotto gli archi; le testate stanno nel livello dei nodi, sopra gli archi.
function renderGroups(heads) {
  const box = $('#groups');
  if (!box) return;
  box.textContent = '';
  if (heads) heads.querySelectorAll('.gfhead').forEach((h) => h.remove());
  for (const g of groups()) {
    if (g.collapsed) continue;
    const b = groupBounds(g);
    if (!b) continue;
    const c = g.color || '#4fd1c5';
    box.append(el('div', {
      class: 'gframe', 'data-group': g.id,
      style: `left:${b[0] - GPAD}px; top:${b[1] - GPAD - GHEAD}px; width:${b[2] - b[0] + 2 * GPAD}px; height:${b[3] - b[1] + 2 * GPAD + GHEAD}px; border-color:${c}b0; background:${c}12`,
    }));
    if (heads) {
      const h = groupHead(g);
      h.classList.add('gfhead');
      h.style.cssText += `;left:${b[0] - GPAD + 1.5}px; top:${b[1] - GPAD - GHEAD + 1.5}px; width:${b[2] - b[0] + 2 * GPAD - 3}px`;
      heads.append(h);
    }
  }
}

function groupNodeEl(g) {
  const box = groupBox(g);
  if (!box) return null;
  const st = groupStatus(g);
  const ports = el('div', { class: 'ports' });
  for (let i = 0; i < Math.max(box.ins.length, box.outs.length, 1); i++) {
    const row = el('div', { class: 'prow' });
    if (box.ins[i]) {
      const [id, p] = box.ins[i];
      row.append(el('span', { class: 'port in on', 'data-node': id, 'data-port': p, title: t('web.port.in') + id + '.' + p }),
        el('span', { class: 'pl', text: groupLabel(id, p) }));
    }
    if (box.outs[i]) {
      const [id, p] = box.outs[i];
      const r = S.results[id];
      row.append(el('span', { class: 'pr', text: groupLabel(id, p) }),
        el('span', { class: 'port out' + (r && r.active && r.active[p] ? ' on' : ''), 'data-node': id, 'data-port': p, title: t('web.port.out') + id + '.' + p }));
    }
    ports.append(row);
  }
  return el('div', { class: `node group st-${st || 'none'}`, 'data-group': g.id, style: `left:${box.x}px; top:${box.y}px; width:${box.w}px` },
    groupHead(g),
    el('div', { class: 'sum', title: g.desc || '' }, el('span', { text: g.desc || t('gui.group.count', (g.nodes || []).length) })),
    ports);
}

function toggleGroup(id) {
  const g = groups().find((x) => x.id === id);
  if (!g) return;
  g.collapsed = !g.collapsed;
  markDirty();
  render();
}

function ungroup(id) {
  S.p.groups = groups().filter((g) => g.id !== id);
  if (!S.p.groups.length) delete S.p.groups;
  markDirty();
  render();
}

function cleanGroups() {
  if (!S.p.groups) return;
  for (const g of S.p.groups) g.nodes = (g.nodes || []).filter((id) => nodeById(id));
  S.p.groups = S.p.groups.filter((g) => g.nodes.length);
  if (!S.p.groups.length) delete S.p.groups;
}

function snippet(n) {
  const r = S.results[n.id];
  if (!r) return '';
  if (r.status === 'running') return r.queued ? t('gui.node.queued') + (r.job ? ' · ' + r.job : '') : (r.job ? r.job + ' · ' + (r.message || '…') : '…');
  if (r.status === 'error' || r.status === 'blocked' || r.status === 'skipped' || r.status === 'waiting') return r.message || STATUS_IT[r.status];
  if (n.type === 'condition') return t('gui.node.branch') + (r.branch === 'true' ? t('common.true') : t('common.false')) + (r.message ? ' · ' + r.message : '');
  if (n.type === 'output') return r.message || '';
  const tt = (r.out && r.out.text) || '';
  const line = tt.split('\n').find((l) => l.trim()) || '';
  if (r.out && r.out.binary) return t('gui.node.binary') + fmtSize(r.out.size);
  return line || t('web.empty');
}

function renderNodes() {
  const box = $('#nodes');
  box.textContent = '';
  renderGroups(box);
  for (const n of S.p.nodes) {
    if (hiddenIn(n.id)) continue;
    const tt = TYPES[n.type];
    const r = S.results[n.id];
    const st = r ? r.status : '';
    const ins = inPorts(n), outs = outPorts(n);
    const rows = Math.max(ins.length, outs.length, 1);
    const ports = el('div', { class: 'ports' });
    for (let i = 0; i < rows; i++) {
      const row = el('div', { class: 'prow' });
      if (ins[i]) {
        const connected = S.p.edges.some((e) => e.to === n.id + '.' + ins[i]);
        row.append(el('span', { class: 'port in' + (connected ? ' on' : ''), 'data-node': n.id, 'data-port': ins[i], title: t('web.port.in') + ins[i] }),
          el('span', { class: 'pl', text: portLabel(ins[i]) }));
      }
      if (outs[i]) {
        const active = r && r.active && r.active[outs[i]];
        row.append(el('span', { class: 'pr', text: portLabel(outs[i]) }),
          el('span', { class: 'port out' + (active ? ' on' : ''), 'data-node': n.id, 'data-port': outs[i], title: t('web.port.out') + outs[i] }));
      }
      ports.append(row);
    }
    let stText = st ? STATUS_IT[st] : '';
    if (n.frozen) stText = t('gui.node.frozen');
    if (r && r.cached && st === 'ok') stText = 'cache';
    if (r && st === 'ok' && r.partial) stText = t('gui.node.partial');
    const div = el('div', {
      class: `node st-${st || 'none'}` + (S.sel && S.sel.kind === 'node' && S.sel.id === n.id ? ' sel' : '') + (S.stale.has(n.id) ? ' stale' : '') +
        (S.diffMarks && S.diffMarks[n.id] ? ' diff-' + S.diffMarks[n.id] : ''),
      'data-diff': S.diffMarks && S.diffMarks[n.id] ? t('gui.diff.mark.' + S.diffMarks[n.id]) : null,
      tabindex: '0', role: 'button', 'aria-pressed': String(!!(S.sel && S.sel.kind === 'node' && S.sel.id === n.id)),
      'aria-label': tt.name + ': ' + (n.label || tt.name) + (stText ? ' — ' + stText : '') + '. ' + summary(n),
      'data-id': n.id, style: `left:${n.pos[0]}px; top:${n.pos[1]}px`,
    },
    el('div', { class: 'head', style: `border-left: 3px solid ${tt.color}` },
      nodeIc(n.type),
      el('span', { class: 'lbl', text: n.label || tt.name }),
      el('span', { class: 'st', text: stText })),
    el('div', { class: 'sum', title: summary(n) }, el('span', { text: summary(n) })),
    el('div', { class: 'snip', title: snippet(n) }, el('span', { text: snippet(n) })),
    ports);
    box.append(div);
  }
  for (const g of groups()) {
    if (g.collapsed) { const d = groupNodeEl(g); if (d) box.append(d); }
  }
  $('#hint').classList.toggle('hidden', S.p.nodes.length > 0);
  // da tastiera il focus resta sul nodo anche quando i nodi si ridisegnano
  if (S.kbFocus) {
    const e = box.querySelector('[data-id="' + CSS.escape(S.kbFocus) + '"]');
    if (e && document.activeElement !== e) e.focus({ preventScroll: true });
  }
}

function renderEdges() {
  const svg = $('#edges');
  const NS = 'http://www.w3.org/2000/svg';
  svg.textContent = '';
  S.p.edges.forEach((e, i) => {
    const a = nodeById(refNode(e.from)), b = nodeById(refNode(e.to));
    if (!a || !b) return;
    const ga = hiddenIn(a.id);
    if (ga && ga === hiddenIn(b.id)) return; // arco interno a un gruppo compresso
    const [x1, y1] = portWorld(a, refPort(e.from), 'out');
    const [x2, y2] = portWorld(b, refPort(e.to), 'in');
    const d = curve(x1, y1, x2, y2, ga ? null : a);
    const ra = S.results[a.id];
    const flow = ra && ra.active && ra.active[refPort(e.from)];
    const sel = S.sel && S.sel.kind === 'edge' && S.sel.id === i;
    const p = document.createElementNS(NS, 'path');
    p.setAttribute('d', d);
    p.setAttribute('class', 'e' + (flow ? ' flow' : '') + (sel ? ' sel' : ''));
    const hit = document.createElementNS(NS, 'path');
    hit.setAttribute('d', d);
    hit.setAttribute('class', 'hit');
    hit.dataset.edge = i;
    svg.append(p, hit);
  });
  if (S.drag && S.drag.kind === 'connect' && S.drag.to) {
    const p = document.createElementNS(NS, 'path');
    p.setAttribute('d', curve(S.drag.x1, S.drag.y1, S.drag.to[0], S.drag.to[1]));
    p.setAttribute('class', 'tmp');
    svg.append(p);
  }
}

function render() {
  renderNodes(); // disegna anche i gruppi
  renderEdges();
}

// ---------------------------------------------------------------- ispettore

function onEdit(n, rerun = true) {
  S.diffMarks = null;
  markDirty();
  renderNodes();
  renderEdges();
  if (rerun) scheduleRun();
}

function field(label, control, help) {
  // La spiegazione sta nel suggerimento dell'icona "i" accanto all'etichetta.
  const lbl = el('label', {}, label, help ? el('span', { class: 'info', title: help, text: 'i' }) : null);
  return el('div', { class: 'f' }, lbl, control);
}

function textInput(obj, key, { placeholder, rerun = true, mono = false, onChange } = {}) {
  return el('input', {
    type: 'text', value: obj[key] ?? '', placeholder, spellcheck: 'false',
    style: mono ? 'font-family: var(--mono)' : '',
    oninput: (ev) => { obj[key] = ev.target.value; if (onChange) onChange(); else onEdit(obj, rerun); },
  });
}

function numInput(obj, key, { min, max, step, placeholder, rerun = true, onChange } = {}) {
  return el('input', {
    type: 'number', value: obj[key] ?? '', min, max, step, placeholder,
    oninput: (ev) => {
      const v = ev.target.value === '' ? undefined : Number(ev.target.value);
      if (v === undefined || Number.isNaN(v)) delete obj[key]; else obj[key] = v;
      if (onChange) onChange(); else onEdit(obj, rerun);
    },
  });
}

function selectInput(obj, key, options, { rerun = true, onChange } = {}) {
  const s = el('select', {
    onchange: (ev) => { obj[key] = ev.target.value; if (onChange) onChange(); else onEdit(obj, rerun); },
  }, options.map(([v, l]) => el('option', { value: v, text: l })));
  s.value = obj[key] ?? options[0][0];
  return s;
}

function codeArea(obj, key, rows) {
  const ta = el('textarea', { spellcheck: 'false', rows: rows || 10, oninput: (ev) => { obj[key] = ev.target.value; onEdit(obj); } });
  ta.value = obj[key] || '';
  ta.addEventListener('keydown', (ev) => {
    if (ev.key === 'Tab' && !ev.shiftKey) {
      ev.preventDefault();
      const s = ta.selectionStart, e = ta.selectionEnd;
      ta.value = ta.value.slice(0, s) + '    ' + ta.value.slice(e);
      ta.selectionStart = ta.selectionEnd = s + 4;
      obj[key] = ta.value;
      onEdit(obj);
    }
  });
  return ta;
}

function argsInput(n) {
  if (S.argsText[n.id] === undefined) S.argsText[n.id] = joinArgs(n.args);
  return el('input', {
    type: 'text', value: S.argsText[n.id], spellcheck: 'false', style: 'font-family: var(--mono)',
    placeholder: t('gui.cmd.args_ph'),
    oninput: (ev) => { S.argsText[n.id] = ev.target.value; n.args = splitArgs(ev.target.value); onEdit(n); },
  });
}

function flagBox(n, flag, title, help) {
  const cb = el('input', {
    type: 'checkbox',
    onchange: (ev) => {
      const f = new Set(n.flags || []);
      if (ev.target.checked) f.add(flag); else f.delete(flag);
      n.flags = [...f];
      if (!n.flags.length) delete n.flags;
      onEdit(n);
    },
  });
  cb.checked = hasFlag(n, flag);
  return el('label', { title: help }, cb, el('span', {}, title));
}

function okCodesInput(n) {
  return el('input', {
    type: 'text', value: (n.ok_codes || []).join(', '), placeholder: '0',
    oninput: (ev) => {
      const codes = ev.target.value.split(/[\s,]+/).filter(Boolean).map(Number).filter((x) => Number.isInteger(x));
      if (codes.length) n.ok_codes = codes; else delete n.ok_codes;
      onEdit(n);
    },
  });
}

function execFields(n) {
  const where = n.host ? 'ssh' : n.container ? 'container' : 'local';
  const sel = el('select', {
    onchange: (ev) => {
      if (ev.target.value === 'local') { delete n.host; delete n.container; }
      if (ev.target.value === 'ssh') { delete n.container; n.host = n.host || 'utente@host'; }
      if (ev.target.value === 'container') { delete n.host; n.container = n.container || 'docker.io/library/alpine:3.20'; }
      renderInspector(); onEdit(n);
    },
  }, [['local', t('gui.exec.local')], ['ssh', t('gui.exec.ssh')], ['container', t('gui.exec.container')]].map(([v, l]) => el('option', { value: v, text: l })));
  sel.value = where;
  const out = [field(t('gui.exec.where'), sel)];
  if (where === 'ssh') out.push(field(t('gui.exec.host'), textInput(n, 'host', { mono: true, placeholder: 'utente@host' }), t('web.exec.ssh_help')));
  if (where === 'container') out.push(field(t('gui.exec.image'), textInput(n, 'container', { mono: true }), t('web.exec.container_help')));
  if (S.p.settings && S.p.settings.cluster && where !== 'ssh' && ['command', 'script', 'foreach', 'repeat'].includes(n.type)) {
    out.push(el('div', { class: 'f flags' }, boolBox(n, 'local', t('gui.cluster.node_local'), t('gui.cluster.node_local_help', S.p.settings.cluster))));
  }
  return out;
}

// Impostazioni del cluster (Slurm o HTCondor) per il run completo.
function clusterSettings() {
  const set = S.p.settings;
  const sel = el('select', { onchange: (ev) => { set.cluster = ev.target.value || undefined; markDirty(); renderInspector(); } },
    [['', t('gui.cluster.none')], ['slurm', 'Slurm'], ['htcondor', 'HTCondor']].map(([v, l]) => el('option', { value: v, text: l })));
  sel.value = set.cluster || '';
  const out = [el('h3', { style: 'margin-top:16px', text: t('gui.cluster.section') }), field(t('gui.cluster.kind'), sel, t('gui.cluster.kind_help'))];
  if (!set.cluster) return out;
  const ta = el('textarea', { rows: 3, spellcheck: 'false', style: 'font-family:var(--mono)',
    placeholder: set.cluster === 'slurm' ? '--partition=short\n--account=progetto' : '+AccountingGroup = "gruppo"',
    oninput: (ev) => { const l = ev.target.value.split('\n').map((x) => x.trim()).filter(Boolean); set.cluster_args = l.length ? l : undefined; markDirty(); } });
  ta.value = (set.cluster_args || []).join('\n');
  out.push(field(t('gui.cluster.args'), ta, t(set.cluster === 'slurm' ? 'gui.cluster.args_help_slurm' : 'gui.cluster.args_help_condor')));
  const dir = el('input', { type: 'text', value: set.cluster_dir || '', placeholder: '{dir}/.pipenode/cluster', style: 'font-family:var(--mono)',
    oninput: (ev) => { set.cluster_dir = ev.target.value.trim() || undefined; markDirty(); } });
  out.push(field(t('gui.cluster.dir'), dir, t('gui.cluster.dir_help')));
  return out;
}

// Chiave dei record (porte logiche, gruppi del Per ogni).
function keyFields(n, dups) {
  const re = () => { renderInspector(); onEdit(n); };
  const out = [field(t('gui.logic.key'), selectInput(n, 'key', [['line', t('gui.logic.key_line')], ['fields', t('gui.logic.key_fields')], ['regex', t('gui.logic.key_regex')]], { onChange: re }), t('gui.logic.key_help'))];
  if (n.key === 'fields') out.push(el('div', { class: 'f inline' },
    el('div', {}, el('label', { text: t('gui.logic.fields'), title: t('gui.logic.fields_help') }), textInput(n, 'key_fields', { mono: true, placeholder: '1,3' })),
    el('div', {}, el('label', { text: t('gui.logic.sep'), title: t('gui.logic.sep_help') }), textInput(n, 'key_sep', { mono: true, placeholder: t('gui.logic.sep_ph') }))));
  if (n.key === 'regex') out.push(field(t('gui.logic.regex'), textInput(n, 'key_regex', { mono: true, placeholder: '[0-9]+(\\.[0-9]+){3}' }), t('gui.logic.regex_help')));
  out.push(el('div', { class: 'f flags' },
    boolBox(n, 'ignore_case', t('gui.logic.ignore_case'), t('gui.logic.ignore_case_help')),
    boolBox(n, 'trim', t('gui.logic.trim'), t('gui.logic.trim_help')),
    dups ? boolBox(n, 'keep_dups', t('gui.logic.keep_dups'), t('gui.logic.keep_dups_help')) : null));
  return out;
}

// Motore del run completo (PipeNode Studio o Nextflow).
function executorSettings() {
  const set = S.p.settings;
  const sel = el('select', { onchange: (ev) => { set.executor = ev.target.value || undefined; markDirty(); renderInspector(); } },
    [['', 'PipeNode Studio'], ['nextflow', 'Nextflow']].map(([v, l]) => el('option', { value: v, text: l })));
  sel.value = set.executor || '';
  const out = [el('h3', { style: 'margin-top:16px', text: t('gui.executor.section') }), field(t('gui.executor.kind'), sel, t('gui.executor.kind_help'))];
  if (set.executor !== 'nextflow') return out;
  const ta = el('textarea', { rows: 3, spellcheck: 'false', style: 'font-family:var(--mono)', placeholder: '-with-report report.html\n-c risorse.config',
    oninput: (ev) => { const l = ev.target.value.split('\n').flatMap((x) => x.trim().split(/\s+/)).filter(Boolean); set.nextflow_args = l.length ? l : undefined; markDirty(); } });
  ta.value = (set.nextflow_args || []).join('\n');
  out.push(field(t('gui.executor.args'), ta, t('gui.executor.args_help')));
  return out;
}

function coreFields(n) {
  const sel = el('select', { onchange: (ev) => { n.parallel = Number(ev.target.value) || undefined; renderInspector(); onEdit(n); } },
    [['0', 'no'], ['-1', t('common.automatic')], ['2', t('web.cpu.parts2')], ['4', t('web.cpu.parts4')], ['8', t('web.cpu.parts8')], ['16', t('web.cpu.parts16')]].map(([v, l]) => el('option', { value: v, text: l })));
  sel.value = String(n.parallel || 0);
  const out = [el('div', { class: 'f inline' },
    el('div', {}, el('label', { text: t('gui.cpu.program_cores') }), numInput(n, 'cpus', { min: 1, step: 1, placeholder: '1' })),
    el('div', {}, el('label', { text: t('gui.cpu.split') }), sel)),
    field(t('gui.mem.limit'), numInput(n, 'mem_limit', { min: 0, step: 64, placeholder: '0' }), t('gui.mem.limit_help'))];
  if (n.parallel && n.parallel !== 1) out.push(field(t('gui.cpu.reduce'), textInput(n, 'reduce', { mono: true, placeholder: t('web.cpu.reduce_help') })));
  return out;
}

function ioFields(n) {
  return [...execFields(n), ...(n.type === 'command' || n.type === 'script' ? coreFields(n) : []),
    el('div', { class: 'f inline' },
      el('div', {}, el('label', { text: t('gui.field.input') }), selectInput(n, 'input', [['stdin', 'stdin'], ['file', t('gui.io.file_in')], ['none', t('common.none')]])),
      el('div', {}, el('label', { text: t('gui.field.output') }), selectInput(n, 'output', [['stdout', 'stdout'], ['file', t('gui.io.file_out')]]))),
    el('div', { class: 'f inline' },
      el('div', {}, el('label', { text: t('gui.field.ok_codes') }), okCodesInput(n)),
      el('div', {}, el('label', { text: t('gui.field.inputs') }), numInput(n, 'inputs', { min: 1, max: 6, step: 1, placeholder: '1', onChange: () => { pruneEdges(); onEdit(n); } })),
      el('div', {}, el('label', { text: t('gui.field.timeout') }), numInput(n, 'timeout', { min: 0, step: 1, placeholder: 'auto' }))),
    el('div', { class: 'f flags' },
      flagBox(n, 'effects', t('gui.flag.effects'), t('web.flag.effects_help')),
      flagBox(n, 'nondeterministic', t('gui.flag.nondet'), t('web.flag.nondet_help')),
      flagBox(n, 'full_input', t('gui.flag.full_input'), t('web.flag.full_input_help')),
      (() => {
        const cb = el('input', { type: 'checkbox', onchange: (ev) => { n.crlf_to_lf = ev.target.checked || undefined; onEdit(n); } });
        cb.checked = !!n.crlf_to_lf;
        return el('label', { title: t('web.flag.crlf_help') }, cb, el('span', {}, 'CRLF → LF'));
      })()),
  ];
}

// Nodo Ripeti: corpo, condizione dei giri, limite.
function repeatFields(n) {
  const re = () => { renderInspector(); onEdit(n); };
  const out = [field(t('gui.foreach.body'), selectInput(n, 'body', [['command', t('gui.foreach.body_command')], ['script', 'script'], ['pipeline', t('gui.foreach.body_sub')]],
    { onChange: () => { pruneEdges(); re(); } }), t('gui.repeat.body_help'))];
  if (n.body === 'pipeline') out.push(...subFields(n), field(t('gui.sub.output_node'), textInput(n, 'output_node', { mono: true, placeholder: t('gui.sub.output_node_ph') })));
  else if (n.body === 'script') out.push(field(t('gui.field.language'), selectInput(n, 'lang', LANGS)), field(t('gui.field.code'), codeArea(n, 'code', 10), t('gui.repeat.code_help')),
    field(t('gui.field.args'), argsInput(n), t('gui.repeat.args_help')));
  else out.push(field(t('gui.field.program'), textInput(n, 'program', { mono: true, placeholder: 'sed' })), field(t('gui.field.args'), argsInput(n), t('gui.repeat.args_help')));
  out.push(el('h4', { text: t('gui.repeat.section') }),
    field(t('gui.repeat.check'), selectInput(n, 'check', [['after', t('gui.repeat.after')], ['before', t('gui.repeat.before')]], { onChange: re }), t('gui.repeat.check_help')),
    field(t('gui.repeat.test'), selectInput(n, 'test', [['converged', t('gui.repeat.converged')], ['regex', t('gui.cond.regex')], ['lines', t('gui.cond.lines')],
      ['empty', t('gui.cond.empty')], ['exitcode', t('gui.repeat.exitcode')], ['command', t('gui.cond.command')]], { onChange: re }), t('gui.repeat.test_help')));
  if (n.test === 'regex' || !n.test) out.push(field(t('gui.cond.expression'), textInput(n, 'pattern', { mono: true, placeholder: 'ERROR|FATAL' }), t('gui.cond.regex_help')));
  if (n.test === 'exitcode' || n.test === 'lines') {
    out.push(el('div', { class: 'f inline' },
      el('div', {}, el('label', { text: t('gui.cond.operator') }), selectInput(n, 'op', [['=', '='], ['!=', '≠'], ['<', '<'], ['<=', '≤'], ['>', '>'], ['>=', '≥']])),
      el('div', {}, el('label', { text: t('gui.cond.value') }), textInput(n, 'value', { mono: true, placeholder: t('gui.cond.value_ph') }))));
  }
  if (n.test === 'command') {
    out.push(field(t('gui.field.program'), textInput(n, 'test_program', { mono: true, placeholder: 'grep' })),
      field(t('gui.field.args'), el('input', {
        type: 'text', value: joinArgs(n.test_args), spellcheck: 'false', style: 'font-family: var(--mono)', placeholder: '-q DONE',
        oninput: (ev) => { const a = splitArgs(ev.target.value); if (a.length) n.test_args = a; else delete n.test_args; onEdit(n); },
      }), t('gui.repeat.command_help')));
  }
  out.push(el('div', { class: 'f flags' },
    boolBox(n, 'negate', t('gui.repeat.negate'), t('gui.repeat.negate_help')),
    boolBox(n, 'max_fail', t('gui.repeat.max_fail'), t('gui.repeat.max_fail_help'))),
  field(t('gui.repeat.max_iter'), numInput(n, 'max_iter', { min: 1, max: 10000, step: 1, placeholder: '10' }), t('gui.repeat.max_iter_help', 5)));
  if (n.body !== 'pipeline') {
    out.push(...ioFields(n), el('div', { class: 'f inline' },
      el('div', {}, el('label', { text: t('gui.cpu.program_cores'), title: t('gui.cpu.program_cores_help') }), numInput(n, 'cpus', { min: 1, step: 1, placeholder: '1' })),
      el('div', {}, el('label', { text: t('gui.mem.limit'), title: t('gui.mem.limit_help') }), numInput(n, 'mem_limit', { min: 0, step: 64, placeholder: '0' }))));
  }
  return out;
}

// Tentativi in caso di errore (Comando, Script, Per ogni, Ripeti).
function retryFields(n) {
  return [el('h4', { text: t('gui.retry.section') }),
    el('div', { class: 'f inline' },
      el('div', {}, el('label', { text: t('gui.retry.retries'), title: t('gui.retry.retries_help', 20) }), numInput(n, 'retries', { min: 0, max: 20, step: 1, placeholder: '0', rerun: false })),
      el('div', {}, el('label', { text: t('gui.retry.codes'), title: t('gui.retry.codes_help') }), el('input', {
        type: 'text', value: (n.retry_codes || []).join(', '), placeholder: t('gui.retry.codes_ph'),
        oninput: (ev) => {
          const codes = ev.target.value.split(/[\s,]+/).filter(Boolean).map(Number).filter((x) => Number.isInteger(x));
          if (codes.length) n.retry_codes = codes; else delete n.retry_codes;
          onEdit(n, false);
        },
      })),
      el('div', {}, el('label', { text: t('gui.retry.factor'), title: t('gui.retry.factor_help') }), numInput(n, 'retry_factor', { min: 0, max: 100, step: 0.5, placeholder: '1', rerun: false })))];
}

// Esegui come: utente (root = privilegi elevati) e metodo per sistema operativo.
const RUNAS_METHODS = { linux: ['pkexec', 'sudo', 'doas', 'run0'], macos: ['osascript', 'sudo'], windows: ['gsudo', 'sudo'] };
const HOST = { user: (window.PNS_I18N || {}).user || '', os: (window.PNS_I18N || {}).os || '' };
function runAsRows(ra, userPH, inherit, changed) {
  const out = [field(t('gui.runas.user'), textInput(ra, 'user', { placeholder: userPH, rerun: false, onChange: () => { if (!ra.user) delete ra.user; changed(); } }), t('gui.runas.user_help'))];
  for (const sys of ['linux', 'macos', 'windows']) {
    const m = ra[sys] || {};
    const opts = [['', inherit(sys)]].concat(RUNAS_METHODS[sys].map((x) => [x, x]));
    const sync = () => { if (m.method || m.flags) ra[sys] = m; else delete ra[sys]; changed(); };
    const flags = el('input', {
      type: 'text', value: (m.flags || []).join(' '), spellcheck: 'false', style: 'font-family: var(--mono)',
      oninput: (ev) => { const f = ev.target.value.split(/\s+/).filter(Boolean); if (f.length) m.flags = f; else delete m.flags; sync(); },
    });
    out.push(el('div', { class: 'f inline' },
      el('div', {}, el('label', { text: t('eng.runas.os.' + sys) + (sys === HOST.os ? t('gui.runas.this_os') : ''), title: t('gui.runas.methods_help') }),
        selectInput(m, 'method', opts, { onChange: () => { if (!m.method) delete m.method; sync(); } })),
      el('div', {}, el('label', { text: t('gui.runas.flags'), title: t('gui.runas.flags_help') }), flags)));
  }
  return out;
}
function projectRunAs() {
  const ra = S.p.settings.run_as || {};
  const changed = () => { if (Object.keys(ra).length) S.p.settings.run_as = ra; else delete S.p.settings.run_as; markDirty(); scheduleRun(); };
  return [el('h3', { style: 'margin-top:16px', text: t('gui.runas.section') }),
    ...runAsRows(ra, t('gui.runas.current').replace('%s', HOST.user), (sys) => t('gui.runas.default_method').replace('%s', RUNAS_METHODS[sys][0]), changed),
    el('div', { class: 'help', style: 'color:var(--faint);font-size:12px', text: t('gui.runas.project_help') })];
}
function nodeRunAs(n) {
  const on = el('input', { type: 'checkbox', onchange: (ev) => {
    if (ev.target.checked) n.run_as = {}; else delete n.run_as;
    onEdit(n);
    renderInspector();
  } });
  on.checked = !!n.run_as;
  const out = [el('h4', { text: t('gui.runas.section') }),
    el('label', { title: t('gui.runas.node_help') }, on, el('span', {}, t('gui.runas.node')))];
  if (!n.run_as) return out;
  const proj = (S.p.settings && S.p.settings.run_as) || {};
  out.push(...runAsRows(n.run_as, proj.user || HOST.user,
    (sys) => t('gui.runas.project_method').replace('%s', (proj[sys] && proj[sys].method) || RUNAS_METHODS[sys][0]), () => onEdit(n)));
  return out;
}

function boolBox(n, key, label, help) {
  const cb = el('input', { type: 'checkbox', onchange: (ev) => { n[key] = ev.target.checked || undefined; onEdit(n); } });
  cb.checked = !!n[key];
  return el('label', { title: help }, cb, el('span', {}, label));
}

function limitFields(n) {
  return el('div', { class: 'f inline' },
    el('div', {}, el('label', { text: t('gui.input.limit_lines'), title: t('gui.input.limit_lines_help') }), numInput(n, 'limit_lines', { min: 0, step: 1, placeholder: '∞' })),
    el('div', {}, el('label', { text: t('gui.input.limit_bytes'), title: t('gui.input.limit_bytes_help') }), numInput(n, 'limit_bytes', { min: 0, step: 1, placeholder: '∞' })),
    el('div', {}, el('label', { text: t('gui.input.limit_seconds'), title: t('gui.input.limit_seconds_help') }), numInput(n, 'limit_seconds', { min: 0, step: 0.1, placeholder: '∞' })));
}

function logicSummary(n) {
  const op = n.logic_op || 'union';
  let s = op === 'atleast' ? t('eng.logic.op.atleast', n.min_count || 2) : t('eng.logic.op.' + op);
  if (n.key === 'fields') s += ' · ' + (n.key_sep ? t('eng.logic.by_fields', n.key_fields || '', n.key_sep) : t('eng.logic.by_fields_ws', n.key_fields || ''));
  if (n.key === 'regex') s += ' · ' + t('eng.logic.by_regex', n.key_regex || '');
  return s;
}

function uploadButton(n) {
  return el('button', {
    text: t('web.upload'), title: t('web.upload_title'),
    onclick: () => {
      const fp = $('#file-pick');
      fp.onchange = async () => {
        const f = fp.files[0];
        fp.value = '';
        if (!f) return;
        setStatus(t('web.uploading') + f.name + '…', 'busy');
        try {
          const res = await (await api('/api/upload?name=' + encodeURIComponent(f.name), { method: 'POST', body: f })).json();
          n.source = 'file';
          n.path = res.path;
          if (!n.label || n.label === t('gui.sample.label')) n.label = f.name;
          renderInspector();
          onEdit(n);
        } catch (e) { setStatus(t('web.upload_failed') + e.message, 'bad'); }
      };
      fp.click();
    },
  });
}

function renderInspector() {
  const box = $('#inspector');
  box.textContent = '';
  const n = S.sel && S.sel.kind === 'node' ? nodeById(S.sel.id) : null;
  if (!n) {
    box.append(el('h2', { text: t('gui.sub.pipeline') }),
      el('div', { class: 'sub', text: S.path || t('gui.pipeline.not_saved') }),
      field(t('common.name'), textInput(S.p, 'name', { rerun: false, onChange: () => { markDirty(); } })),
      field(t('gui.pipeline.workdir'), el('input', { type: 'text', value: S.p.dir || '', readonly: true, title: t('web.pipeline.workdir_title') }),
        t('gui.pipeline.workdir_help')),
      ...moduleSection(),
      el('h3', { style: 'margin-top:16px', text: t('web.pipeline.preview_section') }),
      el('div', { class: 'f inline' },
        el('div', {}, el('label', { text: t('gui.pipeline.sample_lines') }), numInput(S.p.settings, 'sample_lines', { min: 1, placeholder: '1000' })),
        el('div', {}, el('label', { text: t('gui.pipeline.sample_kb') }), numInput(S.p.settings, 'sample_kb', { min: 1, placeholder: '1024' })),
        el('div', {}, el('label', { text: t('gui.field.timeout') }), numInput(S.p.settings, 'preview_timeout', { min: 1, placeholder: '10' }))),
      (() => {
        const cb = el('input', { type: 'checkbox', onchange: (ev) => { S.p.settings.stream = ev.target.checked || undefined; markDirty(); } });
        cb.checked = !!S.p.settings.stream;
        return el('div', { class: 'f flags' }, el('label', { title: t('web.stream.help') }, cb, el('span', {}, t('gui.stream.short'))));
      })(),
      ...clusterSettings(),
      ...executorSettings(),
      ...projectRunAs(),
      (() => {
        const cb = el('input', { type: 'checkbox', onchange: (ev) => { S.p.settings.no_checkpoint = !ev.target.checked || undefined; markDirty(); } });
        cb.checked = !S.p.settings.no_checkpoint;
        return el('div', { class: 'f flags' }, el('label', { title: t('gui.resume.setting_help') }, cb, el('span', {}, t('gui.resume.setting'))));
      })(),
      el('div', { class: 'help', style: 'color:var(--faint);font-size:12px;margin-top:14px' },
        t('gui.inspector.hint')));
    return;
  }
  const tt = TYPES[n.type];
  box.append(el('h2', {}, nodeIc(n.type, 'color:#0e1014;border-radius:4px;width:20px;height:20px;display:inline-grid;place-items:center;vertical-align:-3px;margin-right:6px'), tt.name),
    el('div', { class: 'sub', text: t('gui.inspector.id') + n.id }),
    field(t('common.name'), textInput(n, 'label', { rerun: false, placeholder: tt.name })));

  switch (n.type) {
    case 'input':
      box.append(field(t('gui.input.source'), selectInput(n, 'source', [['file', t('gui.input.src_file')], ['text', t('gui.input.pasted')],
        ['command', t('gui.input.src_command')], ['stream', t('gui.input.src_stream')]], { onChange: () => { renderInspector(); onEdit(n); } }), t('gui.input.source_help')));
      if (n.source === 'text') box.append(field(t('gui.sample.label'), codeArea(n, 'text', 12)));
      else if (n.source === 'command') {
        box.append(field(t('gui.field.program'), textInput(n, 'program', { mono: true, placeholder: 'journalctl' }), t('gui.input.command_help')),
          field(t('gui.field.args'), argsInput(n), t('gui.cmd.args_help')),
          field(t('gui.field.ok_codes'), okCodesInput(n)), limitFields(n),
          el('div', { class: 'f flags' },
            flagBox(n, 'nondeterministic', t('gui.flag.nondet'), t('web.flag.nondet_help')),
            flagBox(n, 'effects', t('gui.flag.effects'), t('web.flag.effects_help'))));
      } else if (n.source === 'stream') {
        box.append(field(t('gui.input.device'), textInput(n, 'path', { mono: true, placeholder: '/dev/ttyUSB0' }), t('gui.input.device_help')), limitFields(n));
      } else box.append(field(t('gui.input.path'), el('div', { class: 'inline' }, textInput(n, 'path', { mono: true, placeholder: '/var/log/syslog' }), uploadButton(n)),
        t('web.input.path_help')));
      break;
    case 'logic': {
      const re = () => { renderInspector(); onEdit(n); };
      box.append(field(t('gui.logic.op'), selectInput(n, 'logic_op', [['union', t('gui.logic.union')], ['intersect', t('gui.logic.intersect')],
        ['diff', t('gui.logic.diff')], ['xor', t('gui.logic.xor')], ['atleast', t('gui.logic.atleast')]], { onChange: re }), t('gui.logic.' + (n.logic_op || 'union') + '_desc')),
      el('div', { class: 'f inline' },
        el('div', {}, el('label', { text: t('gui.field.inputs') }), numInput(n, 'inputs', { min: 2, max: 8, step: 1, placeholder: '2', onChange: () => { pruneEdges(); onEdit(n); } })),
        n.logic_op === 'atleast' ? el('div', {}, el('label', { text: t('gui.logic.min_count'), title: t('gui.logic.min_count_help') }), numInput(n, 'min_count', { min: 1, max: 8, step: 1, placeholder: '2' })) : null),
      ...keyFields(n, true));
      break;
    }
    case 'command':
      box.append(
        field(t('gui.field.program'), textInput(n, 'program', { mono: true, placeholder: t('gui.cmd.program_ph') }), t('gui.cmd.program_help')),
        field(t('gui.field.args'), argsInput(n), t('gui.cmd.args_help')),
        ...ioFields(n));
      break;
    case 'script':
      box.append(field(t('gui.field.language'), selectInput(n, 'lang', LANGS, { onChange: () => { renderInspector(); onEdit(n); } })));
      if (n.lang === 'custom' || n.interpreter) box.append(field(t('gui.field.interpreter'), textInput(n, 'interpreter', { mono: true, placeholder: t('gui.field.interpreter_ph') })));
      box.append(
        field(t('gui.field.code'), codeArea(n, 'code', 14), t('gui.script.code_help')),
        field(t('gui.field.args'), argsInput(n)),
        ...ioFields(n));
      break;
    case 'condition': {
      box.append(field(t('gui.cond.test'), selectInput(n, 'test', [['regex', t('gui.cond.regex')], ['exitcode', t('gui.cond.exitcode')],
        ['lines', t('gui.cond.lines')], ['empty', t('gui.cond.empty')], ['command', t('gui.cond.command')]], { onChange: () => { renderInspector(); onEdit(n); } }), t('gui.cond.help')));
      if (n.test === 'regex' || !n.test) box.append(field(t('gui.cond.expression'), textInput(n, 'pattern', { mono: true, placeholder: 'ERROR|FATAL' }), t('gui.cond.regex_help')));
      if (n.test === 'exitcode' || n.test === 'lines') {
        box.append(el('div', { class: 'f inline' },
          el('div', {}, el('label', { text: t('gui.cond.operator') }), selectInput(n, 'op', [['=', '='], ['!=', '≠'], ['<', '<'], ['<=', '≤'], ['>', '>'], ['>=', '≥']])),
          el('div', {}, el('label', { text: t('gui.cond.value') }), textInput(n, 'value', { mono: true, placeholder: t('gui.cond.value_ph') }))));
      }
      if (n.test === 'command') {
        box.append(field(t('gui.field.program'), textInput(n, 'program', { mono: true, placeholder: 'jq' })),
          field(t('gui.field.args'), argsInput(n), t('gui.cond.command_help')));
      }
      break;
    }
    case 'merge':
      box.append(field(t('gui.merge.mode'), selectInput(n, 'mode', [['first', t('gui.merge.first')], ['concat', t('gui.merge.concat')], ['lines', t('gui.merge.lines')]],
        { onChange: () => { renderInspector(); onEdit(n); } }), t('gui.merge.mode_help')));
      if (n.mode === 'lines') box.append(field(t('gui.merge.sep'), textInput(n, 'join_sep', { placeholder: '\\t' }), t('gui.merge.sep_help')));
      box.append(
        field(t('gui.field.inputs'), numInput(n, 'inputs', { min: 2, max: 8, step: 1, placeholder: '2', onChange: () => { pruneEdges(); onEdit(n); } })));
      break;
    case 'foreach':
      box.append(field(t('gui.foreach.items'), selectInput(n, 'split', [['lines', t('gui.node.each_line')], ['blocks', t('gui.node.each_block')], ['files', t('gui.foreach.files')],
        ['samplesheet', t('gui.foreach.samplesheet')], ['groups', t('gui.foreach.groups')]], { onChange: () => { renderInspector(); onEdit(n); } }), t('gui.foreach.items_help')));
      if (n.split === 'files') box.append(field(t('gui.foreach.glob'), textInput(n, 'glob', { mono: true, placeholder: '{dir}/*.log' })));
      if (n.split === 'groups') box.append(...keyFields(n, false));
      box.append(field(t('gui.foreach.body'), selectInput(n, 'body', [['command', t('gui.foreach.body_command')], ['script', 'script'], ['pipeline', 'sotto-pipeline']], { onChange: () => { renderInspector(); onEdit(n); } })));
      if (n.body === 'pipeline') box.append(...subFields(n));
      else if (n.body === 'script') box.append(field(t('gui.field.language'), selectInput(n, 'lang', LANGS)), field(t('gui.field.code'), codeArea(n, 'code', 10)), field(t('gui.field.args'), argsInput(n)));
      else box.append(field(t('gui.field.program'), textInput(n, 'program', { mono: true })), field(t('gui.field.args'), argsInput(n), t('gui.foreach.script_args_help')));
      box.append(field(t('gui.field.parallel'), numInput(n, 'workers', { min: 1, max: 32, step: 1, placeholder: '1' })));
      if (n.body !== 'pipeline' && S.p.settings && S.p.settings.cluster && !n.local)
        box.append(field(t('gui.foreach.batch'), numInput(n, 'batch', { min: 0, max: 1000, step: 1, placeholder: '1' }), t('gui.foreach.batch_help')));
      break;
    case 'subpipeline':
      box.append(...subFields(n),
        field(t('gui.sub.output_node'), textInput(n, 'output_node', { mono: true, placeholder: t('gui.sub.output_node_ph') })));
      break;
    case 'repeat':
      box.append(...repeatFields(n));
      break;
    case 'nfcore':
      box.append(...nfcoreFields(n));
      break;
    case 'galaxy':
      box.append(...galaxyFields(n));
      break;
    case 'output':
      box.append(field(t('gui.output.dest'), textInput(n, 'path', { mono: true, placeholder: '{dir}/risultato.txt' }),
        t('gui.output.dest_help')));
      break;
  }
  if (['command', 'script', 'foreach', 'repeat', 'nfcore', 'galaxy'].includes(n.type)) box.append(...retryFields(n));
  if (['command', 'script'].includes(n.type) || (['foreach', 'repeat'].includes(n.type) && n.body !== 'pipeline') ||
    (n.type === 'input' && n.source === 'command')) box.append(...nodeRunAs(n));
  const conn = connectSelect(n);
  if (conn) box.append(conn);
  if (n.type !== 'output') {
    box.append(el('div', { style: 'margin-top:18px' },
      el('button', { text: '▶ ' + t('gui.run.until_button'), title: t('gui.run.until_tip'), onclick: () => runUntil(n) })));
  }
  box.append(el('div', { style: 'margin-top:18px; display:flex; gap:8px' },
    el('button', { text: t('common.duplicate'), title: t('gui.tip.duplicate'), onclick: () => duplicateNode(n) }),
    el('button', { class: 'danger', text: t('common.delete'), title: t('gui.tip.delete_node'), onclick: () => deleteNode(n.id) })));
}

// ---------------------------------------------------------------- variabili

function renderVars() {
  const box = $('#vars');
  box.textContent = '';
  if (!S.p.vars.length) {
    box.append(el('div', { class: 'empty', text: t('gui.vars.none') }));
    return;
  }
  S.p.vars.forEach((v, i) => {
    const kind = v.type || 'string';
    const hasRange = v.min !== undefined && v.max !== undefined && ['string', 'int', 'float'].includes(kind);
    const valIn = el('input', { type: v.secret ? 'password' : 'text', class: 'val', value: v.value, spellcheck: 'false', style: 'font-family:var(--mono)', placeholder: v.secret ? t('web.vars.secret_from') + v.name.toUpperCase() : '' });
    const range = hasRange ? el('input', { type: 'range', min: v.min, max: v.max, step: v.step || 1, value: Number(v.value) || v.min }) : null;
    valIn.addEventListener('input', () => {
      v.value = valIn.value;
      if (range) range.value = valIn.value;
      markDirty();
      renderNodes();
      scheduleRun(250);
    });
    if (range) range.addEventListener('input', () => {
      v.value = range.value;
      valIn.value = range.value;
      markDirty();
      scheduleRun(150);
    });
    const limit = (key, ph) => el('input', {
      type: 'number', value: v[key] ?? '', placeholder: ph, title: ph,
      onchange: (ev) => {
        if (ev.target.value === '') delete v[key]; else v[key] = Number(ev.target.value);
        markDirty();
        renderVars();
      },
    });
    const bad = el('div', { class: 'bad' });
    const check = () => { bad.textContent = checkVar(v); };
    valIn.addEventListener('input', check);
    let ctl = valIn;
    if (!v.secret && kind === 'bool') {
      const cb = el('input', { type: 'checkbox', onchange: (ev) => { v.value = String(ev.target.checked); markDirty(); renderNodes(); scheduleRun(150); } });
      cb.checked = /^(true|yes|on|1|si|sì)$/i.test(v.value || '');
      ctl = el('label', { class: 'chk' }, cb, ' true');
    } else if (!v.secret && kind === 'choice') {
      ctl = el('select', { onchange: (ev) => { v.value = ev.target.value; check(); markDirty(); renderNodes(); scheduleRun(150); } },
        (v.choices || []).map((c) => el('option', { value: c, text: c })));
      ctl.value = v.value;
    }
    const info = varInfo(v);
    box.append(el('div', { class: 'var' },
      el('div', { class: 'row' }, el('span', { class: 'name', text: '{var:' + v.name + '}' }),
        el('span', {},
          el('button', { class: 'mini', title: t('gui.tip.var_props'), text: '⚙', onclick: () => varProps(v) }),
          el('button', { class: 'mini', title: t('web.vars.delete'), text: '×', onclick: () => { S.p.vars.splice(i, 1); markDirty(); renderVars(); scheduleRun(); } }))),
      info ? el('div', { class: 'vinfo', text: info }) : null,
      ctl, range, bad,
      hasRange || ['string', 'int', 'float'].includes(kind) ? el('div', { class: 'lim' }, limit('min', 'min'), limit('max', 'max'), limit('step', t('gui.vars.step'))) : null));
    check();
  });
}

async function addVar() {
  const name = await promptModal(t('gui.vars.new'), t('web.vars.name_prompt'), t('gui.vars.name_ph'));
  if (!name) return;
  if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(name)) { alertModal(t('gui.vars.bad_name'), t('gui.vars.bad_name_help')); return; }
  if (S.p.vars.some((v) => v.name === name)) { alertModal(t('gui.vars.dup_title'), t('web.vars.dup_prefix') + name + '.'); return; }
  S.p.vars.push({ name, value: '' });
  markDirty();
  renderVars();
}

// ---------------------------------------------------------------- anteprima

function fmtSize(b) {
  if (b < 1024) return b + ' B';
  if (b < 1048576) return (b / 1024).toFixed(1) + ' KB';
  return (b / 1048576).toFixed(1) + ' MB';
}

function renderPreview() {
  const n = S.sel && S.sel.kind === 'node' ? nodeById(S.sel.id) : null;
  const chips = $('#pv-chips');
  const body = $('#pv-body');
  chips.textContent = '';
  $('#pv-hints').textContent = '';
  body.classList.remove('wrap');
  document.querySelectorAll('#pv-tabs button').forEach((b) => b.classList.toggle('active', b.dataset.tab === S.tab));
  if (!n) {
    $('#pv-title').textContent = t('gui.preview.title');
    body.textContent = t('gui.preview.pick_node');
    return;
  }
  $('#pv-title').textContent = n.label || TYPES[n.type].name;
  const r = S.results[n.id];
  if (!r) {
    body.textContent = S.trusted ? t('gui.preview.no_result') : t('gui.preview.suspended');
    return;
  }
  const chip = (text, cls) => chips.append(el('span', { class: 'chip ' + (cls || ''), text }));
  const stCls = { ok: 'ok', error: 'err', blocked: 'err', waiting: 'warn', running: 'run' }[r.status] || '';
  chip(STATUS_IT[r.status] || r.status, stCls);
  chip(r.mode === 'full' ? t('gui.run.full') : t('gui.run.preview'));
  if (r.sample) chip(t('gui.chip.sample'), 'warn');
  if (r.partial) chip(t('gui.chip.partial'), 'warn');
  if (r.cached) chip(t('gui.chip.cached'));
  if (r.resumed) chip(t('gui.chip.resumed'));
  if (r.job) chip(r.job, 'run');
  if (r.max_rss && r.mode === 'full') chip('RSS ' + fmtSize(r.max_rss));
  if (r.branch) chip(t('gui.node.branch') + (r.branch === 'true' ? t('common.true') : t('common.false')));
  if (n.type === 'command' || n.type === 'script' || (n.type === 'condition' && n.test === 'command')) chip('exit ' + r.exit_code, r.status === 'error' ? 'err' : '');
  if (r.status !== 'running' && r.ms !== undefined) chip(r.ms.toFixed(r.ms < 10 ? 1 : 0) + ' ms');
  if (r.out) chip(fmtSize(r.out.size) + ' · ' + r.out.lines + t('web.lines_suffix'));
  if (S.stale.has(n.id)) chip(t('gui.chip.updating'), 'run');
  showHints(n, r);

  if (S.tab === 'info') {
    body.classList.add('wrap');
    const lines = [];
    lines.push(t('gui.details.status') + (STATUS_IT[r.status] || r.status));
    if (r.message) lines.push(t('gui.details.message') + r.message);
    if (r.active) lines.push(t('gui.details.active') + Object.keys(r.active).map(portLabel).join(', '));
    lines.push('', t('gui.details.config'), summary(n));
    if (n.type === 'command' && hasEffects(n)) lines.push('', t('gui.details.effects'));
    body.textContent = lines.join('\n');
    return;
  }
  const pv = S.tab === 'err' ? r.err : r.out;
  if (!pv || (!pv.size && !pv.text)) {
    body.textContent = r.message ? r.message : (S.tab === 'err' ? t('gui.preview.stderr_empty') : t('gui.preview.no_output'));
    return;
  }
  let text = pv.text;
  if (pv.truncated) text += t('web.preview.shown_first') + fmtSize(pv.size) + ')';
  body.textContent = text;
}

// ---------------------------------------------------------------- esecuzione

function setStatus(text, cls) {
  const s = $('#status');
  s.textContent = text;
  s.className = 'status ' + (cls || '');
}

function scheduleRun(delay = 400) {
  if (!$('#live').checked || !S.trusted) return;
  clearTimeout(S.runTimer);
  S.runTimer = setTimeout(() => runPipeline('sample'), delay);
}

function payload() {
  return JSON.parse(JSON.stringify(S.p));
}

// ancestors: il nodo e tutti quelli da cui dipende.
function ancestors(id) {
  const seen = new Set();
  const visit = (x) => {
    if (seen.has(x)) return;
    seen.add(x);
    for (const e of S.p.edges) if (refNode(e.to) === x) visit(refNode(e.from));
  };
  visit(id);
  return seen;
}

async function runUntil(n) {
  const keep = ancestors(n.id);
  const effects = S.p.nodes.filter((m) => keep.has(m.id) && hasEffects(m));
  if (effects.length) {
    const list = el('ul', {}, effects.map((m) => el('li', { text: (m.label || m.id) + ': ' + summary(m) })));
    const go = await confirmModal(t('gui.run.until_title'), [el('p', { text: t('web.full.confirm') }), list], t('common.run'));
    if (!go) return;
  }
  clearTimeout(S.runTimer);
  runPipeline('full', n.id);
}

async function runPipeline(mode, until, resume) {
  if (S.ctrl) S.ctrl.abort();
  const ctrl = new AbortController();
  S.ctrl = ctrl;
  S.lastMode = mode;
  S.stale = until ? ancestors(until) : new Set(S.p.nodes.map((n) => n.id));
  setStatus(until ? t('gui.run.until', (nodeById(until) || {}).label || until) + '…' : (mode === 'full' ? t('gui.status.full_running') : 'aggiornamento…'), 'busy');
  renderNodes();
  let got = 0, errors = 0;
  try {
    const res = await api('/api/run', {
      method: 'POST', signal: ctrl.signal,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ pipeline: payload(), mode, until: until || '', path: S.path || '', resume: !!resume }),
    });
    const reader = res.body.getReader();
    const dec = new TextDecoder();
    let buf = '';
    let pending = false;
    const flush = () => {
      pending = false;
      if (S.ctrl !== ctrl) return;
      renderNodes();
      renderEdges();
      renderPreview();
    };
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      let i;
      while ((i = buf.indexOf('\n')) >= 0) {
        const line = buf.slice(0, i);
        buf = buf.slice(i + 1);
        if (!line.trim()) continue;
        const msg = JSON.parse(line);
        if (S.ctrl !== ctrl) return;
        if (msg.done) {
          S.stale.clear();
          if (mode === 'full') $('#btn-resume').hidden = !msg.can_resume;
          if (msg.error) setStatus(msg.error, 'bad');
          else {
            const hits = msg.cache_hits ? t('gui.status.run_cached', msg.cache_hits) : '';
            const bad = errors ? t('gui.status.run_errors', errors) : '';
            setStatus(t('gui.status.run_done', mode === 'full' ? t('gui.run.full') : t('gui.run.preview'), got, msg.ms) + hits + bad, errors ? 'bad' : '');
          }
          continue;
        }
        if (msg.status !== 'running') {
          S.stale.delete(msg.node);
          got++;
          if (msg.status === 'error') errors++;
        }
        S.results[msg.node] = msg;
        if (!pending) { pending = true; requestAnimationFrame(flush); }
      }
    }
    flush();
  } catch (e) {
    if (e.name === 'AbortError') return;
    setStatus(t('web.error_prefix') + e.message, 'bad');
  } finally {
    if (S.ctrl === ctrl) {
      S.ctrl = null;
      S.stale.clear();
      renderNodes();
      renderPreview();
    }
  }
}

async function fullRun() {
  const effects = S.p.nodes.filter(hasEffects);
  if (effects.length) {
    const list = el('ul', {}, effects.map((n) => el('li', { text: (n.label || n.id) + ': ' + summary(n) })));
    const go = await confirmModal(t('gui.full.title'), [
      el('p', { text: t('web.full.confirm') }), list,
    ], t('common.run'));
    if (!go) return;
  }
  clearTimeout(S.runTimer);
  runPipeline('full');
}

// Riprende il run completo interrotto (checkpoint del file della pipeline).
async function resumeRun() {
  if (!S.path) return;
  const info = await (await api('/api/checkpoint?path=' + encodeURIComponent(S.path))).json();
  if (!info.nodes) { $('#btn-resume').hidden = true; return; }
  const go = await confirmModal(t('gui.toolbar.resume'), [el('p', { text: t('gui.resume.confirm', info.nodes, info.last) })], t('gui.resume.do'));
  if (!go) return;
  clearTimeout(S.runTimer);
  runPipeline('full', '', true);
}

async function checkResume() {
  const b = $('#btn-resume');
  if (!S.path) { b.hidden = true; return; }
  try {
    const info = await (await api('/api/checkpoint?path=' + encodeURIComponent(S.path))).json();
    b.hidden = !info.nodes;
  } catch (e) { b.hidden = true; }
}

function fmtMs(ms) {
  if (ms < 1000) return Math.round(ms) + 'ms';
  if (ms < 60000) return (ms / 1000).toFixed(1) + 's';
  const s = Math.floor(ms / 1000);
  return s < 3600 ? Math.floor(s / 60) + 'm' + String(s % 60).padStart(2, '0') + 's' : Math.floor(s / 3600) + 'h' + String(Math.floor(s / 60) % 60).padStart(2, '0') + 'm';
}

// Profilo dell'ultimo run: diagramma di Gantt con tempi, CPU, memoria e core.
function profileDialog() {
  const rows = S.p.nodes.map((n) => ({ n, r: S.results[n.id] }))
    .filter((x) => x.r && ['ok', 'error', 'cancelled'].includes(x.r.status))
    .sort((a, b) => (a.r.start_ms || 0) - (b.r.start_ms || 0));
  if (!rows.length) { alertModal(t('gui.profile.title'), t('gui.profile.empty')); return; }
  let end = 0, cpu = 0, peak = 0;
  for (const { r } of rows) {
    end = Math.max(end, (r.start_ms || 0) + (r.ms || 0));
    cpu += r.cpu_ms || 0;
    peak = Math.max(peak, r.max_rss || 0);
  }
  end = end || 1;
  const table = el('table', { class: 'profile' },
    el('tr', {}, [t('eng.prof.node'), t('eng.prof.timeline'), t('eng.prof.time'), 'CPU', 'RSS', t('eng.prof.cores')].map((h) => el('th', { text: h }))),
    rows.map(({ n, r }) => {
      const a = (r.start_ms || 0) / end * 100, w = Math.max((r.ms || 0) / end * 100, 0.6);
      const cls = r.status === 'error' ? 'bad' : r.status === 'cancelled' ? 'off' : (r.cached || r.resumed) ? 'dim' : '';
      const dur = r.resumed ? t('gui.profile.resumed') : r.cached ? t('gui.profile.cached') : fmtMs(r.ms || 0);
      return el('tr', {},
        el('td', {}, el('a', { href: '#', text: n.label || n.id, onclick: (ev) => { ev.preventDefault(); $('#modal-root').textContent = ''; select({ kind: 'node', id: n.id }); } })),
        el('td', { class: 'gantt' }, el('div', { class: 'track' }, el('div', { class: 'bar ' + cls, style: `left:${Math.min(a, 99.4)}%;width:${w}%` }))),
        el('td', { class: 'num', text: dur }),
        el('td', { class: 'num', text: r.cpu_ms ? fmtMs(r.cpu_ms) : '' }),
        el('td', { class: 'num', text: r.max_rss ? fmtSize(r.max_rss) : '' }),
        el('td', { class: 'num', text: r.cores ? String(r.cores) : '' }));
    }));
  modal(t('gui.profile.title'), [
    el('p', { text: t('gui.profile.summary', fmtMs(end), fmtMs(cpu), (cpu / end).toFixed(1), peak ? fmtSize(peak) : '—') }),
    el('div', { class: 'profile-wrap' }, table),
    el('p', { class: 'muted', text: t('gui.profile.note') }),
  ], [{ text: t('common.close'), primary: true, value: () => null }]);
}

// ---------------------------------------------------------------- modifiche al grafo

function markDirty() {
  S.dirty = true;
  updateTitle();
}

function updateTitle() {
  const name = S.p.name || (S.path ? S.path.split(/[\\/]/).pop() : t('gui.untitled'));
  $('#docname').textContent = (S.dirty ? '● ' : '') + name;
  document.title = (S.dirty ? '● ' : '') + name + ' — PipeNode Studio';
}

function addNode(type) {
  const r = $('#canvas').getBoundingClientRect();
  const [cx, cy] = toWorld(r.left + r.width / 2, r.top + r.height / 2);
  const offset = (S.p.nodes.length % 5) * 24;
  const n = Object.assign({ id: newId(type), type, label: TYPES[type].name, pos: [Math.round(cx - W / 2 + offset), Math.round(cy - 60 + offset)] }, defaults(type));
  // Collega automaticamente il nuovo nodo al nodo selezionato, se ha un'uscita libera.
  const prev = S.sel && S.sel.kind === 'node' ? nodeById(S.sel.id) : null;
  S.p.nodes.push(n);
  if (prev && outPorts(prev).length && inPorts(n).length) {
    n.pos = [prev.pos[0] + W + 70, prev.pos[1]];
    S.p.edges.push({ from: prev.id + '.' + outPorts(prev)[0], to: n.id + '.' + inPorts(n)[0] });
  }
  select({ kind: 'node', id: n.id });
  markDirty();
  scheduleRun();
}

function duplicateNode(n) {
  const c = JSON.parse(JSON.stringify(n));
  c.id = newId(n.type);
  c.pos = [n.pos[0] + 30, n.pos[1] + 30];
  S.p.nodes.push(c);
  select({ kind: 'node', id: c.id });
  markDirty();
}

function deleteNode(id) {
  S.p.nodes = S.p.nodes.filter((n) => n.id !== id);
  S.p.edges = S.p.edges.filter((e) => refNode(e.from) !== id && refNode(e.to) !== id);
  cleanGroups();
  delete S.results[id];
  delete S.argsText[id];
  select(null);
  markDirty();
  scheduleRun();
}

function deleteSelection() {
  if (!S.sel) return;
  if (S.sel.kind === 'node') deleteNode(S.sel.id);
  else {
    S.p.edges.splice(S.sel.id, 1);
    select(null);
    markDirty();
    scheduleRun();
  }
}

function select(sel) {
  S.sel = sel;
  render();
  renderInspector();
  renderPreview();
}

function connect(from, to) {
  const a = refNode(from), b = refNode(to);
  if (a === b) return;
  if (createsCycle(a, b)) { setStatus(t('gui.status.cycle'), 'bad'); return; }
  S.p.edges = S.p.edges.filter((e) => e.to !== to);
  S.p.edges.push({ from, to });
  markDirty();
  render();
  scheduleRun();
}

// ---------------------------------------------------------------- mouse

function setupCanvas() {
  const canvas = $('#canvas');
  canvas.addEventListener('mousedown', (ev) => {
    S.kbFocus = null;
    if (ev.button !== 0) return;
    // I nodi non prendono il focus: si toglie dai campi, così Canc agisce sul canvas.
    if (document.activeElement && document.activeElement !== document.body) document.activeElement.blur();
    const port = ev.target.closest('.port');
    if (port && port.classList.contains('out')) {
      const n = nodeById(port.dataset.node);
      const [x1, y1] = portWorld(n, port.dataset.port, 'out');
      S.drag = { kind: 'connect', from: n.id + '.' + port.dataset.port, x1, y1, to: null };
      ev.preventDefault();
      return;
    }
    if (port && port.classList.contains('in')) {
      // Trascinare da un ingresso collegato stacca l'arco e lo riaggancia altrove.
      const ref = port.dataset.node + '.' + port.dataset.port;
      const idx = S.p.edges.findIndex((e) => e.to === ref);
      if (idx >= 0) {
        const e = S.p.edges[idx];
        S.p.edges.splice(idx, 1);
        const n = nodeById(refNode(e.from));
        const [x1, y1] = portWorld(n, refPort(e.from), 'out');
        S.drag = { kind: 'connect', from: e.from, x1, y1, to: toWorld(ev.clientX, ev.clientY), detached: true };
        markDirty();
        renderEdges();
        renderNodes();
      }
      ev.preventDefault();
      return;
    }
    const hit = ev.target.closest('path.hit');
    if (hit) { select({ kind: 'edge', id: Number(hit.dataset.edge) }); return; }
    const gtog = ev.target.closest('.gtog, .gsep');
    if (gtog) {
      if (gtog.classList.contains('gtog')) toggleGroup(gtog.dataset.group); else ungroup(gtog.dataset.group);
      ev.preventDefault();
      return;
    }
    const ghead = ev.target.closest('.ghead');
    if (ghead) {
      const g = groups().find((x) => x.id === ghead.dataset.group);
      if (g) {
        S.drag = { kind: 'group', sx: ev.clientX, sy: ev.clientY, moved: false,
          start: (g.nodes || []).map((id) => nodeById(id)).filter(Boolean).map((n) => [n, n.pos[0], n.pos[1]]) };
        ev.preventDefault();
      }
      return;
    }
    const nodeEl = ev.target.closest('.node');
    if (nodeEl) {
      const id = nodeEl.dataset.id;
      if (!S.sel || S.sel.kind !== 'node' || S.sel.id !== id) select({ kind: 'node', id });
      if (ev.target.closest('.head')) {
        const n = nodeById(id);
        S.drag = { kind: 'node', id, sx: ev.clientX, sy: ev.clientY, ox: n.pos[0], oy: n.pos[1], moved: false };
        ev.preventDefault();
      }
      return;
    }
    S.drag = { kind: 'pan', sx: ev.clientX, sy: ev.clientY, ox: S.view.x, oy: S.view.y, moved: false };
    canvas.classList.add('panning');
  });

  window.addEventListener('mousemove', (ev) => {
    const d = S.drag;
    if (!d) return;
    if (d.kind === 'pan') {
      S.view.x = d.ox + ev.clientX - d.sx;
      S.view.y = d.oy + ev.clientY - d.sy;
      d.moved = d.moved || Math.abs(ev.clientX - d.sx) + Math.abs(ev.clientY - d.sy) > 3;
      applyView();
    } else if (d.kind === 'node') {
      const n = nodeById(d.id);
      n.pos = [Math.round(d.ox + (ev.clientX - d.sx) / S.view.k), Math.round(d.oy + (ev.clientY - d.sy) / S.view.k)];
      d.moved = true;
      const div = document.querySelector(`.node[data-id="${CSS.escape(d.id)}"]`);
      if (div) { div.style.left = n.pos[0] + 'px'; div.style.top = n.pos[1] + 'px'; }
      renderEdges();
      renderGroups($('#nodes'));
    } else if (d.kind === 'group') {
      const dx = (ev.clientX - d.sx) / S.view.k, dy = (ev.clientY - d.sy) / S.view.k;
      for (const [n, ox, oy] of d.start) n.pos = [Math.round(ox + dx), Math.round(oy + dy)];
      d.moved = true;
      render();
    } else if (d.kind === 'connect') {
      d.to = toWorld(ev.clientX, ev.clientY);
      document.querySelectorAll('.port.hot').forEach((p) => p.classList.remove('hot'));
      const tt = document.elementFromPoint(ev.clientX, ev.clientY);
      const port = tt && tt.closest && tt.closest('.port.in');
      if (port) port.classList.add('hot');
      renderEdges();
    }
  });

  window.addEventListener('mouseup', (ev) => {
    const d = S.drag;
    if (!d) return;
    S.drag = null;
    canvas.classList.remove('panning');
    if (d.kind === 'pan' && !d.moved) select(null);
    if ((d.kind === 'node' || d.kind === 'group') && d.moved) markDirty();
    if (d.kind === 'connect') {
      document.querySelectorAll('.port.hot').forEach((p) => p.classList.remove('hot'));
      const tt = document.elementFromPoint(ev.clientX, ev.clientY);
      const port = tt && tt.closest && tt.closest('.port.in');
      if (port) connect(d.from, port.dataset.node + '.' + port.dataset.port);
      else {
        renderEdges();
        if (d.detached) { render(); scheduleRun(); }
      }
    }
  });

  canvas.addEventListener('wheel', (ev) => {
    ev.preventDefault();
    zoomAt(S.view.k * Math.exp(-ev.deltaY * 0.0015), ev.clientX, ev.clientY);
  }, { passive: false });

  const zoomCenter = (f) => {
    const r = canvas.getBoundingClientRect();
    zoomAt(S.view.k * f, r.left + r.width / 2, r.top + r.height / 2);
  };
  $('#zoom-in').onclick = () => zoomCenter(1.2);
  $('#zoom-out').onclick = () => zoomCenter(1 / 1.2);
  $('#zoom-fit').onclick = fitView;
}

// ---------------------------------------------------------------- modali

function modal(title, content, buttons) {
  return new Promise((resolve) => {
    const root = $('#modal-root');
    const prev = document.activeElement;
    const close = (v) => {
      root.textContent = '';
      document.removeEventListener('keydown', onKey, true);
      if (prev && prev.isConnected && prev.focus) prev.focus({ preventScroll: true });
      resolve(v);
    };
    const onKey = (ev) => {
      if (ev.key === 'Escape') { ev.stopPropagation(); close(null); }
      if (ev.key === 'Enter' && ev.target.tagName === 'INPUT') { ev.preventDefault(); const def = buttons.find((b) => b.primary); if (def) close(def.value()); }
    };
    document.addEventListener('keydown', onKey, true);
    const back = el('div', { class: 'modal-back', onmousedown: (ev) => { if (ev.target === back) close(null); } },
      el('div', { class: 'modal', role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': 'modal-title' },
        el('h4', { id: 'modal-title', text: title }),
        el('div', { class: 'mb' }, content),
        el('div', { class: 'mf' }, buttons.map((b) => el('button', { class: b.primary ? 'primary' : '', text: b.text, onclick: () => close(b.value()) })))));
    root.append(back);
    const f = back.querySelector('input, textarea') || back.querySelector('.mf button.primary') || back.querySelector('button');
    if (f) { f.focus(); if (f.select) f.select(); }
  });
}

function promptModal(title, label, value) {
  const input = el('input', { type: 'text', value: value || '', spellcheck: 'false', style: 'font-family:var(--mono)' });
  return modal(title, [el('p', { text: label }), input], [
    { text: t('common.cancel'), value: () => null },
    { text: 'OK', primary: true, value: () => input.value.trim() },
  ]);
}

function confirmModal(title, content, okText) {
  return modal(title, content, [
    { text: t('common.cancel'), value: () => false },
    { text: okText || 'OK', primary: true, value: () => true },
  ]);
}

function alertModal(title, text) {
  return modal(title, [el('p', { text })], [{ text: 'OK', primary: true, value: () => true }]);
}

// ---------------------------------------------------------------- file

async function trustAndLoad(data) {
  const progs = data.programs || [];
  const content = [
    el('p', { text: t('web.trust.intro') }),
    progs.length ? el('ul', {}, progs.map((p) => el('li', { text: p }))) : el('p', { text: t('web.trust.none') }),
    el('p', { text: t('web.trust.outro') }),
  ];
  const v = await modal(t('gui.trust.title_prefix') + (data.path || t('web.trust.the_pipeline')) + '?', content, [
    { text: t('common.cancel'), value: () => 'no' },
    { text: t('gui.trust.open_only'), value: () => 'paused' },
    { text: t('gui.trust.allow'), primary: true, value: () => 'yes' },
  ]);
  if (!v || v === 'no') return false;
  loadPipeline(data.pipeline, data.path);
  S.trusted = v === 'yes';
  $('#live').checked = S.trusted;
  if (!S.trusted) setStatus(t('gui.status.suspended'));
  else scheduleRun(0);
  return true;
}

function loadPipeline(p, path) {
  S.diffMarks = null;
  S.p = normalize(p);
  S.path = path || '';
  S.dirty = false;
  S.results = {};
  checkResume();
  S.argsText = {};
  S.sel = null;
  updateTitle();
  renderVars();
  renderInspector();
  renderPreview();
  render();
  requestAnimationFrame(fitView);
}

async function newPipeline() {
  if (S.dirty && !(await confirmModal(t('gui.new.title'), [el('p', { text: t('gui.unsaved.lost') })], t('common.continue')))) return;
  loadPipeline(emptyPipeline(), '');
  S.trusted = true;
  $('#live').checked = true;
  scheduleRun(0);
}

async function openPipeline() {
  if (S.dirty && !(await confirmModal(t('common.open'), [el('p', { text: t('gui.unsaved.lost') })], t('common.continue')))) return;
  const base = S.path ? S.path.replace(/[^\\/]*$/, '') : (S.cwd ? S.cwd + '/' : '');
  const path = await promptModal(t('web.open.title'), t('web.open.prompt'), base);
  if (!path) return;
  try {
    const data = await (await api('/api/open?path=' + encodeURIComponent(path))).json();
    await trustAndLoad(data);
  } catch (e) { alertModal(t('web.open.failed'), e.message); }
}

// Apri esempio…: gli esempi incorporati si copiano in ~/PipeNodeStudio/examples
// (i file già copiati restano, salvo "ripristina") e si aprono da lì, fidati.
async function openExample() {
  let data;
  try { data = await (await api('/api/examples?lang=' + I18N.lang)).json(); } catch (e) { alertModal(t('web.open.failed'), e.message); return; }
  let chosen = null;
  const desc = el('p', { class: 'ex-desc', text: t('gui.examples.pick') });
  const file = el('p', { class: 'muted ex-file' });
  const restore = el('input', { type: 'checkbox', id: 'ex-restore' });
  const list = el('div', { class: 'ex-list', role: 'listbox', 'aria-label': t('gui.menu.open_example') });
  let last = '';
  const items = [];
  for (const ex of data.examples) {
    if (ex.group !== last) {
      last = ex.group;
      list.append(el('div', { class: 'ex-group', text: data.groups[ex.group] || ex.group }));
    }
    const b = el('button', { class: 'ex-item', role: 'option', 'aria-selected': 'false', text: ex.title });
    b.onclick = () => {
      chosen = ex;
      for (const o of items) o.setAttribute('aria-selected', String(o === b));
      desc.textContent = ex.description;
      file.textContent = data.dir + '/' + ex.path;
    };
    b.ondblclick = () => { b.onclick(); list.closest('.modal').querySelector('.mf button.primary').click(); };
    items.push(b);
    list.append(b);
  }
  if (items.length) items[0].onclick();
  const content = [el('div', { class: 'ex-wrap' }, list, el('div', { class: 'ex-side' }, desc, file)),
    el('label', { class: 'ex-restore' }, restore, ' ' + t('gui.examples.restore')),
    el('p', { class: 'muted', text: t('gui.examples.where').replace('%s', data.dir) })];
  const ok = await modal(t('gui.menu.open_example'), content, [
    { text: t('common.cancel'), value: () => false },
    { text: t('common.open'), primary: true, value: () => true },
  ]);
  if (!ok || !chosen) return;
  if (S.dirty && !(await confirmModal(t('gui.menu.open_example'), [el('p', { text: t('gui.unsaved.lost') })], t('common.continue')))) return;
  try {
    const res = await apiJSON('/api/examples/open', { path: chosen.path, restore: restore.checked });
    loadPipeline(res.pipeline, res.path);
    S.trusted = true;
    $('#live').checked = true;
    scheduleRun(0);
    setStatus(t('gui.examples.opened').replace('%s', res.path));
  } catch (e) { alertModal(t('web.open.failed'), e.message); }
}

async function savePipeline(as) {
  let path = S.path;
  if (as || !path) {
    const def = path || ((S.cwd ? S.cwd + '/' : '') + (S.p.name ? S.p.name.toLowerCase().replace(/[^a-z0-9]+/g, '-') : 'pipeline') + '.pipe.yaml');
    path = await promptModal(t('web.save.title'), t('web.save.prompt'), def);
    if (!path) return;
  }
  try {
    const res = await apiJSON('/api/save', { path, pipeline: payload() });
    const dirChanged = res.dir !== S.p.dir;
    clearRecoveryWeb(S.path);
    S.path = res.path;
    S.p.dir = res.dir;
    checkResume();
    S.dirty = false;
    clearRecoveryWeb(S.path);
    updateTitle();
    renderInspector();
    setStatus(t('gui.status.saved_in') + res.path);
    if (dirChanged) scheduleRun(0);
  } catch (e) { alertModal(t('web.save.failed'), e.message); }
}

function downloadBlob(blob, name) {
  const a = el('a', { href: URL.createObjectURL(blob), download: name });
  document.body.append(a);
  a.click();
  a.remove();
}

// Export: script bash o workflow Galaxy (usegalaxy.it o server personalizzati).
async function exportDialog() {
  const fmt = el('select', {},
    el('option', { value: 'bash', text: t('gui.export.bash') }),
    el('option', { value: 'python', text: t('gui.export.python') }),
    el('option', { value: 'makefile', text: 'Makefile (make -j)' }),
    el('option', { value: 'snakemake', text: 'Snakemake' }),
    el('option', { value: 'dagman', text: 'HTCondor DAGMan' }),
    el('option', { value: 'nextflow', text: 'Nextflow (DSL2)' }),
    el('option', { value: 'cwl', text: 'CWL v1.2 (cwltool, Toil…)' }),
    el('option', { value: 'galaxy', text: t('gui.export.galaxy') }));
  const server = el('select');
  const wrap = el('input', { type: 'checkbox' });
  const addURL = el('input', { type: 'text', placeholder: 'https://galaxy.example.org', spellcheck: 'false' });
  const removeBtn = el('button', { text: t('common.remove'), title: t('gui.galaxy.remove_tip') });
  const addBtn = el('button', { text: t('common.add'), title: t('gui.galaxy.add_tip') });
  const desc = el('p', { text: t('web.export.desc') });
  const ta = el('textarea', { readonly: true, spellcheck: 'false' });
  const gxRow = el('div', { class: 'gxrow' },
    el('div', { class: 'gxline' }, el('label', { text: t('gui.galaxy.server') }), server, removeBtn,
      el('label', { class: 'chk', title: t('gui.galaxy.wrappers_tip') }, wrap, ' ' + t('gui.galaxy.wrappers'))),
    el('div', { class: 'gxline' }, el('label', { text: t('gui.galaxy.add_server') }), addURL, addBtn));
  let servers = [];
  let cur = null;
  const url = () => server.value;
  async function loadServers(sel) {
    servers = await apiJSON('/api/galaxy/servers');
    server.textContent = '';
    for (const s of servers) server.append(el('option', { value: s.url, text: s.name + (s.has_key ? ' 🔑' : '') }));
    server.value = sel || localStorage.getItem('datapipe.galaxy.server') || servers[0].url;
    if (!server.value) server.value = servers[0].url;
    removeBtn.disabled = server.value === servers[0].url;
  }
  async function refresh() {
    cur = null;
    const galaxy = fmt.value === 'galaxy';
    gxRow.hidden = !galaxy;
    desc.textContent = galaxy ? t('web.galaxy.desc') : fmt.value === 'bash' ? t('web.export.desc') : fmt.value === 'python' ? t('web.export.desc_python') : t('web.export.desc_dir');
    ta.value = t('web.galaxy.working');
    try {
      if (galaxy) {
        try { localStorage.setItem('datapipe.galaxy.server', url()); } catch (e) { /* storage non disponibile */ }
        removeBtn.disabled = url() === (servers[0] || {}).url;
        cur = await apiJSON('/api/galaxy/export', { pipeline: payload(), url: url(), wrappers: wrap.checked });
        ta.value = (cur.note ? cur.note + '\n\n' : '') + cur.report + '\n' + cur.workflow;
      } else {
        cur = await apiJSON('/api/export', { pipeline: payload(), format: fmt.value });
        ta.value = cur.zip ? t('gui.export.files_generated') + cur.files + '\n\n' + cur.script : cur.script;
      }
    } catch (e) { ta.value = t('gui.export.error_prefix') + e.message; }
  }
  fmt.onchange = refresh;
  server.onchange = refresh;
  wrap.onchange = refresh;
  addBtn.onclick = async () => {
    try {
      const list = servers.slice(1).map((s) => ({ name: s.name, url: s.url }));
      list.push({ url: addURL.value.trim() });
      await apiJSON('/api/galaxy/servers', list);
      const before = new Set(servers.map((s) => s.url));
      await loadServers();
      const added = servers.find((s) => !before.has(s.url));
      if (added) server.value = added.url;
      addURL.value = '';
      refresh();
    } catch (e) { ta.value = t('gui.export.error_prefix') + e.message; }
  };
  removeBtn.onclick = async () => {
    try {
      const list = servers.slice(1).filter((s) => s.url !== url()).map((s) => ({ name: s.name, url: s.url }));
      await apiJSON('/api/galaxy/servers', list);
      await loadServers(servers[0].url);
      refresh();
    } catch (e) { ta.value = t('gui.export.error_prefix') + e.message; }
  };
  try { await loadServers(); } catch (e) { /* elenco non disponibile */ }
  gxRow.hidden = true;
  refresh();
  const v = await modal(t('web.export.title'), [el('div', { class: 'gxline' }, el('label', { text: t('gui.export.format') }), fmt), gxRow, desc, ta], [
    { text: t('common.close'), value: () => null },
    { text: t('common.copy'), value: () => 'copy' },
    { text: t('gui.galaxy.send'), value: () => 'send' },
    { text: t('web.download'), primary: true, value: () => 'dl' },
  ]);
  if (!v || !cur) return;
  const galaxy = fmt.value === 'galaxy';
  const base = (S.p.name || 'pipeline').replace(/[^\w.-]+/g, '-');
  if (v === 'copy') {
    try { await navigator.clipboard.writeText(galaxy ? cur.workflow : cur.script); setStatus(t('web.export.copied')); } catch (e) { setStatus(t('web.export.copy_failed'), 'bad'); }
  } else if (v === 'dl') {
    if (cur.zip) {
      const bin = Uint8Array.from(atob(cur.zip), (c) => c.charCodeAt(0));
      downloadBlob(new Blob([bin], { type: 'application/zip' }), cur.zip_name);
    } else {
      const py = fmt.value === 'python';
      downloadBlob(new Blob([cur.script], { type: py ? 'text/x-python' : 'text/x-shellscript' }), base + (py ? '.py' : '.sh'));
    }
  } else if (v === 'send') {
    if (!galaxy) { alertModal(t('gui.galaxy.send'), t('web.galaxy.only_galaxy')); return; }
    if (!cur.ok) { alertModal(t('gui.galaxy.send'), t('cli.galaxy.no_push_incomplete')); return; }
    pushGalaxy(cur.server, wrap.checked, cur.has_key);
  }
}

async function pushGalaxy(server, wrappers, hasKey) {
  let key = '';
  let save = false;
  if (!hasKey) {
    const input = el('input', { type: 'password', placeholder: t('gui.galaxy.key_ph'), autocomplete: 'off' });
    const keep = el('input', { type: 'checkbox', checked: true });
    const ok = await modal(t('gui.galaxy.key_title'), [el('p', { text: t('gui.galaxy.key_help', server) }), input,
      el('label', { class: 'chk' }, keep, ' ' + t('web.galaxy.save_key'))], [
      { text: t('common.cancel'), value: () => false },
      { text: t('gui.galaxy.send'), primary: true, value: () => true },
    ]);
    if (!ok || !input.value.trim()) return;
    key = input.value.trim();
    save = keep.checked;
  }
  setStatus(t('gui.galaxy.sending', server));
  try {
    const res = await apiJSON('/api/galaxy/push', { pipeline: payload(), url: server, wrappers, key, save_key: save });
    setStatus(t('cli.galaxy.pushed', res.url));
    const content = [el('p', { text: t('gui.galaxy.sent') }),
      el('p', {}, el('a', { href: res.url, target: '_blank', rel: 'noopener', text: t('gui.galaxy.open_editor') }))];
    if (res.wrappers) content.push(el('p', { text: t('cli.galaxy.wrappers_first') }));
    modal(t('gui.galaxy.send'), content, [{ text: 'OK', primary: true, value: () => true }]);
  } catch (e) { alertModal(t('gui.galaxy.send'), e.message); }
}

async function checkPipeline() {
  try {
    const { problems } = await apiJSON('/api/check', { pipeline: payload() });
    if (!problems || !problems.length) alertModal(t('gui.check.title'), t('gui.check.ok'));
    else modal(t('gui.check.problems'), [el('ul', {}, problems.map((p) => el('li', { text: p })))], [{ text: 'OK', primary: true, value: () => true }]);
  } catch (e) { alertModal(t('web.check.failed'), e.message); }
}

// ---------------------------------------------------------------- avvio

function setupUI() {
  const pal = $('#palette');
  for (const [type, ty] of Object.entries(TYPES)) {
    pal.append(el('button', { class: 'pal', title: t('web.palette.add') + ty.name + t('web.palette.linked'), onclick: () => addNode(type) },
      nodeIc(type),
      el('span', {}, ty.name, el('small', { text: ty.desc }))));
  }
  $('#btn-new').onclick = newPipeline;
  $('#btn-open').onclick = openPipeline;
  $('#btn-example').onclick = openExample;
  $('#btn-save').onclick = () => savePipeline(false);
  $('#btn-saveas').onclick = () => savePipeline(true);
  $('#btn-run').onclick = fullRun;
  $('#btn-resume').onclick = resumeRun;
  $('#btn-profile').onclick = profileDialog;
  $('#btn-export').onclick = exportDialog;
  $('#btn-manual').onclick = () => window.open('/manual?lang=' + I18N.lang, '_blank', 'noopener');
  $('#btn-tutorial').onclick = startTutorial;
  $('#btn-check').onclick = checkPipeline;
  $('#btn-addvar').onclick = addVar;
  $('#live').onchange = (ev) => {
    if (ev.target.checked) { S.trusted = true; scheduleRun(0); }
    else if (S.ctrl) S.ctrl.abort();
  };
  document.querySelectorAll('#pv-tabs button').forEach((b) => { b.onclick = () => { S.tab = b.dataset.tab; renderPreview(); }; });

  document.addEventListener('keydown', (ev) => {
    if (ev.key === 'F1' && ev.shiftKey) { ev.preventDefault(); startTutorial(); return; }
    if (keyboardCanvas(ev)) return;
    if ($('#modal-root').childElementCount) return;
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement.tagName);
    if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 's') { ev.preventDefault(); savePipeline(false); return; }
    if ((ev.ctrlKey || ev.metaKey) && ev.shiftKey && ev.key.toLowerCase() === 'e') { ev.preventDefault(); openExample(); return; }
    if (!typing && (ev.key === 'Delete' || ev.key === 'Backspace')) { ev.preventDefault(); deleteSelection(); }
    if (!typing && ev.key === 'Escape') { if (S.diffMarks) { S.diffMarks = null; renderNodes(); } select(null); }
  });
  window.addEventListener('beforeunload', (ev) => { if (S.dirty) { ev.preventDefault(); ev.returnValue = ''; } });
  window.addEventListener('resize', applyView);
  setupCanvas();
}

async function init() {
  const params = new URLSearchParams(location.search);
  S.token = params.get('t') || '';
  try {
    if (S.token) {
      sessionStorage.setItem('datapipe-token', S.token);
      history.replaceState(null, '', location.pathname);
    } else S.token = sessionStorage.getItem('datapipe-token') || '';
  } catch (e) { /* sessionStorage non disponibile: il token resta nell'URL */ }

  translatePage();
  setupUI();
  S.p = emptyPipeline();
  applyView();
  render();
  renderVars();
  renderInspector();
  renderPreview();
  try {
    const info = await apiJSON('/api/init');
    S.version = info.version;
    S.cwd = info.cwd;
    $('#ver').textContent = info.version;
    const lic = document.querySelector('footer.credits a');
    if (lic) lic.title = t('gui.about.disclaimer');
    if (info.error) alertModal(t('web.init.open_failed'), info.error);
    if (info.pipeline) {
      if (!(await trustAndLoad(info))) { loadPipeline(emptyPipeline(), ''); scheduleRun(0); }
    } else {
      S.p.dir = S.cwd;
      loadPipeline(S.p, '');
      scheduleRun(0);
    }
  } catch (e) {
    setStatus(t('web.init.unreachable'), 'bad');
  }
  await offerRecoveryWeb();
  offerTutorialWeb();
  setInterval(autosaveWeb, 5000);
  window.addEventListener('pagehide', autosaveWeb);
}

init();

// ---------------------------------------------------------------- moduli, parametri, versioni

const VAR_TYPES = ['string', 'int', 'float', 'bool', 'choice', 'file', 'dir'];

function varInfo(v) {
  const parts = [];
  if (v.type && v.type !== 'string') parts.push(t('gui.vars.type.' + v.type));
  if (v.required) parts.push(t('gui.vars.required_short'));
  let s = parts.join(' · ');
  if (v.desc) s += (s ? ' — ' : '') + v.desc;
  return s;
}

// checkVar: lo stesso controllo del motore (params.go), per l'avviso immediato.
function checkVar(v, val) {
  if (val === undefined) val = v.value || '';
  if (v.secret) return '';
  if (val === '') return v.required ? t('eng.param.required').replace('%s', v.name) : '';
  if (val.includes('{')) return '';
  const fmt = (key, ...a) => { let s = t(key); for (const x of a) s = s.replace(/%[sq]/, x); return s; };
  const num = (f) => {
    if (v.min !== undefined && f < v.min) return fmt('eng.param.min', v.name, val, v.min);
    if (v.max !== undefined && f > v.max) return fmt('eng.param.max', v.name, val, v.max);
    return '';
  };
  switch (v.type || 'string') {
    case 'int': return /^\s*[-+]?\d+\s*$/.test(val) ? num(Number(val)) : fmt('eng.param.not_int', v.name, '"' + val + '"');
    case 'float': return val.trim() !== '' && !Number.isNaN(Number(val)) ? num(Number(val)) : fmt('eng.param.not_float', v.name, '"' + val + '"');
    case 'bool': return /^(true|false|yes|no|on|off|1|0|si|sì)$/i.test(val.trim()) ? '' : fmt('eng.param.not_bool', v.name, '"' + val + '"');
    case 'choice': return (v.choices || []).includes(val) ? '' : fmt('eng.param.not_choice', v.name, '"' + val + '"', (v.choices || []).join(', '));
  }
  return '';
}

async function varProps(v) {
  const typ = el('select', {}, VAR_TYPES.map((k) => el('option', { value: k, text: t('gui.vars.type.' + k) })));
  typ.value = v.type || 'string';
  const choices = el('input', { type: 'text', value: (v.choices || []).join(', '), placeholder: t('gui.vars.choices_ph') });
  const desc = el('input', { type: 'text', value: v.desc || '', placeholder: t('gui.vars.desc_ph') });
  const req = el('input', { type: 'checkbox' });
  req.checked = !!v.required;
  const sync = () => { choices.disabled = typ.value !== 'choice'; };
  typ.onchange = sync;
  sync();
  const ok = await modal(t('gui.vars.props_title') + ' {var:' + v.name + '}', [
    field(t('gui.vars.type'), typ), field(t('gui.vars.choices'), choices), field(t('gui.vars.desc'), desc),
    el('label', { class: 'chk' }, req, ' ' + t('gui.vars.required')),
    el('p', { class: 'help', text: t('gui.vars.props_help') })], [
    { text: t('common.cancel'), value: () => false },
    { text: 'OK', primary: true, value: () => true },
  ]);
  if (!ok) return;
  const cs = choices.value.split(',').map((c) => c.trim()).filter(Boolean);
  if (typ.value === 'choice' && !cs.length) { alertModal(t('gui.vars.props_title'), t('eng.param.no_choices').replace('%s', v.name)); return; }
  if (typ.value === 'string') delete v.type; else v.type = typ.value;
  if (desc.value.trim()) v.desc = desc.value.trim(); else delete v.desc;
  if (req.checked) v.required = true; else delete v.required;
  delete v.choices;
  if (v.type === 'choice') { v.choices = cs; if (!cs.includes(v.value)) v.value = cs[0]; }
  if (v.type === 'bool') v.value = String(/^(true|yes|on|1|si|sì)$/i.test(v.value || ''));
  markDirty();
  renderVars();
  scheduleRun(0);
}

// ---------------------------------------------------------------- nf-core

function nfParamsText(m) {
  return Object.keys(m || {}).sort().map((k) => k + '=' + m[k]).join('\n');
}

function parseNfParams(s) {
  const out = {};
  for (let l of s.split('\n')) {
    l = l.trim();
    if (!l || l.startsWith('#')) continue;
    const i = l.indexOf('=');
    const k = (i < 0 ? l : l.slice(0, i)).trim().replace(/^--/, '');
    if (k) out[k] = i < 0 ? '' : l.slice(i + 1).trim();
  }
  return Object.keys(out).length ? out : undefined;
}

// galaxyFields: workflow Galaxy (file o URL), server o Planemo, history,
// parametri del workflow, verifica e report dell'ultimo run.
function galaxyFields(n) {
  const info = el('div', { class: 'substatus' });
  const params = el('div', {});
  const status = el('div', { class: 'substatus' });
  const wf = textInput(n, 'gx_workflow', { mono: true, placeholder: 'workflow.ga' });
  const apply = (r) => {
    const w = r.workflow;
    const ins = r.data_inputs || [];
    const changed = JSON.stringify(ins) !== JSON.stringify(n.gx_inputs || []);
    if (ins.length) n.gx_inputs = ins; else delete n.gx_inputs;
    if (!n.label || n.label === 'Galaxy') n.label = w.name;
    const lines = [t('gui.gx.info').replace('%s', w.name).replace('%d', (w.steps || []).length).replace('%d', (w.outputs || []).length)];
    ins.forEach((l, i) => {
      const x = w.inputs.find((y) => y.label === l) || {};
      lines.push((i ? 'in' + (i + 1) : 'in') + ' → ' + l + (x.kind === 'collection' ? ' (' + x.collection_type + ')' : x.formats ? ' (' + x.formats.join(', ') + ')' : ''));
    });
    info.textContent = lines.join('\n');
    info.style.whiteSpace = 'pre-line';
    params.textContent = '';
    const ps = w.inputs.filter((x) => x.kind === 'parameter');
    if (ps.length) params.append(el('h4', { text: t('gui.gx.sec_params') }));
    for (const x of ps) {
      const cur = (n.gx_params && n.gx_params[x.label]) || '';
      const set = (v) => {
        n.gx_params = n.gx_params || {};
        if (v === '') delete n.gx_params[x.label]; else n.gx_params[x.label] = v;
        if (!Object.keys(n.gx_params).length) delete n.gx_params;
        onEdit(n);
      };
      let ctl;
      if (x.param_type === 'boolean') {
        ctl = el('select', { onchange: (ev) => set(ev.target.value) }, ['', 'true', 'false'].map((o) => el('option', { value: o, text: o || (x.default ? t('gui.nf.default').replace('%s', x.default) : '—') })));
        ctl.value = cur;
      } else {
        const valid = (v) => {
          if (!v || /\{var:/.test(v)) return true;
          if (x.param_type === 'integer' || x.param_type === 'int' || x.param_type === 'float') {
            const f = Number(v);
            if (v.trim() === '' || Number.isNaN(f) || (x.param_type !== 'float' && !Number.isInteger(f))) return false;
            if ((x.min != null && f < x.min) || (x.max != null && f > x.max)) return false;
          }
          return !(x.options && x.options.length && !x.options.includes(v));
        };
        ctl = el('input', { type: 'text', value: cur, placeholder: x.default || '', spellcheck: 'false', oninput: (ev) => {
          const v = ev.target.value.trim();
          ev.target.classList.toggle('bad', !valid(v));
          set(v);
        } });
        ctl.classList.toggle('bad', !valid(cur));
      }
      const range = x.min != null && x.max != null ? x.min + '–' + x.max : x.min != null ? '≥ ' + x.min : x.max != null ? '≤ ' + x.max : '';
      params.append(field(x.label + (x.optional || x.default ? '' : ' *') + '  (' + x.param_type + ')', ctl, [x.annotation || '', range ? t('gui.gxd.range').replace('%s', range) : '', x.options ? t('gui.gxd.range').replace('%s', x.options.join(', ')) : ''].filter(Boolean).join('\n')));
    }
    if (changed) { pruneEdges(); onEdit(n); }
  };
  const load = async (body) => {
    status.className = 'substatus';
    status.textContent = '…';
    let r;
    try { r = await apiJSON('/api/gxwf/inspect', Object.assign({ dir: S.p.dir || '' }, body)); } catch (e) { r = { error: e.message }; }
    if (r.error) { status.className = 'substatus bad'; status.textContent = r.error; return; }
    status.textContent = '';
    if (r.path && r.path !== n.gx_workflow) {
      const d = (S.p.dir || '').replace(/\/$/, '');
      n.gx_workflow = d && r.path.startsWith(d + '/') ? r.path.slice(d.length + 1) : r.path;
      wf.value = n.gx_workflow;
      onEdit(n);
    }
    apply(r);
  };
  wf.addEventListener('change', () => load({ workflow: n.gx_workflow || '' }));
  const urlIn = el('input', { type: 'text', placeholder: t('gui.gx.url_ph'), spellcheck: 'false' });
  const fetchBtn = el('button', { text: t('gui.gx.download'), onclick: () => urlIn.value.trim() && load({ url: urlIn.value.trim() }) });
  const eng = el('select', { onchange: (ev) => {
    if (ev.target.value === 'planemo') { n.gx_engine = 'planemo'; delete n.gx_server; }
    else { delete n.gx_engine; if (ev.target.value === 'https://usegalaxy.it') delete n.gx_server; else n.gx_server = ev.target.value; }
    onEdit(n);
  } });
  (async () => {
    let servers = [];
    try { servers = await apiJSON('/api/galaxy/servers'); } catch (e) { /* senza elenco: solo usegalaxy.it */ }
    if (!servers.length) servers = [{ url: 'https://usegalaxy.it', name: 'UseGalaxy.it' }];
    if (n.gx_server && !servers.some((s) => s.url === n.gx_server)) servers.unshift({ url: n.gx_server, name: n.gx_server });
    for (const s of servers) eng.append(el('option', { value: s.url, text: s.name + (s.has_key ? ' 🔑' : '') }));
    eng.append(el('option', { value: 'planemo', text: t('gui.gx.planemo') }));
    eng.value = n.gx_engine === 'planemo' ? 'planemo' : (n.gx_server || 'https://usegalaxy.it');
  })();
  const checkOut = el('div', { class: 'substatus' });
  checkOut.style.whiteSpace = 'pre-line';
  const check = el('button', { text: t('gui.gx.check'), title: t('gui.gx.check_tip'), onclick: async () => {
    checkOut.className = 'substatus';
    checkOut.textContent = t('gui.gx.checking');
    const connected = (n.gx_inputs || []).filter((_, i) => S.p.edges.some((e) => e.to === n.id + '.' + (i ? 'in' + (i + 1) : 'in')));
    let r;
    try { r = await apiJSON('/api/gxwf/check', { workflow: n.gx_workflow || '', dir: S.p.dir || '', server: n.gx_server || '', engine: n.gx_engine || '', params: n.gx_params || {}, connected }); } catch (e) { r = { error: e.message }; }
    if (r.error) { checkOut.className = 'substatus bad'; checkOut.textContent = r.error; return; }
    checkOut.className = 'substatus' + (r.check.verdict === 'fail' ? ' bad' : '');
    checkOut.textContent = r.text;
  } });
  if (n.gx_workflow) load({ workflow: n.gx_workflow });
  const out = [
    field(t('gui.gx.workflow'), wf, t('gui.gx.workflow_help')),
    field(t('gui.gx.url'), el('div', { class: 'f inline' }, urlIn, fetchBtn), t('gui.gx.url_help')),
    status, info,
    n.gx_workflow ? gxDataBox(n) : el('div', {}),
    el('h4', { text: t('gui.gx.sec_run') }),
    field(t('gui.gx.engine'), eng, t('gui.gx.engine_help')),
    field(t('gui.gx.history'), textInput(n, 'gx_history', { placeholder: t('gui.gx.history_ph') }), t('gui.gx.history_help')),
    check, checkOut, params,
  ];
  const res = S.results[n.id];
  if (res && res.reports) {
    out.push(el('h4', { text: t('gui.nf.sec_reports') }));
    for (const [k, label] of [['invocation', 'gui.gx.rep_invocation'], ['history', 'gui.gx.rep_history'], ['gx_report', 'gui.gx.rep_report'], ['gx_jobs', 'gui.gx.rep_jobs'], ['gx_crate', 'gui.gx.rep_crate'], ['outdir', 'gui.nf.rep_outdir']]) {
      const v = res.reports[k];
      if (!v) continue;
      out.push(field(t(label), /^https?:/.test(v) ? el('a', { href: v, target: '_blank', rel: 'noopener', text: v }) : el('code', { text: v })));
    }
    if (res.reports.gx_jobs) {
      const jobs = el('div', { class: 'substatus' });
      jobs.style.whiteSpace = 'pre-line';
      out.push(el('h4', { text: t('gui.gx.sec_jobs') }), jobs);
      apiJSON('/api/gxwf/jobs', { workflow: res.reports.gx_jobs }).then((r) => {
        jobs.textContent = r.error ? r.error : r.line + '\n\n' + r.compact;
      }).catch(() => {});
    }
  }
  return out;
}

// gxBindInput mette i dati in un nodo Input collegato alla porta del nodo
// Galaxy: riusa quello collegato se serve solo a questo ingresso, altrimenti
// ne crea uno a sinistra.
function gxBindInput(n, i, label, set) {
  const port = n.id + '.' + (i ? 'in' + (i + 1) : 'in');
  const e = S.p.edges.find((x) => x.to === port);
  const up = e ? nodeById(refNode(e.from)) : null;
  if (up && up.type === 'input' && S.p.edges.filter((x) => refNode(x.from) === up.id).length === 1) {
    set(up);
  } else {
    const x = { id: newId('input'), type: 'input', label, pos: [n.pos[0] - W - 70, n.pos[1] + i * 90] };
    set(x);
    S.p.nodes.push(x);
    S.p.edges = S.p.edges.filter((y) => y.to !== port);
    S.p.edges.push({ from: x.id + '.out', to: port });
  }
  onEdit(n);
}

// gxDataBox: dati del workflow (tipo atteso, sorgente, compatibilità, file o
// URL, tipo di dato al caricamento) e casi di test.
function gxDataBox(n) {
  const box = el('div', {});
  const refresh = async () => {
    let r;
    try { r = await apiJSON('/api/gxwf/data', { pipeline: payload(), node: n.id }); } catch (e) { r = { error: e.message }; }
    box.textContent = '';
    if (r.error) return;
    if (!(r.states || []).length && !r.tests) return;
    box.append(el('h4', { text: t('gui.gxd.sec') }));
    if (r.tests && r.tests.length) {
      const sel = el('select', {}, r.tests.map((x, k) => el('option', { value: k, text: (k + 1) + '. ' + (x.doc || '') })));
      const prev = el('div', { class: 'substatus' });
      prev.style.whiteSpace = 'pre-line';
      const show = () => {
        const p = r.tests[+sel.value];
        const lines = (p.inputs || []).map((x) => '• ' + x.label + ': ' + (x.path || (x.items === 1 ? (x.text || '').trim() : t('gui.gxd.n_items').replace('%d', x.items))) + (x.format ? ' (' + x.format + ')' : ''));
        for (const [k, v] of Object.entries(p.params || {})) lines.push('• ' + k + ' = ' + v);
        for (const w of p.warnings || []) lines.push('⚠ ' + w);
        prev.textContent = lines.join('\n');
      };
      sel.onchange = show;
      show();
      const apply = el('button', { text: t('gui.gxd.apply'), onclick: () => {
        const p = r.tests[+sel.value];
        for (const x of p.inputs || []) {
          const i = (n.gx_inputs || []).indexOf(x.label);
          if (i < 0) continue;
          gxBindInput(n, i, x.label, (u) => {
            delete u.path; delete u.text;
            if (x.path) { u.source = 'file'; u.path = x.path; } else { u.source = 'text'; u.text = x.text; }
          });
          if (x.format) { n.gx_formats = n.gx_formats || {}; n.gx_formats[x.label] = x.format; }
        }
        if (p.params && Object.keys(p.params).length) n.gx_params = Object.assign(n.gx_params || {}, p.params);
        onEdit(n);
        renderInspector();
      } });
      box.append(field(t('gui.gxd.tests'), el('div', { class: 'f inline' }, sel, apply), t('gui.gxd.tests_help').replace('%s', r.tests_file || '')), prev);
    }
    for (const st of r.states || []) {
      const i = (n.gx_inputs || []).indexOf(st.label);
      const coll = st.kind === 'collection';
      const lines = [t('gui.gxd.expected').replace('%s', coll ? st.collection_type + (st.expected ? ' · ' + st.expected.join(', ') + (st.expected_from === 'described' ? ' ' + t('cli.gx.described') : st.inferred ? ' ' + t('cli.gx.inferred') : '') : '') : (st.expected ? st.expected.join(', ') + (st.expected_from === 'described' ? ' ' + t('cli.gx.described') : st.inferred ? ' ' + t('cli.gx.inferred') : '') : t('gui.gxd.any')))];
      if (coll) lines.push(t({ list: 'gui.gxd.coll_list', 'list:paired': 'gui.gxd.coll_list_paired', paired: 'gui.gxd.coll_paired' }[st.collection_type] || 'gui.gxd.coll_other'));
      if (st.exts && st.exts.length <= 12) lines.push(t('gui.gxd.exts').replace('%s', st.exts.join(' ')));
      const from = st.from ? t('gui.gxd.from_node').replace('%s', (nodeById(st.from) || {}).label || st.from) : '';
      const d = (S.p.dir || '').replace(/\/$/, '');
      const rel = (p) => (d && p.startsWith(d + '/') ? p.slice(d.length + 1) : p);
      const what = from + (st.sources && st.sources.length ? (coll ? ' ' + t('gui.gxd.n_files').replace('%d', st.sources.length) : ': ' + rel(st.sources[0])) : '');
      let bad = false;
      switch (st.state) {
        case 'none': lines.push(st.optional ? '○ ' + t('gui.gxd.unlinked_opt') : '✗ ' + t('gui.gxd.unlinked')); bad = !st.optional; break;
        case 'content': lines.push('● ' + what + ' ' + t('gui.gxd.content')); break;
        case 'runtime': lines.push('● ' + what + ' ' + t('gui.gxd.runtime')); break;
        case 'not_list': lines.push('✗ ' + what + (st.error ? '\n' + st.error : ' ' + t('gui.gxd.not_list'))); bad = true; break;
        case 'bad': lines.push('⚠ ' + what + '\n' + t('eng.gx.format_bad').replace('%s', st.detected).replace('%s', (st.expected || []).join(', ')) + ' ' + t('eng.gx.format_hint').replace('%s', st.detected)); break;
        case 'convert': lines.push('✓ ' + what + '\n' + t('eng.gx.format_conv')); break;
        default: lines.push('✓ ' + what + (st.types ? ' · ' + st.types.join(', ') : ''));
      }
      const desc = el('div', { class: 'substatus' + (bad ? ' bad' : '') });
      desc.style.whiteSpace = 'pre-line';
      desc.textContent = lines.join('\n');
      const ta = coll ? el('textarea', { rows: 4, spellcheck: 'false', placeholder: t('gui.gxd.urls_ph') }) : el('input', { type: 'text', spellcheck: 'false', placeholder: 'data/file' + ((st.exts || [])[0] || '') + '  ·  https://…' });
      ta.classList.add('mono');
      const set = el('button', { text: t('gui.gxd.apply'), title: t('gui.gxd.url_help'), onclick: () => {
        const v = ta.value.trim();
        if (!v || i < 0) return;
        gxBindInput(n, i, st.label, (u) => {
          delete u.path; delete u.text;
          if (coll || v.includes('://')) { u.source = 'text'; u.text = v + '\n'; } else { u.source = 'file'; u.path = v; }
        });
        refresh();
      } });
      // menu dei tipi noti, ma si può scrivere qualsiasi tipo di Galaxy
      const dl = el('datalist', { id: 'gxdt-' + n.id + '-' + st.port }, [...new Set([...(st.expected || []), ...(r.datatypes || [])])].map((x) => el('option', { value: x })));
      const typ = el('input', { type: 'text', spellcheck: 'false', placeholder: t('common.automatic'), value: st.format || '', onchange: (ev) => {
        const v = ev.target.value.trim();
        n.gx_formats = n.gx_formats || {};
        if (v) n.gx_formats[st.label] = v; else delete n.gx_formats[st.label];
        if (!Object.keys(n.gx_formats).length) delete n.gx_formats;
        onEdit(n);
        refresh();
      } });
      typ.setAttribute('list', dl.id);
      box.append(el('div', { class: 'f' }, el('label', { text: st.port + ' · ' + st.label }), desc),
        field(t('gui.gxd.files') + ' / ' + t('gui.gxd.url'), el('div', { class: 'f inline' }, ta, set), t('gui.gxd.url_help')),
        field(t('gui.gxd.type'), el('div', {}, typ, dl), t('gui.gxd.type_help')));
    }
  };
  refresh();
  return box;
}

// nfcoreFields: pipeline (con il catalogo di nf-co.re), revisione, profili,
// parametri (anche dal modulo dello schema), copia offline e report.
function nfcoreFields(n) {
  const list = el('datalist', { id: 'nf-catalog-' + n.id });
  const revs = el('datalist', { id: 'nf-revs-' + n.id });
  let catalog = [];
  const fillRevs = () => {
    revs.textContent = '';
    const e = catalog.find((c) => 'nf-core/' + c.name === n.nf_pipeline);
    for (const r of (e && e.releases) || []) revs.append(el('option', { value: r }));
  };
  const pipe = textInput(n, 'nf_pipeline', { mono: true, placeholder: 'nf-core/rnaseq', onChange: () => { fillRevs(); onEdit(n); } });
  pipe.setAttribute('list', list.id);
  pipe.addEventListener('focus', async () => {
    if (catalog.length) return;
    try {
      const r = await apiJSON('/api/nfcore/catalog', { query: '' });
      if (r.error) return;
      catalog = r.pipelines || [];
      for (const c of catalog) list.append(el('option', { value: 'nf-core/' + c.name, text: (c.releases && c.releases[0] ? c.releases[0] + ' · ' : '') + c.description }));
      fillRevs();
    } catch (e) { /* catalogo non raggiungibile: si scrive a mano */ }
  });
  const rev = textInput(n, 'nf_revision', { mono: true, placeholder: t('gui.nf.rev_ph') });
  rev.setAttribute('list', revs.id);
  const ta = el('textarea', { spellcheck: 'false', rows: 5, placeholder: 'genome=GRCh38\naligner=star_salmon',
    oninput: (ev) => { n.nf_params = parseNfParams(ev.target.value); onEdit(n); } });
  ta.value = nfParamsText(n.nf_params);
  const form = el('div', {});
  const status = el('div', { class: 'substatus' });
  const loadForm = async () => {
    form.textContent = '';
    status.className = 'substatus';
    status.textContent = t('gui.nf.loading_schema');
    let r;
    try { r = await apiJSON('/api/nfcore/schema', { pipeline: n.nf_pipeline || '', revision: n.nf_revision || '', dir: S.p.dir || '' }); } catch (e) { r = { error: e.message }; }
    if (r.error) { status.className = 'substatus bad'; status.textContent = r.error; return; }
    status.textContent = r.title || '';
    let group = null;
    for (const p of r.params) {
      if (p.hidden && !(n.nf_params && n.nf_params[p.name])) continue;
      if (p.group !== group) { group = p.group; form.append(el('h4', { text: group || t('gui.nf.params') })); }
      const set = (v) => {
        n.nf_params = n.nf_params || {};
        if (v === '') delete n.nf_params[p.name]; else n.nf_params[p.name] = v;
        if (!Object.keys(n.nf_params).length) delete n.nf_params;
        ta.value = nfParamsText(n.nf_params);
        onEdit(n);
      };
      const cur = (n.nf_params && n.nf_params[p.name]) || '';
      let ctl;
      if ((p.enum && p.enum.length) || p.type === 'boolean') {
        const opts = p.type === 'boolean' ? ['true', 'false'] : p.enum;
        ctl = el('select', { onchange: (ev) => set(ev.target.value) },
          [el('option', { value: '', text: p.default ? t('gui.nf.default').replace('%s', p.default) : '—' })].concat(opts.map((o) => el('option', { value: o, text: o }))));
        ctl.value = cur;
      } else {
        ctl = el('input', { type: 'text', value: cur, placeholder: p.default || '', spellcheck: 'false', style: 'font-family: var(--mono)',
          oninput: (ev) => set(ev.target.value.trim()) });
      }
      let help = p.description || '';
      if (p.name === 'input') help += ' ' + t('gui.nf.input_help');
      if (p.name === 'outdir') help += ' ' + t('gui.nf.outdir_help');
      form.append(field(p.name + (p.required ? ' *' : '') + '  (' + (p.format || p.type || 'string') + ')', ctl, help.trim()));
    }
  };
  const cont = el('select', {}, ['none', 'singularity', 'docker'].map((v) => el('option', { value: v, text: v })));
  const dl = el('button', { text: t('gui.nf.download'), title: t('gui.nf.download_tip'), onclick: async () => {
    status.className = 'substatus';
    status.textContent = '…';
    let r;
    try { r = await apiJSON('/api/nfcore/download', { pipeline: n.nf_pipeline || '', revision: n.nf_revision || '', containers: cont.value, dir: S.p.dir || '' }); } catch (e) { r = { error: e.message }; }
    if (r.error) { status.className = 'substatus bad'; status.textContent = r.error; return; }
    status.textContent = t('gui.nf.offline_ok').replace('%s', r.dir);
  } });
  const out = [
    field(t('gui.nf.pipeline'), el('div', {}, pipe, list), t('gui.nf.pipeline_help')),
    el('div', { class: 'f inline' },
      el('div', {}, el('label', { text: t('gui.nf.revision'), title: t('gui.nf.rev_help') }), rev, revs),
      el('div', {}, el('label', { text: t('gui.nf.profile'), title: t('gui.nf.profile_help') }), textInput(n, 'nf_profile', { mono: true, placeholder: 'docker' }))),
    el('h4', { text: t('gui.nf.sec_params') }),
    field(t('gui.nf.params'), ta, t('gui.nf.params_help')),
    el('button', { text: t('gui.nf.params_form'), title: t('gui.nf.params_form_tip'), onclick: loadForm }),
    status, form,
    field(t('gui.nf.args'), Object.assign(argsInput(n), { placeholder: '-stub' }), t('gui.nf.args_help')),
    el('h4', { text: t('gui.nf.sec_offline') }),
    boolBox(n, 'nf_offline', t('gui.nf.offline'), t('gui.nf.offline_tip')),
    field(t('gui.nf.containers'), el('div', { class: 'f inline' }, cont, dl), t('gui.nf.containers_help')),
  ];
  const res = S.results[n.id];
  if (res && res.reports) {
    out.push(el('h4', { text: t('gui.nf.sec_reports') }));
    for (const [k, label] of [['multiqc', 'gui.nf.rep_multiqc'], ['report', 'gui.nf.rep_report'], ['timeline', 'gui.nf.rep_timeline'], ['dag', 'gui.nf.rep_dag'], ['outdir', 'gui.nf.rep_outdir']]) {
      if (res.reports[k]) out.push(field(t(label), el('code', { text: res.reports[k] })));
    }
  }
  return out;
}

// subFields: riferimento della sotto-pipeline (file o modulo), stato e parametri.
function subFields(n) {
  const status = el('div', { class: 'substatus' });
  const params = el('div', {});
  let seq = 0;
  const refresh = async () => {
    const my = ++seq;
    params.textContent = '';
    status.textContent = '';
    if (!n.pipeline || n.pipeline.includes('{var:')) { params.append(setVarsArea(n)); return; }
    let info;
    try { info = await apiJSON('/api/subinfo', { ref: n.pipeline, dir: S.p.dir || '' }); } catch (e) { info = { error: e.message }; }
    if (my !== seq) return;
    if (info.error) { status.className = 'substatus bad'; status.textContent = info.error; params.append(setVarsArea(n)); return; }
    status.className = 'substatus';
    let txt = info.module ? t('gui.module.resolved').replace('%s', refModule(n.pipeline)).replace('%s', info.version || '—')
      : info.version ? t('gui.module.file_version').replace('%s', info.version) : '';
    if (info.description) txt += (txt ? ' — ' : '') + info.description;
    status.textContent = txt;
    if (!info.params.length) { params.append(setVarsArea(n)); return; }
    params.append(el('h3', { text: t('gui.module.params') }));
    for (const v of info.params) params.append(...paramField(n, v));
    const extra = Object.keys(n.set_vars || {}).filter((k) => !info.params.some((v) => v.name === k));
    if (extra.length) {
      params.append(el('div', { class: 'bad', text: t('gui.module.extra').replace('%s', extra.join(', ')) }),
        el('button', { text: t('gui.module.extra_remove'), onclick: () => { for (const k of extra) delete n.set_vars[k]; onEdit(n); refresh(); } }));
    }
  };
  const input = textInput(n, 'pipeline', { mono: true, placeholder: 'altra.pipe.yaml  ·  module:nome@^1.0', onChange: () => { onEdit(n); refresh(); } });
  const pick = el('button', { text: t('gui.module.pick'), title: t('gui.module.pick_tip'), onclick: () => modulesDialog((ref) => { n.pipeline = ref; input.value = ref; onEdit(n); refresh(); }) });
  refresh();
  return [field(t('gui.sub.pipeline'), el('div', { class: 'inline' }, input, pick), t('gui.sub.pipeline_help')), status, params];
}

function refModule(ref) { return ref.replace(/^module:/, '').replace(/@.*$/, ''); }

function setVarsArea(n) {
  const text = Object.keys(n.set_vars || {}).sort().map((k) => k + '=' + n.set_vars[k]).join('\n');
  const ta = el('textarea', { rows: 3, spellcheck: 'false', oninput: (ev) => {
    const m = {};
    for (const l of ev.target.value.split('\n')) {
      const i = l.indexOf('=');
      if (i > 0 && /^[A-Za-z_][A-Za-z0-9_]*$/.test(l.slice(0, i).trim())) m[l.slice(0, i).trim()] = l.slice(i + 1);
    }
    if (Object.keys(m).length) n.set_vars = m; else delete n.set_vars;
    onEdit(n);
  } });
  ta.value = text;
  return field(t('gui.sub.setvars'), ta, t('gui.sub.setvars_help'));
}

function paramField(n, v) {
  const cur = (n.set_vars || {})[v.name] || '';
  const bad = el('div', { class: 'bad' });
  const set = (val) => {
    if (val === '') { if (n.set_vars) { delete n.set_vars[v.name]; if (!Object.keys(n.set_vars).length) delete n.set_vars; } }
    else { n.set_vars = n.set_vars || {}; n.set_vars[v.name] = val; }
    bad.textContent = checkVar(v, val === '' ? undefined : val);
    onEdit(n);
  };
  let ctl;
  if (v.type === 'bool' || v.type === 'choice') {
    const opts = v.type === 'bool' ? ['true', 'false'] : (v.choices || []);
    ctl = el('select', { onchange: (ev) => set(ev.target.value) },
      el('option', { value: '', text: t('gui.module.default') + ' (' + (v.value || '') + ')' }), opts.map((o) => el('option', { value: o, text: o })));
    ctl.value = cur;
  } else {
    ctl = el('input', { type: 'text', value: cur, placeholder: v.value || '', spellcheck: 'false', style: 'font-family:var(--mono)', oninput: (ev) => set(ev.target.value) });
  }
  bad.textContent = checkVar(v, cur === '' ? undefined : cur);
  let help = t('gui.vars.type.' + (v.type || 'string'));
  if (v.desc) help += ' — ' + v.desc;
  return [field(v.name + (v.required ? ' *' : ''), ctl, help), bad];
}

async function modulesDialog(onPick) {
  let data;
  try { data = await apiJSON('/api/modules', { dir: S.p.dir || '' }); } catch (e) { alertModal(t('gui.module.title'), e.message); return; }
  if (!data.modules.length) { alertModal(t('gui.module.title'), t('gui.module.none') + '\n' + data.dirs.join('\n')); return; }
  const byName = {};
  for (const m of data.modules) (byName[m.name] = byName[m.name] || []).push(m);
  const names = Object.keys(byName);
  const list = el('select', { size: Math.min(12, names.length + 1), style: 'width:100%' }, names.map((nm) => el('option', { value: nm, text: nm + '  ' + byName[nm][0].version })));
  const ver = el('select');
  const mode = el('select', {}, [['^', t('gui.module.mode_compatible')], ['=', t('gui.module.mode_exact')], ['*', t('gui.module.mode_latest')]].map(([v, l]) => el('option', { value: v, text: l })));
  const detail = el('pre', { class: 'moddetail' });
  const show = () => {
    const m = (byName[list.value] || [])[ver.selectedIndex] || null;
    if (!m) return;
    let s = m.name + ' ' + m.version + ' — ' + m.title + '\n' + m.path + '\n';
    if (m.description) s += '\n' + m.description + '\n';
    if (m.params.length) s += '\n' + t('cli.module.params') + '\n' + m.params.map((v) => '  ' + v.name + ' (' + t('gui.vars.type.' + (v.type || 'string')) + ')' + (v.required ? ' *' : '') + (v.value ? ' = ' + v.value : '') + (v.desc ? ' — ' + v.desc : '')).join('\n');
    detail.textContent = s;
  };
  list.onchange = () => { ver.textContent = ''; for (const m of byName[list.value]) ver.append(el('option', { text: m.version })); show(); };
  ver.onchange = show;
  list.value = names[0];
  list.onchange();
  const ok = await modal(t('gui.module.title'), [el('div', { class: 'modgrid' }, list,
    el('div', {}, field(t('gui.module.version'), ver), field(t('gui.module.mode'), mode, t('gui.module.mode_help')), detail))], [
    { text: t('common.cancel'), value: () => false },
    { text: t('gui.module.use'), primary: true, value: () => true },
  ]);
  if (!ok) return;
  const m = byName[list.value][ver.selectedIndex];
  onPick('module:' + m.name + (mode.value === '^' ? '@^' + m.version : mode.value === '=' ? '@' + m.version : ''));
}

function moduleSection() {
  return [
    el('h3', { style: 'margin-top:16px', text: t('gui.module.section') }),
    field(t('gui.module.version'), textInput(S.p, 'version', { mono: true, placeholder: '1.0.0', onChange: () => markDirty() }), t('gui.module.version_help')),
    field(t('gui.vars.desc'), textInput(S.p, 'description', { placeholder: t('gui.module.desc_ph'), onChange: () => markDirty() })),
    el('div', { class: 'f', style: 'display:flex; gap:8px; flex-wrap:wrap' },
      el('button', { text: t('gui.module.publish'), title: t('gui.module.publish_tip'), onclick: publishWeb }),
      el('button', { text: t('gui.diff.compare'), title: t('gui.diff.compare_tip'), onclick: diffDialog }),
      el('button', { text: t('gui.git.history'), title: t('gui.git.history_tip'), onclick: gitDialogWeb })),
  ];
}

async function publishWeb() {
  if (!S.path || S.dirty) { alertModal(t('gui.module.publish'), t('gui.module.save_first')); return; }
  let info;
  try { info = await apiJSON('/api/module/publish', { path: S.path, dry: true }); } catch (e) { alertModal(t('gui.module.publish'), e.message); return; }
  const lib = el('select', {}, info.libs.map((l) => el('option', { value: l, text: l })));
  const name = el('input', { type: 'text', value: info.name, spellcheck: 'false' });
  const ver = el('input', { type: 'text', value: info.version, spellcheck: 'false' });
  const ok = await modal(t('gui.module.publish'), [field(t('gui.module.lib'), lib), field(t('common.name'), name), field(t('gui.module.version'), ver),
    el('p', { class: 'help', text: t('gui.module.publish_help') })], [
    { text: t('common.cancel'), value: () => false },
    { text: t('gui.module.publish_ok'), primary: true, value: () => true },
  ]);
  if (!ok) return;
  try {
    const r = await apiJSON('/api/module/publish', { path: S.path, lib: lib.value, name: name.value.trim(), version: ver.value.trim() });
    alertModal(t('gui.module.publish'), r.message);
    setStatus(r.message.split('\n')[0]);
  } catch (e) { alertModal(t('gui.module.publish'), e.message); }
}

async function showDiffWeb(against) {
  let r;
  try { r = await apiJSON('/api/diff', { pipeline: payload(), path: S.path, against }); } catch (e) { alertModal(t('gui.diff.title'), e.message); return; }
  const v = await modal(t('gui.diff.title'), [el('pre', { class: 'diffout', text: r.text })], [
    { text: t('common.close'), value: () => null },
    { text: t('gui.diff.highlight'), primary: true, value: () => 'mark' },
  ]);
  if (v === 'mark') {
    S.diffMarks = r.nodes;
    renderNodes();
    setStatus(t('gui.diff.esc'));
  }
}

async function diffDialog() {
  const btns = [];
  const content = [el('p', { text: t('gui.diff.intro') })];
  const pick = (v) => () => v;
  if (S.path) {
    btns.push({ text: t('gui.diff.saved'), value: pick('saved') });
    btns.push({ text: t('gui.diff.git_head'), value: pick('HEAD') });
    btns.push({ text: t('gui.diff.git_other'), value: pick('git') });
  }
  const other = el('input', { type: 'text', placeholder: t('gui.diff.other_file') + ' (…pipe.yaml)', spellcheck: 'false', style: 'font-family:var(--mono)' });
  content.push(other);
  btns.push({ text: t('gui.diff.other_file'), primary: true, value: () => other.value.trim() ? other.value.trim() : null });
  btns.unshift({ text: t('common.cancel'), value: () => null });
  const v = await modal(t('gui.diff.title'), content, btns);
  if (!v) return;
  if (v === 'git') { gitDialogWeb(); return; }
  showDiffWeb(v);
}

async function gitDialogWeb() {
  if (!S.path) { alertModal(t('gui.git.history'), t('gui.module.save_first')); return; }
  const info = await apiJSON('/api/git/log', { path: S.path });
  if (info.error) { alertModal(t('gui.git.history'), info.error); return; }
  let state = t('gui.git.state').replace('%s', info.branch) + (info.status ? ' · ' + info.status : '') + (S.dirty ? ' · ' + t('gui.git.unsaved') : '');
  if (!info.commits.length) state += '\n' + t('gui.git.no_commits');
  const list = el('select', { size: Math.min(12, Math.max(info.commits.length, 2)), style: 'width:100%; font-family:var(--mono)' },
    info.commits.map((c) => el('option', { value: c.hash, text: c.short + '  ' + c.date + '  ' + c.author + ' — ' + c.subject })));
  const msg = el('input', { type: 'text', placeholder: t('gui.git.message_ph') });
  const v = await modal(t('gui.git.history'), [el('p', { text: state }), list,
    el('div', { class: 'f' }, msg), el('p', { class: 'help', text: t('gui.git.commit_help') })], [
    { text: t('common.close'), value: () => null },
    { text: t('gui.git.compare'), value: () => list.value ? 'cmp' : null },
    { text: t('gui.git.restore'), value: () => list.value ? 'restore' : null },
    { text: t('gui.git.commit'), primary: true, value: () => 'commit' },
  ]);
  const rev = list.value;
  if (v === 'cmp') showDiffWeb(rev);
  else if (v === 'restore') {
    if (S.dirty && !(await confirmModal(t('gui.git.restore'), [el('p', { text: t('gui.unsaved.lost') })]))) return;
    try {
      const r = await apiJSON('/api/git/show', { path: S.path, against: rev });
      const path = S.path;
      loadPipeline(r.pipeline, path);
      S.trusted = false;
      $('#live').checked = false;
      markDirty();
      setStatus(t('gui.git.restored').replace('%s', rev.slice(0, 7)));
    } catch (e) { alertModal(t('gui.git.restore'), e.message); }
  } else if (v === 'commit') {
    if (!msg.value.trim()) { alertModal(t('gui.git.commit'), t('eng.git.no_message')); return; }
    if (S.dirty) { await savePipeline(false); if (S.dirty) return; }
    try {
      const r = await apiJSON('/api/git/commit', { path: S.path, message: msg.value.trim() });
      setStatus(t('cli.git.committed') + ' ' + r.hash);
    } catch (e) { alertModal(t('gui.git.commit'), e.message); }
  }
}

// Spiegazione dell'errore di un nodo e correzioni con un clic (engine/hints.go).
function showHints(n, r) {
  const box = $('#pv-hints');
  if (!r.hints || !r.hints.length) return;
  for (const h of r.hints) {
    const row = el('div', { class: 'errhint' }, el('span', { text: '💡 ' + h.text }));
    if (h.fix) {
      row.append(el('button', { class: 'primary', text: h.label, onclick: () => {
        if (applyFix(n, h.fix, h.arg)) { renderInspector(); onEdit(n); setStatus(h.label + ': ' + (n.label || n.id)); }
      } }));
    }
    box.append(row);
  }
}

function applyFix(n, fix, arg) {
  switch (fix) {
    case 'ok_code': {
      const c = Number(arg);
      n.ok_codes = n.ok_codes && n.ok_codes.length ? n.ok_codes : [0];
      if (!n.ok_codes.includes(c)) n.ok_codes.push(c);
      return true;
    }
    case 'timeout': n.timeout = Number(arg); return true;
    case 'mem_limit': n.mem_limit = Number(arg); return true;
    case 'script_lf': n.code = (n.code || '').replace(/\r\n/g, '\n'); return true;
  }
  return false;
}

// ---------------------------------------------------------------- copia di recupero

// Le modifiche non salvate si copiano ogni 5 secondi nella memoria del browser:
// se la scheda si chiude o il server si ferma, al prossimo avvio si recuperano.
const RECOVERY = 'datapipe.recovery.';

function recoveryKey(path) { return RECOVERY + (path || 'untitled'); }

function autosaveWeb() {
  if (!S.dirty || !S.p) return;
  const p = payload();
  for (const v of p.vars || []) if (v.secret) v.value = ''; // i segreti non si salvano
  try { localStorage.setItem(recoveryKey(S.path), JSON.stringify({ path: S.path, saved: Date.now(), pipeline: p })); } catch (e) { /* memoria del browser non disponibile */ }
}

function clearRecoveryWeb(path) {
  try { localStorage.removeItem(recoveryKey(path)); } catch (e) { /* memoria del browser non disponibile */ }
}

async function offerRecoveryWeb() {
  let items = [];
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i);
      if (!k.startsWith(RECOVERY)) continue;
      try { const v = JSON.parse(localStorage.getItem(k)); if (v && v.pipeline) items.push({ key: k, ...v }); } catch (e) { localStorage.removeItem(k); }
    }
  } catch (e) { return; }
  if (!items.length) return;
  items.sort((a, b) => b.saved - a.saved);
  const fmt = (ms) => new Date(ms).toLocaleString();
  const list = el('select', { size: Math.min(8, items.length + 1), style: 'width:100%' },
    items.map((it, i) => el('option', { value: String(i), text: fmt(it.saved) + '  ·  ' + (it.path || t('gui.recovery.never_saved')) })));
  list.value = '0';
  const v = await modal(t('gui.recovery.title'), [el('p', { text: t('gui.recovery.intro') }), list], [
    { text: t('gui.recovery.discard_all'), value: () => 'all' },
    { text: t('gui.recovery.discard'), value: () => 'one' },
    { text: t('common.cancel'), value: () => null },
    { text: t('gui.recovery.recover'), primary: true, value: () => 'recover' },
  ]);
  const it = items[Number(list.value) || 0];
  if (v === 'all') { for (const x of items) localStorage.removeItem(x.key); return; }
  if (v === 'one') { localStorage.removeItem(it.key); return offerRecoveryWeb(); }
  if (v !== 'recover') return;
  if (S.dirty && !(await confirmModal(t('gui.recovery.title'), [el('p', { text: t('gui.unsaved.lost') })]))) return;
  localStorage.removeItem(it.key);
  loadPipeline(it.pipeline, it.path);
  S.trusted = false;
  $('#live').checked = false;
  markDirty();
  autosaveWeb();
  setStatus(t('gui.status.recovered'));
}

// ---------------------------------------------------------------- tutorial interattivo

// Gli stessi passi dell'interfaccia nativa (gui/tutorial.go): il passo si
// completa da solo; la zona da usare ha una cornice ambra.
const TUT = {
  step: 0, timer: null, card: null,
  zones: {
    palette: () => $('#palette').parentElement, canvas: () => $('#canvas'), inspector: () => $('#inspector'),
    preview: () => $('#preview'), vars: () => $('#vars').parentElement, run: () => $('#btn-run'), save: () => $('#btn-save'),
  },
};

function tutFirst(type) { return S.p.nodes.find((n) => n.type === type); }

const TUT_STEPS = [
  { key: 'welcome', zone: 'canvas' },
  { key: 'input', zone: 'palette', done: () => !!tutFirst('input') },
  { key: 'text', zone: 'inspector', done: () => { const n = tutFirst('input'); return !!n && n.source === 'text' && (n.text || '').trim().includes('\n'); } },
  { key: 'command', zone: 'palette', done: () => {
    const i = tutFirst('input'), c = tutFirst('command');
    return !!i && !!c && S.p.edges.some((e) => e.from.startsWith(i.id + '.') && e.to.startsWith(c.id + '.'));
  } },
  { key: 'grep', zone: 'inspector', done: () => { const c = tutFirst('command'); return !!c && /(^|[\\/])grep(\.exe)?$/.test(c.program || '') && (c.args || []).length > 0; } },
  { key: 'preview', zone: 'preview', done: () => { const c = tutFirst('command'); const r = c && S.results[c.id]; return !!r && r.status === 'ok' && r.out && r.out.size > 0; } },
  { key: 'variable', zone: 'vars', done: () => { const c = tutFirst('command'); return !!c && S.p.vars.length > 0 && (c.args || []).join(' ').includes('{var:'); } },
  { key: 'run', zone: 'run', done: () => { const c = tutFirst('command'); const r = c && S.results[c.id]; return !!r && r.mode === 'full' && r.status === 'ok'; } },
  { key: 'save', zone: 'save', done: () => !!S.path && !S.dirty },
  { key: 'end', zone: '' },
];

async function startTutorial() {
  if (S.dirty && !(await confirmModal(t('gui.tutorial.title'), [el('p', { text: t('gui.tutorial.unsaved') })]))) return;
  const p = emptyPipeline();
  p.nodes = []; p.edges = [];
  p.dir = S.cwd;
  loadPipeline(p, '');
  S.trusted = true;
  $('#live').checked = true;
  TUT.step = 0;
  if (!TUT.card) {
    TUT.card = el('div', { class: 'tutcard', role: 'dialog', 'aria-live': 'polite', onmousedown: (ev) => ev.stopPropagation(), onwheel: (ev) => ev.stopPropagation() });
    $('#canvas').append(TUT.card);
  }
  TUT.card.hidden = false;
  clearInterval(TUT.timer);
  TUT.timer = setInterval(tutCheck, 400);
  tutShow();
}

function stopTutorial() {
  clearInterval(TUT.timer);
  if (TUT.card) TUT.card.hidden = true;
  document.querySelectorAll('.tut-zone').forEach((e) => e.classList.remove('tut-zone'));
}

function tutGo(d) {
  TUT.step += d;
  if (TUT.step >= TUT_STEPS.length) { stopTutorial(); return; }
  if (TUT.step < 0) TUT.step = 0;
  tutShow();
}

function tutShow() {
  const s = TUT_STEPS[TUT.step];
  document.querySelectorAll('.tut-zone').forEach((e) => e.classList.remove('tut-zone'));
  if (s.zone) TUT.zones[s.zone]().classList.add('tut-zone');
  const last = TUT.step === TUT_STEPS.length - 1;
  TUT.card.textContent = '';
  TUT.card.append(
    el('div', { class: 'tuthead' }, el('b', { text: t('web.tut.' + s.key + '.title') }),
      el('span', { class: 'tutcount', text: t('gui.tutorial.count').replace('%d', TUT.step + 1).replace('%d', TUT_STEPS.length) }),
      el('button', { class: 'mini', text: t('gui.tutorial.exit'), onclick: stopTutorial })),
    el('p', { text: t('web.tut.' + s.key + '.text') }),
    el('div', { class: 'tutbtns' },
      el('button', { text: t('gui.tutorial.back'), disabled: TUT.step === 0, onclick: () => tutGo(-1) }),
      el('button', { id: 'tut-next', text: last ? t('gui.tutorial.finish') : t('gui.tutorial.next'), onclick: () => tutGo(1) })));
  tutCheck();
}

function tutCheck() {
  if (!TUT.card || TUT.card.hidden) return;
  const s = TUT_STEPS[TUT.step];
  const b = $('#tut-next');
  if (!b) return;
  const done = !s.done || s.done();
  b.disabled = !done;
  b.classList.toggle('primary', done);
  if (done && s.done && !b.textContent.startsWith('✓')) b.textContent = '✓ ' + t('gui.tutorial.next');
}

async function offerTutorialWeb() {
  try {
    if (localStorage.getItem('datapipe.tutorial.offered')) return;
    localStorage.setItem('datapipe.tutorial.offered', '1');
  } catch (e) { return; }
  if (S.path) return; // si è aperta una pipeline: niente proposta
  if (await confirmModal(t('gui.tutorial.title'), [el('p', { text: t('gui.tutorial.offer') })])) startTutorial();
}

// ---------------------------------------------------------------- accessibilità

// keyboardCanvas: i nodi si usano da tastiera. Tab li raggiunge; Invio o
// spazio seleziona; le frecce spostano il nodo (Maiusc: di più); Pagina
// giù/su passa al nodo successivo o precedente.
function keyboardCanvas(ev) {
  const a = document.activeElement;
  const typing = a && (a.tagName === 'INPUT' || a.tagName === 'TEXTAREA' || a.tagName === 'SELECT' || a.isContentEditable);
  if (typing || $('#modal-root').childElementCount) return false;
  const onNode = a && a.classList && a.classList.contains('node') ? a.dataset.id : null;
  if (!ev.ctrlKey && !ev.metaKey && !ev.altKey) {
    const z = { '+': () => zoomCenter(1.2), '=': () => zoomCenter(1.2), '-': () => zoomCenter(1 / 1.2), '0': fitView }[ev.key];
    if (z) { ev.preventDefault(); z(); return true; }
  }
  if (ev.key === 'PageDown' || ev.key === 'PageUp') {
    const ns = [...S.p.nodes].sort((x, y) => x.pos[0] - y.pos[0] || x.pos[1] - y.pos[1]);
    if (!ns.length) return false;
    const cur = S.sel && S.sel.kind === 'node' ? ns.findIndex((n) => n.id === S.sel.id) : -1;
    const d = ev.key === 'PageDown' ? 1 : -1;
    const i = cur < 0 ? (d > 0 ? 0 : ns.length - 1) : (cur + d + ns.length) % ns.length;
    ev.preventDefault();
    S.kbFocus = ns[i].id;
    select({ kind: 'node', id: ns[i].id });
    setStatus(t('gui.access.selected', ns[i].label || TYPES[ns[i].type].name, TYPES[ns[i].type].name));
    return true;
  }
  if (!onNode) return false;
  if (ev.key === 'Enter' || ev.key === ' ') {
    ev.preventDefault();
    S.kbFocus = onNode;
    select({ kind: 'node', id: onNode });
    return true;
  }
  const step = ev.shiftKey ? 50 : 10;
  const move = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[ev.key];
  if (move) {
    ev.preventDefault();
    const n = nodeById(onNode);
    n.pos = [n.pos[0] + move[0], n.pos[1] + move[1]];
    S.kbFocus = onNode;
    if (!(S.sel && S.sel.kind === 'node' && S.sel.id === onNode)) select({ kind: 'node', id: onNode });
    else render();
    markDirty();
    return true;
  }
  return false;
}

// connectSelect: collega un'uscita del nodo a un ingresso libero di un altro
// nodo, senza trascinare.
function connectSelect(n) {
  const outs = outPorts(n);
  if (!outs.length) return null;
  const taken = new Set(S.p.edges.map((e) => e.to));
  const opts = [];
  for (const m of S.p.nodes) {
    if (m.id === n.id) continue;
    for (const inp of inPorts(m)) {
      if (taken.has(m.id + '.' + inp)) continue;
      for (const out of outs) opts.push([n.id + '.' + out, m.id + '.' + inp, portLabel(out) + ' → ' + (m.label || TYPES[m.type].name) + ' · ' + portLabel(inp)]);
    }
  }
  if (!opts.length) return null;
  const sel = el('select', { onchange: (ev) => {
    const o = opts[Number(ev.target.value)];
    if (!o) return;
    connect(o[0], o[1]);
    renderInspector();
  } }, el('option', { value: '', text: t('gui.access.connect_ph') }), opts.map((o, i) => el('option', { value: String(i), text: o[2] })));
  return field(t('gui.access.connect'), sel, t('gui.access.connect_help'));
}

import { setEvents } from './events.js';

// Décrit un élément par un simple objet. Rien n'est créé dans la page à ce stade.
export function h(tag, attrs, ...children) {
  return { tag, attrs: attrs ?? {}, children };
}

// Ces valeurs changent quand l'utilisateur agit : on les compare à la page, pas à l'ancien objet.
const LIVE = new Set(['value', 'checked', 'selected']);
const SPECIAL = new Set(['key', 'on', 'onMount', 'onUnmount']);

let mounted = []; // onMount à appeler une fois la page à jour

// Aplatit les enfants dans une Map clé -> nœud.
// Sans clé, un enfant est identifié par sa position : null et false gardent la leur,
// donc « condition && h(...) » ne décale pas les éléments suivants.
function normalize(children, path = '', out = new Map()) {
  children.forEach((child, i) => {
    if (Array.isArray(child)) return normalize(child, `${path}${i}/`, out);
    if (child === null || child === undefined || typeof child === 'boolean') return;
    const node = typeof child === 'object' ? child : { text: String(child) };
    const key = node.attrs?.key !== undefined ? `${path}key:${node.attrs.key}` : `${path}${i}`;
    if (out.has(key)) throw new Error(`Clé en double : ${node.attrs.key}`);
    out.set(key, node);
  });
  return out;
}

const classes = (v) => (Array.isArray(v) ? v.filter(Boolean).join(' ') : v);

function setAttr(el, name, value) {
  if (LIVE.has(name)) {
    const next = value ?? (name === 'value' ? '' : false);
    if (el[name] !== next) el[name] = next;
    return;
  }
  if (name === 'class') value = classes(value) || null;
  if (name === 'style' && value && typeof value === 'object') {
    value = Object.entries(value).map(([k, v]) => `${k}:${v}`).join(';');
  }
  if (value === null || value === undefined || value === false) el.removeAttribute(name);
  else {
    const text = value === true ? '' : String(value);
    if (el.getAttribute(name) !== text) el.setAttribute(name, text);
  }
}

function patchAttrs(el, before, after) {
  for (const name of Object.keys(before)) {
    if (!SPECIAL.has(name) && !(name in after)) setAttr(el, name, null);
  }
  for (const name of Object.keys(after)) {
    if (SPECIAL.has(name)) continue;
    if (LIVE.has(name) || before[name] !== after[name]) setAttr(el, name, after[name]);
  }
  if (before.on || after.on) setEvents(el, after.on);
}

function create(node) {
  if (node.text !== undefined) {
    node.el = document.createTextNode(node.text);
    return node.el;
  }
  node.el = document.createElement(node.tag);
  node.kids = patchChildren(node.el, new Map(), node.children);
  patchAttrs(node.el, {}, node.attrs);
  if (node.attrs.onMount) mounted.push(node);
  return node.el;
}

function unmount(node) {
  node.kids?.forEach(unmount);
  node.attrs?.onUnmount?.(node.el);
}

// Réutilise l'élément existant et n'y change que ce qui diffère.
function patch(before, after) {
  if (before === after) return;
  after.el = before.el;
  if (after.text !== undefined) {
    if (before.text !== after.text) after.el.data = after.text;
    return;
  }
  after.kids = patchChildren(after.el, before.kids, after.children);
  patchAttrs(after.el, before.attrs, after.attrs);
}

function patchChildren(parent, before, children) {
  const after = normalize(children);
  // 1. Retirer ce qui a disparu ou changé de balise.
  for (const [key, old] of before) {
    if (after.get(key)?.tag !== old.tag || !after.has(key)) {
      unmount(old);
      old.el.remove();
      before.delete(key);
    }
  }
  // 2. Mettre à jour, créer, et déplacer seulement si la place a changé.
  let cursor = after.size ? parent.firstChild : null;
  for (const [key, node] of after) {
    const old = before.get(key);
    if (old) patch(old, node);
    else create(node);
    if (node.el === cursor) cursor = cursor.nextSibling;
    else parent.insertBefore(node.el, cursor);
  }
  return after;
}

const trees = new WeakMap(); // conteneur -> enfants actuellement affichés

// Affiche un nœud (ou un tableau de nœuds) dans un conteneur.
export function render(view, container) {
  if (!trees.has(container)) container.replaceChildren();
  trees.set(container, patchChildren(container, trees.get(container) ?? new Map(), [view]));
  const ready = mounted;
  mounted = [];
  for (const node of ready) node.attrs.onMount(node.el);
}

// Relie une vue à un store : la page se met à jour quand l'état change.
// Plusieurs set() dans la même action ne provoquent qu'un seul rendu.
export function mount(container, view, store) {
  let queued = false;
  const update = () => {
    queued = false;
    render(view(store.get()), container);
  };
  const stop = store.subscribe(() => {
    if (queued) return;
    queued = true;
    queueMicrotask(update);
  });
  update();
  return () => { stop(); render(null, container); };
}

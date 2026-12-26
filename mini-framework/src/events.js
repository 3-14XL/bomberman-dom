// Événements par délégation, sans aucun addEventListener.
// Un seul point d'écoute par type est posé sur document. Il remonte ensuite
// de l'élément touché vers la racine et appelle les fonctions du registre.

const registry = new WeakMap(); // élément -> { 'click': fn, 'keydown.enter': fn }
const globals = new Map(); // type -> Set de fonctions (voir listen)

// Ces événements ne remontent pas dans le DOM : on les branche sur l'élément lui-même.
const DIRECT = new Set(['blur', 'focus', 'scroll', 'load', 'error', 'mouseenter', 'mouseleave']);

const MODIFIERS = ['ctrl', 'shift', 'alt', 'meta'];
const ALIASES = { esc: 'escape', space: ' ', up: 'arrowup', down: 'arrowdown', left: 'arrowleft', right: 'arrowright' };

const typeOf = (name) => name.split('.', 1)[0];

// 'keydown.ctrl.s' ne correspond qu'à Ctrl + S.
function matches(name, event) {
  const [type, ...parts] = name.split('.');
  if (type !== event.type) return false;
  return parts.every((part) => (MODIFIERS.includes(part)
    ? event[`${part}Key`]
    : event.key?.toLowerCase() === (ALIASES[part] ?? part)));
}

function run(el, event) {
  const handlers = registry.get(el);
  if (!handlers) return;
  for (const name of Object.keys(handlers)) {
    if (matches(name, event)) handlers[name](event, el);
  }
}

function delegate(event) {
  for (let el = event.target; el && el !== document; el = el.parentNode) {
    run(el, event);
    if (event.cancelBubble) return; // un handler a appelé stopPropagation()
  }
}

function check(type, target) {
  if (!(`on${type}` in target)) throw new Error(`Événement inconnu : "${type}"`);
}

// Utilisé par dom.js : remplace les événements d'un élément.
export function setEvents(el, next = {}) {
  const previous = registry.get(el) ?? {};
  for (const name of Object.keys(previous)) {
    const type = typeOf(name);
    if (DIRECT.has(type)) el[`on${type}`] = null;
  }
  for (const name of Object.keys(next)) {
    const type = typeOf(name);
    check(type, el);
    if (DIRECT.has(type)) el[`on${type}`] = (event) => run(el, event);
    else document[`on${type}`] = delegate;
  }
  registry.set(el, next);
}

// Écoute au niveau de la page : listen('keydown.esc', fn), listen('scroll', fn)...
// Renvoie une fonction qui arrête l'écoute.
export function listen(name, fn) {
  const type = typeOf(name);
  check(type, window);
  if (!globals.has(type)) {
    globals.set(type, new Set());
    window[`on${type}`] = (event) => {
      for (const entry of [...globals.get(type)]) if (matches(entry.name, event)) entry.fn(event);
    };
  }
  const entry = { name, fn };
  globals.get(type).add(entry);
  return () => globals.get(type).delete(entry);
}

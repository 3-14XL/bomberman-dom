import { listen } from './events.js';

// '/salle/:id' et '/salle/42' donnent { id: '42' } ; null si ça ne correspond pas.
function match(pattern, path) {
  const a = pattern.split('/').filter(Boolean);
  const b = path.split('/').filter(Boolean);
  if (a.length !== b.length) return null;
  const params = {};
  for (let i = 0; i < a.length; i++) {
    if (a[i][0] === ':') {
      try { params[a[i].slice(1)] = decodeURIComponent(b[i]); } catch { return null; }
    } else if (a[i] !== b[i]) return null;
  }
  return params;
}

// Garde store.get().route synchronisé avec l'URL (#/chemin).
// La route '*' sert quand aucune autre ne correspond.
export function createRouter(store, routes) {
  function sync() {
    const path = location.hash.slice(1) || '/';
    for (const [pattern, name] of Object.entries(routes)) {
      const params = pattern === '*' ? null : match(pattern, path);
      if (params) return store.set({ route: { name, path, params } });
    }
    store.set({ route: { name: routes['*'] ?? null, path, params: {} } });
  }
  const stop = listen('hashchange', sync);
  sync();
  return { stop, navigate: (path) => { location.hash = path; } };
}

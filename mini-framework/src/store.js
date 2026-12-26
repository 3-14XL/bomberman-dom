// État global : un seul objet, lisible partout, modifié uniquement par set().
export function createStore(initial = {}) {
  let state = Object.freeze({ ...initial });
  const subscribers = new Set();

  return {
    get: () => state,

    // set({ a: 1 }) ou set((state) => ({ a: state.a + 1 }))
    set(change) {
      const patch = typeof change === 'function' ? change(state) : change;
      const changed = Object.keys(patch ?? {}).some((k) => !Object.is(state[k], patch[k]));
      if (!changed) return;
      state = Object.freeze({ ...state, ...patch });
      for (const fn of [...subscribers]) fn(state);
    },

    // Renvoie une fonction qui annule l'abonnement.
    subscribe(fn) {
      subscribers.add(fn);
      return () => subscribers.delete(fn);
    },
  };
}

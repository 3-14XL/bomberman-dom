import { listen } from '/mini-framework/src/index.js';

// On reconnaît la lettre tapée : ZQSD et WASD marchent, quelle que soit la disposition du clavier.
const DIRS = {
  arrowup: 'up', arrowdown: 'down', arrowleft: 'left', arrowright: 'right',
  z: 'up', w: 'up', s: 'down', q: 'left', a: 'left', d: 'right',
};

export function listenKeys({ onDir, onBomb }) {
  const held = new Map(); // touche physique -> direction ; la dernière enfoncée gagne
  let last = '';
  const update = () => {
    const d = [...held.values()].pop() ?? '';
    if (d !== last) onDir(last = d);
  };

  listen('keydown', (e) => {
    if (e.target.matches?.('input, select') || e.ctrlKey || e.metaKey || e.altKey) return; // chat ou raccourci du navigateur
    const dir = DIRS[e.key.toLowerCase()];
    if (dir) {
      e.preventDefault();
      if (!held.has(e.code)) held.set(e.code, dir);
      update();
    } else if (e.code === 'Space' && !e.target.matches?.('button')) {
      e.preventDefault();
      if (!e.repeat) onBomb();
    }
  });
  listen('keyup', (e) => {
    held.delete(e.code);
    update();
  });
  listen('blur', () => { held.clear(); update(); }); // la fenêtre perd le focus
}

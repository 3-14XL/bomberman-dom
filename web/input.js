import { listen } from '/mini-framework/src/index.js';

// Codes physiques des touches : KeyW/KeyA correspondent à Z/Q sur un clavier AZERTY.
const DIRS = {
  ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right',
  KeyW: 'up', KeyS: 'down', KeyA: 'left', KeyD: 'right',
};

export function listenKeys({ onDir, onBomb }) {
  const held = []; // la dernière touche enfoncée gagne
  let last = '';
  const update = () => {
    const d = held.length ? DIRS[held[held.length - 1]] : '';
    if (d !== last) onDir(last = d);
  };

  listen('keydown', (e) => {
    if (e.target.matches?.('input, button')) return; // on écrit dans le chat ou on active un bouton
    if (DIRS[e.code]) {
      e.preventDefault();
      if (!held.includes(e.code)) held.push(e.code);
      update();
    } else if (e.code === 'Space') {
      e.preventDefault();
      if (!e.repeat) onBomb();
    }
  });
  listen('keyup', (e) => {
    const i = held.indexOf(e.code);
    if (i >= 0) held.splice(i, 1);
    update();
  });
  listen('blur', () => { held.length = 0; update(); }); // la fenêtre perd le focus
}

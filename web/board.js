// Plateau de jeu : seul endroit qui touche au DOM à chaque image.
// Volontairement hors du mini-framework : pas de diff à 60 fps, juste des transform.
const TILE_CLASS = { '.': 'floor', '#': 'wall', x: 'block', '*': 'block burning', b: 'item bomb-up', f: 'item range-up', s: 'item speed-up',
  h: 'item heal', k: 'item kick-up', t: 'item throw-up' };
const DELAY = 2; // retard d'affichage, en ticks, qui absorbe les irrégularités du réseau

// Chargées d'avance : sinon la première explosion s'afficherait en retard.
const preload = ['flame', 'bomb', 'bomb-hot', 'debris', 'item-bomb', 'item-range', 'item-speed',
  'item-heal', 'item-kick', 'item-throw'].map((name) => {
  const img = new Image();
  img.src = `img/${name}.png`;
  return img;
});

const div = (cls) => { const d = document.createElement('div'); d.className = cls; return d; };

export function createBoard(root, { w, h, rate, tiles, nicks, robots, you }) {
  // Plus grande case qui laisse tout le plateau visible sous le logo et le bandeau des joueurs.
  // Le bandeau prend la largeur du plateau et peut se replier : on remesure jusqu'à ce que ça tienne.
  scrollTo(0, 0);
  let size = Math.min(56, Math.floor((innerWidth - 24) / w));
  for (; size > 24; size--) {
    root.style.width = `${w * size}px`;
    if (root.getBoundingClientRect().top + h * size <= innerHeight - 12) break;
  }
  root.style.setProperty('--t', `${size}px`);
  root.style.width = `${w * size}px`;
  root.style.height = `${h * size}px`;

  // Pour ce qui bouge : les joueurs, et les bombes poussées ou lancées (will-change dans le CSS).
  const move = (node, x, y) => { node.style.transform = `translate(${x * size}px, ${y * size}px)`; };

  // Le reste est posé une fois avec left/top et partage le calque du plateau.
  const put = (node, x, y) => { node.style.left = `${x * size}px`; node.style.top = `${y * size}px`; };
  const placeIndex = (node, i) => put(node, i % w, Math.floor(i / w));

  const cells = [...tiles].map((t, i) => {
    const n = div(`tile ${TILE_CLASS[t]}`);
    placeIndex(n, i);
    root.append(n);
    return n;
  });

  const flames = cells.map((_, i) => { // créées une fois, puis montrées ou cachées
    const n = div('flame');
    placeIndex(n, i);
    root.append(n);
    return n;
  });

  const players = nicks.map((nick, i) => {
    const n = div(`player r${robots[i]}${i === you ? ' me' : ''}`);
    const body = div('body');
    body.append(div('sheet')); // planche d'images du personnage, animée par le CSS
    const tag = div('tag');
    tag.textContent = nick;
    n.append(body, tag);
    root.append(n);
    return { n, cls: '', lives: 0, hitUntil: 0 };
  });

  const bombs = new Map();
  let burning = new Set();
  const shapes = []; // dessin de flamme actuel de chaque case

  const fps = div('fps');
  fps.textContent = 'FPS: …';
  root.append(fps);

  const buffer = [];
  let offset = Infinity; // écart horloge locale / horloge serveur
  const tickMs = 1000 / rate;

  function push(state) {
    offset = Math.min(offset, performance.now() - state.tick * tickMs);
    buffer.push(state);
  }

  // La caisse vole en débris dans le sens de la flamme, donc à l'opposé de la bombe.
  // Une seule animation, dessinée vers la droite puis tournée ; elle se retire d'elle-même.
  function blowUp(i, dir) {
    const n = div(`debris to-${dir}`);
    n.append(div('strip'));
    placeIndex(n, i);
    n.onanimationend = () => n.remove();
    root.append(n);
  }

  // Au sol, .bomb suit la case ; .shell, à l'intérieur, monte de z pendant un lancer.
  function drawBomb(view, x, y, z) {
    const at = `${x} ${y} ${z}`;
    if (view.at === at) return; // bombe immobile : aucune écriture
    view.at = at;
    move(view.n, x, y);
    view.shell.style.translate = z ? `0 ${-z * size}px` : '';
  }

  // Changements ponctuels : appliqués une fois, quand leur tick est affiché.
  function apply(s) {
    for (const { i, t, d, o, f } of s.tiles) {
      cells[i].className = `tile ${TILE_CLASS[t]}${o ? ' old' : ''}${f ? ' dropped' : ''}`; // old : bonus qui va disparaître
      if (f) { // bonus relâché : il vole depuis la case du robot éliminé
        cells[i].style.setProperty('--dx', `${(f % w - i % w) * size}px`);
        cells[i].style.setProperty('--dy', `${(Math.floor(f / w) - Math.floor(i / w)) * size}px`);
      }
      if (d) blowUp(i, d);
    }

    const now = new Set(s.flames);
    for (const i of burning) if (!now.has(i)) flames[i].classList.remove('on');
    for (const i of now) {
      if (!burning.has(i)) flames[i].classList.add('on');
      // Choisit parmi 16 dessins selon les cases voisines en feu : 1 haut, 2 droite, 4 bas, 8 gauche.
      const shape = now.has(i - w) + 2 * now.has(i + 1) + 4 * now.has(i + w) + 8 * now.has(i - 1);
      if (shapes[i] !== shape) flames[i].style.backgroundPositionX = `${(shapes[i] = shape) / 15 * 100}%`;
    }
    burning = now;

    const alive = new Set();
    for (const b of s.bombs) {
      alive.add(b.id);
      let view = bombs.get(b.id);
      if (!view) {
        view = { n: div('bomb'), shell: div('shell'), at: '' };
        view.n.append(view.shell);
        root.append(view.n);
        bombs.set(b.id, view);
      }
      drawBomb(view, b.x, b.y, b.z);
      // Clignote en rouge pendant la dernière seconde, puis gonfle juste avant d'exploser.
      const cls = `bomb${b.fuse <= rate ? ' hot' : ''}${b.fuse <= rate * 0.3 ? ' boom' : ''}${b.roll ? ' roll' : ''}${b.z > 0 ? ' air' : ''}`;
      if (view.n.className !== cls) view.n.className = cls;
    }
    for (const [id, view] of bombs) if (!alive.has(id)) { view.n.remove(); bombs.delete(id); }

    for (const p of s.players) {
      const view = players[p.id];
      if (p.lives < view.lives) view.hitUntil = s.tick + rate; // une vie perdue : pose « touché » pendant 1 s
      view.lives = p.lives;
      const cls = `player r${robots[p.id]} ${p.dir}${p.id === you ? ' me' : ''}${p.mv ? ' walk' : ''}${p.safe ? ' safe' : ''}${s.tick < view.hitUntil ? ' hit' : ''}${p.stun ? ' stun' : ''}${p.act ? ` ${p.act}` : ''}${p.lives ? '' : ' dead'}`;
      if (view.cls !== cls) view.n.className = view.cls = cls;
    }
  }

  let raf = 0;
  let prev = null;
  let frames = 0, since = performance.now();

  function frame(now) {
    raf = requestAnimationFrame(frame);
    measure(now);
    const t = (now - offset) / tickMs - DELAY;
    while (buffer.length && buffer[0].tick <= t) apply(prev = buffer.shift());
    if (!prev) {
      if (buffer.length) prev = buffer[0];
      else return;
    }
    const next = buffer[0] ?? prev;
    const span = next.tick - prev.tick;
    const k = span > 0 ? Math.min(1, Math.max(0, (t - prev.tick) / span)) : 0;
    prev.players.forEach((a, i) => {
      if (!a.lives) return;
      const b = next.players[i];
      move(players[i].n, a.x + (b.x - a.x) * k, a.y + (b.y - a.y) * k);
    });
    for (const a of prev.bombs) {
      if (!a.roll && !a.z) continue;
      const view = bombs.get(a.id);
      const b = next.bombs.find((n) => n.id === a.id) ?? a;
      if (view) drawBomb(view, a.x + (b.x - a.x) * k, a.y + (b.y - a.y) * k, a.z + (b.z - a.z) * k);
    }
  }

  // Nombre d'images réellement affichées pendant la dernière seconde.
  function measure(now) {
    frames++;
    if (now - since < 1000) return;
    fps.textContent = `FPS: ${Math.round(frames * 1000 / (now - since))}`;
    frames = 0;
    since = now;
  }

  raf = requestAnimationFrame(frame);
  return { push, destroy() { cancelAnimationFrame(raf); root.replaceChildren(); } };
}

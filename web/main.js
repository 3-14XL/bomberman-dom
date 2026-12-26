// Relie le réseau, l'état global et le plateau.
import { mount, createStore } from '/mini-framework/src/index.js';
import { App, listenChatKeys, listenHomeKey, nextRobot } from './ui.js';
import { createBoard } from './board.js';
import { listenKeys } from './input.js';

const store = createStore({
  page: 'home', // home, nick, lobby, game ou offline
  leaving: false, // transition entre l'accueil et le choix du pseudo
  error: '',
  lobby: null, // { phase, left, nicks, robots, max }
  me: '', // mon pseudo, une fois accepté par le serveur
  nicks: [],
  robots: [], // robot de chaque joueur
  you: -1,
  hud: [], // une ligne de texte par joueur
  skills: '', // pouvoirs par joueur : k (pied) et t (lancer), par exemple « k- -t »
  end: '', // message de fin de partie
  chat: [], // { id, from, text }
});

const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
const send = (msg) => ws.readyState === WebSocket.OPEN && ws.send(JSON.stringify(msg));

let startInfo = null;
let board = null;
let nextChatId = 0;

const TRANSITION = matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 800; // ms, au pic de l'éclair

const actions = {
  start: () => {
    if (store.get().page !== 'home' || store.get().leaving) return;
    store.set({ leaving: true });
    setTimeout(() => {
      if (store.get().page === 'home') store.set({ page: 'nick', leaving: false });
    }, TRANSITION);
  },
  join: (nick) => { store.set({ error: '' }); send({ t: 'join', nick }); },
  chat: (text) => send({ t: 'chat', text }),
  robot: (n) => send({ t: 'robot', n }),
  boardReady: (el) => { board = createBoard(el, startInfo); },
  boardGone: () => { board?.destroy(); board = null; },
};

const describe = (p) => (p.lives
  ? `${'♥'.repeat(p.lives)}  bombes ${p.bombs}  portée ${p.range}  vitesse ${p.speed}`
  : 'éliminé');

// Un message du serveur = une modification de l'état.
const handlers = {
  joined(m) { store.set({ me: m.nick }); },
  error(m) { store.set({ error: m.text }); },
  chat({ from, text }) {
    store.set((s) => ({ chat: [...s.chat, { id: nextChatId++, from, text }].slice(-100) }));
  },
  lobby(m) { if (store.get().me) store.set({ page: 'lobby', lobby: m }); },
  start(m) {
    startInfo = m;
    store.set({ page: 'game', nicks: m.nicks, robots: m.robots, you: m.you, end: '', hud: m.nicks.map(() => ''), skills: '' });
  },
  state(m) {
    if (!board) return;
    board.push(m); // 30 fois par seconde : directement au plateau, sans rendu du framework
    const hud = m.players.map(describe);
    const skills = m.players.map((p) => (p.kick ? 'k' : '-') + (p.throw ? 't' : '-')).join(' ');
    if (hud.join() !== store.get().hud.join() || skills !== store.get().skills) store.set({ hud, skills });
  },
  end(m) {
    if (board) store.set((s) => ({ end: m.winner < 0 ? 'Égalité !' : `${s.nicks[m.winner]} gagne !` }));
  },
};

ws.onmessage = (e) => { const m = JSON.parse(e.data); handlers[m.t]?.(m); };
ws.onclose = () => store.set({ page: 'offline' });

// Au clavier, se déplacer dans la grille choisit directement le robot.
function moveRobot(dir) {
  const { lobby, me } = store.get();
  const mine = lobby.nicks.indexOf(me);
  const current = lobby.robots[mine];
  const next = nextRobot(current, dir, lobby.robots.filter((_, i) => i !== mine));
  if (next !== current) actions.robot(next);
  // Si un bouton de la grille avait le focus, il suit la sélection.
  const focused = document.activeElement?.closest('.robots');
  if (focused) focused.children[next].focus();
}

listenKeys({
  onDir: (d) => {
    if (board) send({ t: 'dir', d });
    else if (d && store.get().page === 'lobby') moveRobot(d);
  },
  onBomb: () => board && send({ t: 'bomb' }),
});

listenChatKeys();
listenHomeKey(actions.start);
mount(document.getElementById('app'), (state) => App(state, actions), store);

// Relie le réseau, l'état global et le plateau.
import { mount, createStore } from '/mini-framework/src/index.js';
import { App, listenChatKeys, listenHomeKey, humanRobots, nextRobot, viewOf } from './ui.js';
import { createBoard } from './board.js';
import { listenKeys } from './input.js';

const store = createStore({
  page: 'home', // home, nick, lobby, game ou offline
  leaving: false, // transition entre l'accueil et le choix du pseudo
  error: '',
  lobby: null, // { phase, left, nicks, robots, ready, bots, levels, host, size }
  editSize: false, // le premier joueur modifie la taille de la salle
  me: '', // mon pseudo, une fois accepté par le serveur
  nicks: [],
  robots: [], // robot de chaque joueur
  you: -1,
  hud: [], // une ligne de texte par joueur
  skills: '', // pouvoirs par joueur : k (pied) et t (lancer), par exemple « k- -t »
  end: null, // fin de partie : { nick, robot }, ou {} en cas d'égalité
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
  ready: (yes) => send({ t: 'ready', n: yes ? 1 : 0 }),
  size: (n) => { send({ t: 'size', n }); store.set({ editSize: false }); },
  addBot: () => send({ t: 'addbot' }),
  botLevel: (nick, n) => send({ t: 'level', nick, n }),
  removeBot: (nick) => send({ t: 'delbot', nick }),
  editSize: () => store.set({ editSize: true }),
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
    store.set({ page: 'game', editSize: false, nicks: m.nicks, robots: m.robots, you: m.you, end: null, hud: m.nicks.map(() => ''), skills: '' });
  },
  state(m) {
    if (!board) return;
    board.push(m); // 30 fois par seconde : directement au plateau, sans rendu du framework
    const hud = m.players.map(describe);
    const skills = m.players.map((p) => (p.kick ? 'k' : '-') + (p.throw ? 't' : '-')).join(' ');
    if (hud.join() !== store.get().hud.join() || skills !== store.get().skills) store.set({ hud, skills });
  },
  end(m) {
    if (board) store.set((s) => ({ end: m.winner < 0 ? {} : { nick: s.nicks[m.winner], robot: s.robots[m.winner] } }));
  },
};

ws.onmessage = (e) => { const m = JSON.parse(e.data); handlers[m.t]?.(m); };
ws.onclose = () => store.set({ page: 'offline' });

// Au clavier, se déplacer dans la grille choisit directement le robot.
function moveRobot(dir) {
  const { lobby, me } = store.get();
  const mine = lobby.nicks.indexOf(me);
  if (lobby.ready[mine]) return; // robot validé
  const current = lobby.robots[mine];
  const next = nextRobot(current, dir, humanRobots(lobby).filter((r) => r !== current));
  if (next !== current) actions.robot(next);
  // Si un bouton de la grille avait le focus, il suit la sélection.
  const focused = document.activeElement?.closest('.robots');
  if (focused) focused.children[next].focus();
}

// Écran du nombre de joueurs : les flèches passent d'un bouton à l'autre.
function moveFocus(dir) {
  const buttons = [...document.querySelectorAll('.sizes button:enabled')];
  const step = dir === 'right' || dir === 'down' ? 1 : -1;
  const i = Math.max(0, buttons.indexOf(document.activeElement));
  buttons[(i + step + buttons.length) % buttons.length]?.focus();
}

listenKeys({
  onDir: (d) => {
    if (board) send({ t: 'dir', d });
    else if (d && viewOf(store.get()) === 'lobby') moveRobot(d);
    else if (d && viewOf(store.get()) === 'size') moveFocus(d);
  },
  onBomb: () => {
    if (board) return send({ t: 'bomb' });
    const { lobby, me } = store.get();
    if (viewOf(store.get()) === 'lobby') actions.ready(!lobby.ready[lobby.nicks.indexOf(me)]);
  },
});

listenChatKeys();
listenHomeKey(actions.start);
mount(document.getElementById('app'), (state) => App(state, actions), store);

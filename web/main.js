// Relie le réseau, l'état global et le plateau.
import { mount, createStore } from '/mini-framework/src/index.js';
import { App, listenChatKeys } from './ui.js';
import { createBoard } from './board.js';
import { listenKeys } from './input.js';

const store = createStore({
  page: 'nick', // nick, lobby, game ou offline
  error: '',
  lobby: null, // { phase, left, nicks, robots, max }
  me: '', // mon pseudo, une fois accepté par le serveur
  nicks: [],
  robots: [], // robot de chaque joueur
  you: -1,
  hud: [], // une ligne de texte par joueur
  end: '', // message de fin de partie
  chat: [], // { id, from, text }
});

const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
const send = (msg) => ws.readyState === WebSocket.OPEN && ws.send(JSON.stringify(msg));

let startInfo = null;
let board = null;
let nextChatId = 0;

const actions = {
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
    store.set({ page: 'game', nicks: m.nicks, robots: m.robots, you: m.you, end: '', hud: m.nicks.map(() => '') });
  },
  state(m) {
    if (!board) return;
    board.push(m); // 30 fois par seconde : directement au plateau, sans rendu du framework
    const hud = m.players.map(describe);
    if (hud.join() !== store.get().hud.join()) store.set({ hud });
  },
  end(m) {
    if (board) store.set((s) => ({ end: m.winner < 0 ? 'Égalité !' : `${s.nicks[m.winner]} gagne !` }));
  },
};

ws.onmessage = (e) => { const m = JSON.parse(e.data); handlers[m.t]?.(m); };
ws.onclose = () => store.set({ page: 'offline' });

listenKeys({
  onDir: (d) => board && send({ t: 'dir', d }),
  onBomb: () => board && send({ t: 'bomb' }),
});

listenChatKeys();
mount(document.getElementById('app'), (state) => App(state, actions), store);

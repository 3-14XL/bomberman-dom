// Relie le réseau, l'état global et le plateau.
import { mount, createStore, listen } from '/mini-framework/src/index.js';
import { App, isLocked, listenChatKeys, listenHomeKey, humanRobots, nextRobot, robotOf, viewOf } from './ui.js';
import { createBoard } from './board.js';
import { listenKeys } from './input.js';

const store = createStore({
  page: 'home', // home, nick, menu, lobby, game ou offline
  leaving: false, // transition entre l'accueil et le choix du pseudo
  error: '',
  rooms: [], // parties publiques à rejoindre : { code, host, count, size }
  lobby: null, // { phase, left, code, public, nicks, robots, ready, times, bots, levels, host, size }
  copied: '', // message affiché après un clic sur le code de la partie
  waited: 0, // partie publique : secondes d'attente depuis ma validation
  editSize: false, // le premier joueur est revenu au nombre de joueurs
  quitting: '', // « Êtes-vous sûr de vouloir quitter ? » est affiché ; page où aller ensuite : menu ou home
  me: '', // mon pseudo, une fois accepté par le serveur
  nicks: [],
  away: [], // joueurs déconnectés, remplacés par une IA
  notice: '', // annonce passagère : déconnexion ou retour d'un joueur
  replaced: false, // la partie continue dans un autre onglet
  robots: [], // robot de chaque joueur
  you: -1,
  hud: [], // une ligne de texte par joueur
  skills: '', // pouvoirs par joueur : k (pied) et t (lancer), par exemple « k- -t »
  end: null, // fin de partie : { nick, robot }, ou {} en cas d'égalité
  chat: [], // { id, from, robot, text }
});

let ws = null;
let lastMessage = 0; // heure du dernier message reçu
const send = (msg) => ws?.readyState === WebSocket.OPEN && ws.send(JSON.stringify(msg));

// Le serveur donne à chaque joueur un jeton secret, qui permet de reprendre sa place après une coupure.
// Le navigateur garde les derniers : ils servent encore si l'onglet a été fermé.
let token = '';
const savedTokens = () => {
  try { return JSON.parse(localStorage.getItem('explode-tokens')) ?? []; } catch { return []; }
};
function saveToken(t) {
  token = t;
  try {
    localStorage.setItem('explode-tokens', JSON.stringify([t, ...savedTokens().filter((x) => x !== t)].slice(0, 8)));
  } catch { /* stockage refusé : on pourra revenir tant que l'onglet reste ouvert */ }
}

let startInfo = null;
let board = null;
let nextChatId = 0;

const TRANSITION = matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 800; // ms, au pic de l'éclair

let afterLeave = 'menu'; // page affichée une fois la partie quittée
let copiedTimer = 0;
let noticeTimer = 0;

// Le presse-papiers moderne n'existe qu'en https ou sur localhost. Ailleurs (partie en réseau local),
// on passe par l'ancienne méthode : copier un champ sélectionné.
async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    const field = document.createElement('textarea');
    field.value = text;
    field.style.cssText = 'position:fixed;opacity:0';
    document.body.append(field);
    field.select();
    const done = document.execCommand('copy');
    field.remove();
    return done;
  }
}

const actions = {
  start: () => {
    if (store.get().page !== 'home' || store.get().leaving) return;
    store.set({ leaving: true });
    setTimeout(() => {
      if (store.get().page === 'home') store.set({ page: 'nick', leaving: false });
    }, TRANSITION);
  },
  join: (nick) => { store.set({ error: '' }); send({ t: 'join', nick }); },
  create: (isPublic) => { store.set({ error: '' }); send({ t: 'create', n: isPublic ? 1 : 0 }); },
  enter: (code) => { store.set({ error: '' }); send({ t: 'enter', text: code }); },
  askQuit: (next) => store.set({ quitting: next }),
  stay: () => store.set({ quitting: '' }),
  leave: () => {
    afterLeave = store.get().quitting || 'menu';
    store.set({ quitting: '' });
    send({ t: 'leave' }); // le serveur répond « menu »
  },
  goHome: () => {
    if (['lobby', 'game'].includes(store.get().page)) actions.askQuit('home');
    else store.set({ page: 'home', error: '' });
  },
  chat: (text) => send({ t: 'chat', text }),
  copyCode: async () => {
    const done = await copyText(store.get().lobby.code);
    store.set({ copied: done ? 'Copié ✓' : 'Copie impossible' });
    clearTimeout(copiedTimer);
    copiedTimer = setTimeout(() => store.set({ copied: '' }), 1500);
  },
  robot: (n) => send({ t: 'robot', n }),
  ready: (yes) => send({ t: 'ready', n: yes ? 1 : 0 }),
  size: (n) => { send({ t: 'size', n }); store.set({ editSize: false }); },
  addBot: () => send({ t: 'addbot' }),
  botLevel: (nick, n) => send({ t: 'level', nick, n }),
  removeBot: (nick) => send({ t: 'delbot', nick }),
  // Pages : pseudo, menu, nombre de joueurs (premier joueur seulement), salle d'attente.
  back: () => {
    const { lobby, me } = store.get();
    const page = viewOf(store.get());
    if (page === 'menu') store.set({ page: 'nick', error: '' });
    else if (page === 'lobby' && lobby.host === me) store.set({ editSize: true });
    else if (lobby.size) actions.askQuit('menu'); // ce retour fait quitter une partie déjà prête
    else actions.leave();
  },
  boardReady: (el) => { board = createBoard(el, startInfo); },
  boardGone: () => { board?.destroy(); board = null; },
};

const describe = (p) => (p.lives
  ? `${'♥'.repeat(p.lives)}  bombes ${p.bombs}  portée ${p.range}  vitesse ${p.speed}`
  : 'éliminé');

// Chrono d'attente : il part quand je valide mon robot, s'arrête quand la salle est complète et revient
// à zéro si j'annule. On compare des heures : un onglet en arrière-plan ralentit les minuteries.
const clock = { timer: 0, since: 0, before: 0 }; // before : ms déjà comptées avant le dernier départ
function runClock({ nicks, ready, size }) {
  const mine = ready[nicks.indexOf(store.get().me)];
  const running = mine && nicks.length < size;
  const tick = () => store.set({ waited: Math.floor((clock.before + Date.now() - clock.since) / 1000) });

  if (running && !clock.timer) {
    clock.since = Date.now();
    clock.timer = setInterval(tick, 200);
  } else if (!running && clock.timer) {
    tick();
    stopClock();
  }
  if (!mine) resetClock();
}
function stopClock() {
  clearInterval(clock.timer);
  clock.timer = 0;
  clock.before += Date.now() - clock.since;
}
function resetClock() {
  clearInterval(clock.timer);
  clock.timer = clock.before = 0;
  if (store.get().waited) store.set({ waited: 0 });
}

// Un message du serveur = une modification de l'état.
const handlers = {
  joined(m) { saveToken(m.token); store.set({ me: m.nick }); },
  // Place retrouvée. « start » suit aussitôt, ou « lobby » si la partie vient de finir.
  resumed(m) {
    saveToken(m.token);
    store.set({ page: 'offline', me: m.nick, lobby: m.lobby, leaving: false });
  },
  // Aucune partie à reprendre : retour au menu avec le même pseudo, ou à l'accueil.
  noresume() {
    const { me, page } = store.get();
    if (me) send({ t: 'join', nick: me });
    else if (page === 'offline') store.set({ page: 'home' });
  },
  replaced() {
    drop();
    store.set({ page: 'offline', replaced: true });
  },
  away({ id, away, quit }) {
    const { nicks, hud } = store.get();
    const text = away
      ? `${nicks[id]} ${quit ? 'a quitté la partie' : 'est déconnecté'}${hud[id] === 'éliminé' ? '' : ' : une IA prend sa place'}`
      : `${nicks[id]} est de retour`;
    store.set((s) => ({
      away: s.away.map((a, i) => (i === id ? away : a)),
      notice: text,
      chat: [...s.chat, { id: nextChatId++, from: '', text }].slice(-100),
    }));
    clearTimeout(noticeTimer);
    noticeTimer = setTimeout(() => store.set({ notice: '' }), 4000);
  },
  // Le menu arrive après le pseudo, puis chaque fois que l'on quitte une partie.
  menu(m) {
    resetClock();
    store.set({ page: afterLeave, rooms: m.rooms, lobby: null, editSize: false, quitting: '', notice: '', error: '', chat: [] });
    afterLeave = 'menu';
  },
  rooms(m) { store.set({ rooms: m.rooms }); },
  // Hors ligne, l'erreur vient du retour automatique : notre pseudo a été pris entre-temps.
  error(m) { store.set((s) => ({ error: m.text, page: s.page === 'offline' ? 'nick' : s.page })); },
  chat({ from, text }) {
    store.set((s) => ({ chat: [...s.chat, { id: nextChatId++, from, robot: robotOf(s, from), text }].slice(-100) }));
  },
  lobby(m) {
    if (!store.get().me) return;
    store.set({ page: 'lobby', lobby: m });
    if (isLocked(m)) store.set({ editSize: false, quitting: '' }); // ces écrans se ferment
    runClock(m);
  },
  start(m) {
    startInfo = m;
    store.set({ page: 'game', editSize: false, nicks: m.nicks, robots: m.robots, away: m.away, you: m.you, end: null, hud: m.nicks.map(() => ''), skills: '' });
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

// Oublie la connexion actuelle sans attendre la réponse du serveur.
function drop() {
  if (!ws) return;
  ws.onopen = ws.onmessage = ws.onclose = null;
  ws.close();
  ws = null;
}

function connect() {
  ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
  ws.onopen = () => {
    lastMessage = Date.now();
    send({ t: 'resume', token, tokens: savedTokens() });
  };
  ws.onmessage = (e) => {
    lastMessage = Date.now();
    const m = JSON.parse(e.data);
    handlers[m.t]?.(m);
  };
  ws.onclose = reconnect;
}

function reconnect() {
  drop();
  store.set({ page: 'offline', leaving: false });
  setTimeout(connect, 1000);
}

// Le navigateur ne signale pas toujours une coupure du réseau. En jeu, le serveur parle 30 fois par seconde :
// 3 s de silence suffisent pour conclure.
setInterval(() => {
  if (ws && board && !store.get().end && Date.now() - lastMessage > 3000) reconnect();
}, 1000);

connect();

// Au clavier, se déplacer dans la grille choisit directement le robot.
function moveRobot(dir) {
  const { lobby, me } = store.get();
  const mine = lobby.nicks.indexOf(me);
  if (lobby.ready[mine] || isLocked(lobby)) return; // robot validé ou décompte lancé
  const current = lobby.robots[mine];
  const next = nextRobot(current, dir, humanRobots(lobby).filter((r) => r !== current));
  if (next !== current) actions.robot(next);
  // Si un bouton de la grille avait le focus, il suit la sélection.
  const focused = document.activeElement?.closest('.robots');
  if (focused) focused.children[next].focus();
}

// Menu, nombre de joueurs et confirmation : les flèches passent d'un bouton à l'autre.
function moveFocus(dir) {
  const buttons = [...document.querySelectorAll(store.get().quitting ? '.quit-dialog button' : '.menu button, .sizes button:enabled')];
  const step = dir === 'right' || dir === 'down' ? 1 : -1;
  const i = Math.max(0, buttons.indexOf(document.activeElement));
  buttons[(i + step + buttons.length) % buttons.length]?.focus();
}

listenKeys({
  onDir: (d) => {
    if (board) send({ t: 'dir', d });
    else if (store.get().quitting) { if (d) moveFocus(d); }
    else if (d && viewOf(store.get()) === 'lobby') moveRobot(d);
    else if (d && ['menu', 'size'].includes(viewOf(store.get()))) moveFocus(d);
  },
  onBomb: () => {
    if (board) return send({ t: 'bomb' });
    const { lobby, me } = store.get();
    if (viewOf(store.get()) === 'lobby' && !isLocked(lobby)) actions.ready(!lobby.ready[lobby.nicks.indexOf(me)]);
  },
});

listen('keydown.esc', () => store.get().quitting && actions.stay());
listenChatKeys();
listenHomeKey(actions.start);
mount(document.getElementById('app'), (state) => App(state, actions), store);

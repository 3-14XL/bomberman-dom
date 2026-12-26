// Écrans, chat et bandeau des joueurs, écrits avec le mini-framework.
// Chaque fonction reçoit l'état et renvoie des objets : aucune ne modifie la page.
import { h, listen } from '/mini-framework/src/index.js';

const Logo = () => h('h1', { class: 'logo' }, h('img', { src: 'img/logo.png', alt: 'Explode' }));

// Illustration commune à l'accueil et au pseudo : « go » lance la plongée dans l'explosion.
const Backdrop = (go) => h('div', { id: 'backdrop', class: go && 'go' },
  h('div', { class: 'camera' }, h('div', { class: 'scene' })),
  h('div', { class: 'shade' }),
  h('div', { class: 'flash' }));

const HomePage = ({ leaving }, { start }) => h('div', { id: 'home', class: leaving && 'go' },
  Logo(),
  h('p', { class: 'tagline' }, 'a Bomberman Project'),
  h('button', { type: 'button', class: 'press', on: { click: start } }, 'Appuyez sur espace'));

const NickPage = ({ error }, { join }) => h('form', {
  class: 'card',
  on: { submit: (event, form) => { event.preventDefault(); join(form.elements.nick.value); } },
},
Logo(),
h('label', { for: 'nick' }, 'Ton pseudo'),
h('input', { id: 'nick', name: 'nick', maxlength: 12, required: true, autocomplete: 'off', onMount: (el) => el.focus() }),
h('button', {}, 'Rejoindre'),
h('p', { class: 'error', role: 'alert' }, error));

const status = ({ phase, left }) => ({
  waiting: `Compte à rebours dans ${left} s si personne ne rejoint`,
  countdown: `La partie commence dans ${left} s`,
}[phase] ?? "En attente d'un autre joueur");

const ROBOTS = ['Bélier', 'Cyclope', 'Chantier', 'Lames', 'Commando', 'Radar', 'Spectre', 'Pixie'];

// Robot libre voisin dans la grille de 4 colonnes, en sautant ceux des autres joueurs.
export function nextRobot(current, dir, taken) {
  const n = ROBOTS.length;
  const free = (i) => !taken.includes(i);
  if (dir === 'left' || dir === 'right') {
    const step = dir === 'right' ? 1 : n - 1;
    let i = (current + step) % n;
    while (!free(i) && i !== current) i = (i + step) % n;
    return i;
  }
  // Haut ou bas : l'autre ligne, à la colonne libre la plus proche.
  const column = current % 4;
  const row = current < 4 ? [4, 5, 6, 7] : [0, 1, 2, 3];
  return row.filter(free).sort((a, b) => Math.abs(a % 4 - column) - Math.abs(b % 4 - column))[0] ?? current;
}

// Le robot choisi marche sur place ; ceux des autres joueurs sont désactivés.
const RobotPicker = ({ lobby, me }, { robot: choose }) => {
  const mine = lobby.robots[lobby.nicks.indexOf(me)];
  return h('div', { class: 'robots', role: 'group', 'aria-label': 'Choisis ton robot' }, ROBOTS.map((name, i) => h('button', {
    key: i,
    type: 'button',
    class: [`r${i}`, i === mine && 'mine walk'],
    'aria-pressed': String(i === mine),
    disabled: i !== mine && lobby.robots.includes(i),
    on: { click: () => i !== mine && choose(i) },
  },
  h('span', { class: 'portrait' }, h('span', { class: 'sheet' })),
  name)));
};

const LobbyPage = ({ lobby, me }, actions) => h('section', { class: 'card lobby' },
  h('h1', {}, `${lobby.nicks.length} / ${lobby.max} joueurs`),
  h('ul', {}, lobby.nicks.map((nick, i) => h('li', { key: nick, class: `r${lobby.robots[i]}` }, nick))),
  h('h2', {}, 'Choisis ton robot'),
  RobotPicker({ lobby, me }, actions),
  h('p', { class: 'status' }, status(lobby)),
  h('p', { class: 'help' }, 'Flèches ou ZQSD : choisir son robot, puis se déplacer en jeu'),
  h('p', { class: 'help' }, 'Espace : poser une bombe'),
  h('p', { class: 'help' }, 'Avec les bonus : avancer contre une bombe la pousse, Espace sur sa bombe la lance'));

const SKILLS = { k: ['kick-up', 'Coup de pied'], t: ['throw-up', 'Lancer de bombe'] };

// #board n'a pas d'enfant ici : le framework n'y touche jamais, board.js s'en occupe.
const GamePage = ({ nicks, robots, you, hud, skills, end }, { boardReady, boardGone }) => h('div', { id: 'game' },
  h('div', { id: 'hud' }, nicks.map((nick, i) => h('div', { key: nick, class: `r${robots[i]}` },
    h('b', {}, i === you ? `${nick} (toi)` : nick,
      [...skills.split(' ')[i] ?? ''].map((s) => SKILLS[s] && h('i', {
        key: s, class: `skill item ${SKILLS[s][0]}`, role: 'img', 'aria-label': SKILLS[s][1], title: SKILLS[s][1],
      }))),
    h('span', {}, hud[i])))),
  h('div', {
    id: 'board',
    onMount: (el) => { document.activeElement?.blur(); boardReady(el); },
    onUnmount: boardGone,
  }),
  end && h('div', { class: 'overlay' }, h('div', { class: 'card' },
    h('h1', {}, end),
    h('p', {}, "Retour à la salle d'attente…"))));

const OfflinePage = () => h('section', { class: 'card' },
  h('h1', {}, 'Connexion perdue'),
  h('button', { on: { click: () => location.reload() } }, 'Recharger'));

const Chat = ({ chat }, { chat: sendChat }) => h('form', {
  id: 'chat',
  on: {
    submit: (event, form) => {
      event.preventDefault();
      const input = form.elements.message;
      if (input.value.trim()) sendChat(input.value);
      input.value = '';
      input.blur(); // rend le clavier au jeu
    },
  },
},
h('h2', {}, 'Chat'),
h('div', { class: 'log', role: 'log' }, chat.map(({ id, from, text }) => h('p', {
    key: id,
    onMount: (el) => { el.parentNode.scrollTop = el.parentNode.scrollHeight; },
  },
  h('b', {}, `${from} `), text))),
  h('input', {
    id: 'message',
    name: 'message',
    maxlength: 200,
    autocomplete: 'off',
    placeholder: 'Entrée pour écrire',
    'aria-label': 'Message',
    on: { 'keydown.esc': (event, el) => el.blur() },
  }));

const PAGES = { home: HomePage, nick: NickPage, lobby: LobbyPage, game: GamePage, offline: OfflinePage };

export const App = (state, actions) => [
  (state.page === 'home' || state.page === 'nick') && Backdrop(state.leaving || state.page === 'nick'),
  h('main', { id: 'screen' }, [h('div', { key: state.page }, PAGES[state.page](state, actions))]),
  (state.page === 'lobby' || state.page === 'game') && Chat(state, actions),
];

export function listenHomeKey(start) {
  listen('keydown.space', start); // start ne fait rien hors de l'accueil
}

// Entrée donne le clavier au chat quand rien d'autre ne l'a.
export function listenChatKeys() {
  listen('keydown.enter', (event) => {
    const input = document.getElementById('message');
    if (!input || document.activeElement !== document.body) return;
    event.preventDefault();
    input.focus();
  });
}

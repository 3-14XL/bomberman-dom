// Écrans, chat et bandeau des joueurs, écrits avec le mini-framework.
// Chaque fonction reçoit l'état et renvoie des objets : aucune ne modifie la page.
import { h, listen } from '/mini-framework/src/index.js';

const NickPage = ({ error }, { join }) => h('form', {
  class: 'card',
  on: { submit: (event, form) => { event.preventDefault(); join(form.elements.nick.value); } },
},
h('h1', {}, 'explode'),
h('label', { for: 'nick' }, 'Ton pseudo'),
h('input', { id: 'nick', name: 'nick', maxlength: 12, required: true, autocomplete: 'off', onMount: (el) => el.focus() }),
h('button', {}, 'Rejoindre'),
h('p', { class: 'error', role: 'alert' }, error));

const status = ({ phase, left }) => ({
  waiting: `Compte à rebours dans ${left} s si personne ne rejoint`,
  countdown: `La partie commence dans ${left} s`,
}[phase] ?? "En attente d'un autre joueur");

const ROBOTS = ['Bélier', 'Cyclope', 'Chantier', 'Lames', 'Commando', 'Radar', 'Spectre', 'Pixie'];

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
  h('p', { class: 'help' }, 'Flèches ou ZQSD pour bouger, Espace pour poser une bombe'));

// #board n'a pas d'enfant ici : le framework n'y touche jamais, board.js s'en occupe.
const GamePage = ({ nicks, robots, you, hud, end }, { boardReady, boardGone }) => h('div', { id: 'game' },
  h('div', { id: 'hud' }, nicks.map((nick, i) => h('div', { key: nick, class: `r${robots[i]}` },
    h('b', {}, i === you ? `${nick} (toi)` : nick),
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

const PAGES = { nick: NickPage, lobby: LobbyPage, game: GamePage, offline: OfflinePage };

export const App = (state, actions) => [
  h('main', { id: 'screen' }, [h('div', { key: state.page }, PAGES[state.page](state, actions))]),
  (state.page === 'lobby' || state.page === 'game') && Chat(state, actions),
];

// Entrée donne le clavier au chat quand rien d'autre ne l'a.
export function listenChatKeys() {
  listen('keydown.enter', (event) => {
    const input = document.getElementById('message');
    if (!input || document.activeElement !== document.body) return;
    event.preventDefault();
    input.focus();
  });
}

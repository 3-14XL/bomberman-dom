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

// Aucune durée ici : le seul décompte visible est le grand chiffre (voir Count).
const status = ({ phase, nicks, size, bots }) => ({
  waiting: nicks.length === size
    ? 'Validez vos robots pour commencer'
    : "En attente d'autres joueurs, la partie démarrera bientôt",
  countdown: 'La partie va commencer !',
  ready: 'Tout le monde est prêt !',
}[phase] ?? (nicks.length < size
  ? "En attente d'autres joueurs"
  : `Valide ton robot pour affronter ${bots.filter(Boolean).length > 1 ? 'les IA' : "l'IA"}`));

// Le même décompte, qu'il vienne de la fin de l'attente ou de la validation de tous les robots.
// Un nouvel élément à chaque seconde (key) relance l'animation du chiffre.
const Count = ({ phase, left }) => (phase === 'countdown' || phase === 'ready')
  && h('div', { class: 'count' }, [h('span', { key: left }, left)]);

// Le premier arrivé choisit la taille de la salle ; les autres patientent.
export function viewOf({ page, lobby, me, editSize }) {
  if (page !== 'lobby') return page;
  const host = lobby.host === me;
  if (host && (!lobby.size || editSize)) return 'size';
  return lobby.size ? 'lobby' : 'waitSize';
}

const SizePage = ({ lobby }, { size: choose }) => h('section', { class: 'card lobby' },
  h('h1', {}, 'Combien de joueurs ?'),
  h('div', { class: 'sizes', role: 'group', 'aria-label': 'Nombre de joueurs' }, [2, 3, 4].map((n) => h('button', {
    key: n,
    type: 'button',
    disabled: n < lobby.nicks.length,
    onMount: (el) => { if (n === (lobby.size || 4)) el.focus(); },
    on: { click: () => choose(n) },
  },
  h('strong', {}, n),
  h('span', { class: 'team' }, Array.from({ length: n }, (_, i) => h('span', { class: `portrait r${i}` }, h('span', { class: 'sheet' }))))))),
  h('p', { class: 'help' }, 'Flèches ou ZQSD pour changer, Entrée ou Espace pour valider'));

const WaitSizePage = ({ lobby }) => h('section', { class: 'card' },
  h('h1', {}, 'Encore un instant'),
  h('p', { class: 'status' }, `${lobby.host} choisit le nombre de joueurs…`));

const ROBOTS = ['Bélier', 'Cyclope', 'Chantier', 'Lames', 'Commando', 'Radar', 'Spectre', 'Pixie'];

// Robots pris par des humains. Ceux des IA restent disponibles : elles cèdent leur place.
export const humanRobots = (lobby) => lobby.robots.filter((_, i) => !lobby.bots[i]);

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
  const index = lobby.nicks.indexOf(me);
  const mine = lobby.robots[index];
  const locked = lobby.ready[index]; // choix validé : on ne change plus
  return h('div', { class: 'robots', role: 'group', 'aria-label': 'Choisis ton robot' }, ROBOTS.map((name, i) => h('button', {
    key: i,
    type: 'button',
    class: [`r${i}`, i === mine && 'mine walk'],
    'aria-pressed': String(i === mine),
    disabled: i !== mine && (locked || humanRobots(lobby).includes(i)),
    on: { click: () => i !== mine && choose(i) },
  },
  h('span', { class: 'portrait' }, h('span', { class: 'sheet' })),
  name)));
};

const ReadyButton = ({ lobby, me }, actions) => {
  const ready = lobby.ready[lobby.nicks.indexOf(me)];
  return h('button', {
    type: 'button',
    class: ['validate', ready && 'done'],
    'aria-pressed': String(ready),
    on: { click: () => actions.ready(!ready) },
  }, ready ? 'Robot validé ✓ (cliquer pour changer)' : 'Valider mon robot');
};

const LEVELS = ['Facile', 'Normal', 'Difficile', 'Extrême'];

// Niveau d'une IA : réglable par le premier joueur, affiché aux autres.
const BotControls = (nick, level, isHost, actions) => (isHost
  ? h('span', { class: 'bot-controls' },
    h('select', {
      'aria-label': `Difficulté de ${nick}`,
      value: String(level),
      on: { change: (event, el) => { actions.botLevel(nick, Number(el.value)); el.blur(); } }, // rend le clavier au choix du robot
    }, LEVELS.map((name, n) => h('option', { key: n, value: String(n) }, name))),
    h('button', { type: 'button', class: 'seat-action', 'aria-label': `Retirer ${nick}`, on: { click: () => actions.removeBot(nick) } }, 'Retirer'))
  : h('span', { class: 'state' }, LEVELS[level]));

const LobbyPage = ({ lobby, me }, actions) => h('section', { class: 'card lobby' },
  h('h1', {}, `${lobby.nicks.length} / ${lobby.size} joueurs`),
  h('ul', {}, lobby.nicks.map((nick, i) => h('li', { key: nick, class: `r${lobby.robots[i]}` }, nick,
    lobby.bots[i]
      ? BotControls(nick, lobby.levels[i], lobby.host === me, actions)
      : h('span', { class: ['state', lobby.ready[i] && 'done'] }, lobby.ready[i] ? 'Prêt ✓' : 'choisit…'))),
  // Une ligne par place libre ; le premier joueur peut y mettre une IA.
  Array.from({ length: lobby.size - lobby.nicks.length }, (_, i) => h('li', { key: `libre ${i}`, class: 'free' }, 'Place libre',
    lobby.host === me && h('button', {
      type: 'button', class: 'seat-action', on: { click: actions.addBot },
    }, '+ Ajouter une IA')))),
  lobby.host === me && h('button', {
    type: 'button', class: 'link', on: { click: actions.editSize },
  }, 'Changer le nombre de joueurs'),
  h('h2', {}, 'Choisis ton robot'),
  RobotPicker({ lobby, me }, actions),
  ReadyButton({ lobby, me }, actions),
  h('p', { class: 'status', role: 'status' }, status(lobby)),
  h('p', { class: 'help' }, 'Flèches ou ZQSD : choisir son robot, puis se déplacer en jeu'),
  h('p', { class: 'help' }, 'Espace : valider son robot, puis poser une bombe en jeu'),
  h('p', { class: 'help' }, 'Avec les bonus : avancer contre une bombe la pousse, Espace sur sa bombe la lance'),
  Count(lobby));

// Donne au pseudo la même largeur que « a gagné ! » en réglant sa taille de police : il n'est jamais étiré.
function fitWinner(el) {
  const shout = el.nextElementSibling;
  const em = parseFloat(getComputedStyle(shout).fontSize);
  const target = shout.offsetWidth - SHOUT_BLANK * em;
  el.style.fontSize = '100px';
  const size = 100 * target / (el.offsetWidth - 10); // 10 : marges autour des lettres, environ 0,1 em
  el.style.fontSize = `${Math.min(size, innerHeight * 0.3)}px`; // un pseudo d'une ou deux lettres serait géant
}
const SHOUT_BLANK = 0.375; // vide à droite du « ! » dans la police pixel, en em

const SKILLS = { k: ['kick-up', 'Coup de pied'], t: ['throw-up', 'Lancer de bombe'] };

// #board n'a pas d'enfant ici : le framework n'y touche jamais, board.js s'en occupe.
const GamePage = ({ nicks, robots, you, hud, skills, end }, { boardReady, boardGone }) => h('div', { id: 'game' },
  h('div', { id: 'hud' }, nicks.map((nick, i) => h('div', { key: nick, class: `r${robots[i]}` },
    h('b', {}, i === you ? `${nick} (toi)` : nick,
      [...skills.split(' ')[i] ?? ''].map((s) => SKILLS[s] && h('i', {
        key: s, class: `skill item ${SKILLS[s][0]}`, role: 'img', 'aria-label': SKILLS[s][1], title: SKILLS[s][1],
      }))),
    h('span', {}, h('em', { class: 'hearts' }, hud[i].replace(/[^♥]/g, '')), hud[i].replaceAll('♥', ''))))),
  h('div', {
    id: 'board',
    onMount: (el) => { document.activeElement?.blur(); boardReady(el); },
    onUnmount: boardGone,
  }),
  end && h('div', { class: 'overlay' }, h('div', { class: ['card win', end.nick && `r${end.robot}`], role: 'status' },
    end.nick && h('p', { class: 'winner', onMount: fitWinner }, end.nick),
    h('p', { class: 'shout' }, end.nick ? 'a gagné !' : 'Égalité !'),
    h('p', { class: 'back' }, "Retour à la salle d'attente…"))));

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

const PAGES = { home: HomePage, nick: NickPage, size: SizePage, waitSize: WaitSizePage, lobby: LobbyPage, game: GamePage, offline: OfflinePage };

export const App = (state, actions) => [
  (state.page === 'home' || state.page === 'nick') && Backdrop(state.leaving || state.page === 'nick'),
  h('main', { id: 'screen' }, [h('div', { key: viewOf(state) }, PAGES[viewOf(state)](state, actions))]),
  ['lobby', 'game'].includes(viewOf(state)) && Chat(state, actions), // pas de chat pendant le choix du nombre de joueurs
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

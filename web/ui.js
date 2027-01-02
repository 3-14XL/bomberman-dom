// Écrans, chat et bandeau des joueurs, écrits avec le mini-framework.
// Chaque fonction reçoit l'état et renvoie des objets : aucune ne modifie la page.
import { h, listen } from '/mini-framework/src/index.js';

const Logo = () => h('h1', { class: 'logo' }, h('img', { src: 'img/logo.png', alt: 'Explode' }));

// Sur les autres pages, un clic sur le logo ramène à l'accueil.
const LogoLink = ({ goHome }, disabled) => h('button', {
  type: 'button',
  class: 'logo-link',
  'aria-label': "Revenir à l'accueil",
  disabled,
  on: { click: (event, el) => { el.blur(); goHome(); } },
}, h('img', { src: 'img/logo.png', alt: 'Explode' }));

// Illustration commune à l'accueil, au pseudo et au menu : « go » lance la plongée dans l'explosion.
const Backdrop = (go) => h('div', { id: 'backdrop', class: go && 'go' },
  h('div', { class: 'camera' }, h('div', { class: 'scene' })),
  h('div', { class: 'shade' }),
  h('div', { class: 'flash' }));

const HomePage = ({ leaving }, { start }) => h('div', { id: 'home', class: leaving && 'go' },
  Logo(),
  h('p', { class: 'tagline' }, 'a Bomberman Project'),
  h('button', { type: 'button', class: 'press', on: { click: start } }, 'Appuyez sur espace'));

const NickPage = ({ me, error }, { join }) => h('form', {
  class: 'card',
  on: { submit: (event, form) => { event.preventDefault(); join(form.elements.nick.value); } },
},
h('label', { for: 'nick' }, 'Ton pseudo'),
h('input', { id: 'nick', name: 'nick', maxlength: 12, required: true, autocomplete: 'off', onMount: (el) => { el.value = me; el.select(); } }),
h('button', {}, 'Continuer'),
h('p', { class: 'error', role: 'alert' }, error));

// Créer une partie, ou en rejoindre une par son code ou par la liste des parties publiques.
const MenuPage = ({ me, rooms, error }, { create, enter }) => h('section', { class: 'card menu' },
  h('h2', {}, 'Créer une partie'),
  h('div', { class: 'kinds' },
    h('button', { type: 'button', onMount: (el) => el.focus(), on: { click: () => create(true) } },
      h('strong', {}, 'Publique'), h('span', {}, 'Visible par tous')),
    h('button', { type: 'button', on: { click: () => create(false) } },
      h('strong', {}, 'Privée'), h('span', {}, 'Avec le code seulement'))),
  h('h2', {}, 'Rejoindre une partie'),
  h('form', {
    class: 'enter',
    on: { submit: (event, form) => { event.preventDefault(); enter(form.elements.code.value); } },
  },
  h('input', { name: 'code', maxlength: 5, required: true, autocomplete: 'off', spellcheck: 'false', placeholder: 'CODE', 'aria-label': 'Code de la partie' }),
  h('button', {}, 'Rejoindre')),
  h('p', { class: 'error', role: 'alert' }, error),
  h('ul', { class: 'rooms', 'aria-label': 'Parties publiques' }, rooms.length
    ? rooms.map(({ code, host, count, size }) => h('li', { key: code },
      h('button', { type: 'button', on: { click: () => enter(code) } },
        h('span', {}, `Partie de ${host}`), h('span', {}, `${count} / ${size}`))))
    : h('li', { key: 'vide', class: 'free' }, 'Aucune partie publique pour le moment')),
  h('p', { class: 'help' }, `Tu joues sous le pseudo ${me}`));

// Aucune durée ici : le seul décompte visible est le grand chiffre (voir Count).
const status = ({ phase, nicks, size, bots, public: open }) => ({
  waiting: nicks.length === size
    ? 'Validez vos robots pour commencer'
    : "En attente d'autres joueurs, la partie démarrera bientôt",
  countdown: 'La partie va commencer !',
  ready: 'Tout le monde est prêt !',
}[phase] ?? (nicks.length < size
  ? `En attente de ${size - nicks.length} joueur${size - nicks.length > 1 ? 's' : ''}`
  : open ? 'Validez tous votre robot pour commencer' : `Valide ton robot pour affronter ${bots.filter(Boolean).length > 1 ? 'les IA' : "l'IA"}`));

// Le même décompte, qu'il vienne de la fin de l'attente ou de la validation de tous les robots.
// Un nouvel élément à chaque seconde (key) relance l'animation du chiffre.
const Count = (lobby) => isLocked(lobby)
  && h('div', { class: 'count' }, [h('span', { key: lobby.left }, lobby.left)]);

// Décompte lancé : plus rien ne se change, seuls le chat et la copie du code restent possibles.
export const isLocked = ({ phase }) => phase === 'countdown' || phase === 'ready';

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
  const locked = lobby.ready[index] || isLocked(lobby); // choix validé ou décompte lancé : on ne change plus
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
  const left = lobby.times[lobby.nicks.indexOf(me)]; // 0 sans limite (voir times dans hub.go)
  return h('button', {
    type: 'button',
    class: ['validate', ready && 'done'],
    'aria-pressed': String(ready),
    disabled: isLocked(lobby),
    on: { click: () => actions.ready(!ready) },
  }, ready ? `Prêt ✓${isLocked(lobby) ? '' : ' (cliquer pour changer)'}` : `Valider${left ? ` (${left} s)` : ''}`);
};

const LEVELS = ['Facile', 'Normal', 'Difficile', 'Extrême'];

// Niveau d'une IA : réglable par le premier joueur, affiché aux autres.
const BotControls = (nick, level, canEdit, actions) => (canEdit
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
  h('p', { class: 'help' }, lobby.public ? 'Partie publique : tout le monde peut la rejoindre' : 'Partie privée : donne le code à tes amis'),
  h('ul', {}, lobby.nicks.map((nick, i) => h('li', { key: nick, class: `r${lobby.robots[i]}` }, nick,
    lobby.bots[i]
      ? BotControls(nick, lobby.levels[i], lobby.host === me && !isLocked(lobby), actions)
      : h('span', { class: ['state', lobby.ready[i] && 'done'] }, lobby.ready[i] ? 'Prêt ✓' : 'choisit…'))),
  // Une ligne par place libre ; le premier joueur peut y mettre une IA.
  Array.from({ length: lobby.size - lobby.nicks.length }, (_, i) => h('li', { key: `libre ${i}`, class: 'free' }, 'Place libre',
    lobby.host === me && !lobby.public && h('button', {
      type: 'button', class: 'seat-action', on: { click: actions.addBot },
    }, '+ Ajouter une IA')))),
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
const GamePage = ({ nicks, robots, away, notice, you, hud, skills, end }, { boardReady, boardGone }) => h('div', { id: 'game' },
  h('div', { id: 'hud' }, nicks.map((nick, i) => h('div', { key: nick, class: `r${robots[i]}` },
    h('b', {}, i === you ? `${nick} (toi)` : nick + (away[i] ? ' (IA)' : ''),
      [...skills.split(' ')[i] ?? ''].map((s) => SKILLS[s] && h('i', {
        key: s, class: `skill item ${SKILLS[s][0]}`, role: 'img', 'aria-label': SKILLS[s][1], title: SKILLS[s][1],
      }))),
    h('span', {}, h('em', { class: 'hearts' }, hud[i].replace(/[^♥]/g, '')), hud[i].replaceAll('♥', ''))))),
  h('div', {
    id: 'board',
    onMount: (el) => { document.activeElement?.blur(); boardReady(el); },
    onUnmount: boardGone,
  }),
  h('div', { class: ['notice', notice && 'on'], role: 'status' }, notice),
  end && h('div', { class: 'overlay' }, h('div', { class: ['card win', end.nick && `r${end.robot}`], role: 'status' },
    end.nick && h('p', { class: 'winner', onMount: fitWinner }, end.nick),
    h('p', { class: 'shout' }, end.nick ? 'a gagné !' : 'Égalité !'),
    h('p', { class: 'back' }, "Retour à la salle d'attente…"))));

const OfflinePage = ({ replaced }) => h('section', { class: 'card' },
  h('h1', {}, replaced ? 'Partie reprise ailleurs' : 'Connexion perdue'),
  h('p', { class: 'status', role: 'status' }, replaced ? 'Elle continue dans un autre onglet.' : 'Reconnexion en cours…'),
  h('button', { on: { click: () => location.reload() } }, 'Recharger'));

// Robot d'un joueur dans la salle ou la partie en cours, pour la couleur de son nom.
export function robotOf({ page, lobby, nicks, robots }, nick) {
  return page === 'game' ? robots[nicks.indexOf(nick)] : lobby?.robots[lobby.nicks.indexOf(nick)];
}

const Chat = (state, { chat: sendChat }) => h('form', {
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
h('div', { class: 'log', role: 'log' }, state.chat.map(({ id, from, robot, text }) => h('p', {
    key: id,
    onMount: (el) => { el.parentNode.scrollTop = el.parentNode.scrollHeight; },
  },
  // robot : sa couleur à l'envoi du message, si ce joueur est parti depuis.
  from ? h('b', { class: `who r${robotOf(state, from) ?? robot}` }, from) : '', from ? text : h('em', {}, text)))),
  h('input', {
    id: 'message',
    name: 'message',
    maxlength: 200,
    autocomplete: 'off',
    placeholder: 'Entrée pour écrire',
    'aria-label': 'Message',
    on: { 'keydown.esc': (event, el) => el.blur() },
  }));

const RoomCode = ({ lobby, copied }, { copyCode }) => h('section', { class: 'room-code' },
  h('h2', {}, 'Code de la partie', h('span', { class: 'copied', role: 'status' }, copied)),
  h('button', {
    type: 'button',
    title: 'Copier le code',
    'aria-label': `Copier le code ${lobby.code}`,
    // blur : sinon Espace recopierait le code au lieu de poser une bombe.
    on: { click: (event, el) => { copyCode(); el.blur(); } },
  }, lobby.code));

const PAGES = { home: HomePage, nick: NickPage, menu: MenuPage, size: SizePage, waitSize: WaitSizePage, lobby: LobbyPage, game: GamePage, offline: OfflinePage };

// Partie publique : « en cours ... » tant que je n'ai pas validé, puis le temps écoulé jusqu'à l'arrivée du dernier joueur.
const WaitClock = ({ lobby, me, waited }) => {
  const ready = lobby.ready[lobby.nicks.indexOf(me)];
  const time = [60, 1].map((unit) => String(Math.floor(waited / unit) % 60).padStart(2, '0')).join(':');
  return h('section', { class: 'room-code' },
    h('h2', {}, ready ? "Temps d'attente" : 'Sélection'),
    h('div', { class: ['clock', !ready && 'choosing'], role: 'timer' }, ready ? time : isLocked(lobby) ? 'terminée' : 'en cours ...'));
};

// Au-dessus du chat : le code d'une partie privée, ou le chrono d'une partie publique avant le jeu.
const SideTop = (state, actions) => (state.lobby.public
  ? viewOf(state) === 'lobby' && WaitClock(state)
  : RoomCode(state, actions));

const countingDown = ({ page, lobby }) => page === 'lobby' && isLocked(lobby);

// Pas de retour depuis l'accueil et le pseudo, pendant le décompte ni en jeu.
const canGoBack = (state) => ['menu', 'size', 'waitSize', 'lobby'].includes(viewOf(state))
  && !countingDown(state);

const BackButton = ({ back }) => h('button', {
  id: 'back',
  type: 'button',
  title: 'Page précédente',
  'aria-label': 'Revenir à la page précédente',
  on: { click: (event, el) => { el.blur(); back(); } }, // blur : Espace doit rester libre pour la page suivante
}, '<');

// Quitter : dans toutes les pages d'une partie, sauf pendant le décompte où plus rien ne change.
const canQuit = (state) => ['size', 'waitSize', 'lobby', 'game'].includes(viewOf(state))
  && !countingDown(state);

const QuitButton = ({ askQuit }) => h('button', {
  id: 'quit',
  type: 'button',
  title: 'Quitter la partie',
  'aria-label': 'Quitter la partie',
  on: { click: (event, el) => { el.blur(); askQuit('menu'); } },
}, 'X');

// <dialog> bloque le reste de la page et garde le focus. « Rester » est choisi d'avance, contre les erreurs.
const QuitDialog = ({ page, hud, you, end }, { leave, stay }) => h('dialog', {
  class: 'card quit-dialog',
  'aria-labelledby': 'quit-title',
  onMount: (el) => { el.showModal(); el.querySelector('.stay').focus(); },
},
h('h1', { id: 'quit-title' }, 'Êtes-vous sûr de vouloir quitter ?'),
page === 'game' && !end && hud[you] !== 'éliminé' && h('p', { class: 'help' }, 'Une IA finira la partie à votre place.'),
h('div', { class: 'choices' },
  h('button', { type: 'button', class: 'stay', on: { click: stay } }, 'Rester'),
  h('button', { type: 'button', class: 'leave', on: { click: leave } }, 'Quitter')));

const INTRO = ['home', 'nick', 'menu']; // pages sur fond illustré

// En-tête : retour à gauche, logo au centre, quitter à droite, alignés sur les bords des sections en dessous.
const Header = (state, actions) => h('header', { class: 'banner' },
  canGoBack(state) && BackButton(actions),
  LogoLink(actions, state.page === 'offline' || countingDown(state)),
  canQuit(state) && QuitButton(actions));

const Screen = (state, actions) => h('main', { id: 'screen' }, [h('div', { key: viewOf(state), class: 'page' },
  ['nick', 'menu'].includes(state.page) && Header(state, actions), // au-dessus de la section, sur l'illustration
  PAGES[viewOf(state)](state, actions))]);

export const App = (state, actions) => (INTRO.includes(state.page)
  ? [Backdrop(state.leaving || state.page !== 'home'), Screen(state, actions)]
  : [
    h('div', { class: 'frame' },
      Header(state, actions),
      h('div', { class: 'row' },
        Screen(state, actions),
        ['lobby', 'game'].includes(viewOf(state)) && h('aside', { id: 'side' }, SideTop(state, actions), Chat(state, actions)))), // rien pendant le choix du nombre de joueurs
    state.quitting && canQuit(state) && QuitDialog(state, actions),
  ]);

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

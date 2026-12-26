# mini-framework

Un petit framework JavaScript sans dépendance : DOM virtuel, événements, état global et routage.

| Besoin | Fonction | Fichier |
| --- | --- | --- |
| Décrire des éléments | `h(balise, attributs, ...enfants)` | `src/dom.js` |
| Les afficher | `render(vue, conteneur)`, `mount(conteneur, vue, store)` | `src/dom.js` |
| Réagir à l'utilisateur | attribut `on`, `listen(événement, fn)` | `src/events.js` |
| Garder un état commun | `createStore(étatInitial)` | `src/store.js` |
| Lier l'état à l'URL | `createRouter(store, routes)` | `src/router.js` |

## Lancer

Les modules JavaScript ont besoin d'un serveur HTTP. Depuis la racine du projet :

```bash
python3 -m http.server 8000
```

- TodoMVC : http://localhost:8000/todomvc/
- Tests : http://localhost:8000/tests/

## Premier exemple

```js
import { h, mount, createStore } from './src/index.js';

const store = createStore({ count: 0 });

const view = (state) => h('button', {
  on: { click: () => store.set({ count: state.count + 1 }) },
}, `Clics : ${state.count}`);

mount(document.getElementById('app'), view, store);
```

La boucle est toujours la même : **action → `store.set` → la vue est recalculée → la page est mise à jour**.
On ne modifie jamais la page à la main.

## Créer un élément

```js
h('p', {}, 'Bonjour')
```

`h` renvoie un simple objet, sans rien créer dans la page :

```js
{ tag: 'p', attrs: {}, children: ['Bonjour'] }
```

## Ajouter des attributs

```js
h('input', {
  type: 'text',
  placeholder: 'Pseudo',
  class: ['champ', erreur && 'invalide'], // les valeurs fausses sont ignorées
  style: { color: 'red' },
  disabled: true, // true ajoute l'attribut, false ou null le retire
})
```

`value`, `checked` et `selected` sont comparés à la page elle-même, car l'utilisateur peut les changer.
Sans `value`, le champ garde librement ce que l'utilisateur tape.

## Imbriquer des éléments

```js
h('ul', { class: 'joueurs' },
  h('li', {}, 'Ana'),
  h('li', {}, h('strong', {}, 'Bob'), ' (toi)'))
```

Un tableau et une condition fonctionnent directement :

```js
h('div', {},
  chargement && h('p', {}, 'Chargement…'),
  h('ul', {}, joueurs.map((j) => h('li', { key: j.id }, j.nom))))
```

**Mets une `key` unique sur les éléments d'une liste** qui peut changer. Elle permet de reconnaître un élément
déplacé et de garder son état (focus, texte tapé). Deux clés identiques dans la même liste provoquent une erreur.

## Créer un événement

```js
h('input', {
  on: {
    input: (event, el) => console.log(el.value),
    'keydown.enter': () => valider(),
    'keydown.ctrl.s': (event) => { event.preventDefault(); sauver(); },
  },
})
```

La fonction reçoit l'événement et l'élément. Après un point viennent les touches : `enter`, `esc`, `space`,
`up`, `down`, `left`, `right`, une lettre, et les touches `ctrl`, `shift`, `alt`, `meta`.

Pour toute la page :

```js
const stop = listen('keydown.esc', fermer);
listen('scroll', () => console.log(window.scrollY));
stop(); // arrête l'écoute
```

## État global

```js
const store = createStore({ joueurs: [], pseudo: '' });

store.get().pseudo;                                    // lire
store.set({ pseudo: 'Ana' });                          // fusionner
store.set((s) => ({ joueurs: [...s.joueurs, 'Bob'] })); // à partir de l'état actuel
const stop = store.subscribe((state) => {});           // suivre les changements
```

Crée toujours un nouveau tableau ou un nouvel objet. `s.joueurs.push('Bob')` ne serait pas détecté, car c'est
la référence qui est comparée.

## Routage

```js
const router = createRouter(store, {
  '/': 'accueil',
  '/salle/:id': 'salle',
  '*': 'introuvable',
});

store.get().route;            // { name: 'salle', path: '/salle/42', params: { id: '42' } }
router.navigate('/salle/42'); // ou un lien : h('a', { href: '#/salle/42' }, 'Salle 42')
```

## Accéder au vrai élément

```js
h('input', { onMount: (el) => el.focus(), onUnmount: (el) => {} })
```

Un élément déclaré sans enfant n'est jamais vidé par le framework. On peut donc y placer une zone gérée à la
main, comme un plateau de jeu animé à 60 images par seconde.

## Pourquoi ça marche ainsi

**DOM virtuel.** Modifier la page coûte bien plus cher que comparer des objets. À chaque changement, la vue
est recalculée en objets, comparée à la précédente, et seules les différences sont appliquées.

**Comparaison des enfants.** Chaque enfant est identifié par sa `key`, sinon par sa position. Les anciens
sans équivalent sont retirés, puis on parcourt les nouveaux dans l'ordre : un élément connu est mis à jour,
un inconnu est créé, et rien n'est déplacé s'il est déjà à sa place.

**Événements délégués.** Le framework n'utilise pas `addEventListener`. Il pose un seul point d'écoute par type
sur `document`, via la propriété `onclick`, `onkeydown`, etc. Un registre associe chaque élément à ses fonctions.
Quand un événement arrive, on part de l'élément touché, on remonte ses parents et on appelle les fonctions
trouvées. Mille boutons ne demandent donc qu'une seule écoute. `blur`, `focus` et `scroll` ne remontent pas dans
le DOM : ils sont branchés sur l'élément concerné.

**Rendu groupé.** Plusieurs `set` dans une même action ne provoquent qu'un seul rendu, juste après, grâce à
`queueMicrotask`.

**Routage par `#`.** Changer la partie après `#` ne recharge pas la page et ne demande aucune configuration
du serveur. Le bouton Retour du navigateur fonctionne aussi.

## Limites

- Pas de SVG ni de rendu côté serveur.
- N'écris pas toi-même `document.onclick = …` ou `window.onkeydown = …` : tu remplacerais l'écoute du framework.

## Crédits

`todomvc/css` vient de `todomvc-app-css` (CC-BY-4.0) et de `todomvc-common` (MIT). Les licences sont à côté.

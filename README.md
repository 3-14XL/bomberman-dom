# Explode, a Bomberman Project

Jeu de bombes multijoueur (2 à 4 joueurs). Serveur Go, client en DOM pur : ni canvas, ni WebGL.

## Lancer

```bash
go run .
```

Ouvrir <http://localhost:8080> dans deux fenêtres. Pour tester sans attendre :

```bash
go run . -wait 2s -countdown 1s
```

En ligne, le port vient de la variable d'environnement `PORT` si l'hébergeur la définit.

Commandes : flèches ou ZQSD, Espace pour poser une bombe, Entrée pour le chat.

L'écran d'accueil s'ouvre en premier : Espace (ou un clic) mène au choix du pseudo, puis au menu :

- **Créer une partie publique** : tout le monde la voit dans la liste du menu.
- **Créer une partie privée** : elle n'est pas dans la liste, il faut son code pour entrer.
- **Rejoindre une partie** : avec son code, ou en cliquant dans la liste des parties publiques.

Un pseudo est unique parmi les joueurs connectés, sans tenir compte des majuscules. Il se libère quand le joueur quitte le
site, ou à la fin de la partie s'il a été déconnecté en jeu.

Plusieurs parties peuvent se jouer en même temps. Une partie disparaît quand son dernier joueur la quitte.

Le bouton « < », à gauche du logo, ramène à la page précédente, sauf pendant le décompte et la partie. Le premier
joueur s'en sert aussi pour changer le nombre de joueurs.

Le bouton rouge, à droite du logo, quitte la partie après une confirmation, dans la salle d'attente comme en jeu. Un clic
sur le logo ramène à l'accueil, avec la même confirmation si l'on est dans une partie.

Le premier joueur choisit la taille de la salle (2, 3 ou 4). Ensuite, chaque joueur choisit un robot parmi 8 et le
valide. Un robot ne peut être pris qu'une fois.

Le premier joueur peut aussi remplir les places libres avec des **IA**, et donc jouer seul contre elles. Une IA est
toujours prête et cède son robot si un joueur le veut. Ce n'est possible que dans une partie privée.

Chaque IA a son niveau : facile, normal (par défaut), difficile ou extrême. Une nouvelle IA reprend le dernier niveau
choisi, et les niveaux sont gardés d'une partie à l'autre. Les réglages sont dans `skills`, au début de `game/bot.go`.

Chaque joueur, sauf le premier, a 20 s pour valider son robot. Passé ce délai, son robot actuel est validé d'office.
Annuler sa validation redonne 20 s. Dans une partie publique, le premier joueur a aussi 20 s dès que la salle est
complète, en même temps que le dernier arrivé.

Le décompte de 10 s démarre :

- **Partie publique** : quand la salle est complète et que le dernier joueur a validé. On ne peut pas y ajouter d'IA. Un
  chrono compte le temps d'attente, de la validation du joueur jusqu'à ce que la salle soit complète. Si quelqu'un part
  pendant le décompte, il s'arrête et l'attente reprend.
- **Partie privée** : 20 s après l'arrivée du dernier joueur, à partir de 2 joueurs. Chaque arrivée relance ces 20 s. Des
  IA prennent alors les places encore libres. Si la salle est complète et que tous ont validé, il démarre aussitôt.

Seul contre des IA, la partie attend la validation du joueur.

Le décompte à l'écran est le même dans les deux cas. Il n'y en a jamais qu'un.

Dès que le décompte de 10 s est lancé, plus rien ne se change : robot, validation, nombre de joueurs, IA. On ne peut plus
quitter la salle non plus. Le chat et la copie du code restent possibles.

Un bonus non ramassé clignote au bout de 5 s et disparaît 2 s plus tard.

À la création de la partie, le serveur tire un code de 5 caractères (lettres capitales et chiffres). Dans une
partie privée, il s'affiche au-dessus du chat et un clic le copie ; une partie publique ne le montre pas.

## Sécurité

- Le serveur vérifie tout : le client n'envoie que ses touches et ses choix. Les textes ne sont jamais lus comme du HTML.
- Limites : 400 connexions, 50 parties, 40 messages par seconde et par joueur, un code essayé toutes les 0,5 s.
- Les WebSockets venant d'un autre site sont refusées, et les en-têtes HTTP (`secure`, dans `main.go`) bloquent les scripts
  étrangers et l'affichage dans un cadre.
- Aucune donnée n'est enregistrée : pseudos et messages disparaissent avec la partie.

## Déconnexion

Un joueur déconnecté en pleine partie est remplacé par une IA de niveau normal, et les autres sont prévenus (annonce,
chat et mention « IA » dans le bandeau). La page se reconnecte seule : le joueur retrouve son robot avec ses vies et ses
bonus du moment. Il peut aussi recharger la page, ou la rouvrir dans le même navigateur.

Sa place est gardée jusqu'à la fin de la partie. Si plus aucun humain n'est connecté, la partie s'arrête au bout de 20 s.

Quitter la partie avec le bouton rouge laisse aussi le robot à une IA, mais cette place ne se reprend pas.

## Bonus

| Bonus | Effet |
| --- | --- |
| Bombe, portée, vitesse | +1 bombe, +1 case de flamme, déplacement plus rapide |
| Soin | Rend un cœur perdu (reste au sol si on a ses 3 cœurs) |
| Coup de pied | Avancer contre une bombe la pousse jusqu'au prochain obstacle |
| Lancer | Espace sur sa bombe la lance à 2 cases |

Le coup de pied et le lancer ne se prennent qu'une fois : si on les a déjà, le bonus reste au sol pour les autres.

Un robot éliminé, joueur ou IA, relâche tous les bonus qu'il a ramassés sur des cases libres autour de lui. Chacun peut
les prendre, pendant 7 s comme les autres.

Une bombe lancée passe au-dessus des caisses et des robots, mais pas des pierres. Sur un robot, elle l'assomme et
rebondit d'une case ; sur une caisse, elle rebondit jusqu'à la prochaine case libre. Si aucune case ne convient, elle
retombe aux pieds du lanceur.

## Organisation

| Fichier | Rôle |
| --- | --- |
| `game/game.go` | Règles du jeu, sans réseau ni affichage |
| `game/moves.go` | Coup de pied, lancer, étourdissement |
| `game/bot.go` | Robots IA : prévision du feu, chemins sûrs, choix d'un objectif |
| `game/game_test.go` | Tests des règles (`go test ./...`) |
| `server.go` | WebSocket, pseudo, menu, liste des salles, boucle à 30 ticks/s |
| `hub.go` | Une salle : attente, robots, chat, partie en cours |
| `server_test.go`, `hub_test.go` | Tests du menu, des salles et des délais |
| `web/main.js` | Relie réseau, écrans et plateau |
| `web/ui.js` | Écrans, chat, HUD : **à réécrire avec le mini-framework** |
| `web/board.js` | Plateau, interpolation à 60 fps, mesure des images |
| `web/input.js` | Clavier |
| `mini-framework/` | Framework maison ([documentation](mini-framework/README.md)), son TodoMVC et ses tests |

Le plateau (`board.js`) est animé à chaque image hors du rendu du framework, qui ne gère que les écrans.

Serveur lancé, le TodoMVC est sur <http://localhost:8080/mini-framework/todomvc/> et les tests du framework sur <http://localhost:8080/mini-framework/tests/>.

Le client n'envoie que ses touches. Le serveur décide de tout le reste.

## Inspiration

Certaines règles et durées ont été relevées dans le projet de fan
[Super-Bomberman-6-Unity](https://github.com/MauricioSuporte/Super-Bomberman-6-Unity).
Aucun code ni aucune image n'en est repris.

## Crédits

Police : Press Start 2P, sous licence SIL Open Font License (`web/font/LICENSE.txt`).

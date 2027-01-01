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

Commandes : flèches ou ZQSD, Espace pour poser une bombe, Entrée pour le chat.

L'écran d'accueil s'ouvre en premier : Espace (ou un clic) mène au choix du pseudo.

Le premier joueur choisit la taille de la salle (2, 3 ou 4). Ensuite, chaque joueur choisit un robot parmi 8 et le
valide. Un robot ne peut être pris qu'une fois.

Le premier joueur peut aussi remplir les places libres avec des **IA**, et donc jouer seul contre elles. Une IA est
toujours prête et cède son robot si un joueur le veut.

Chaque IA a son niveau : facile, normal (par défaut), difficile ou extrême. Une nouvelle IA reprend le dernier niveau
choisi, et les niveaux sont gardés d'une partie à l'autre. Les réglages sont dans `skills`, au début de `game/bot.go`.

La partie démarre de deux façons :

- **Tous les robots sont validés** et la salle est complète : décompte de 10 s, sans attendre les 20 s.
- **Sinon, délais du sujet** : 20 s d'attente à partir de 2 joueurs, puis 10 s. À 4 joueurs, les 10 s démarrent aussitôt.

Ces délais ne comptent que les humains : seul contre des IA, la partie attend la validation.

Le décompte à l'écran est le même dans les deux cas. Il n'y en a jamais qu'un : s'il est déjà lancé,
valider ne le relance pas.

Un bonus non ramassé clignote au bout de 5 s et disparaît 2 s plus tard.

## Bonus

| Bonus | Effet |
| --- | --- |
| Bombe, portée, vitesse | +1 bombe, +1 case de flamme, déplacement plus rapide |
| Soin | Rend un cœur perdu (reste au sol si on a ses 3 cœurs) |
| Coup de pied | Avancer contre une bombe la pousse jusqu'au prochain obstacle |
| Lancer | Espace sur sa bombe la lance à 2 cases |

Le coup de pied et le lancer ne se prennent qu'une fois : si on les a déjà, le bonus reste au sol pour les autres.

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
| `hub.go` | WebSocket, salle d'attente, chat, boucle à 30 ticks/s |
| `hub_test.go` | Tests de la salle d'attente et des délais |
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

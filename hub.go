package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode"

	"explode/game"
)

const (
	minPlayers = 2 // l'audit teste le délai de 20 s avec deux joueurs
	maxPlayers = 4
	robotCount = 8 // images web/img/player-0.png à player-7.png

	resumeMin = 3 * time.Second  // temps laissé au minimum quand une validation est annulée
	botsAlone = 20 * time.Second // temps laissé aux IA pour finir quand tous les humains sont éliminés
	endDelay  = 6 * time.Second
)

// hub est une salle : ses joueurs, sa salle d'attente et sa partie. Le serveur (server.go) en gère plusieurs.
type hub struct {
	wait, countdown time.Duration

	clients  map[*client]bool
	players  []*client // ordre d'arrivée
	botLevel int       // niveau des prochaines IA : le dernier choisi, « normal » au départ
	code     string    // code de la partie, pour la rejoindre
	public   bool      // visible dans la liste des parties
	size     int       // nombre de joueurs choisi par le premier arrivé, 0 au départ
	phase    string    // idle, waiting, countdown, ready, playing, ended
	deadline time.Time
	resume   struct { // minuterie à reprendre si quelqu'un annule sa validation
		phase    string
		deadline time.Time
	}
	lastLeft  int
	lastTimes string // derniers délais de validation envoyés
	game      *game.Game
	humansOut time.Time // moment où le dernier humain a été éliminé
}

func newHub(wait, countdown time.Duration) *hub {
	return &hub{
		wait: wait, countdown: countdown, clients: map[*client]bool{}, phase: "idle", botLevel: game.Normal,
	}
}

func (h *hub) handle(m message) {
	c := m.from
	switch m.T {
	case "chat":
		text := clean(m.Text, 200)
		if c.nick == "" || text == "" || time.Since(c.lastChat) < 300*time.Millisecond {
			return
		}
		c.lastChat = time.Now()
		h.broadcast(map[string]any{"t": "chat", "from": c.nick, "text": text})
	case "robot":
		h.chooseRobot(c, m.N)
	case "ready":
		h.setReady(c, m.N == 1)
	case "addbot":
		h.addBot(c)
	case "delbot":
		h.removeBot(c, m.Nick)
	case "level":
		h.setBotLevel(c, m.Nick, m.N)
	case "size":
		h.chooseSize(c, m.N)
	case "dir":
		if h.phase == "playing" && c.id >= 0 {
			h.game.SetDir(c.id, m.D)
		}
	case "bomb":
		if h.phase == "playing" && c.id >= 0 {
			h.game.WantBomb(c.id)
		}
	}
}

// addPlayer fait entrer un joueur dans la salle. Elle renvoie la raison d'un refus, ou "".
func (h *hub) addPlayer(c *client) string {
	switch {
	case !h.inLobby():
		return "Cette partie a déjà commencé."
	case len(h.players) >= h.capacity():
		return "Cette partie est complète."
	case h.nickTaken(c.nick):
		return "Ton pseudo est déjà pris dans cette partie."
	}

	for c.robot = 0; h.robotTaken(c.robot); { // premier robot libre, modifiable ensuite
		c.robot++
	}
	c.room, c.id, c.ready = h, -1, false
	c.limit = time.Now().Add(h.wait)
	if h.phase == "waiting" { // seuls comptent les 20 s du dernier arrivé
		h.setTimer("waiting", h.wait)
	}
	h.clients[c] = true
	h.players = append(h.players, c)
	if h.hostIsTimed() { // salle publique complète : le premier joueur a le même délai que le dernier arrivé
		h.host().limit = c.limit
	}
	h.refreshLobby()

	return ""
}

// chooseRobot change le robot d'un joueur dans la salle d'attente. Un robot pris par un humain est refusé ;
// une IA cède le sien et reçoit celui du joueur en échange.
func (h *hub) chooseRobot(c *client, n int) {
	if c.nick == "" || !h.canEdit() || c.ready || n < 0 || n >= robotCount || n == c.robot {
		return
	}
	for _, p := range h.players {
		if p.robot == n {
			if !p.bot {
				return
			}
			p.robot = c.robot
		}
	}

	c.robot = n
	h.sendLobby()
}

// setReady valide ou annule le choix du robot, tant que le décompte n'est pas lancé.
func (h *hub) setReady(c *client, ready bool) {
	if c.nick == "" || !h.canEdit() || h.size == 0 || c.ready == ready {
		return
	}

	c.ready = ready
	c.limit = time.Now().Add(h.wait) // après une annulation, un nouveau délai
	h.refreshLobby()
}

// chooseSize fixe le nombre de joueurs. Seul le premier arrivé peut le faire.
func (h *hub) chooseSize(c *client, n int) {
	if c != h.host() || !h.canEdit() || n < minPlayers || n > maxPlayers || n < len(h.players) {
		return
	}

	if h.size == 0 { // personne ne pouvait valider avant : les délais partent maintenant
		h.restartLimits()
	}
	h.size = n
	c.limit = time.Now().Add(h.wait) // utile si ce nouveau nombre rend la salle complète
	h.refreshLobby()
}

// host est le premier humain arrivé : il règle la salle.
func (h *hub) host() *client {
	for _, p := range h.players {
		if !p.bot && !p.away {
			return p
		}
	}

	return nil
}

// humans compte les humains connectés.
func (h *hub) humans() int {
	n := 0
	for _, p := range h.players {
		if !p.bot && !p.away {
			n++
		}
	}

	return n
}

var botNames = []string{"IA Boulon", "IA Turbo", "IA Rouille", "IA Piston", "IA Vis"}

// addBot ajoute une IA à la demande du premier joueur, s'il reste une place. Une partie publique n'en accepte pas.
func (h *hub) addBot(c *client) {
	if h.public || c != h.host() || !h.canEdit() || h.size == 0 || len(h.players) >= h.size {
		return
	}

	h.seatBot()
	h.refreshLobby()
}

// seatBot installe un robot contrôlé par l'ordinateur, toujours prêt.
func (h *hub) seatBot() {
	bot := &client{bot: true, ready: true, id: -1, level: h.botLevel}
	for _, name := range botNames { // plus de noms que de places : il en reste toujours un
		if !h.nickTaken(name) {
			bot.nick = name
			break
		}
	}
	for h.robotTaken(bot.robot) {
		bot.robot++
	}
	h.players = append(h.players, bot)
}

// setBotLevel change la difficulté d'une IA. Les suivantes seront créées au même niveau.
func (h *hub) setBotLevel(c *client, nick string, level int) {
	if c != h.host() || !h.canEdit() || level < game.Easy || level >= game.LevelCount {
		return
	}

	for _, p := range h.players {
		if p.bot && p.nick == nick {
			p.level, h.botLevel = level, level
			h.sendLobby()
			return
		}
	}
}

func (h *hub) removeBot(c *client, nick string) {
	if c != h.host() || !h.canEdit() {
		return
	}

	for i, p := range h.players {
		if p.bot && p.nick == nick {
			h.players = append(h.players[:i], h.players[i+1:]...)
			h.refreshLobby()
			return
		}
	}
}

func (h *hub) nickTaken(nick string) bool {
	for _, p := range h.players {
		if strings.EqualFold(p.nick, nick) {
			return true
		}
	}

	return false
}

func (h *hub) inLobby() bool { return h.phase != "playing" && h.phase != "ended" }

// canEdit : on ne change plus rien dans la salle dès que le décompte de 10 s est lancé.
func (h *hub) canEdit() bool { return h.phase == "idle" || h.phase == "waiting" }

func (h *hub) capacity() int {
	if h.size == 0 {
		return maxPlayers
	}

	return h.size
}

// allReady : la salle est complète et chacun a validé son robot.
func (h *hub) allReady() bool {
	for _, p := range h.players {
		if !p.ready {
			return false
		}
	}

	return h.size > 0 && len(h.players) == h.size
}

func (h *hub) robotTaken(n int) bool {
	for _, p := range h.players {
		if p.robot == n {
			return true
		}
	}

	return false
}

func (h *hub) remove(c *client) {
	if !h.clients[c] {
		return
	}

	delete(h.clients, c)
	c.room = nil
	if !h.inLobby() {
		h.setAway(c)
		return
	}

	for i, p := range h.players {
		if p == c {
			h.players = append(h.players[:i], h.players[i+1:]...)
			break
		}
	}

	h.refreshLobby()
}

// setAway garde la place d'un joueur déconnecté en pleine partie et confie son robot à une IA normale.
func (h *hub) setAway(c *client) {
	c.away = true
	h.game.AddBot(c.id, game.Normal)
	h.broadcast(map[string]any{"t": "away", "id": c.id, "away": true})
}

// quitGame fait sortir un joueur d'une partie en cours, à sa demande. Une IA normale finit à sa place.
// Sans jeton, ce siège ne peut plus être repris.
func (h *hub) quitGame(c *client) {
	delete(h.clients, c)
	c.room = nil
	h.players[c.id] = &client{nick: c.nick, id: c.id, robot: c.robot, away: true}
	h.game.AddBot(c.id, game.Normal)
	h.broadcast(map[string]any{"t": "away", "id": c.id, "away": true, "quit": true})
}

// abandoned : plus aucun humain, ni personne qui puisse revenir.
func (h *hub) abandoned() bool {
	for _, p := range h.players {
		if !p.bot && (!p.away || p.token != "" && !h.inLobby()) {
			return false
		}
	}

	return true
}

// comeBack rend sa place à un joueur : c est sa nouvelle connexion, seat l'ancienne.
func (h *hub) comeBack(c, seat *client) {
	c.nick, c.token, c.room = seat.nick, seat.token, h
	c.id, c.robot, c.ready = seat.id, seat.robot, seat.ready
	h.players[c.id] = c // pendant une partie, l'ordre des joueurs ne change pas
	h.game.RemoveBot(c.id)
	h.broadcast(map[string]any{"t": "away", "id": c.id, "away": false})

	h.clients[c] = true
	c.sendJSON(map[string]any{"t": "resumed", "nick": c.nick, "token": c.token, "lobby": h.lobby()})
	if h.phase == "playing" { // sinon la partie vient de finir : la salle d'attente arrive dans un instant
		h.sendStart(c)
	}
}

// restartLimits redonne à chacun son délai complet pour valider.
func (h *hub) restartLimits() {
	for _, p := range h.players {
		p.limit = time.Now().Add(h.wait)
	}
}

// hostIsTimed : le premier joueur n'a de limite que dans une partie publique complète, où tous l'attendent.
func (h *hub) hostIsTimed() bool { return h.public && len(h.players) == h.size }

// times donne à chaque joueur les secondes qui lui restent pour valider, 0 s'il n'a pas de limite
// ou s'il a déjà validé.
func (h *hub) times() []int {
	out := make([]int, len(h.players))
	for i, p := range h.players {
		if h.canEdit() && h.size > 0 && !p.ready && (p != h.host() || h.hostIsTimed()) {
			out[i] = max(1, secondsUntil(p.limit))
		}
	}

	return out
}

// validateLate valide d'office le robot des joueurs dont le délai est écoulé.
func (h *hub) validateLate(now time.Time) {
	late := false
	for i, left := range h.times() {
		if p := h.players[i]; left > 0 && !now.Before(p.limit) {
			p.ready, late = true, true
		}
	}
	if late {
		h.refreshLobby()
	}
}

// refreshLobby choisit la phase d'attente selon le nombre de joueurs et les validations.
//   - Tous ont validé et la salle est complète : décompte de 10 s (« ready »).
//   - Sinon, une partie privée démarre 20 s après la dernière arrivée (« waiting » puis « countdown »).
func (h *hub) refreshLobby() {
	humans := h.humans()
	if humans == 0 {
		h.players, h.size, h.botLevel = nil, 0, game.Normal // plus personne : le serveur va fermer la salle
	}

	if h.phase == "ready" && !h.allReady() { // validation annulée : on reprend la minuterie d'avant
		h.phase, h.deadline = h.resume.phase, h.resume.deadline
		if soonest := time.Now().Add(resumeMin); h.deadline.Before(soonest) {
			h.deadline = soonest
		}
	}

	switch {
	case len(h.players) < minPlayers || h.size == 0:
		h.phase = "idle"
	case h.public && !h.allReady(): // une partie publique attend d'être complète, puis la validation de chacun
		h.phase = "idle"
	case h.phase == "ready":
	case h.allReady():
		if h.phase == "idle" && humans >= minPlayers {
			h.setTimer("waiting", h.wait)
		}
		if h.phase != "countdown" { // sinon le décompte est déjà lancé : on le laisse finir
			h.resume.phase, h.resume.deadline = h.phase, h.deadline
			h.setTimer("ready", h.countdown)
		}
	case humans < minPlayers: // un seul humain et des IA : on attend qu'il valide
		h.phase = "idle"
	case h.phase == "idle":
		h.setTimer("waiting", h.wait)
	}

	// Le décompte d'une partie privée est lancé : des IA prennent les places encore libres.
	for h.phase == "countdown" && len(h.players) < h.size {
		h.seatBot()
	}

	h.sendLobby()
}

func (h *hub) setTimer(phase string, d time.Duration) {
	h.phase, h.deadline = phase, time.Now().Add(d)
}

func (h *hub) update(now time.Time) {
	h.validateLate(now)
	expired := !now.Before(h.deadline)
	switch h.phase {
	case "waiting", "countdown", "ready":
		if expired && h.phase == "waiting" {
			h.setTimer("countdown", h.countdown)
			for _, p := range h.players { // trop tard pour changer : chacun garde son robot actuel
				p.ready = true
			}
			h.refreshLobby()
		} else if expired {
			h.start()
			return
		}
	case "playing":
		h.game.ThinkBots()
		h.game.Step()
		h.broadcast(map[string]any{
			"t": "state", "tick": h.game.Tick, "players": h.game.Players,
			"bombs": orEmpty(h.game.Bombs), "flames": h.game.Flames(), "tiles": h.game.Changes(),
		})
		if over, winner := h.result(now); over {
			h.broadcast(map[string]any{"t": "end", "winner": winner})
			h.setTimer("ended", endDelay)
		}
	case "ended":
		if expired {
			h.phase, h.game = "idle", nil
			here := []*client{}
			for _, p := range h.players { // ceux qui ne sont pas revenus perdent leur place
				if !p.away {
					p.id, p.ready = -1, p.bot
					here = append(here, p)
				}
			}
			h.players = here
			h.restartLimits()
			h.refreshLobby()
		}
	}

	if h.inLobby() && h.size > 0 && (h.secondsLeft() != h.lastLeft || fmt.Sprint(h.times()) != h.lastTimes) {
		h.sendLobby() // une seconde de plus vient de passer
	}
}

// result dit si la partie est finie. Une fois tous les humains éliminés ou déconnectés, les IA ont un temps limité :
// ensuite, celle à qui il reste le plus de vies gagne.
func (h *hub) result(now time.Time) (bool, int) {
	over, winner := h.game.Over()
	if over {
		return true, winner
	}

	for _, p := range h.players {
		if !p.bot && !p.away && h.game.Players[p.id].Lives > 0 {
			h.humansOut = time.Time{}
			return false, -1
		}
	}
	if h.humansOut.IsZero() {
		h.humansOut = now
	}
	if now.Sub(h.humansOut) < botsAlone {
		return false, -1
	}

	best := 0
	for _, p := range h.game.Players {
		switch {
		case p.Lives > best:
			best, winner = p.Lives, p.ID
		case p.Lives == best:
			winner = -1 // égalité
		}
	}

	return true, winner
}

func (h *hub) start() {
	h.phase, h.humansOut = "playing", time.Time{}
	h.game = game.New(len(h.players), time.Now().UnixNano())

	for i, p := range h.players {
		p.id = i
		if p.bot {
			h.game.AddBot(i, p.level)
		}
	}
	for _, p := range h.players {
		if !p.bot {
			h.sendStart(p)
		}
	}
}

// sendStart envoie le plateau tel qu'il est, au début de la partie ou au retour d'un joueur.
func (h *hub) sendStart(c *client) {
	nicks, robots := h.roster()
	away := []bool{}
	for _, p := range h.players {
		away = append(away, p.away)
	}
	c.sendJSON(map[string]any{
		"t": "start", "you": c.id, "nicks": nicks, "robots": robots, "away": away, "w": game.W, "h": game.H,
		"rate": game.TickRate, "tiles": h.game.Tiles(),
	})
}

func (h *hub) secondsLeft() int {
	switch h.phase {
	case "waiting", "countdown", "ready":
	default:
		return 0
	}

	return secondsUntil(h.deadline)
}

func secondsUntil(t time.Time) int { return int((time.Until(t) + time.Second - 1) / time.Second) }

func (h *hub) sendLobby() {
	h.lastLeft, h.lastTimes = h.secondsLeft(), fmt.Sprint(h.times())
	h.broadcast(h.lobby())
}

// lobby décrit la salle d'attente.
func (h *hub) lobby() map[string]any {
	nicks, robots := h.roster()
	ready, bots, levels := []bool{}, []bool{}, []int{}
	for _, p := range h.players {
		ready = append(ready, p.ready)
		bots = append(bots, p.bot)
		levels = append(levels, p.level)
	}
	code := h.code
	if h.public { // elle se rejoint par la liste : son code ne sert qu'au serveur et au menu
		code = ""
	}
	host := ""
	if p := h.host(); p != nil {
		host = p.nick
	}

	return map[string]any{
		"t": "lobby", "phase": h.phase, "left": h.lastLeft, "code": code, "public": h.public,
		"nicks": nicks, "robots": robots, "ready": ready, "times": h.times(), "bots": bots, "levels": levels, "host": host, "size": h.size,
	}
}

// roster renvoie les pseudos et les robots, dans l'ordre des joueurs.
func (h *hub) roster() ([]string, []int) {
	nicks, robots := []string{}, []int{}
	for _, p := range h.players {
		nicks = append(nicks, p.nick)
		robots = append(robots, p.robot)
	}

	return nicks, robots
}

func (h *hub) broadcast(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Println("json:", err)
		return
	}

	for c := range h.clients {
		c.push(data)
	}
}

func orEmpty(b []*game.Bomb) []*game.Bomb {
	if b == nil {
		return []*game.Bomb{}
	}

	return b
}

// clean limite un texte et retire ce qui ne se voit pas ou déforme l'affichage des autres : caractères de
// contrôle, invisibles, sens d'écriture inversé, accents empilés.
func clean(s string, max int) string {
	marks := 0
	s = strings.Map(func(c rune) rune {
		if unicode.Is(unicode.M, c) {
			marks++
		} else {
			marks = 0
		}
		if marks > 2 || !unicode.IsPrint(c) && !unicode.IsSpace(c) {
			return -1
		}
		if unicode.IsSpace(c) {
			return ' '
		}
		return c
	}, s)

	r := []rune(strings.TrimSpace(s))
	if len(r) > max {
		r = r[:max]
	}

	return string(r)
}

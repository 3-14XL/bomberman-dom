package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"explode/game"

	"github.com/gorilla/websocket"
)

const (
	minPlayers = 2 // l'audit teste le délai de 20 s avec deux joueurs
	maxPlayers = 4
	robotCount = 8 // images web/img/player-0.png à player-7.png

	resumeMin = 3 * time.Second  // temps laissé au minimum quand une validation est annulée
	botsAlone = 20 * time.Second // temps laissé aux IA pour finir quand tous les humains sont éliminés
	endDelay  = 6 * time.Second
	writeWait = 5 * time.Second
	pongWait  = 30 * time.Second
)

type client struct {
	conn     *websocket.Conn
	send     chan []byte
	nick     string // vide tant que le joueur n'a pas rejoint
	id       int    // numéro dans la partie en cours, -1 sinon
	robot    int    // robot choisi, unique dans la salle
	ready    bool   // robot validé
	level    int    // difficulté d'une IA, de game.Easy à game.Extreme
	bot      bool   // joueur contrôlé par l'ordinateur : ni connexion, ni chat
	lastChat time.Time
}

type message struct {
	from *client
	T    string `json:"t"`
	Nick string `json:"nick"`
	Text string `json:"text"`
	D    string `json:"d"`
	N    int    `json:"n"`
}

// hub possède tout l'état. Seule la goroutine run y touche : aucun mutex nécessaire.
type hub struct {
	join, leave     chan *client
	in              chan message
	wait, countdown time.Duration

	clients  map[*client]bool
	players  []*client // ordre d'arrivée
	botLevel int       // niveau des prochaines IA : le dernier choisi, « normal » au départ
	size     int       // nombre de joueurs choisi par le premier arrivé, 0 au départ
	phase    string    // idle, waiting, countdown, ready, playing, ended
	deadline time.Time
	resume   struct { // minuterie à reprendre si quelqu'un annule sa validation
		phase    string
		deadline time.Time
	}
	lastLeft  int
	game      *game.Game
	humansOut time.Time // moment où le dernier humain a été éliminé
}

func newHub(wait, countdown time.Duration) *hub {
	return &hub{
		join: make(chan *client), leave: make(chan *client), in: make(chan message, 64),
		wait: wait, countdown: countdown, clients: map[*client]bool{}, phase: "idle", botLevel: game.Normal,
	}
}

func (h *hub) run() {
	tick := time.NewTicker(time.Second / game.TickRate)
	defer tick.Stop()

	for {
		select {
		case c := <-h.join:
			h.clients[c] = true
			h.sendLobby()
		case c := <-h.leave:
			h.remove(c)
		case m := <-h.in:
			if h.clients[m.from] {
				h.handle(m)
			}
		case now := <-tick.C:
			h.update(now)
		}
	}
}

func (h *hub) handle(m message) {
	c := m.from
	switch m.T {
	case "join":
		h.addPlayer(c, m.Nick)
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

func (h *hub) addPlayer(c *client, nick string) {
	nick = clean(nick, 12)
	reason := ""
	switch {
	case c.nick != "":
		return
	case nick == "":
		reason = "Choisis un pseudo."
	case h.phase == "playing" || h.phase == "ended":
		reason = "Une partie est en cours, réessaie dans un instant."
	case len(h.players) >= h.capacity():
		reason = "La salle est pleine."
	}

	if h.nickTaken(nick) {
		reason = "Ce pseudo est déjà pris."
	}

	if reason != "" {
		h.sendTo(c, map[string]any{"t": "error", "text": reason})
		return
	}

	c.nick = nick
	for c.robot = 0; h.robotTaken(c.robot); { // premier robot libre, modifiable ensuite
		c.robot++
	}
	h.players = append(h.players, c)
	h.sendTo(c, map[string]any{"t": "joined", "nick": nick})
	h.refreshLobby()
}

// chooseRobot change le robot d'un joueur dans la salle d'attente. Un robot pris par un humain est refusé ;
// une IA cède le sien et reçoit celui du joueur en échange.
func (h *hub) chooseRobot(c *client, n int) {
	if c.nick == "" || !h.inLobby() || c.ready || n < 0 || n >= robotCount || n == c.robot {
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

// setReady valide ou annule le choix du robot.
func (h *hub) setReady(c *client, ready bool) {
	if c.nick == "" || !h.inLobby() || h.size == 0 || c.ready == ready {
		return
	}

	c.ready = ready
	h.refreshLobby()
}

// chooseSize fixe le nombre de joueurs. Seul le premier arrivé peut le faire.
func (h *hub) chooseSize(c *client, n int) {
	if c != h.host() || !h.inLobby() || n < minPlayers || n > maxPlayers || n < len(h.players) {
		return
	}

	h.size = n
	h.refreshLobby()
}

// host est le premier humain arrivé : il règle la salle.
func (h *hub) host() *client {
	for _, p := range h.players {
		if !p.bot {
			return p
		}
	}

	return nil
}

func (h *hub) humans() int {
	n := 0
	for _, p := range h.players {
		if !p.bot {
			n++
		}
	}

	return n
}

var botNames = []string{"IA Boulon", "IA Turbo", "IA Rouille", "IA Piston", "IA Vis"}

// addBot ajoute un robot contrôlé par l'ordinateur, toujours prêt, sur une place libre.
func (h *hub) addBot(c *client) {
	if c != h.host() || !h.inLobby() || h.size == 0 || len(h.players) >= h.size {
		return
	}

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
	h.refreshLobby()
}

// setBotLevel change la difficulté d'une IA. Les suivantes seront créées au même niveau.
func (h *hub) setBotLevel(c *client, nick string, level int) {
	if c != h.host() || !h.inLobby() || level < game.Easy || level >= game.LevelCount {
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
	if c != h.host() || !h.inLobby() {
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
	close(c.send)

	for i, p := range h.players {
		if p == c {
			h.players = append(h.players[:i], h.players[i+1:]...)
			break
		}
	}

	if h.phase == "playing" && c.id >= 0 {
		h.game.Kill(c.id)
	}
	if !h.inLobby() && h.humans() == 0 { // des IA seules n'ont pas besoin de jouer
		h.phase, h.game = "idle", nil
	}
	if h.inLobby() {
		h.refreshLobby()
	}
}

// refreshLobby choisit la phase d'attente selon le nombre de joueurs et les validations.
// Les délais du sujet (20 s puis 10 s) courent toujours : ils servent si quelqu'un ne valide pas.
func (h *hub) refreshLobby() {
	humans := h.humans()
	if humans == 0 {
		h.players, h.size, h.botLevel = nil, 0, game.Normal // plus personne : le prochain arrivé choisira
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
	case humans == maxPlayers && h.phase != "countdown":
		h.setTimer("countdown", h.countdown)
	case h.phase == "idle":
		h.setTimer("waiting", h.wait)
	}

	h.sendLobby()
}

func (h *hub) setTimer(phase string, d time.Duration) {
	h.phase, h.deadline = phase, time.Now().Add(d)
}

func (h *hub) update(now time.Time) {
	expired := !now.Before(h.deadline)
	switch h.phase {
	case "waiting", "countdown", "ready":
		if expired && h.phase == "waiting" {
			h.setTimer("countdown", h.countdown)
		} else if expired {
			h.start()
			return
		}
		if left := h.secondsLeft(); left != h.lastLeft {
			h.sendLobby()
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
			for _, p := range h.players {
				p.id, p.ready = -1, p.bot
			}
			h.refreshLobby()
		}
	}
}

// result dit si la partie est finie. Une fois tous les humains éliminés, les IA ont un temps limité :
// ensuite, celle à qui il reste le plus de vies gagne.
func (h *hub) result(now time.Time) (bool, int) {
	over, winner := h.game.Over()
	if over {
		return true, winner
	}

	for _, p := range h.players {
		if !p.bot && h.game.Players[p.id].Lives > 0 {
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
	nicks, robots := h.roster()
	for _, p := range h.players {
		if p.bot {
			continue
		}
		h.sendTo(p, map[string]any{
			"t": "start", "you": p.id, "nicks": nicks, "robots": robots, "w": game.W, "h": game.H,
			"rate": game.TickRate, "tiles": h.game.Tiles(),
		})
	}
}

func (h *hub) secondsLeft() int {
	switch h.phase {
	case "waiting", "countdown", "ready":
	default:
		return 0
	}

	return int((time.Until(h.deadline) + time.Second - 1) / time.Second)
}

func (h *hub) sendLobby() {
	h.lastLeft = h.secondsLeft()

	nicks, robots := h.roster()
	ready, bots, levels := []bool{}, []bool{}, []int{}
	for _, p := range h.players {
		ready = append(ready, p.ready)
		bots = append(bots, p.bot)
		levels = append(levels, p.level)
	}
	host := ""
	if p := h.host(); p != nil {
		host = p.nick
	}
	h.broadcast(map[string]any{
		"t": "lobby", "phase": h.phase, "left": h.lastLeft,
		"nicks": nicks, "robots": robots, "ready": ready, "bots": bots, "levels": levels, "host": host, "size": h.size,
	})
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
		h.push(c, data)
	}
}

func (h *hub) sendTo(c *client, v any) {
	if data, err := json.Marshal(v); err == nil {
		h.push(c, data)
	}
}

// push n'attend jamais : un client trop lent est déconnecté plutôt que de ralentir la partie.
func (h *hub) push(c *client, data []byte) {
	select {
	case c.send <- data:
	default:
		c.conn.Close() // readLoop se terminera et appellera leave
	}
}

func orEmpty(b []*game.Bomb) []*game.Bomb {
	if b == nil {
		return []*game.Bomb{}
	}

	return b
}

func clean(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > max {
		r = r[:max]
	}

	return string(r)
}

// Par défaut, gorilla refuse les connexions venant d'un autre site.
var upgrader = websocket.Upgrader{}

func (h *hub) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	c := &client{conn: conn, send: make(chan []byte, 128), id: -1}
	h.join <- c
	go c.writeLoop()
	c.readLoop(h)
}

func (c *client) readLoop(h *hub) {
	defer func() { h.leave <- c; c.conn.Close() }()

	c.conn.SetReadLimit(2048)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error { return c.conn.SetReadDeadline(time.Now().Add(pongWait)) })
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}

		var m message
		if json.Unmarshal(data, &m) == nil {
			m.from = c
			h.in <- m
		}
	}
}

func (c *client) writeLoop() {
	ping := time.NewTicker(pongWait / 3)
	defer func() { ping.Stop(); c.conn.Close() }()

	for {
		kind, data := websocket.PingMessage, []byte(nil)
		select {
		case d, ok := <-c.send:
			if !ok {
				return
			}
			kind, data = websocket.TextMessage, d
		case <-ping.C:
		}

		c.conn.SetWriteDeadline(time.Now().Add(writeWait))
		if c.conn.WriteMessage(kind, data) != nil {
			return
		}
	}
}

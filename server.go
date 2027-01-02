package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"explode/game"

	"github.com/gorilla/websocket"
)

const (
	maxRooms  = 50  // parties en même temps
	maxConns  = 400 // connexions en même temps : 50 parties de 4, et autant de monde dans les menus
	writeWait = 5 * time.Second
	tryEvery  = 500 * time.Millisecond
	pongWait  = 6 * time.Second // sans réponse pendant ce temps, le joueur est considéré comme déconnecté
)

type client struct {
	conn     *websocket.Conn
	send     chan []byte
	nick     string    // vide tant que le joueur n'a pas choisi de pseudo
	room     *hub      // salle où il se trouve, nil dans le menu
	id       int       // numéro dans la partie en cours, -1 sinon
	robot    int       // robot choisi, unique dans la salle
	ready    bool      // robot validé
	level    int       // difficulté d'une IA, de game.Easy à game.Extreme
	bot      bool      // joueur contrôlé par l'ordinateur : ni connexion, ni chat
	away     bool      // déconnecté en pleine partie : une IA joue à sa place
	token    string    // secret du joueur, qui lui permet de reprendre sa place
	limit    time.Time // fin du délai pour valider son robot
	lastChat time.Time
	lastTry  time.Time // dernier code de partie essayé
}

type message struct {
	from *client
	T    string `json:"t"`
	Nick string `json:"nick"`
	Text string `json:"text"`
	D    string `json:"d"`
	N    int    `json:"n"`

	Token  string   `json:"token"`  // « resume » : jeton de l'onglet, s'il vient de perdre la connexion
	Tokens []string `json:"tokens"` // « resume » : jetons connus du navigateur, le plus récent d'abord
}

// server accueille les connexions, tient le menu et distribue les messages aux salles.
// Il possède tout l'état. Seule la goroutine run y touche : aucun mutex nécessaire.
type server struct {
	join, leave     chan *client
	in              chan message
	wait, countdown time.Duration

	clients  map[*client]bool
	rooms    map[string]*hub // code -> salle
	conns    atomic.Int32    // connexions ouvertes, modifié par serveWS
	lastList []byte          // dernière liste publique envoyée, pour ne rien renvoyer d'identique
}

func newServer(wait, countdown time.Duration) *server {
	return &server{
		join: make(chan *client), leave: make(chan *client), in: make(chan message, 64),
		wait: wait, countdown: countdown, clients: map[*client]bool{}, rooms: map[string]*hub{},
	}
}

func (s *server) run() {
	tick := time.NewTicker(time.Second / game.TickRate)
	defer tick.Stop()

	for {
		select {
		case c := <-s.join:
			s.clients[c] = true
		case c := <-s.leave:
			s.drop(c)
		case m := <-s.in:
			if s.clients[m.from] {
				s.handle(m)
				s.sendList()
			}
		case now := <-tick.C:
			for _, room := range s.rooms {
				room.update(now)
				s.closeIfEmpty(room)
			}
			s.sendList()
		}
	}
}

// handle traite les messages du menu et transmet les autres à la salle du joueur.
func (s *server) handle(m message) {
	c := m.from
	switch {
	case c.nick == "":
		switch m.T {
		case "join":
			s.chooseNick(c, m.Nick)
		case "resume":
			s.resume(c, m.Token, m.Tokens)
		}
	case c.room == nil:
		switch m.T {
		case "join": // retour à la page du pseudo
			s.chooseNick(c, m.Nick)
		case "create":
			s.createRoom(c, m.N == 1)
		case "enter":
			s.enterRoom(c, m.Text)
		}
	case m.T == "leave":
		switch room := c.room; {
		case room.canEdit():
			s.leaveRoom(c)
		case room.inLobby(): // décompte lancé : plus rien ne change
			return
		default:
			room.quitGame(c)
			s.closeIfEmpty(room)
		}
		s.sendMenu(c)
	default:
		c.room.handle(m)
	}
}

func (s *server) chooseNick(c *client, nick string) {
	nick = strings.Join(strings.Fields(clean(nick, 12)), " ") // deux espaces de suite s'affichent comme un seul
	if nick == "" {
		c.sendError("Choisis un pseudo.")
		return
	}
	if s.nickUsed(nick, c) {
		c.sendError("Ce pseudo est déjà pris, choisis-en un autre.")
		return
	}

	c.nick, c.token = nick, newToken()
	c.sendJSON(map[string]any{"t": "joined", "nick": nick, "token": c.token})
	s.sendMenu(c)
}

// nickUsed : un pseudo est réservé tant que son joueur est connecté, ou peut encore revenir dans sa partie.
// Les noms des IA ne sont jamais disponibles.
func (s *server) nickUsed(nick string, except *client) bool {
	for c := range s.clients {
		if c != except && strings.EqualFold(c.nick, nick) {
			return true
		}
	}
	for _, room := range s.rooms {
		for _, p := range room.players {
			if p.away && p.token != "" && strings.EqualFold(p.nick, nick) {
				return true
			}
		}
	}
	for _, name := range botNames {
		if strings.EqualFold(name, nick) {
			return true
		}
	}

	return false
}

// resume rend sa place à un joueur déconnecté en pleine partie.
func (s *server) resume(c *client, own string, tokens []string) {
	// L'onglet a pu perdre le réseau sans que le serveur le sache encore : on ferme son ancienne connexion.
	for old := range s.clients {
		if own != "" && old.token == own {
			old.sendJSON(map[string]any{"t": "replaced"})
			s.drop(old)
		}
	}

	for _, token := range append([]string{own}, tokens...) {
		for _, room := range s.rooms {
			for _, p := range room.players {
				if p.away && token != "" && p.token == token {
					room.comeBack(c, p)
					return
				}
			}
		}
	}
	c.sendJSON(map[string]any{"t": "noresume"})
}

func (s *server) createRoom(c *client, public bool) {
	if len(s.rooms) >= maxRooms {
		c.sendError("Trop de parties en cours, réessaie plus tard.")
		return
	}

	room := newHub(s.wait, s.countdown)
	room.public = public
	for room.code = newCode(); s.rooms[room.code] != nil; { // déjà pris : on retire au sort
		room.code = newCode()
	}
	s.rooms[room.code] = room
	room.addPlayer(c)
}

func (s *server) enterRoom(c *client, code string) {
	if time.Since(c.lastTry) < tryEvery { // empêche de deviner un code en les essayant tous
		c.sendError("Attends un instant avant de réessayer.")
		return
	}
	c.lastTry = time.Now()

	room := s.rooms[strings.ToUpper(clean(code, 5))]
	if room == nil {
		c.sendError("Aucune partie avec ce code.")
		return
	}
	if reason := room.addPlayer(c); reason != "" {
		c.sendError(reason)
	}
}

// leaveRoom fait sortir un joueur de sa salle.
func (s *server) leaveRoom(c *client) {
	room := c.room
	if room == nil {
		return
	}

	room.remove(c)
	s.closeIfEmpty(room)
}

// closeIfEmpty ferme une salle abandonnée. Si des joueurs déconnectés peuvent revenir, la partie va jusqu'au
// bout (20 s au plus, voir result).
func (s *server) closeIfEmpty(room *hub) {
	if room.abandoned() {
		delete(s.rooms, room.code)
	}
}

func (s *server) drop(c *client) {
	if !s.clients[c] {
		return
	}

	s.leaveRoom(c)
	delete(s.clients, c)
	close(c.send)
}

// --- Liste des parties publiques ---

type listing struct {
	Code  string `json:"code"`
	Host  string `json:"host"`
	Count int    `json:"count"`
	Size  int    `json:"size"`
}

// openRooms liste les parties publiques que l'on peut encore rejoindre.
func (s *server) openRooms() []listing {
	list := []listing{}
	for _, r := range s.rooms {
		if r.public && r.size > 0 && r.inLobby() && len(r.players) < r.size {
			list = append(list, listing{r.code, r.host().nick, len(r.players), r.size})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Code < list[j].Code })

	return list
}

func (s *server) sendMenu(c *client) {
	c.sendJSON(map[string]any{"t": "menu", "rooms": s.openRooms()})
}

// sendList prévient les joueurs du menu quand la liste a changé.
func (s *server) sendList() {
	data, err := json.Marshal(map[string]any{"t": "rooms", "rooms": s.openRooms()})
	if err != nil || bytes.Equal(data, s.lastList) {
		return
	}

	s.lastList = data
	for c := range s.clients {
		if c.nick != "" && c.room == nil {
			c.push(data)
		}
	}
}

const codeChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// newCode tire au hasard 5 caractères alphanumériques en capitales, par exemple « K7X2M ».
func newCode() string {
	code := make([]byte, 5)
	for i := range code {
		// Générateur sécurisé du système ; rand.Int donne la même chance à chaque caractère.
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeChars))))
		if err != nil {
			log.Fatal("générateur aléatoire indisponible : ", err)
		}
		code[i] = codeChars[n.Int64()]
	}

	return string(code)
}

// newToken tire un jeton impossible à deviner.
func newToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		log.Fatal("hasard du système indisponible : ", err)
	}

	return hex.EncodeToString(b)
}

// --- Connexions ---

func (c *client) sendError(text string) { c.sendJSON(map[string]any{"t": "error", "text": text}) }

func (c *client) sendJSON(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Println("json:", err)
		return
	}

	c.push(data)
}

// push n'attend jamais : un client trop lent est déconnecté plutôt que de ralentir les parties.
func (c *client) push(data []byte) {
	select {
	case c.send <- data:
	default:
		c.conn.Close() // readLoop se terminera et appellera leave
	}
}

// Par défaut, gorilla refuse les connexions venant d'un autre site.
var upgrader = websocket.Upgrader{}

func (s *server) serveWS(w http.ResponseWriter, r *http.Request) {
	defer s.conns.Add(-1)
	if s.conns.Add(1) > maxConns {
		http.Error(w, "Serveur complet, réessaie plus tard.", http.StatusServiceUnavailable)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	c := &client{conn: conn, send: make(chan []byte, 128), id: -1}
	s.join <- c
	go c.writeLoop()
	c.readLoop(s)
}

func (c *client) readLoop(s *server) {
	defer func() { s.leave <- c; c.conn.Close() }()

	c.conn.SetReadLimit(2048)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error { return c.conn.SetReadDeadline(time.Now().Add(pongWait)) })
	var pace pace
	for {
		time.Sleep(pace.next(time.Now()))
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}

		var m message
		if json.Unmarshal(data, &m) == nil {
			m.from = c
			s.in <- m
		}
	}
}

// pace limite un client à 40 messages par seconde, avec une réserve de 2 s. Au-delà, on lit plus lentement
// au lieu d'ignorer des messages : un joueur qui relâche une touche ne reste jamais bloqué.
type pace struct{ due time.Time }

func (p *pace) next(now time.Time) time.Duration {
	const every, reserve = time.Second / 40, 2 * time.Second
	if oldest := now.Add(-reserve); p.due.Before(oldest) {
		p.due = oldest
	}
	p.due = p.due.Add(every)

	return p.due.Sub(now) // négatif : aucune attente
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

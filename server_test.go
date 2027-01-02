package main

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
	"time"
)

func testServer() *server { return newServer(20*time.Second, 10*time.Second) }

func visitor(s *server, nick string) *client {
	c := &client{send: make(chan []byte, 10000), id: -1}
	s.clients[c] = true
	if nick != "" {
		s.handle(message{from: c, T: "join", Nick: nick})
	}
	return c
}

// received renvoie tout ce que le client a reçu, puis vide sa file.
func received(c *client) string {
	var all strings.Builder
	for len(c.send) > 0 {
		all.Write(<-c.send)
	}
	return all.String()
}

func create(s *server, c *client, public, size int) *hub {
	s.handle(message{from: c, T: "create", N: public})
	s.handle(message{from: c, T: "size", N: size})
	return c.room
}

func TestRoomCode(t *testing.T) {
	format := regexp.MustCompile("^[0-9A-Z]{5}$")
	seen, used := map[string]bool{}, map[rune]bool{}
	for i := 0; i < 200; i++ {
		c := newCode()
		if !format.MatchString(c) {
			t.Fatalf("code invalide : %q", c)
		}
		seen[c] = true
		for _, r := range c {
			used[r] = true
		}
	}
	if len(used) != 36 {
		t.Fatalf("%d caractères utilisés, attendu 26 lettres et 10 chiffres", len(used))
	}
	if len(seen) < 190 {
		t.Fatalf("codes trop répétés : %d différents sur 200", len(seen))
	}
}

func TestNickComesFirst(t *testing.T) {
	s := testServer()
	c := visitor(s, "")
	s.handle(message{from: c, T: "create", N: 1})
	s.handle(message{from: c, T: "join", Nick: "   "})
	if len(s.rooms) != 0 || c.nick != "" {
		t.Fatal("pas de partie sans pseudo")
	}
}

func TestPublicRoomIsListedAndPrivateIsNot(t *testing.T) {
	s := testServer()
	ana, bob, zoe := visitor(s, "Ana"), visitor(s, "Bob"), visitor(s, "Zoé")
	s.handle(message{from: ana, T: "create", N: 1})
	if len(s.openRooms()) != 0 {
		t.Fatal("pas dans la liste avant le choix du nombre de joueurs")
	}
	s.handle(message{from: ana, T: "size", N: 2})
	private := create(s, bob, 0, 2)
	list := s.openRooms()
	if len(list) != 1 || list[0].Host != "Ana" || list[0].Count != 1 || list[0].Size != 2 {
		t.Fatalf("seule la partie publique doit apparaître : %+v", list)
	}
	received(zoe)
	s.sendList()
	if msg := received(zoe); !strings.Contains(msg, ana.room.code) || strings.Contains(msg, private.code) {
		t.Fatalf("le code privé ne doit jamais sortir : %s", msg)
	}
	s.handle(message{from: zoe, T: "enter", Text: ana.room.code})
	if zoe.room != ana.room || len(s.openRooms()) != 0 {
		t.Fatal("la partie est complète : elle quitte la liste")
	}
}

func TestEnterWithCode(t *testing.T) {
	s := testServer()
	ana, bob, zoe := visitor(s, "Ana"), visitor(s, "Bob"), visitor(s, "Zoé")
	room := create(s, ana, 0, 2)
	s.handle(message{from: bob, T: "enter", Text: "?????"})
	if bob.room != nil || !strings.Contains(received(bob), "Aucune partie avec ce code") {
		t.Fatal("code inconnu : message attendu")
	}
	bob.lastTry = time.Time{}
	s.handle(message{from: bob, T: "enter", Text: " " + strings.ToLower(room.code) + " "})
	if bob.room != room {
		t.Fatal("le code doit marcher en minuscules et avec des espaces")
	}
	s.handle(message{from: zoe, T: "enter", Text: room.code})
	if zoe.room != nil || !strings.Contains(received(zoe), "complète") {
		t.Fatal("partie complète : refus attendu")
	}
}

func TestNicksAreUnique(t *testing.T) {
	s := testServer()
	room, _, bob := playing(s) // Ana et Bob
	for _, nick := range []string{"Bob", " bOB ", "IA Boulon", "ia  turbo"} {
		c := visitor(s, nick)
		if c.nick != "" || !strings.Contains(received(c), "déjà pris") {
			t.Fatalf("%q doit être refusé", nick)
		}
		s.handle(message{from: c, T: "join", Nick: "Zoé"})
		if c.nick != "Zoé" {
			t.Fatal("un autre pseudo doit passer ensuite")
		}
		s.handle(message{from: c, T: "join", Nick: "zoé"})
		if c.nick != "zoé" {
			t.Fatal("on peut reprendre son propre pseudo")
		}
		s.drop(c) // Zoé redevient libre
	}

	s.drop(bob)
	if visitor(s, "Bob").nick != "" {
		t.Fatal("Bob peut revenir dans sa partie : son pseudo reste réservé")
	}
	room.game.Kill(1)
	room.update(time.Now())
	pass(room, endDelay)
	if visitor(s, "Bob").nick != "Bob" {
		t.Fatal("après la partie, le pseudo de Bob est libre")
	}
}

func TestRoomsAreIndependent(t *testing.T) {
	s := testServer()
	a, b, c := visitor(s, "A"), visitor(s, "B"), visitor(s, "C")
	r1 := create(s, a, 1, 2)
	r2 := create(s, c, 1, 2)
	s.handle(message{from: b, T: "enter", Text: r1.code})
	s.handle(message{from: a, T: "ready", N: 1})
	s.handle(message{from: b, T: "ready", N: 1})
	pass(r1, 10*time.Second)
	if r1.phase != "playing" || r2.phase != "idle" {
		t.Fatalf("phases %q et %q", r1.phase, r2.phase)
	}
	received(c)
	s.handle(message{from: a, T: "chat", Text: "secret"})
	r1.update(time.Now())
	if msg := received(c); msg != "" {
		t.Fatalf("l'autre salle ne doit rien recevoir : %s", msg)
	}
	s.handle(message{from: visitor(s, "D"), T: "enter", Text: r1.code})
	if len(r1.clients) != 2 {
		t.Fatal("on n'entre pas dans une partie commencée")
	}
}

func TestLeaveAndCleanup(t *testing.T) {
	s := testServer()
	a, b := visitor(s, "A"), visitor(s, "B")
	room := create(s, a, 0, 3)
	s.handle(message{from: b, T: "enter", Text: room.code})
	s.handle(message{from: a, T: "leave"})
	if a.room != nil || room.host() != b || !strings.Contains(received(a), `"t":"menu"`) {
		t.Fatal("A revient au menu et B devient l'hôte")
	}
	s.handle(message{from: b, T: "addbot"})
	s.drop(b)
	if len(s.rooms) != 0 {
		t.Fatal("une salle sans humain doit être fermée")
	}
	if create(s, a, 0, 2) == nil {
		t.Fatal("A doit pouvoir recréer une partie")
	}
}

// playing lance une partie entre Ana et Bob.
func playing(s *server) (*hub, *client, *client) {
	ana, bob := visitor(s, "Ana"), visitor(s, "Bob")
	room := create(s, ana, 0, 2)
	s.handle(message{from: bob, T: "enter", Text: room.code})
	s.handle(message{from: ana, T: "ready", N: 1})
	s.handle(message{from: bob, T: "ready", N: 1})
	pass(room, 10*time.Second)
	return room, ana, bob
}

func TestDisconnectedPlayerIsReplacedThenComesBack(t *testing.T) {
	s := testServer()
	room, ana, bob := playing(s)
	room.game.Players[1].Lives = 2
	received(ana)
	s.drop(bob)
	if !strings.Contains(received(ana), `"away":true`) {
		t.Fatal("Ana doit être prévenue")
	}
	if room.phase != "playing" || room.game.Players[1].Lives != 2 {
		t.Fatal("la partie continue et le robot de Bob garde ses vies")
	}
	x, y := room.game.Players[1].X, room.game.Players[1].Y
	moved := false
	for i := 0; i < 300 && !moved; i++ {
		room.update(time.Now())
		moved = room.game.Players[1].X != x || room.game.Players[1].Y != y
	}
	if !moved {
		t.Fatal("une IA doit jouer à la place de Bob")
	}

	thief := visitor(s, "")
	s.handle(message{from: thief, T: "resume", Tokens: []string{"", "faux"}})
	if thief.room != nil || !strings.Contains(received(thief), "noresume") {
		t.Fatal("un mauvais jeton ne donne rien")
	}

	received(ana)
	back := visitor(s, "")
	s.handle(message{from: back, T: "resume", Tokens: []string{"ancien", bob.token}})
	msg := received(back)
	if room.players[1] != back || back.nick != "Bob" || !strings.Contains(msg, `"t":"start"`) || !strings.Contains(msg, room.code) {
		t.Fatalf("Bob doit reprendre sa place : %s", msg)
	}
	if !strings.Contains(received(ana), `"away":false`) {
		t.Fatal("Ana doit savoir que Bob est revenu")
	}
	s.handle(message{from: back, T: "dir", D: ""})
	x = room.game.Players[1].X
	for i := 0; i < 60; i++ {
		room.game.ThinkBots()
		room.game.Step()
	}
	if d := room.game.Players[1].X - x; d > 1 || d < -1 {
		t.Fatal("l'IA ne doit plus bouger le robot de Bob")
	}
}

func TestTokenDoesNotStealAConnectedSeat(t *testing.T) {
	s := testServer()
	room, _, bob := playing(s)
	tab := visitor(s, "")
	s.handle(message{from: tab, T: "resume", Tokens: []string{bob.token}})
	if tab.room != nil || room.players[1] != bob {
		t.Fatal("un deuxième onglet ne prend pas la place d'un joueur connecté")
	}
	// Mais le même onglet, qui a perdu le réseau avant que le serveur le sache, remplace sa connexion.
	s.handle(message{from: tab, T: "resume", Token: bob.token})
	if room.players[1] != tab || s.clients[bob] {
		t.Fatal("la nouvelle connexion doit remplacer l'ancienne")
	}
}

func TestAbsentPlayerLosesSeatAfterTheGame(t *testing.T) {
	s := testServer()
	room, ana, bob := playing(s)
	s.drop(bob)
	room.game.Kill(1)
	room.update(time.Now())
	pass(room, endDelay)
	if !room.inLobby() || len(room.players) != 1 || room.host() != ana {
		t.Fatal("Ana revient seule dans la salle d'attente")
	}
}

func TestEverybodyDisconnects(t *testing.T) {
	s := testServer()
	room, ana, bob := playing(s)
	s.drop(ana)
	s.drop(bob)
	if s.rooms[room.code] == nil {
		t.Fatal("la salle attend un retour")
	}
	now := time.Now()
	room.result(now)
	if over, _ := room.result(now.Add(botsAlone)); !over {
		t.Fatal("sans retour, la partie doit finir au bout de 20 s")
	}
	room.game.Kill(0)
	room.game.Kill(1)
	room.update(time.Now())
	pass(room, endDelay)
	s.closeIfEmpty(room)
	if len(s.rooms) != 0 {
		t.Fatal("la salle vide doit être fermée")
	}
}

func TestChangeNickFromTheMenu(t *testing.T) {
	s := testServer()
	c := visitor(s, "Ana")
	s.handle(message{from: c, T: "join", Nick: "Zoé"})
	if c.nick != "Zoé" || !strings.Contains(received(c), `"t":"menu"`) {
		t.Fatal("on doit pouvoir changer de pseudo depuis le menu")
	}
	create(s, c, 0, 2)
	s.handle(message{from: c, T: "join", Nick: "Bob"})
	if c.nick != "Zoé" {
		t.Fatal("le pseudo ne change plus une fois dans une partie")
	}
}

func TestQuitDuringTheGame(t *testing.T) {
	s := testServer()
	room, ana, bob := playing(s)
	received(ana)
	received(bob)
	token := bob.token
	s.handle(message{from: bob, T: "leave"})
	if bob.room != nil || !strings.Contains(received(bob), `"t":"menu"`) {
		t.Fatal("Bob revient au menu")
	}
	if room.phase != "playing" || !strings.Contains(received(ana), `"quit":true`) {
		t.Fatal("la partie continue et Ana est prévenue")
	}

	// Ni un jeton vide ni celui de Bob ne redonnent cette place : il l'a quittée exprès.
	for _, tokens := range [][]string{{""}, {token}} {
		tab := visitor(s, "")
		s.handle(message{from: tab, T: "resume", Tokens: tokens})
		if tab.room != nil {
			t.Fatal("la place quittée ne se reprend pas")
		}
	}
	if other := create(s, bob, 0, 2); other == nil || other == room || bob.away {
		t.Fatal("Bob peut créer une autre partie")
	}

	s.handle(message{from: ana, T: "leave"})
	if s.rooms[room.code] != nil {
		t.Fatal("tout le monde est parti : la partie s'arrête")
	}
}

func TestQuitWaitsForDisconnectedPlayer(t *testing.T) {
	s := testServer()
	room, ana, bob := playing(s)
	s.drop(bob)
	s.handle(message{from: ana, T: "leave"})
	if s.rooms[room.code] == nil {
		t.Fatal("Bob, déconnecté, peut encore revenir")
	}
	back := visitor(s, "")
	s.handle(message{from: back, T: "resume", Tokens: []string{bob.token}})
	if back.room != room {
		t.Fatal("Bob doit retrouver sa place")
	}
}

func TestNoQuitDuringCountdown(t *testing.T) {
	s := testServer()
	ana, bob := visitor(s, "Ana"), visitor(s, "Bob")
	room := create(s, ana, 0, 2)
	s.handle(message{from: bob, T: "enter", Text: room.code})
	s.handle(message{from: ana, T: "ready", N: 1})
	s.handle(message{from: bob, T: "ready", N: 1})
	s.handle(message{from: bob, T: "leave"})
	if bob.room != room || room.phase != "ready" {
		t.Fatal("on ne quitte pas pendant le décompte")
	}
}

func TestCodesCannotBeTriedInARow(t *testing.T) {
	s := testServer()
	room, c := create(s, visitor(s, "Ana"), 0, 2), visitor(s, "Bob")
	s.handle(message{from: c, T: "enter", Text: "AAAA?"})
	s.handle(message{from: c, T: "enter", Text: room.code})
	if c.room != nil {
		t.Fatal("deux essais de suite : le second doit attendre")
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"  Zoé  ":                   "Zoé",
		"Ze\u0301":                  "Ze\u0301",
		"A\u200bn\u200ea":           "Ana",
		"x\u202Egnp":                "xgnp",
		"a\nb\tc\x00":               "a b c",
		"e\u0301\u0301\u0301\u0301": "e\u0301\u0301",
		"\u200b\u200b":              "",
		"<b>😀</b>":                  "<b>😀</b>", // affiché comme du texte, jamais comme du HTML
	} {
		if got := clean(in, 20); got != want {
			t.Errorf("clean(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestPace(t *testing.T) {
	var p pace
	now := time.Now()
	for i := 0; i < 80; i++ {
		if p.next(now) > 0 {
			t.Fatalf("message %d ralenti : la réserve est de 80", i)
		}
	}
	if p.next(now) <= 0 {
		t.Fatal("au-delà, il faut ralentir")
	}
	if p.next(now.Add(5*time.Second)) > 0 {
		t.Fatal("la réserve se reconstitue")
	}
}

// Des messages quelconques, dans n'importe quel ordre, ne doivent jamais faire planter le serveur.
func TestRandomMessages(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	types := strings.Fields("join create enter leave resume chat robot ready addbot delbot level size dir bomb ??")
	texts := []string{"", "Ana", "IA Boulon", "up", "left", "zzz", "\u202e", strings.Repeat("é", 500)}
	for round := 0; round < 40; round++ {
		s := testServer()
		cs := []*client{}
		for i := 0; i < 6; i++ {
			cs = append(cs, visitor(s, ""))
		}
		for i := 0; i < 1500; i++ {
			n := rnd.Intn(len(cs))
			c := cs[n]
			if rnd.Intn(60) == 0 {
				s.drop(c)
				cs[n] = visitor(s, "")
				continue
			}
			text := texts[rnd.Intn(len(texts))]
			if rnd.Intn(3) == 0 {
				for code := range s.rooms {
					text = code
				}
			}
			c.lastTry = time.Time{}
			s.handle(message{
				from: c, T: types[rnd.Intn(len(types))], Nick: texts[rnd.Intn(len(texts))], Text: text, D: text,
				N:     []int{-1 << 62, -1, 0, 1, 2, 3, 4, 7, 8, 1 << 62}[rnd.Intn(10)],
				Token: cs[rnd.Intn(len(cs))].token, Tokens: []string{"", cs[rnd.Intn(len(cs))].token},
			})
			for _, c := range cs {
				if !s.clients[c] { // « resume » a pu remplacer cette connexion
					continue
				}
				received(c)
			}
			for i := range cs {
				if !s.clients[cs[i]] {
					cs[i] = visitor(s, "")
				}
			}
			for _, room := range s.rooms {
				if rnd.Intn(20) == 0 {
					room.deadline = time.Time{}
				}
				room.update(time.Now())
				s.closeIfEmpty(room)
			}
			s.sendList()
		}
	}
}

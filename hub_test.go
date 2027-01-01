package main

import (
	"fmt"
	"testing"
	"time"

	"explode/game"
)

// room crée une salle avec n joueurs, sans réseau.
func room(n, size int) (*hub, []*client) {
	h := newHub(20*time.Second, 10*time.Second)
	var cs []*client
	for i := 0; i < n; i++ {
		c := &client{nick: fmt.Sprintf("J%d", i+1), send: make(chan []byte, 10000), id: -1}
		h.addPlayer(c)
		cs = append(cs, c)
		if i == 0 && size > 0 {
			h.chooseSize(c, size)
		}
	}
	return h, cs
}

func expect(t *testing.T, h *hub, phase string, left int) {
	t.Helper()
	if h.phase != phase || h.secondsLeft() != left {
		t.Fatalf("phase %q, %d s ; attendu %q, %d s", h.phase, h.secondsLeft(), phase, left)
	}
}

// pass fait comme si d s'était écoulé.
func pass(h *hub, d time.Duration) {
	h.deadline = h.deadline.Add(-d)
	h.resume.deadline = h.resume.deadline.Add(-d)
	for _, p := range h.players {
		p.limit = p.limit.Add(-d)
	}
	h.update(time.Now())
}

func TestSubjectTimersWithTwoPlayers(t *testing.T) {
	h, _ := room(2, 2)
	expect(t, h, "waiting", 20)
	pass(h, 20*time.Second)
	expect(t, h, "countdown", 10)
	pass(h, 10*time.Second)
	if h.phase != "playing" || len(h.game.Players) != 2 {
		t.Fatal("la partie doit commencer à 2 joueurs")
	}
}

// Partie privée : chaque arrivée relance les 20 s, même la quatrième.
func TestLastArrivalRestartsPrivateTimer(t *testing.T) {
	h, _ := room(2, 4)
	for _, nick := range []string{"J3", "J4"} {
		pass(h, 15*time.Second)
		expect(t, h, "waiting", 5)
		h.addPlayer(&client{nick: nick, send: make(chan []byte, 10000), id: -1})
		expect(t, h, "waiting", 20)
	}
	pass(h, 20*time.Second)
	if h.secondsLeft() != 10 {
		t.Fatal("les 10 s partent 20 s après la dernière arrivée")
	}
}

// Chacun a 20 s pour valider, sauf le premier joueur.
func TestEachPlayerHasHisOwnLimit(t *testing.T) {
	for _, public := range []bool{false, true} {
		h, cs := room(1, 4)
		h.public = public
		add := func(nick string) *client {
			c := &client{nick: nick, send: make(chan []byte, 10000), id: -1}
			h.addPlayer(c)
			return c
		}
		pass(h, time.Minute)
		b := add("B")
		pass(h, 12*time.Second)
		c := add("C")
		if got := fmt.Sprint(h.times()); got != "[0 8 20]" {
			t.Fatalf("délais %s, attendu [0 8 20]", got)
		}
		pass(h, 8*time.Second)
		if !b.ready || c.ready || cs[0].ready {
			t.Fatal("seul B a dépassé son délai")
		}
		h.setReady(b, false)
		if b.ready || h.times()[1] != 20 {
			t.Fatal("après une annulation, un nouveau délai de 20 s")
		}
	}
}

func TestLimitsWaitForTheSize(t *testing.T) {
	h, cs := room(2, 0)
	pass(h, time.Minute)
	if cs[1].ready {
		t.Fatal("on ne peut pas valider avant le choix du nombre de joueurs")
	}
	h.chooseSize(cs[0], 3)
	if h.times()[1] != 20 {
		t.Fatal("le délai part au choix du nombre de joueurs")
	}
}

// Partie publique : les 10 s attendent la validation du dernier joueur. Le premier n'a de délai qu'une fois
// la salle complète, le même que celui du dernier arrivé.
func TestPublicCountdownNeedsEveryValidation(t *testing.T) {
	h, cs := room(1, 3)
	h.public = true
	add := func(nick string) *client {
		c := &client{nick: nick, send: make(chan []byte, 10000), id: -1}
		h.addPlayer(c)
		return c
	}
	b := add("B")
	pass(h, time.Minute)
	if cs[0].ready || !b.ready {
		t.Fatal("salle incomplète : pas de limite pour le premier joueur")
	}
	c := add("C")
	if got := fmt.Sprint(h.times()); got != "[20 0 20]" {
		t.Fatalf("délais %s, attendu [20 0 20]", got)
	}
	h.setReady(c, true)
	pass(h, 19*time.Second)
	expect(t, h, "idle", 0)
	pass(h, time.Second)
	if !cs[0].ready {
		t.Fatal("le premier joueur est validé d'office")
	}
	expect(t, h, "ready", 10)
}

func TestShrinkingPublicRoomGivesHostFullLimit(t *testing.T) {
	h, cs := room(2, 3)
	h.public, h.phase = true, "idle"
	pass(h, time.Minute)
	h.chooseSize(cs[0], 2)
	if h.times()[0] != 20 {
		t.Fatal("la salle vient d'être complète : le premier joueur a 20 s")
	}
}

func TestNothingStartsBeforeSizeIsChosen(t *testing.T) {
	h, cs := room(3, 0)
	expect(t, h, "idle", 0)
	h.chooseSize(cs[1], 4)
	if h.size != 0 {
		t.Fatal("seul le premier arrivé choisit")
	}
	h.chooseSize(cs[0], 2)
	h.chooseSize(cs[0], 5)
	if h.size != 0 {
		t.Fatal("taille refusée : trop petite pour 3 joueurs, ou au-dessus de 4")
	}
	h.chooseSize(cs[0], 3)
	expect(t, h, "waiting", 20)
}

func TestRoomSizeLimitsPlayers(t *testing.T) {
	h, _ := room(3, 2)
	if len(h.players) != 2 {
		t.Fatalf("%d joueurs dans une salle de 2", len(h.players))
	}
}

func TestAllReadyStartsCountdown(t *testing.T) {
	for size := 2; size <= 4; size++ {
		h, cs := room(size, size)
		for i, c := range cs {
			if h.phase == "ready" {
				t.Fatalf("décompte lancé avec %d validations sur %d", i, size)
			}
			h.setReady(c, true)
		}
		expect(t, h, "ready", 10)
		pass(h, 10*time.Second)
		if h.phase != "playing" {
			t.Fatal("la partie doit commencer")
		}
	}
}

func TestReadyDoesNotRestartCountdown(t *testing.T) {
	h, cs := room(2, 2)
	pass(h, 20*time.Second)
	pass(h, 4*time.Second)
	expect(t, h, "countdown", 6)
	h.setReady(cs[0], true)
	h.setReady(cs[1], true)
	expect(t, h, "countdown", 6)
}

func TestReadyNeedsAFullRoom(t *testing.T) {
	h, cs := room(2, 3)
	h.setReady(cs[0], true)
	h.setReady(cs[1], true)
	expect(t, h, "waiting", 20)
}

func TestLeavingDuringReadyResumesTimer(t *testing.T) {
	h, cs := room(2, 2)
	pass(h, 5*time.Second)
	h.setReady(cs[0], true)
	h.setReady(cs[1], true)
	expect(t, h, "ready", 10)
	pass(h, time.Second)
	h.remove(cs[1])
	expect(t, h, "idle", 0)

	h, cs = room(3, 3)
	pass(h, 5*time.Second)
	for _, c := range cs {
		h.setReady(c, true)
	}
	pass(h, time.Second)
	h.remove(cs[2])
	expect(t, h, "waiting", 14)
}

func TestReadyLocksRobot(t *testing.T) {
	h, cs := room(2, 2)
	h.setReady(cs[0], true)
	h.chooseRobot(cs[0], 7)
	if cs[0].robot != 0 {
		t.Fatal("un robot validé ne change plus")
	}
	h.setReady(cs[0], false)
	h.chooseRobot(cs[0], 7)
	if cs[0].robot != 7 {
		t.Fatal("après annulation, on peut changer")
	}
}

func TestReadyIsResetAfterAGame(t *testing.T) {
	h, cs := room(2, 2)
	h.setReady(cs[0], true)
	h.setReady(cs[1], true)
	pass(h, 10*time.Second)
	h.game.Kill(1)
	h.update(time.Now())
	pass(h, endDelay)
	if cs[0].ready || cs[1].ready || h.size != 2 {
		t.Fatal("nouvelle partie : validations effacées, taille gardée")
	}
	expect(t, h, "waiting", 20)
}

func TestEmptyRoomForgetsSize(t *testing.T) {
	h, cs := room(1, 2)
	h.remove(cs[0])
	if h.size != 0 {
		t.Fatal("la taille doit être oubliée")
	}
}

func TestSoloAgainstBots(t *testing.T) {
	h, cs := room(1, 4)
	for i := 0; i < 5; i++ {
		h.addBot(cs[0])
	}
	if len(h.players) != 4 || h.humans() != 1 {
		t.Fatalf("%d joueurs, attendu 4", len(h.players))
	}
	expect(t, h, "idle", 0) // les délais du sujet ne concernent que les humains
	h.setReady(cs[0], true)
	expect(t, h, "ready", 10)
	pass(h, 10*time.Second)
	if h.phase != "playing" || len(h.game.Players) != 4 {
		t.Fatal("la partie doit commencer à 4")
	}
	for i := 0; i < 300; i++ {
		h.update(time.Now())
	}
	moved := false
	for _, p := range h.game.Players[1:] {
		moved = moved || p.Moving || len(h.game.Bombs) > 0 || p.X != float64(int(p.X))
	}
	if !moved {
		t.Fatal("les IA doivent jouer")
	}
}

func TestSubjectTimersStillRunWithBots(t *testing.T) {
	h, cs := room(2, 4)
	h.addBot(cs[0])
	expect(t, h, "waiting", 20)
	h.addBot(cs[0])
	expect(t, h, "waiting", 20)
	h.setReady(cs[0], true)
	h.setReady(cs[1], true)
	expect(t, h, "ready", 10)
}

func TestOnlyHostManagesBots(t *testing.T) {
	h, cs := room(2, 4)
	h.addBot(cs[1])
	if len(h.players) != 2 {
		t.Fatal("seul le premier joueur ajoute des IA")
	}
	h.addBot(cs[0])
	h.removeBot(cs[1], "IA Boulon")
	if len(h.players) != 3 {
		t.Fatal("seul le premier joueur retire des IA")
	}
	h.removeBot(cs[0], "J2")
	if len(h.players) != 3 {
		t.Fatal("on ne retire pas un humain")
	}
	h.remove(cs[0]) // l'hôte part : le suivant prend sa place, même derrière une IA
	h.removeBot(cs[1], "IA Boulon")
	if len(h.players) != 1 || h.host() != cs[1] {
		t.Fatal("le second humain doit devenir l'hôte")
	}
}

func TestBotGivesItsRobotToHuman(t *testing.T) {
	h, cs := room(1, 2)
	h.addBot(cs[0])
	h.chooseRobot(cs[0], 1)
	if cs[0].robot != 1 || h.players[1].robot != 0 {
		t.Fatalf("échange attendu, obtenu %d et %d", cs[0].robot, h.players[1].robot)
	}
}

func TestBotsLeaveWithLastHuman(t *testing.T) {
	h, cs := room(1, 2)
	h.addBot(cs[0])
	h.setReady(cs[0], true)
	h.remove(cs[0])
	if h.phase != "idle" || len(h.players) != 0 || h.size != 0 || h.game != nil {
		t.Fatal("la salle doit être libérée")
	}
	h.update(time.Now())
}

func TestBotsDoNotPlayForeverWithoutHumans(t *testing.T) {
	h, cs := room(1, 3)
	h.addBot(cs[0])
	h.addBot(cs[0])
	h.setReady(cs[0], true)
	pass(h, 10*time.Second)
	h.game.Kill(0)
	h.game.Players[1].Lives, h.game.Players[2].Lives = 2, 3
	now := time.Now()
	if over, _ := h.result(now); over {
		t.Fatal("les IA ont encore du temps")
	}
	if over, winner := h.result(now.Add(botsAlone)); !over || winner != 2 {
		t.Fatalf("l'IA avec le plus de vies doit gagner, obtenu %v %d", over, winner)
	}
}

func TestBotLevels(t *testing.T) {
	h, cs := room(1, 4)
	h.addBot(cs[0])
	if h.players[1].level != game.Normal {
		t.Fatal("niveau par défaut : normal")
	}
	h.setBotLevel(cs[0], h.players[1].nick, game.Extreme)
	h.addBot(cs[0])
	if h.players[1].level != game.Extreme || h.players[2].level != game.Extreme {
		t.Fatal("la nouvelle IA doit reprendre le dernier niveau choisi")
	}
	h.setBotLevel(cs[0], h.players[2].nick, game.Easy)
	h.setBotLevel(cs[0], h.players[2].nick, 9)
	h.setBotLevel(cs[0], "J1", game.Hard)
	if h.players[1].level != game.Extreme || h.players[2].level != game.Easy || h.players[0].level != 0 {
		t.Fatal("chaque IA a son propre niveau")
	}

	// D'une partie à l'autre, les niveaux restent.
	h.addBot(cs[0])
	h.setReady(cs[0], true)
	pass(h, 10*time.Second)
	h.game.Kill(0)
	h.game.Kill(1)
	h.game.Kill(2)
	h.update(time.Now())
	pass(h, endDelay)
	if !h.inLobby() || h.players[1].level != game.Extreme || h.players[2].level != game.Easy || h.players[3].level != game.Easy {
		t.Fatal("les niveaux doivent être conservés")
	}
	h.setBotLevel(cs[0], h.players[1].nick, game.Hard)
	if h.players[1].level != game.Hard {
		t.Fatal("on doit pouvoir encore changer le niveau")
	}
	h.remove(cs[0])
	if h.botLevel != game.Normal {
		t.Fatal("une salle vide revient au niveau normal")
	}
}

func TestOnlyHostSetsLevels(t *testing.T) {
	h, cs := room(2, 3)
	h.addBot(cs[0])
	h.setBotLevel(cs[1], h.players[2].nick, game.Easy)
	if h.players[2].level != game.Normal {
		t.Fatal("seul le premier joueur règle les niveaux")
	}
}

func TestCountdownFillsRoomWithBots(t *testing.T) {
	h, cs := room(2, 4)
	h.botLevel = 2
	pass(h, 19*time.Second)
	if len(h.players) != 2 {
		t.Fatal("pas d'IA ajoutée pendant les 20 s d'attente")
	}
	pass(h, time.Second)
	expect(t, h, "countdown", 10)
	if len(h.players) != 4 || h.humans() != 2 || h.players[2].level != 2 {
		t.Fatalf("%d joueurs dont %d humains, attendu 4 dont 2", len(h.players), h.humans())
	}

	h.removeBot(cs[0], h.players[2].nick)
	if len(h.players) != 4 {
		t.Fatal("une IA ne se retire pas pendant le décompte")
	}
	pass(h, 10*time.Second)
	if h.phase != "playing" || len(h.game.Players) != 4 {
		t.Fatal("la partie doit commencer à 4")
	}
}

func TestBotReplacesHumanWhoLeavesDuringCountdown(t *testing.T) {
	h, cs := room(3, 3)
	pass(h, 20*time.Second)
	pass(h, 4*time.Second)
	h.remove(cs[2])
	expect(t, h, "countdown", 6)
	if len(h.players) != 3 || h.humans() != 2 {
		t.Fatal("une IA doit prendre la place libérée")
	}
}

func TestPublicRoomWaitsUntilFull(t *testing.T) {
	h, cs := room(0, 0)
	h.public = true
	add := func(nick string) {
		c := &client{nick: nick, send: make(chan []byte, 10000), id: -1}
		h.addPlayer(c)
		cs = append(cs, c)
	}
	add("A")
	h.chooseSize(cs[0], 3)
	add("B")
	h.setReady(cs[0], true)
	h.setReady(cs[1], true)
	pass(h, time.Minute)
	expect(t, h, "idle", 0)
	if len(h.players) != 2 {
		t.Fatal("aucune IA ne doit arriver d'elle-même")
	}

	add("C")
	expect(t, h, "idle", 0)
	h.setReady(cs[2], true)
	expect(t, h, "ready", 10)
	h.remove(cs[2])
	expect(t, h, "idle", 0)
	if len(h.players) != 2 {
		t.Fatal("la place libérée attend un joueur, pas une IA")
	}

	h.addBot(cs[0])
	if len(h.players) != 2 {
		t.Fatal("pas d'IA dans une partie publique")
	}
	if h.lobby()["code"] != "" {
		t.Fatal("pas de code affiché pour une partie publique")
	}
	add("D")
	h.setReady(cs[3], true)
	expect(t, h, "ready", 10)
	pass(h, 10*time.Second)
	if h.phase != "playing" {
		t.Fatal("la partie doit commencer une fois complète")
	}
}

func TestNothingChangesDuringCountdown(t *testing.T) {
	for _, phase := range []string{"countdown", "ready"} {
		h, cs := room(2, 3)
		h.addBot(cs[0])
		if phase == "ready" {
			h.setReady(cs[0], true)
			h.setReady(cs[1], true)
		} else {
			pass(h, 20*time.Second)
		}
		expect(t, h, phase, 10)

		before := fmt.Sprint(h.lobby())
		h.chooseRobot(cs[1], 7)
		h.setReady(cs[0], phase == "countdown")
		h.chooseSize(cs[0], 4)
		h.setBotLevel(cs[0], h.players[2].nick, 3)
		h.removeBot(cs[0], h.players[2].nick)
		h.addBot(cs[0])
		if after := fmt.Sprint(h.lobby()); after != before {
			t.Fatalf("%s : la salle a changé\n%s\n%s", phase, before, after)
		}
	}
}

package main

import (
	"fmt"
	"testing"
	"time"
)

// room crée une salle avec n joueurs, sans réseau.
func room(n, size int) (*hub, []*client) {
	h := newHub(20*time.Second, 10*time.Second)
	var cs []*client
	for i := 0; i < n; i++ {
		c := &client{send: make(chan []byte, 10000), id: -1}
		h.clients[c] = true
		h.addPlayer(c, fmt.Sprintf("J%d", i+1))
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
	h.update(time.Now())
}

func TestSubjectTimersWithTwoPlayers(t *testing.T) {
	h, _ := room(2, 4)
	expect(t, h, "waiting", 20)
	pass(h, 20*time.Second)
	expect(t, h, "countdown", 10)
	pass(h, 10*time.Second)
	if h.phase != "playing" || len(h.game.Players) != 2 {
		t.Fatal("la partie doit commencer à 2 joueurs")
	}
}

func TestSubjectTimersWithFourPlayers(t *testing.T) {
	h, _ := room(3, 4)
	expect(t, h, "waiting", 20)
	h, _ = room(4, 4)
	expect(t, h, "countdown", 10)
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
		if size == maxPlayers { // à 4, le décompte était déjà lancé par l'arrivée du dernier
			expect(t, h, "countdown", 10)
		} else {
			expect(t, h, "ready", 10)
		}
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

func TestCancelReadyResumesTimer(t *testing.T) {
	h, cs := room(2, 2)
	pass(h, 5*time.Second)
	h.setReady(cs[0], true)
	h.setReady(cs[1], true)
	expect(t, h, "ready", 10)
	pass(h, time.Second)
	h.setReady(cs[1], false)
	expect(t, h, "waiting", 14)

	h.setReady(cs[1], true)
	h.remove(cs[1])
	expect(t, h, "idle", 0)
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

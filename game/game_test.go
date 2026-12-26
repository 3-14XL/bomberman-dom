package game

import (
	"math"
	"math/rand"
	"testing"
)

// arena renvoie une partie à deux joueurs sans aucun bloc destructible.
func arena() *Game {
	g := New(2, 1)
	for y := range g.grid {
		for x := range g.grid[y] {
			if g.grid[y][x] == Block {
				g.grid[y][x] = Empty
			}
		}
	}
	return g
}

func steps(g *Game, n int) {
	for i := 0; i < n; i++ {
		g.Step()
	}
}

func TestStartsAreEscapable(t *testing.T) {
	for seed := int64(0); seed < 200; seed++ {
		g := New(4, seed)
		for _, s := range starts {
			dx, dy := 1, 1
			if s.x > W/2 {
				dx = -1
			}
			if s.y > H/2 {
				dy = -1
			}
			for _, c := range []cell{s, {s.x + dx, s.y}, {s.x + 2*dx, s.y}, {s.x, s.y + dy}, {s.x, s.y + 2*dy}} {
				if g.solid(c) {
					t.Fatalf("seed %d : case %v occupée", seed, c)
				}
			}
		}
	}
}

func TestBombFuseDamageAndInvulnerability(t *testing.T) {
	g := arena()
	g.WantBomb(0)
	g.Step()
	steps(g, fuseTicks-2)
	if g.Players[0].Lives != 3 || len(g.Bombs) != 1 {
		t.Fatal("la bombe a explosé trop tôt")
	}
	steps(g, flameTicks+5)
	if g.Players[0].Lives != 2 {
		t.Fatalf("vies = %d, attendu 2 (un seul coup par explosion)", g.Players[0].Lives)
	}
	if !g.Players[0].Safe {
		t.Fatal("le joueur devrait être invulnérable")
	}
}

func TestBombLimit(t *testing.T) {
	g := arena()
	g.Players[0].Speed = 7.5
	g.WantBomb(0)
	g.SetDir(0, "right")
	steps(g, 15)
	g.WantBomb(0)
	g.Step()
	if len(g.Bombs) != 1 {
		t.Fatalf("%d bombes posées, attendu 1", len(g.Bombs))
	}
}

func TestFlameStopsAtFirstBlock(t *testing.T) {
	g := arena()
	g.grid[1][3], g.grid[1][4] = Block, Block
	g.explode(&Bomb{X: 1, Y: 1, rng: 5})
	if g.grid[1][3] != Burning || g.grid[1][4] != Block {
		t.Fatal("la flamme doit brûler le premier bloc et s'arrêter")
	}
	if !g.solid(cell{3, 1}) {
		t.Fatal("un bloc qui brûle reste solide")
	}
	steps(g, flameTicks)
	if g.solid(cell{3, 1}) {
		t.Fatal("le bloc devrait avoir disparu")
	}
}

func TestDebrisFlyAwayFromTheBomb(t *testing.T) {
	want := map[string]cell{"up": {5, 4}, "down": {5, 6}, "left": {4, 5}, "right": {6, 5}}
	g := arena()
	for _, c := range want {
		g.grid[c.y][c.x] = Block
	}
	g.explode(&Bomb{X: 5, Y: 5, rng: 1})
	got := map[int]string{}
	for _, ch := range g.Changes() {
		got[ch.I] = ch.D
	}
	for dir, c := range want {
		if got[c.y*W+c.x] != dir {
			t.Fatalf("caisse %v : sens %q, attendu %q", c, got[c.y*W+c.x], dir)
		}
	}
	steps(g, flameTicks)
	for _, ch := range g.Changes() {
		if ch.D != "" {
			t.Fatal("le sens ne doit être envoyé qu'une fois")
		}
	}
}

func TestChainReaction(t *testing.T) {
	g := arena()
	g.Bombs = []*Bomb{{ID: 1, X: 5, Y: 5, rng: 2, Fuse: 1}, {ID: 2, X: 7, Y: 5, rng: 2, Fuse: 60}}
	g.Step()
	if len(g.Bombs) != 1 {
		t.Fatal("la seconde bombe doit attendre un court délai")
	}
	steps(g, chainTicks)
	if len(g.Bombs) != 0 {
		t.Fatal("la chaîne ne s'est pas propagée")
	}
}

func TestCanLeaveOwnBombButNotReturn(t *testing.T) {
	g := arena()
	p := g.Players[0]
	g.WantBomb(0)
	g.SetDir(0, "right")
	steps(g, 10)
	if p.X <= 1.5 {
		t.Fatalf("bloqué sur sa propre bombe : x=%v", p.X)
	}
	g.SetDir(0, "left")
	steps(g, 20)
	if p.X != 2 {
		t.Fatalf("x=%v, attendu 2 (la bombe bloque)", p.X)
	}
}

func TestCornerAssist(t *testing.T) {
	g := arena()
	p := g.Players[0]
	p.X = 1.7 // plus proche de la colonne 2, fermée par un mur en (2,2)
	g.SetDir(0, "down")
	steps(g, 20)
	if p.X != 1 || p.Y <= 1 {
		t.Fatalf("virage raté : (%v, %v)", p.X, p.Y)
	}
}

func TestPickupsAndWinner(t *testing.T) {
	g := arena()
	for _, it := range []byte{ItemB, ItemF, ItemS} {
		g.grid[1][1] = it
		g.Step()
	}
	p := g.Players[0]
	if p.Bombs != 2 || p.Range != 2 || p.Speed != 4 {
		t.Fatalf("bonus mal appliqués : %+v", p)
	}
	g.Kill(1)
	if over, w := g.Over(); !over || w != 0 {
		t.Fatal("le joueur 0 devrait gagner")
	}
}

func TestItemsBlinkThenDisappear(t *testing.T) {
	// On cherche une caisse qui lâche un bonus.
	var g *Game
	c := cell{5, 5}
	for g == nil || g.grid[c.y][c.x] == Empty {
		seed := int64(0)
		if g != nil {
			seed = g.rnd.Int63()
		}
		g = arena()
		g.rnd = rand.New(rand.NewSource(seed))
		g.burning[c] = 1
		g.Step()
	}
	if ch := g.Changes(); len(ch) != 1 || ch[0].O {
		t.Fatalf("un bonus neuf ne doit pas clignoter : %+v", ch)
	}

	steps(g, 5*TickRate-1)
	if len(g.Changes()) != 0 {
		t.Fatal("rien ne doit changer avant 5 s")
	}
	g.Step()
	if ch := g.Changes(); len(ch) != 1 || !ch[0].O {
		t.Fatalf("le bonus doit clignoter à 5 s : %+v", ch)
	}
	steps(g, 2*TickRate-1)
	if g.grid[c.y][c.x] == Empty {
		t.Fatal("le bonus a disparu trop tôt")
	}
	g.Step()
	if g.grid[c.y][c.x] != Empty || len(g.items) != 0 {
		t.Fatal("le bonus doit disparaître à 7 s")
	}
}

func TestPickedItemHasNoTimer(t *testing.T) {
	g := arena()
	g.set(cell{1, 1}, ItemB)
	g.items[cell{1, 1}] = g.Tick + itemTicks
	g.Step() // le joueur 0 est dessus
	if g.Players[0].Bombs != 2 || len(g.items) != 0 {
		t.Fatal("un bonus ramassé ne doit plus avoir de minuterie")
	}
}

// Des joueurs au hasard ne doivent jamais traverser un mur ni faire planter le moteur.
func TestRandomPlay(t *testing.T) {
	keys := []string{"up", "down", "left", "right", ""}
	for seed := int64(0); seed < 60; seed++ {
		g, r := New(4, seed), rand.New(rand.NewSource(seed))
		for i := 0; i < 3000; i++ {
			for id := range g.Players {
				if r.Intn(8) == 0 {
					g.SetDir(id, keys[r.Intn(5)])
				}
				if r.Intn(60) == 0 {
					g.WantBomb(id)
				}
			}
			g.Step()
			for _, p := range g.Players {
				c := p.cell()
				if k := g.grid[c.y][c.x]; k == Wall || k == Block || k == Burning {
					t.Fatalf("seed %d tick %d : joueur dans %c", seed, i, k)
				}
				if math.Abs(p.X-math.Round(p.X)) > 1e-6 && math.Abs(p.Y-math.Round(p.Y)) > 1e-6 {
					t.Fatalf("seed %d : joueur décalé sur deux axes (%v,%v)", seed, p.X, p.Y)
				}
			}
		}
	}
}

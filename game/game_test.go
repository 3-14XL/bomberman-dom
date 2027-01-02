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

func TestHealOnlyWhenHurt(t *testing.T) {
	g := arena()
	p := g.Players[0]
	g.grid[1][1] = ItemH
	g.Step()
	if p.Lives != 3 || g.grid[1][1] != ItemH {
		t.Fatal("à 3 cœurs, le soin doit rester au sol")
	}
	p.Lives = 1
	g.Step()
	if p.Lives != 2 || g.grid[1][1] != Empty {
		t.Fatalf("vies = %d, attendu 2", p.Lives)
	}
}

func TestOwnedSkillStaysForOthers(t *testing.T) {
	for _, item := range []byte{ItemK, ItemT} {
		g := arena()
		c := cell{1, 1}
		g.Players[0].Kick, g.Players[0].Throw = true, true
		g.set(c, item)
		g.items[c] = g.Tick + itemTicks
		steps(g, 10)
		if g.at(c) != item {
			t.Fatalf("%c : déjà acquis, il doit rester au sol", item)
		}
		steps(g, itemTicks-10)
		if g.at(c) != Empty {
			t.Fatalf("%c : il doit quand même disparaître à la fin de sa durée", item)
		}

		g.set(c, item)
		g.Players[1].X, g.Players[1].Y = 1, 1
		g.Step()
		if p := g.Players[1]; g.at(c) != Empty || p.Kick != (item == ItemK) || p.Throw != (item == ItemT) {
			t.Fatalf("%c : un autre joueur doit pouvoir le prendre", item)
		}
	}
}

// bombOn pose directement une bombe du joueur 0.
func bombOn(g *Game, x, y, fuse int) *Bomb {
	b := &Bomb{ID: 50 + len(g.Bombs), X: float64(x), Y: float64(y), rng: 1, Fuse: fuse}
	g.Bombs = append(g.Bombs, b)
	return b
}

func TestKickSlidesToObstacle(t *testing.T) {
	g := arena()
	b := bombOn(g, 2, 1, 1000)
	g.grid[1][8] = Block
	g.SetDir(0, "right")
	steps(g, 10)
	if b.X != 2 {
		t.Fatal("sans le bonus, la bombe ne doit pas bouger")
	}
	g.Players[0].Kick = true
	steps(g, 40)
	if b.X != 7 || b.Y != 1 || b.Rolling {
		t.Fatalf("bombe en (%v, %v), attendu (7, 1) contre la caisse", b.X, b.Y)
	}
}

func TestKickStopsAtRobot(t *testing.T) {
	g := arena()
	b := bombOn(g, 2, 1, 1000)
	g.Players[0].Kick = true
	g.Players[1].X, g.Players[1].Y = 6, 1
	g.SetDir(0, "right")
	steps(g, 40)
	if b.X != 5 || b.Rolling {
		t.Fatalf("bombe en %v, attendu 5, juste avant le robot", b.X)
	}
}

func TestRollingBombExplodesOnNearestCell(t *testing.T) {
	for fuse := 2; fuse < 25; fuse++ {
		g := arena()
		b := bombOn(g, 2, 1, fuse)
		g.kick(&Player{Kick: true}, cell{2, 1}, dirs["right"])
		steps(g, fuse)
		if len(g.Bombs) != 0 {
			t.Fatal("la bombe devait exploser")
		}
		c := b.cell()
		for _, n := range []cell{c, {c.x - 1, 1}, {c.x + 1, 1}} {
			if _, ok := g.flames[n]; !ok && g.at(n) != Wall {
				t.Fatalf("mèche %d : explosion mal centrée sur %v (bombe en %v)", fuse, c, b.X)
			}
		}
		if math.Abs(b.X-float64(c.x)) > 0.5 {
			t.Fatal("ce n'est pas l'intersection la plus proche")
		}
	}
}

// throwFrom lance une bombe depuis (3,5) vers la droite, après réglage du terrain.
func throwFrom(setup func(g *Game)) (*Game, *Bomb) {
	g := arena()
	p := g.Players[0]
	p.X, p.Y, p.Dir, p.Throw = 3, 5, "right", true
	b := bombOn(g, 3, 5, 1000)
	setup(g)
	g.WantBomb(0)
	g.Step()
	return g, b
}

func TestThrow(t *testing.T) {
	cases := []struct {
		name  string
		setup func(g *Game)
		x     float64
	}{
		{"2 cases", func(g *Game) {}, 5},
		{"par-dessus une caisse", func(g *Game) { g.grid[5][4] = Block }, 5},
		{"par-dessus un robot", func(g *Game) { g.Players[1].X, g.Players[1].Y = 4, 5 }, 5},
		{"rebond sur une caisse", func(g *Game) { g.grid[5][5] = Block }, 6},
		{"rebond sur trois caisses", func(g *Game) { g.grid[5][5], g.grid[5][6], g.grid[5][7] = Block, Block, Block }, 8},
		{"pierre juste devant", func(g *Game) { g.grid[5][4] = Wall }, 3},
		{"pierre à l'arrivée", func(g *Game) { g.grid[5][5] = Wall }, 3},
		{"caisse puis pierre", func(g *Game) { g.grid[5][5], g.grid[5][6] = Block, Wall }, 3},
		{"robot puis pierre", func(g *Game) { g.Players[1].X, g.Players[1].Y = 5, 5; g.grid[5][6] = Wall }, 3},
	}
	for _, c := range cases {
		g, b := throwFrom(c.setup)
		steps(g, 60)
		if b.air != nil || b.X != c.x || b.Y != 5 || b.Z != 0 {
			t.Errorf("%s : bombe en (%v, %v), attendu (%v, 5)", c.name, b.X, b.Y, c.x)
		}
		if g.Players[1].stun > 0 {
			t.Errorf("%s : le robot ne devait pas être assommé", c.name)
		}
	}
}

func TestThrowStunsAndBounces(t *testing.T) {
	g, b := throwFrom(func(g *Game) {
		g.Players[1].X, g.Players[1].Y = 5, 5
		g.SetDir(1, "right")
		g.Players[1].Speed = 0
	})
	steps(g, throwTicks+hopTicks)
	p := g.Players[1]
	if b.X != 6 || b.air != nil {
		t.Fatalf("la bombe doit rebondir en 6, elle est en %v", b.X)
	}
	if !p.Stun || p.Lives != 3 {
		t.Fatal("le robot doit être assommé, sans perdre de vie")
	}
	p.Speed = 3.5
	g.Step()
	if p.X != 5 {
		t.Fatal("un robot assommé ne bouge pas")
	}
	steps(g, stunTicks)
	if p.Stun {
		t.Fatal("le robot doit se réveiller")
	}
}

func TestThrownBombWaitsForLanding(t *testing.T) {
	g, b := throwFrom(func(g *Game) { g.Bombs[0].Fuse = 4 })
	steps(g, throwTicks-3)
	if len(g.Bombs) != 1 || len(g.flames) != 0 {
		t.Fatal("la bombe ne doit pas exploser en l'air")
	}
	steps(g, 4)
	if len(g.Bombs) != 0 || b.X != 5 {
		t.Fatal("elle doit exploser en atterrissant")
	}
}

func TestThrowNeedsBonus(t *testing.T) {
	g := arena()
	g.WantBomb(0)
	g.Step()
	g.WantBomb(0)
	steps(g, 20)
	if g.Bombs[0].X != 1 || g.Players[0].Act != "" {
		t.Fatal("sans le bonus, la bombe reste en place")
	}
}

// Des joueurs au hasard ne doivent jamais traverser un mur ni faire planter le moteur.
func TestRandomPlay(t *testing.T) {
	keys := []string{"up", "down", "left", "right", ""}
	for seed := int64(0); seed < 60; seed++ {
		g, r := New(4, seed), rand.New(rand.NewSource(seed))
		for _, p := range g.Players {
			p.Kick, p.Throw, p.Lives = true, true, 99
		}
		for i := 0; i < 3000; i++ {
			for id := range g.Players {
				if r.Intn(8) == 0 {
					g.SetDir(id, keys[r.Intn(5)])
				}
				if r.Intn(20) == 0 {
					g.WantBomb(id)
				}
			}
			g.Step()
			for _, b := range g.Bombs {
				if k := g.at(b.cell()); b.air == nil && (k == Wall || k == Block || k == Burning) {
					t.Fatalf("seed %d tick %d : bombe dans %c", seed, i, k)
				}
				if b.air == nil && !b.Rolling && (b.X != math.Round(b.X) || b.Y != math.Round(b.Y)) {
					t.Fatalf("seed %d : bombe arrêtée hors du quadrillage", seed)
				}
			}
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

func TestEliminatedRobotDropsItsItems(t *testing.T) {
	far := map[int]bool{}
	for seed := int64(0); seed < 30; seed++ {
		g := arena()
		g.rnd.Seed(seed)
		p := g.Players[0]
		p.X, p.Y = 7, 5
		for _, item := range []byte("bbfskt") {
			g.set(p.cell(), item)
			g.pickup(p)
		}
		p.Lives = 2
		g.set(p.cell(), ItemH)
		g.pickup(p)
		g.Changes()

		hurt := func() {
			g.flames[p.cell()] = g.Tick + 10
			p.invuln = 0
			g.damage()
		}
		hurt()
		hurt()
		if len(g.items) != 0 {
			t.Fatal("rien ne tombe tant qu'il reste une vie")
		}
		hurt()

		found := map[byte]int{}
		for c, end := range g.items {
			found[g.at(c)]++
			if _, hot := g.flames[c]; hot || end != g.Tick+itemTicks {
				t.Fatal("un bonus tombe hors des flammes, avec sa durée normale")
			}
			far[abs(c.x-7)+abs(c.y-5)] = true
		}
		if found['b'] != 2 || found['f'] != 1 || found['s'] != 1 || found['k'] != 1 || found['t'] != 1 || found['h'] != 1 {
			t.Fatalf("bonus relâchés : %v", found)
		}
		n := 0
		for _, c := range g.Changes() {
			if c.F == 5*W+7 {
				n++
			}
		}
		if n != 7 {
			t.Fatalf("%d bonus annoncés au client, attendu 7", n)
		}
		g.damage()
		if len(g.items) != 7 {
			t.Fatal("les bonus ne tombent qu'une fois")
		}
	}
	if len(far) < 4 {
		t.Fatalf("distances trop peu variées : %v", far)
	}
}

func TestDropWithoutRoom(t *testing.T) {
	g := arena()
	for y := range g.grid {
		for x := range g.grid[y] {
			if g.grid[y][x] == Empty {
				g.grid[y][x] = Block
			}
		}
	}
	g.grid[1][1], g.grid[1][2] = Empty, Empty
	g.flames[cell{1, 1}] = g.Tick + 10
	p := g.Players[0]
	p.Lives, p.bag = 1, []byte("bfs")
	g.damage()
	if len(g.items) != 1 || g.grid[1][2] != ItemB {
		t.Fatal("une seule case libre : un seul bonus")
	}
}

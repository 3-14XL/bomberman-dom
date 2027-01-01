package game

import (
	"testing"
	"time"
)

func botGame(n int, seed int64) *Game {
	g := New(n, seed)
	for i := 0; i < n; i++ {
		g.AddBot(i, Hard)
	}
	return g
}

func play(g *Game, ticks int) {
	for i := 0; i < ticks; i++ {
		g.ThinkBots()
		g.Step()
		if over, _ := g.Over(); over {
			return
		}
	}
}

// Seule sur la carte, une IA casse des caisses, ramasse des bonus et ne se blesse pas elle-même.
func TestBotAloneMinesSafely(t *testing.T) {
	hurt, blocks := 0, 0
	for seed := int64(0); seed < 20; seed++ {
		g := New(2, seed)
		g.AddBot(0, Hard)
		g.Players[1].invuln = 1 << 30 // figurant intouchable
		count := func() (n int) {
			for _, c := range g.Tiles() {
				if c == Block {
					n++
				}
			}
			return n
		}
		before := count()
		play(g, 40*TickRate)
		hurt += StartLives - g.Players[0].Lives
		blocks += before - count()
	}
	t.Logf("20 parties de 40 s : %d vies perdues, %d caisses cassées", hurt, blocks)
	if hurt > 0 {
		t.Errorf("l'IA s'est blessée %d fois toute seule", hurt)
	}
	if blocks < 20*10 {
		t.Errorf("l'IA ne casse presque rien : %d caisses", blocks)
	}
}

func TestBotFleesBomb(t *testing.T) {
	g := arena()
	g.AddBot(0, Hard)
	p := g.Players[0]
	p.X, p.Y = 5, 5
	g.Bombs = []*Bomb{{ID: 1, X: 5, Y: 6, rng: 4, Fuse: 40, owner: 1}}
	play(g, 60)
	if p.Lives != StartLives {
		t.Fatal("l'IA devait esquiver")
	}
}

func TestBotForeseesChainReaction(t *testing.T) {
	g := arena()
	g.Bombs = []*Bomb{
		{ID: 1, X: 3, Y: 5, rng: 2, Fuse: 20, owner: 0},
		{ID: 2, X: 5, Y: 5, rng: 3, Fuse: 55, owner: 0},
	}
	f := g.forecast(g.Players[0], nil)
	if !f.burns(cell{8, 5}, 20+chainTicks, 20+chainTicks) {
		t.Fatal("la seconde bombe doit être prévue juste après la première")
	}
	if f.burns(cell{8, 5}, 50, 60) {
		t.Fatal("elle ne doit plus être prévue à sa mèche d'origine")
	}
}

func TestBotNeverTrapsItself(t *testing.T) {
	g := arena()
	for _, c := range []cell{{2, 1}, {1, 2}} { // coin fermé : aucune issue
		g.grid[c.y][c.x] = Block
	}
	if g.escapable(g.Players[0], &bot{}, cell{1, 1}) {
		t.Fatal("aucune issue : il ne faut pas poser de bombe")
	}
}

func TestBotsFinishTheirGames(t *testing.T) {
	const games = 4
	finished, ticks := 0, 0
	start := time.Now()
	for seed := int64(0); seed < games; seed++ {
		g := botGame(4, seed)
		play(g, 300*TickRate)
		if over, _ := g.Over(); over {
			finished++
		}
		ticks += g.Tick
	}
	per := time.Since(start) / time.Duration(ticks)
	t.Logf("%d/%d parties finies en 5 min, durée moyenne %d s, %v par tick à 4 IA", finished, games, ticks/games/TickRate, per)
	if finished < games*3/4 {
		t.Errorf("les IA se battent trop peu : %d parties finies sur %d", finished, games)
	}
}

// duel fait jouer deux niveaux l'un contre l'autre et compte les vies perdues par chacun.
func duel(a, b, games int) (lostA, lostB int) {
	for seed := 0; seed < games; seed++ {
		g := New(2, int64(7000+seed))
		first := seed % 2 // chacun commence une fois sur deux dans chaque coin
		g.AddBot(first, a)
		g.AddBot(1-first, b)
		play(g, 150*TickRate)
		lostA += StartLives - g.Players[first].Lives
		lostB += StartLives - g.Players[1-first].Lives
	}
	return lostA, lostB
}

func TestHigherLevelsAreStronger(t *testing.T) {
	names := []string{"facile", "normal", "difficile", "extrême"}
	for _, pair := range [][2]int{{Easy, Normal}, {Normal, Hard}, {Normal, Extreme}} {
		weak, strong := duel(pair[0], pair[1], 10)
		t.Logf("vies perdues : %s %d, %s %d", names[pair[0]], weak, names[pair[1]], strong)
		if strong >= weak {
			t.Errorf("%s doit perdre moins de vies que %s", names[pair[1]], names[pair[0]])
		}
	}
}

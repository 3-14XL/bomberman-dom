package game

import "math"

// Coup de pied, lancer de bombe et étourdissement.

const (
	kickSpeed = 9.0 // cases par seconde

	throwTicks = 12 // vol de 2 cases : 0,4 s
	hopTicks   = 6  // rebond d'une case : 0,2 s
	throwHigh  = 1.2
	hopHigh    = 0.6

	stunTicks     = TickRate * 3 / 2 // robot assommé : 1,5 s
	kickPoseTicks = 6
	throwPose     = 9 // le lanceur reste sur place pendant son geste
)

// flight décrit une bombe en l'air.
type flight struct {
	from, to cell
	t, dur   int
	high     float64
	home     bool // retombe aux pieds du lanceur, quoi qu'il arrive
}

// --- Coup de pied ---

// kick fait glisser la bombe contre laquelle le joueur avance.
func (g *Game) kick(p *Player, c, d cell) {
	b := g.bombAt(c)
	if !p.Kick || b == nil || b.Rolling || !g.freeForBomb(add(c, d)) {
		return
	}
	b.Rolling, b.dir, b.next = true, d, c
	p.pose("kick", kickPoseTicks)
}

// slide avance une bombe poussée. À chaque centre de case, elle vérifie si la suivante est libre.
func (g *Game) slide(b *Bomb) {
	budget := kickSpeed * dt
	for b.Rolling {
		dx, dy := float64(b.next.x)-b.X, float64(b.next.y)-b.Y
		dist := math.Abs(dx) + math.Abs(dy) // un seul des deux est non nul
		if budget < dist {
			b.X += float64(b.dir.x) * budget
			b.Y += float64(b.dir.y) * budget
			break
		}
		b.X, b.Y = float64(b.next.x), float64(b.next.y)
		budget -= dist
		if n := add(b.next, b.dir); g.freeForBomb(n) {
			b.next = n
		} else {
			b.Rolling = false
		}
	}
	g.igniteIfInFlames(b)
}

// freeForBomb indique si une bombe poussée peut entrer dans la case.
func (g *Game) freeForBomb(c cell) bool {
	if g.solid(c) {
		return false
	}
	for _, p := range g.Players {
		if p.Lives > 0 && math.Abs(p.X-float64(c.x)) < 1-1e-6 && math.Abs(p.Y-float64(c.y)) < 1-1e-6 {
			return false
		}
	}
	return true
}

// --- Lancer ---

// throw lance la bombe b, posée sous le joueur, à 2 cases dans la direction de son regard.
func (g *Game) throw(p *Player, b *Bomb) {
	from, d := b.cell(), dirs[p.Dir]
	near := add(from, d)
	far := add(near, d)
	b.dir = d
	p.pose("throw", throwPose)
	p.lock = throwPose
	if g.at(near) == Wall || !g.canLand(far, d) {
		b.air = &flight{from: from, to: from, dur: hopTicks, high: hopHigh, home: true}
		return
	}
	b.air = &flight{from: from, to: far, dur: throwTicks, high: throwHigh}
}

// canLand cherche une case d'arrivée à partir de c, en rebondissant dans la direction d.
// Une pierre arrête la recherche.
func (g *Game) canLand(c, d cell) bool {
	for ; g.at(c) != Wall; c = add(c, d) {
		if !g.solid(c) && len(g.robotsOn(c)) == 0 {
			return true
		}
	}
	return false
}

func (g *Game) fly(b *Bomb) {
	f := b.air
	f.t++
	u := float64(f.t) / float64(f.dur)
	b.X = float64(f.from.x) + float64(f.to.x-f.from.x)*u
	b.Y = float64(f.from.y) + float64(f.to.y-f.from.y)*u
	b.Z = 4 * f.high * u * (1 - u)
	if f.t >= f.dur {
		b.Z = 0
		g.land(b)
	}
}

// land décide de la suite : assommer, rebondir d'une case, se poser ou revenir au lanceur.
func (g *Game) land(b *Bomb) {
	c := b.air.to
	if b.air.home {
		b.air = nil
		g.igniteIfInFlames(b)
		return
	}
	hit := g.robotsOn(c)
	for _, p := range hit {
		p.stun = stunTicks
	}
	if len(hit) == 0 && !g.solid(c) {
		b.air = nil
		g.igniteIfInFlames(b)
		return
	}
	if n := add(c, b.dir); g.canLand(n, b.dir) {
		b.air = &flight{from: c, to: n, dur: hopTicks, high: hopHigh}
		return
	}
	// Plus aucune case possible (la situation a changé pendant le vol) : retour au lanceur.
	b.air = &flight{from: c, to: g.Players[b.owner].cell(), dur: throwTicks, high: throwHigh, home: true}
}

func (g *Game) robotsOn(c cell) []*Player {
	var out []*Player
	for _, p := range g.Players {
		if p.Lives > 0 && p.cell() == c {
			out = append(out, p)
		}
	}
	return out
}

// --- Commun ---

// igniteIfInFlames : une bombe qui arrive dans une flamme explose presque aussitôt.
func (g *Game) igniteIfInFlames(b *Bomb) {
	if _, hot := g.flames[b.cell()]; hot {
		b.Fuse = min(b.Fuse, chainTicks)
	}
}

func (p *Player) pose(name string, ticks int) { p.Act, p.actTicks = name, ticks }

// tickTimers fait avancer les minuteries d'un joueur.
func (p *Player) tickTimers() {
	p.stun = max(p.stun-1, 0)
	p.lock = max(p.lock-1, 0)
	p.actTicks = max(p.actTicks-1, 0)
	if p.actTicks == 0 {
		p.Act = ""
	}
	p.Stun = p.stun > 0
}

func (g *Game) at(c cell) byte { return g.grid[c.y][c.x] }

func add(a, b cell) cell { return cell{a.x + b.x, a.y + b.y} }

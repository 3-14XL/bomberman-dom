// Package game contient toutes les règles de la partie.
// Il ne connaît ni le réseau ni l'affichage : on l'avance avec Step et on lit son état.
package game

import (
	"math"
	"math/rand"
	"sort"
)

const (
	W, H     = 15, 13
	TickRate = 30
	dt       = 1.0 / TickRate

	StartLives = 3
	MaxBombs   = 9
	MaxRange   = 9

	BaseSpeed = 3.5 // cases par seconde
	SpeedStep = 0.5
	MaxSpeed  = 7.5

	fuseTicks   = 69 // 2,3 s
	flameTicks  = 15 // 0,5 s
	chainTicks  = 3  // 0,1 s entre deux bombes d'une chaîne
	invulnTicks = 90 // 3 s après un coup

	itemTicks  = 7 * TickRate // un bonus non ramassé disparaît au bout de 7 s
	itemWarnAt = 2 * TickRate // il clignote pendant les 2 dernières secondes

	dropSpread = 4.0 // cases : plus c'est grand, plus les bonus d'un robot éliminé s'éparpillent

	blockChance = 0.75
	dropChance  = 0.35
	dropTable   = "bbbbffffssshhkktt" // plus une lettre revient, plus le bonus est fréquent
)

// Une case est représentée par un caractère, envoyé tel quel au client.
const (
	Empty   = '.'
	Wall    = '#'
	Block   = 'x'
	Burning = '*' // bloc en train de brûler, encore solide
	ItemB   = 'b' // +1 bombe
	ItemF   = 'f' // +1 portée
	ItemS   = 's' // + vitesse
	ItemH   = 'h' // soin : rend un cœur perdu
	ItemK   = 'k' // coup de pied
	ItemT   = 't' // lancer de bombe
)

type Player struct {
	ID     int     `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Dir    string  `json:"dir"` // dernière direction regardée
	Moving bool    `json:"mv"`
	Lives  int     `json:"lives"`
	Bombs  int     `json:"bombs"`
	Range  int     `json:"range"`
	Speed  float64 `json:"speed"`
	Safe   bool    `json:"safe"`  // invulnérable
	Kick   bool    `json:"kick"`  // sait pousser les bombes
	Throw  bool    `json:"throw"` // sait lancer les bombes
	Stun   bool    `json:"stun"`  // assommé
	Act    string  `json:"act"`   // geste en cours : "kick", "throw" ou ""

	input    string
	wantBomb bool
	invuln   int
	stun     int
	lock     int // immobile pendant un lancer
	actTicks int
	bag      []byte // bonus ramassés, relâchés à l'élimination
}

type Bomb struct {
	ID      int     `json:"id"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Z       float64 `json:"z"`    // hauteur, en cases, pendant un lancer
	Rolling bool    `json:"roll"` // poussée d'un coup de pied
	Fuse    int     `json:"fuse"` // ticks restants avant l'explosion

	owner int
	rng   int
	dir   cell
	next  cell    // case vers laquelle elle roule
	air   *flight // nil au sol
}

type cell struct{ x, y int }

type Game struct {
	Tick    int
	Players []*Player
	Bombs   []*Bomb

	grid    [H][W]byte
	flames  map[cell]int // case -> tick de fin
	burning map[cell]int
	items   map[cell]int // bonus visible -> tick de disparition
	changed map[cell]bool
	dropped map[cell]cell   // bonus relâchés depuis le dernier Changes -> case du robot éliminé
	blown   map[cell]string // caisses touchées depuis le dernier Changes -> sens de la flamme
	nextID  int
	bots    map[int]*bot // joueurs contrôlés par l'ordinateur
	rnd     *rand.Rand
}

var starts = []cell{{1, 1}, {W - 2, H - 2}, {W - 2, 1}, {1, H - 2}}

var dirNames = []string{"up", "down", "left", "right"}

var dirs = map[string]cell{"up": {0, -1}, "down": {0, 1}, "left": {-1, 0}, "right": {1, 0}}

func New(players int, seed int64) *Game {
	g := &Game{
		flames: map[cell]int{}, burning: map[cell]int{}, items: map[cell]int{}, changed: map[cell]bool{},
		blown: map[cell]string{}, dropped: map[cell]cell{},
		rnd: rand.New(rand.NewSource(seed)),
	}
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			switch {
			case x == 0 || y == 0 || x == W-1 || y == H-1 || (x%2 == 0 && y%2 == 0):
				g.grid[y][x] = Wall
			case !nearStart(x, y) && g.rnd.Float64() < blockChance:
				g.grid[y][x] = Block
			default:
				g.grid[y][x] = Empty
			}
		}
	}
	for i := 0; i < players && i < len(starts); i++ {
		g.Players = append(g.Players, &Player{
			ID: i, X: float64(starts[i].x), Y: float64(starts[i].y), Dir: "down",
			Lives: StartLives, Bombs: 1, Range: 1, Speed: BaseSpeed,
		})
	}
	return g
}

// Chaque coin garde deux cases libres dans chaque sens : de quoi fuir sa première bombe.
func nearStart(x, y int) bool {
	for _, s := range starts {
		if abs(x-s.x)+abs(y-s.y) <= 2 {
			return true
		}
	}
	return false
}

// SetDir enregistre la touche tenue ("" pour l'arrêt). Les valeurs inconnues sont ignorées.
func (g *Game) SetDir(id int, d string) {
	if _, ok := dirs[d]; ok || d == "" {
		g.Players[id].input = d
	}
}

func (g *Game) WantBomb(id int) { g.Players[id].wantBomb = true }

func (g *Game) Kill(id int) { g.Players[id].Lives = 0 }

// Step avance la partie d'un tick.
func (g *Game) Step() {
	g.Tick++
	g.expire()
	for _, p := range g.Players {
		p.tickTimers()
		if p.Lives > 0 {
			if p.stun == 0 && p.lock == 0 {
				g.move(p)
				if p.wantBomb {
					g.useBomb(p)
				}
			} else {
				p.Moving = false
			}
			g.pickup(p)
		}
		p.wantBomb = false
	}
	g.stepBombs()
	g.damage()
}

func (g *Game) expire() {
	for c, end := range g.flames {
		if g.Tick >= end {
			delete(g.flames, c)
		}
	}
	for i := 0; i < W*H; i++ { // dans l'ordre des cases : une même graine donne toujours la même partie
		c := cell{i % W, i / W}
		if end, ok := g.burning[c]; ok && g.Tick >= end {
			delete(g.burning, c)
			t := byte(Empty)
			if g.rnd.Float64() < dropChance {
				t = dropTable[g.rnd.Intn(len(dropTable))]
			}
			g.set(c, t)
			if t != Empty {
				g.items[c] = g.Tick + itemTicks
			}
		}
	}
	for c, end := range g.items {
		switch end - g.Tick {
		case itemWarnAt:
			g.changed[c] = true // prévient le client, sans changer la case
		case 0:
			g.set(c, Empty)
		}
	}
}

// move garde un invariant simple : au plus un des deux axes est décalé du centre d'une case.
// Pour tourner, on recentre d'abord l'autre axe. C'est l'aide au virage du jeu d'origine.
func (g *Game) move(p *Player) {
	d, ok := dirs[p.input]
	p.Moving = ok
	if !ok {
		return
	}
	p.Dir = p.input
	along, across := &p.X, &p.Y
	step := d.x
	at := func(a, b int) cell { return cell{a, b} }
	if d.y != 0 {
		along, across = &p.Y, &p.X
		step = d.y
		at = func(a, b int) cell { return cell{b, a} }
	}
	here := round(*along)
	lane := round(*across)
	off := *across - float64(lane)

	if g.solid(at(here+step, lane)) && math.Abs(off) > 1e-6 {
		// Le couloir le plus proche est bouché : l'autre est peut-être ouvert.
		if other := lane + sign(off); !g.solid(at(here, other)) && !g.solid(at(here+step, other)) {
			lane = other
		}
	}

	budget := p.Speed * dt
	gap := float64(lane) - *across
	if math.Abs(gap) > budget {
		*across += math.Copysign(budget, gap)
		return
	}
	*across = float64(lane)
	budget -= math.Abs(gap)

	next := *along + float64(step)*budget
	if g.solid(at(here+step, lane)) {
		// Bloqué : on peut au mieux rejoindre le centre de la case actuelle.
		if (float64(here)-*along)*float64(step) <= 0 {
			g.kick(p, at(here+step, lane), d)
			return
		}
		if (next-float64(here))*float64(step) > 0 {
			next = float64(here)
		}
	}
	*along = next
}

func (g *Game) solid(c cell) bool {
	switch g.grid[c.y][c.x] {
	case Wall, Block, Burning:
		return true
	}
	return g.bombBlocks(c)
}

func (g *Game) pickup(p *Player) {
	c := p.cell()
	item := g.at(c)
	switch item {
	case ItemB:
		p.Bombs = min(p.Bombs+1, MaxBombs)
	case ItemF:
		p.Range = min(p.Range+1, MaxRange)
	case ItemS:
		p.Speed = min(p.Speed+SpeedStep, MaxSpeed)
	case ItemH:
		if p.Lives == StartLives {
			return // aucun cœur à rendre : le bonus reste au sol
		}
		p.Lives++
	case ItemK:
		if p.Kick {
			return // déjà acquis : le bonus reste pour les autres
		}
		p.Kick = true
	case ItemT:
		if p.Throw {
			return
		}
		p.Throw = true
	default:
		return
	}
	p.bag = append(p.bag, item)
	g.set(c, Empty)
}

// dropBag éparpille les bonus d'un robot éliminé sur des cases libres, plus ou moins loin autour de lui.
// S'il n'y a pas assez de cases libres, les derniers sont perdus.
func (g *Game) dropBag(p *Player) {
	type spot struct {
		cell
		rank float64 // distance, brouillée par le hasard
	}
	from := p.cell()
	var spots []spot
	for i := 0; i < W*H; i++ {
		c := cell{i % W, i / W}
		_, hot := g.flames[c]
		if g.at(c) == Empty && !hot && !g.bombBlocks(c) && len(g.robotsOn(c)) == 0 {
			far := math.Hypot(float64(c.x-from.x), float64(c.y-from.y))
			spots = append(spots, spot{c, far + dropSpread*g.rnd.Float64()})
		}
	}
	sort.Slice(spots, func(i, j int) bool { return spots[i].rank < spots[j].rank })

	for i, item := range p.bag[:min(len(p.bag), len(spots))] {
		c := spots[i].cell
		g.set(c, item)
		g.items[c] = g.Tick + itemTicks
		g.dropped[c] = from
	}
	p.bag = nil
}

// useBomb pose une bombe, ou lance celle qui est déjà sous le joueur s'il a le bonus.
func (g *Game) useBomb(p *Player) {
	if b := g.bombAt(p.cell()); b != nil && p.Throw && !b.Rolling {
		g.throw(p, b)
		return
	}
	g.placeBomb(p)
}

func (g *Game) placeBomb(p *Player) {
	c := p.cell()
	if g.bombsOf(p) >= p.Bombs || g.bombBlocks(c) {
		return
	}
	g.nextID++
	g.Bombs = append(g.Bombs, &Bomb{ID: g.nextID, X: float64(c.x), Y: float64(c.y), owner: p.ID, rng: p.Range, Fuse: fuseTicks})
}

func (g *Game) stepBombs() {
	var due []*Bomb
	kept := g.Bombs[:0:0]
	for _, b := range g.Bombs {
		switch {
		case b.air != nil:
			g.fly(b)
		case b.Rolling:
			g.slide(b)
		}
		b.Fuse--
		if b.air != nil {
			b.Fuse = max(b.Fuse, 1) // jamais d'explosion en l'air : elle attend l'atterrissage
		}
		if b.Fuse <= 0 {
			due = append(due, b)
		} else {
			kept = append(kept, b)
		}
	}
	g.Bombs = kept
	for _, b := range due {
		g.explode(b)
	}
}

// explode part de l'intersection la plus proche, même si la bombe roulait entre deux cases.
func (g *Game) explode(b *Bomb) {
	end := g.Tick + flameTicks
	center := b.cell()
	g.flames[center] = end
	if _, onItem := g.items[center]; onItem {
		g.set(center, Empty) // la bombe avait roulé ou atterri sur un bonus
	}
	for _, name := range dirNames {
		d := dirs[name]
		for i := 1; i <= b.rng; i++ {
			c := cell{center.x + d.x*i, center.y + d.y*i}
			t := g.grid[c.y][c.x]
			if t == Wall || t == Burning {
				break
			}
			g.flames[c] = end
			if t == Block {
				g.set(c, Burning)
				g.burning[c] = end
				g.blown[c] = name
				break
			}
			if t != Empty { // un bonus touché est détruit et arrête la flamme
				g.set(c, Empty)
				break
			}
			if o := g.bombAt(c); o != nil { // réaction en chaîne
				o.Fuse = min(o.Fuse, chainTicks)
				break
			}
		}
	}
}

func (g *Game) damage() {
	for _, p := range g.Players {
		if p.invuln > 0 {
			p.invuln--
		}
		if _, hit := g.flames[p.cell()]; hit && p.Lives > 0 && p.invuln == 0 {
			p.Lives--
			p.invuln = invulnTicks
			if p.Lives == 0 {
				g.dropBag(p)
			}
		}
		p.Safe = p.invuln > 0
	}
}

// Over indique si la partie est finie, et l'id du gagnant (-1 pour une égalité).
func (g *Game) Over() (bool, int) {
	alive, winner := 0, -1
	for _, p := range g.Players {
		if p.Lives > 0 {
			alive++
			winner = p.ID
		}
	}
	if alive > 1 {
		return false, -1
	}
	return true, winner
}

// Tiles renvoie la carte complète, ligne par ligne.
func (g *Game) Tiles() string {
	s := make([]byte, 0, W*H)
	for y := range g.grid {
		s = append(s, g.grid[y][:]...)
	}
	return string(s)
}

type Change struct {
	I int    `json:"i"` // index y*W+x
	T string `json:"t"`
	D string `json:"d,omitempty"` // sens dans lequel une caisse vole en débris
	O bool   `json:"o,omitempty"` // bonus sur le point de disparaître
	F int    `json:"f,omitempty"` // bonus relâché : index de la case d'où il vient (jamais 0, qui est une pierre)
}

// Changes renvoie les cases modifiées depuis le dernier appel.
func (g *Game) Changes() []Change {
	out := []Change{}
	for c := range g.changed {
		end, isItem := g.items[c]
		from := 0
		if f, ok := g.dropped[c]; ok {
			from = f.y*W + f.x
		}
		out = append(out, Change{
			I: c.y*W + c.x, T: string(rune(g.grid[c.y][c.x])),
			D: g.blown[c], O: isItem && end-g.Tick <= itemWarnAt, F: from,
		})
	}
	clear(g.changed)
	clear(g.blown)
	clear(g.dropped)
	return out
}

// Flames renvoie les index des cases en feu.
func (g *Game) Flames() []int {
	out := []int{}
	for c := range g.flames {
		out = append(out, c.y*W+c.x)
	}
	return out
}

// set change une case. Un bonus ramassé, détruit ou expiré n'a plus de minuterie.
func (g *Game) set(c cell, t byte) {
	g.grid[c.y][c.x] = t
	g.changed[c] = true
	delete(g.items, c)
}

// bombAt renvoie la bombe au sol dans cette case. Une bombe en l'air n'est dans aucune case.
func (g *Game) bombAt(c cell) *Bomb {
	for _, b := range g.Bombs {
		if b.air == nil && b.cell() == c {
			return b
		}
	}
	return nil
}

// bombBlocks : une bombe qui roule occupe aussi la case où elle entre.
func (g *Game) bombBlocks(c cell) bool {
	for _, b := range g.Bombs {
		if b.air == nil && (b.cell() == c || (b.Rolling && b.next == c)) {
			return true
		}
	}
	return false
}

func (b *Bomb) cell() cell { return cell{round(b.X), round(b.Y)} }

func (p *Player) cell() cell { return cell{round(p.X), round(p.Y)} }

func round(f float64) int { return int(math.Round(f)) }

func sign(f float64) int {
	if f < 0 {
		return -1
	}
	return 1
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

package game

import (
	"math"
	"sort"
)

// Joueurs contrôlés par l'ordinateur.
//
// À chaque tick, un robot IA :
//  1. prévoit quelles cases seront en feu, et quand (forecast) ;
//  2. cherche les cases atteignables sans être touché (explore) ;
//  3. fuit s'il est menacé, sinon va vers le meilleur objectif (chooseGoal).
//
// Il passe par les mêmes commandes qu'un humain : une direction et « bombe ».

const (
	horizon   = 110 // ticks prévus : une mèche, une flamme et un peu de marge
	margin    = 2   // ticks de sécurité autour d'une flamme
	goalEvery = 8   // un nouvel objectif est étudié tous les 8 ticks
)

// Niveaux de difficulté, du plus simple au plus fort.
const (
	Easy = iota
	Normal
	Hard
	Extreme
	LevelCount
)

// skill règle le comportement d'une IA. Les durées sont en ticks (30 par seconde).
type skill struct {
	reflexMin int     // temps minimum pour remarquer la bombe d'un autre
	reflexVar int     // part variable, différente à chaque bombe
	pauseMin  int     // hésitation avant de poser une bombe
	pauseVar  int     //
	attack    float64 // envie de viser un adversaire
	trap      float64 // envie de le coincer sans issue, 0 : ne sait pas faire
	wary      float64 // prudence près des autres : évite les culs-de-sac et les couloirs
	careless  float64 // probabilité de poser une bombe sans vérifier sa fuite
}

var skills = [LevelCount]skill{
	Easy:    {reflexMin: 30, reflexVar: 36, pauseMin: 20, pauseVar: 30, attack: 1, careless: 0.10},
	Normal:  {reflexMin: 18, reflexVar: 40, pauseMin: 8, pauseVar: 14, attack: 3},
	Hard:    {reflexMin: 8, reflexVar: 36, pauseMin: 2, pauseVar: 6, attack: 6, trap: 25},
	Extreme: {reflexMin: 2, reflexVar: 5, pauseMin: 0, pauseVar: 2, attack: 8, trap: 40, wary: 0.8},
}

var steps4 = [4]cell{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}

type bot struct {
	skill
	goal    cell
	hasGoal bool
	bomb    bool // l'objectif est de poser une bombe
	pause   int  // courte hésitation avant de poser
	avoid   map[cell]int
}

// AddBot confie un joueur à l'ordinateur, avec un niveau de Easy à Extreme.
func (g *Game) AddBot(id, level int) {
	if g.bots == nil {
		g.bots = map[int]*bot{}
	}
	g.bots[id] = &bot{skill: skills[level], avoid: map[cell]int{}}
}

// RemoveBot rend son robot à un joueur.
func (g *Game) RemoveBot(id int) {
	delete(g.bots, id)
	g.Players[id].input = ""
}

// ThinkBots choisit les commandes de tous les robots IA pour le prochain tick.
func (g *Game) ThinkBots() {
	for _, p := range g.Players {
		if b := g.bots[p.ID]; b != nil && p.Lives > 0 {
			p.input = g.think(p, b)
		}
	}
}

func (g *Game) think(p *Player, b *bot) string {
	fire := g.forecast(p, nil)
	here := p.cell()
	threatened := !fire.safeFrom(here, 0)
	routes := g.explore(p, fire, threatened && b.wary == 0)

	if threatened { // la fuite passe avant tout
		b.hasGoal = false
		if b.wary > 0 {
			return routes.firstMove(g.bestRefuge(p, routes))
		}
		return routes.firstMove(routes.nearest)
	}
	if here != b.goal && g.Tick%goalEvery == p.ID || !b.hasGoal {
		g.chooseGoal(p, b, routes, fire)
	}
	if !b.hasGoal {
		return routes.center
	}
	if here == b.goal {
		if b.bomb {
			if b.pause--; b.pause <= 0 {
				g.tryBomb(p, b)
			}
		} else {
			b.hasGoal = false
		}
		return routes.center
	}
	end := routes.arrival(b.goal)
	if end < 0 {
		b.hasGoal = false
	}
	return routes.firstMove(end)
}

// tryBomb pose une bombe seulement s'il reste une issue ensuite.
func (g *Game) tryBomb(p *Player, b *bot) {
	b.hasGoal = false
	if g.rnd.Float64() < b.careless || g.escapable(p, b, p.cell()) {
		p.wantBomb = true
	} else {
		b.avoid[p.cell()] = g.Tick + TickRate
	}
}

// escapable vérifie qu'on survivrait à sa propre bombe posée en c.
// Une IA prudente veut en plus plusieurs refuges, au cas où un adversaire en bloquerait un.
func (g *Game) escapable(p *Player, b *bot, c cell) bool {
	extra := &Bomb{X: float64(c.x), Y: float64(c.y), rng: p.Range, Fuse: fuseTicks, owner: p.ID}
	there := *p
	there.X, there.Y = extra.X, extra.Y
	careful := b.wary > 0 && g.nearestRival(p, c) <= 6
	routes := g.explore(&there, g.forecast(p, extra), !careful)
	if !careful {
		return routes.nearest >= 0
	}
	refuges := 0
	for y := range routes.safe {
		for _, state := range routes.safe[y] {
			if state >= 0 {
				refuges++
			}
		}
	}
	return refuges >= 4
}

// bestRefuge choisit où fuir : vite, mais de préférence dans un endroit ouvert.
func (g *Game) bestRefuge(p *Player, routes *routes) int {
	best, bestCost := -1, math.Inf(1)
	for y := range routes.safe {
		for x, state := range routes.safe[y] {
			if state < 0 {
				continue
			}
			cost := float64(state/(W*H))/routes.perCell + 4*g.confinement(p, cell{x, y})
			if cost < bestCost {
				best, bestCost = state, cost
			}
		}
	}
	return best
}

// --- Objectifs ---

func (g *Game) chooseGoal(p *Player, b *bot, routes *routes, fire *fire) {
	previous := cell{-1, -1}
	if b.hasGoal {
		previous = b.goal
	}
	type option struct {
		c     cell
		bomb  bool
		score float64
	}
	var options []option
	canBomb := g.bombsOf(p) < p.Bombs
	for y := 1; y < H-1; y++ {
		for x := 1; x < W-1; x++ {
			c := cell{x, y}
			end := routes.arrival(c)
			if end < 0 {
				continue
			}
			first := len(options)
			ticks := end / (W * H)
			far := float64(ticks)/routes.perCell + 1.5
			noise := 0.85 + 0.3*g.rnd.Float64() // évite que deux IA jouent à l'identique
			if c == previous {
				noise = 1.5 // et préférence pour l'objectif en cours, pour ne pas hésiter
			}
			if v := g.itemValue(p, c, ticks); v > 0 {
				options = append(options, option{c, false, v / far * noise})
			}
			if canBomb && g.bombAt(c) == nil && b.avoid[c] <= g.Tick {
				if v := g.bombValue(p, b, c); v > 0 {
					options = append(options, option{c, true, v / far * noise})
				}
			}
			if b.wary > 0 && len(options) > first {
				risk := b.wary * g.confinement(p, c)
				for i := first; i < len(options); i++ {
					options[i].score *= 1 - risk
				}
			}
			// À défaut, se rapprocher d'un adversaire.
			if d := g.nearestRival(p, c); d < 99 {
				options = append(options, option{c, false, 0.6 / (float64(d) + 1)})
			}
		}
	}
	sort.Slice(options, func(i, j int) bool { return options[i].score > options[j].score })

	b.hasGoal = false
	for i, o := range options {
		if i == 12 {
			break
		}
		if o.bomb && !g.escapable(p, b, o.c) {
			continue
		}
		if b.wary > 0 && g.exposed(p, o.c) {
			continue
		}
		b.pause = b.pauseMin + g.rnd.Intn(b.pauseVar)
		b.goal, b.bomb, b.hasGoal = o.c, o.bomb, true
		return
	}
}

// confinement mesure, de 0 à 1, le risque de se faire enfermer en c par un adversaire proche.
func (g *Game) confinement(p *Player, c cell) float64 {
	if g.nearestRival(p, c) > 5 {
		return 0
	}
	exits := 0
	for _, d := range steps4 {
		if !g.solid(add(c, d)) {
			exits++
		}
	}
	return 1 - min(float64(exits), 4)/4
}

func (g *Game) itemValue(p *Player, c cell, ticks int) float64 {
	if end, timed := g.items[c]; timed && end-g.Tick <= ticks {
		return 0 // il aura disparu
	}
	switch g.at(c) {
	case ItemB, ItemF:
		return 6
	case ItemS:
		return 5
	case ItemH:
		if p.Lives < StartLives {
			return 12
		}
	}
	return 0 // coup de pied et lancer : l'IA ne s'en sert pas et les laisse aux autres
}

// bombValue estime l'intérêt d'une bombe posée en c.
func (g *Game) bombValue(p *Player, b *bot, c cell) float64 {
	v := 0.0
	for _, t := range g.blast(c, p.Range, nil, 0) {
		switch g.at(t) {
		case Block:
			v += 1.6
		case ItemB, ItemF, ItemS, ItemH:
			v -= 3 // il serait détruit
		}
		for _, o := range g.Players {
			if o.ID != p.ID && o.Lives > 0 && o.invuln == 0 && o.cell() == t {
				v += b.attack
			}
		}
	}
	if b.trap > 0 && g.traps(p, c) {
		v += b.trap
	}
	return v
}

// traps : une bombe en c ne laisserait-elle aucune issue à un adversaire proche ?
func (g *Game) traps(p *Player, c cell) bool {
	for _, o := range g.Players {
		q := o.cell()
		if o.ID == p.ID || o.Lives <= 0 || o.invuln > fuseTicks || abs(q.x-c.x)+abs(q.y-c.y) > min(p.Range, 3) {
			continue
		}
		bomb := &Bomb{X: float64(c.x), Y: float64(c.y), rng: p.Range, Fuse: fuseTicks, owner: p.ID}
		g.Bombs = append(g.Bombs, bomb) // posée le temps du calcul : elle bloque aussi le passage
		fire := g.forecast(p, nil)
		trapped := g.explore(o, fire, true).nearest < 0
		g.Bombs = g.Bombs[:len(g.Bombs)-1]
		if trapped {
			return true
		}
	}
	return false
}

// exposed : si un adversaire proche posait une bombe maintenant, serait-on coincé en c ?
func (g *Game) exposed(p *Player, c cell) bool {
	there := *p
	there.X, there.Y = float64(c.x), float64(c.y)
	for _, o := range g.Players {
		q := o.cell()
		if o.ID == p.ID || o.Lives <= 0 || q == c || abs(q.x-c.x)+abs(q.y-c.y) > 4 || g.bombBlocks(q) {
			continue
		}
		bomb := &Bomb{X: float64(q.x), Y: float64(q.y), rng: o.Range, Fuse: fuseTicks, owner: p.ID}
		g.Bombs = append(g.Bombs, bomb)
		trapped := g.explore(&there, g.forecast(p, nil), true).nearest < 0
		g.Bombs = g.Bombs[:len(g.Bombs)-1]
		if trapped {
			return true
		}
	}
	return false
}

func (g *Game) nearestRival(p *Player, c cell) int {
	best := 99
	for _, o := range g.Players {
		if o.ID != p.ID && o.Lives > 0 {
			q := o.cell()
			best = min(best, abs(q.x-c.x)+abs(q.y-c.y))
		}
	}
	return best
}

func (g *Game) bombsOf(p *Player) int {
	n := 0
	for _, b := range g.Bombs {
		if b.owner == p.ID {
			n++
		}
	}
	return n
}

// --- Prévision du feu ---

type span struct{ from, to int } // en ticks à partir de maintenant

type fire struct {
	spans [H][W][]span
	last  [H][W]int // dernier tick dangereux de chaque case, -1 si aucun
}

func (f *fire) add(c cell, s span) {
	f.spans[c.y][c.x] = append(f.spans[c.y][c.x], s)
	f.last[c.y][c.x] = max(f.last[c.y][c.x], s.to+margin)
}

// burns : la case est-elle en feu à un moment entre a et b ?
func (f *fire) burns(c cell, a, b int) bool {
	for _, s := range f.spans[c.y][c.x] {
		if a <= s.to+margin && b >= s.from-margin {
			return true
		}
	}
	return false
}

func (f *fire) safeFrom(c cell, t int) bool { return t > f.last[c.y][c.x] }

// forecast rejoue les explosions à venir dans l'ordre, réactions en chaîne comprises.
// extra est une bombe imaginaire, pour savoir ce qui se passerait en la posant.
func (g *Game) forecast(p *Player, extra *Bomb) *fire {
	f := &fire{}
	for y := range f.last {
		for x := range f.last[y] {
			f.last[y][x] = -1
		}
	}
	for c, end := range g.flames {
		f.add(c, span{0, end - g.Tick})
	}

	type fuse struct {
		c    cell
		t    int
		rng  int
		done bool
	}
	var fuses []*fuse
	for _, b := range g.Bombs {
		if b.owner != p.ID && b.Fuse > fuseTicks-g.reflex(p, b) {
			continue // pas encore remarquée
		}
		fuses = append(fuses, &fuse{c: g.restCell(b), t: b.Fuse, rng: b.rng})
	}
	if extra != nil {
		fuses = append(fuses, &fuse{c: extra.cell(), t: extra.Fuse, rng: extra.rng})
	}

	immune := 0 // une IA prudente sait que les flammes ne la blessent pas juste après un coup
	if who := g.bots[p.ID]; who != nil && who.wary > 0 {
		immune = p.invuln
	}
	opened := map[cell]int{} // caisse détruite -> tick où la voie est libre
	for range fuses {
		var next *fuse
		for _, u := range fuses {
			if !u.done && (next == nil || u.t < next.t) {
				next = u
			}
		}
		next.done = true
		for _, c := range g.blast(next.c, next.rng, opened, next.t) {
			if next.t+flameTicks+margin >= immune {
				f.add(c, span{next.t, next.t + flameTicks})
			}
			if g.at(c) == Block {
				if _, known := opened[c]; !known {
					opened[c] = next.t + flameTicks
				}
			}
			for _, u := range fuses {
				if !u.done && u.c == c {
					u.t = min(u.t, next.t+chainTicks)
				}
			}
		}
	}
	return f
}

// reflex varie d'une bombe à l'autre, mais reste le même tant que la bombe est là.
func (g *Game) reflex(p *Player, b *Bomb) int {
	who := g.bots[p.ID]
	if who == nil {
		return 0 // un humain dont une IA imagine la fuite : on le suppose attentif
	}
	return who.reflexMin + (b.ID*31+p.ID*17)%who.reflexVar
}

// blast liste les cases touchées par une explosion au tick t.
func (g *Game) blast(center cell, rng int, opened map[cell]int, t int) []cell {
	out := []cell{center}
	for _, d := range steps4 {
		c := center
		for i := 0; i < rng; i++ {
			c = add(c, d)
			k := g.at(c)
			if k == Wall || (k == Burning && g.burning[c]-g.Tick > t) {
				break
			}
			out = append(out, c)
			free, known := opened[c]
			if k == Block && (!known || t < free) {
				break
			}
		}
	}
	return out
}

// restCell prévoit où une bombe poussée ou lancée va s'arrêter.
func (g *Game) restCell(b *Bomb) cell {
	switch {
	case b.air != nil:
		return b.air.to
	case b.Rolling:
		c := b.next
		for g.freeForBomb(add(c, b.dir)) {
			c = add(c, b.dir)
		}
		return c
	}
	return b.cell()
}

// --- Recherche de chemin dans le temps ---

// routes contient les couples (case, tick) atteignables sans brûler.
// Un état est numéroté tick*W*H + y*W + x ; from donne l'état précédent.
type routes struct {
	from    []int32
	start   int
	safe    [H][W]int // premier état sûr de chaque case, -1 si aucun
	nearest int       // état sûr le plus proche dans le temps, -1 si le robot est piégé
	perCell float64   // ticks pour parcourir une case
	center  string    // direction pour revenir au centre de la case, "" si on y est
}

// explore remplit la carte des arrivées. Avec quick, elle s'arrête à la première case sûre.
func (g *Game) explore(p *Player, f *fire, quick bool) *routes {
	const cells = W * H
	r := &routes{from: make([]int32, (horizon+1)*cells), nearest: -1, perCell: 1 / (p.Speed * dt)}
	for i := range r.from {
		r.from[i] = -1
	}
	for y := range r.safe {
		for x := range r.safe[y] {
			r.safe[y][x] = -1
		}
	}
	var todo [horizon + 1][]int // cases à étudier, rangées par tick
	var open [H][W]bool
	for y := range open {
		for x := range open[y] {
			open[y][x] = !g.solid(cell{x, y})
		}
	}
	here := p.cell()
	r.start = here.y*W + here.x
	r.from[r.start] = int32(r.start)
	todo[0] = []int{r.start}

	// Entre deux cases, « attendre » commence par se recentrer : cela prend du temps.
	settle := 2
	for _, name := range dirNames {
		d := dirs[name]
		if off := (float64(here.x)-p.X)*float64(d.x) + (float64(here.y)-p.Y)*float64(d.y); off > p.Speed*dt {
			r.center = name
			settle = max(settle, int(math.Ceil(off*r.perCell)))
		}
	}

	visit := func(state, t int, c cell) {
		if next := t*cells + c.y*W + c.x; t <= horizon && r.from[next] < 0 {
			r.from[next] = int32(state)
			todo[t] = append(todo[t], next%cells)
		}
	}
	for t := 0; t <= horizon; t++ {
		for _, i := range todo[t] {
			state := t*cells + i
			c := cell{i % W, i / W}
			if f.safeFrom(c, t) {
				if r.safe[c.y][c.x] < 0 {
					r.safe[c.y][c.x] = state
				}
				if r.nearest < 0 {
					r.nearest = state
					if quick {
						return r
					}
				}
			}
			wait := 2
			if state == r.start {
				wait = settle
			}
			if !f.burns(c, t, t+wait) {
				visit(state, t+wait, c)
			}
			for _, d := range steps4 {
				n := add(c, d)
				if !open[n.y][n.x] {
					continue
				}
				along, across := 0.0, 0.0 // décalage de départ par rapport au centre de la case
				if state == r.start {
					ox, oy := p.X-float64(c.x), p.Y-float64(c.y)
					along = ox*float64(d.x) + oy*float64(d.y)
					across = math.Abs(ox*float64(d.y)) + math.Abs(oy*float64(d.x))
				}
				enter := t + int((0.5-along+across)*r.perCell)
				arrive := t + int(math.Ceil((1-along+across)*r.perCell))
				if !f.burns(c, t, enter) && !f.burns(n, enter, arrive) {
					visit(state, max(arrive, t+1), n)
				}
			}
		}
	}
	return r
}

// arrival renvoie le premier état où l'on peut rester en c sans risque, ou -1.
func (r *routes) arrival(c cell) int { return r.safe[c.y][c.x] }

// firstMove remonte le chemin jusqu'au départ et renvoie la première direction.
func (r *routes) firstMove(state int) string {
	if state < 0 || state == r.start {
		return r.center
	}
	for int(r.from[state]) != r.start {
		state = int(r.from[state])
	}
	to := state % (W * H)
	d := cell{to%W - r.start%W, to/W - r.start/W}
	for _, name := range dirNames {
		if dirs[name] == d {
			return name
		}
	}
	return r.center // attendre sur place
}

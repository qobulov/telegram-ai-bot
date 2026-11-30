package game

import "time"

// G2048ShortName is 2048's short name, as it must be registered with
// @BotFather's /newgame.
const G2048ShortName = "g2048"

// G2048Path is where 2048's page is, under the games' address.
const G2048Path = "2048/"

// 2048 is played on a 4×4 board: each swipe slides every tile as far as it
// goes, two equal tiles meeting become one of their sum, which is added to
// the score, and a new tile, a 2 or now and then a 4, comes on an empty
// square. It ends when no swipe moves anything.
//
// The page plays the same rules (public/game/2048/sim.js) and sends each
// swipe's direction and when it was made, from the first; the server plays
// them again from the play's seed, which gives the score, and refuses a
// swipe that moves nothing, swipes quicker than a hand makes them, or a
// play that took less time than its swipes did.
const (
	g2048Size      = 4
	g2048Start     = 2
	g2048FourIn    = 10 // one new tile in ten is a 4
	g2048MinGap    = 35
	g2048MaxMoves  = 30000
	g2048RunAge    = 6 * time.Hour
	g2048FastMoves = 300
	g2048FastGap   = 60
)

// G2048Rules is what the page needs to play as the server does.
type G2048Rules struct {
	Size     int `json:"size"`
	Start    int `json:"start"`
	FourIn   int `json:"four_in"`
	MinGap   int `json:"min_gap"`
	MaxMoves int `json:"max_moves"`
}

var g2048Rules = G2048Rules{Size: g2048Size, Start: g2048Start, FourIn: g2048FourIn, MinGap: g2048MinGap, MaxMoves: g2048MaxMoves}

// G2048Play is a play of 2048 as the page gets it.
type G2048Play struct {
	Seed  uint32     `json:"seed"`
	Rules G2048Rules `json:"rules"`
}

// Start2048 begins a play of 2048 for a session: its seed and rules, and
// the run token its swipes are sent in with.
func (g *Game) Start2048(sessionToken string) (string, G2048Play, error) {
	s, err := g.session(sessionToken)
	if err != nil || s.Game != G2048ShortName {
		return "", G2048Play{}, ErrToken
	}
	r := run{Player: s.Player, Game: G2048ShortName, Started: g.now().UnixMilli(), Seed: newSeed()}
	return g.sign(kindRun, r), G2048Play{Seed: otinchiSeed(r.Seed), Rules: g2048Rules}, nil
}

// Finish2048 scores a play of 2048: moves has a U, D, L or R for each
// swipe, and times when each was made, in milliseconds from the first.
func (g *Game) Finish2048(runToken, moves string, times []int) (Result, error) {
	r, elapsed, err := g.run(runToken, G2048ShortName, g2048RunAge)
	if err != nil {
		return Result{}, err
	}
	if len(times) > 0 && time.Duration(times[len(times)-1])*time.Millisecond > elapsed+skew {
		return Result{Player: r.Player}, ErrImplausible
	}
	score, err := Score2048(otinchiSeed(r.Seed), moves, times)
	if err != nil {
		return Result{Player: r.Player}, err
	}
	return Result{Player: r.Player, Score: score}, nil
}

// Score2048 plays a play's swipes again on the board seed deals and gives
// its score. A play with no swipes scores 0.
func Score2048(seed uint32, moves string, times []int) (int, error) {
	if len(moves) != len(times) || len(moves) > g2048MaxMoves || len(times) > 0 && times[0] != 0 {
		return 0, ErrImplausible
	}
	for i := 1; i < len(times); i++ {
		if times[i]-times[i-1] < g2048MinGap {
			return 0, ErrImplausible
		}
	}
	for i := g2048FastMoves; i < len(times); i++ {
		if times[i]-times[i-g2048FastMoves] < g2048FastMoves*g2048FastGap {
			return 0, ErrImplausible
		}
	}
	b := newBoard2048(seed)
	score := 0
	for i := range len(moves) {
		gained, moved := b.swipe(moves[i])
		if !moved {
			return 0, ErrImplausible
		}
		score += gained
		b.spawn()
	}
	return score, nil
}

// board2048 is a 2048 board, row by row, and the random numbers its new
// tiles come from.
type board2048 struct {
	cells  [g2048Size * g2048Size]int
	random uint32
}

func newBoard2048(seed uint32) *board2048 {
	b := &board2048{random: seed}
	for range g2048Start {
		b.spawn()
	}
	return b
}

// next is the next random number, xorshift32 as the page has it.
func (b *board2048) next() uint32 {
	x := b.random
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	b.random = x
	return x
}

// spawn puts a new tile on an empty square, counted row by row.
func (b *board2048) spawn() {
	var empty []int
	for i, v := range b.cells {
		if v == 0 {
			empty = append(empty, i)
		}
	}
	if len(empty) == 0 {
		return
	}
	at := empty[b.next()%uint32(len(empty))]
	value := 2
	if b.next()%g2048FourIn == 0 {
		value = 4
	}
	b.cells[at] = value
}

// line is the squares of one row or column, in the order a swipe towards
// dir packs them: the one it packs towards first; ok is false for no dir.
func line2048(dir byte, l int) (idx [g2048Size]int, ok bool) {
	n := g2048Size
	for k := range n {
		switch dir {
		case 'L':
			idx[k] = l*n + k
		case 'R':
			idx[k] = l*n + n - 1 - k
		case 'U':
			idx[k] = k*n + l
		case 'D':
			idx[k] = (n-1-k)*n + l
		default:
			return idx, false
		}
	}
	return idx, true
}

// swipe slides the board towards dir, U, D, L or R, and gives the sum of
// the tiles merged and whether anything moved.
func (b *board2048) swipe(dir byte) (gained int, moved bool) {
	for l := range g2048Size {
		idx, ok := line2048(dir, l)
		if !ok {
			return 0, false
		}
		var line [g2048Size]int
		for k, i := range idx {
			line[k] = b.cells[i]
		}
		packed, got := pack2048(line)
		gained += got
		for k, i := range idx {
			if b.cells[i] != packed[k] {
				moved = true
			}
			b.cells[i] = packed[k]
		}
	}
	return gained, moved
}

// pack2048 packs a line towards its start, each pair of equal tiles meeting
// merged once, and gives the sum of those merged.
func pack2048(line [g2048Size]int) (out [g2048Size]int, gained int) {
	o, held := 0, 0
	for _, v := range line {
		switch {
		case v == 0:
		case held == v:
			out[o] = v * 2
			gained += out[o]
			o++
			held = 0
		case held != 0:
			out[o] = held
			o++
			held = v
		default:
			held = v
		}
	}
	if held != 0 {
		out[o] = held
	}
	return out, gained
}

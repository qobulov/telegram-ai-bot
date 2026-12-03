package game

import (
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"
)

// A line packs towards its start, each pair merged once.
func TestPack2048(t *testing.T) {
	for _, c := range []struct {
		in, want [4]int
		gained   int
	}{
		{[4]int{2, 2, 2, 0}, [4]int{4, 2, 0, 0}, 4},
		{[4]int{2, 2, 2, 2}, [4]int{4, 4, 0, 0}, 8},
		{[4]int{0, 4, 4, 8}, [4]int{8, 8, 0, 0}, 8},
		{[4]int{2, 4, 0, 2}, [4]int{2, 4, 2, 0}, 0},
		{[4]int{0, 0, 0, 0}, [4]int{0, 0, 0, 0}, 0},
	} {
		if got, gained := pack2048(c.in); got != c.want || gained != c.gained {
			t.Errorf("pack %v = %v +%d, want %v +%d", c.in, got, gained, c.want, c.gained)
		}
	}
}

// played2048 swipes the board seed deals until n swipes moved it or none
// would, a slow hand's 200 ms apart, and gives what the page sends and the
// score.
func played2048(seed uint32, n int) (string, []int, int) {
	b := newBoard2048(seed)
	moves, times, score := "", []int{}, 0
	for len(moves) < n {
		swiped := false
		for _, d := range []byte("LDRU") {
			trial := *b
			if gained, moved := trial.swipe(d); moved {
				*b = trial
				b.spawn()
				moves += string(d)
				times = append(times, 200*len(times))
				score += gained
				swiped = true
				break
			}
		}
		if !swiped {
			break
		}
	}
	return moves, times, score
}

// The server plays a play again and gives its score; what no play could
// be is refused.
func TestScore2048(t *testing.T) {
	moves, times, want := played2048(12345, 5000) // to the end
	if got, err := Score2048(12345, moves, times); err != nil || got != want || want == 0 {
		t.Fatalf("score = %d %v, want %d", got, err, want)
	}
	if got, err := Score2048(12345, "", nil); err != nil || got != 0 {
		t.Errorf("no swipes = %d %v", got, err)
	}
	// a swipe the board does not move under
	for _, d := range []byte("LRUD") {
		trial := *newBoard2048(99)
		if _, moved := trial.swipe(d); !moved {
			if _, err := Score2048(99, string(d), []int{0}); err == nil {
				t.Errorf("a swipe that moves nothing was accepted")
			}
			break
		}
	}
	quick := append([]int{}, times...)
	quick[5] = quick[4] + 10
	last := times[len(times)-1]
	for name, c := range map[string]struct {
		moves string
		times []int
	}{
		"too quick":        {moves, quick},
		"not a direction":  {"X", []int{0}},
		"lengths differ":   {moves, times[:len(times)-1]},
		"does not start 0": {moves[:1], []int{5}},
		"after the end":    {moves + "L", append(append([]int{}, times...), last+200)},
	} {
		if _, err := Score2048(12345, c.moves, c.times); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The page starts a play of 2048, sends its swipes, and gets the score the
// server counted, set on the game message.
func TestHandlerPlays2048(t *testing.T) {
	g, c := newTestGame()
	scores := &fakeScores{}
	h := g.Handler(scores, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	status, start := post(t, h, request{Action: "start", Session: sessionOf(t, playURL(t, g, G2048ShortName, player))})
	if status != http.StatusOK || start["rules"] == nil {
		t.Fatalf("start: %d %v", status, start)
	}
	moves, times, want := played2048(uint32(start["seed"].(float64)), 60)
	c.now = c.now.Add(time.Duration(times[len(times)-1])*time.Millisecond + time.Second)
	status, done := post(t, h, request{Action: "finish", Run: start["run"].(string), Moves: moves, Times: times})
	if status != http.StatusOK || done["score"] != float64(want) || scores.score != want {
		t.Fatalf("finish: %d %v, want %d", status, done, want)
	}
}

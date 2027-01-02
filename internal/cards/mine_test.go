package cards

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"reflect"
	"testing"
)

// page is what the mini app keeps, put together as app.js does it.
type page struct {
	mark  string
	cards map[int64]cardView
}

func (p *page) take(answer map[string]any) {
	views := answer["cards"].([]cardView)
	next := map[int64]cardView{}
	if answer["since"] == true {
		for id, v := range p.cards {
			next[id] = v
		}
		for _, id := range answer["gone"].([]int64) {
			delete(next, id)
		}
	}
	for _, v := range views {
		if v.Count > 0 {
			next[v.ID] = v
		}
	}
	p.mark, p.cards = answer["mine"].(string), next
}

// Whatever happens to the cards held, and whichever of a player's pages
// asks, a page that puts the changes into what it kept has them all.
func TestLightenedStatesAddUp(t *testing.T) {
	h := &handler{Options: Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}}
	rng := rand.New(rand.NewPCG(1, 2))
	views := make([]cardView, 60)
	for i := range views {
		views[i] = cardView{ID: int64(i + 1), Name: fmt.Sprint("card ", i), Count: i % 2}
	}
	pages := make([]page, 5) // more than are remembered
	light := 0
	for step := range 400 {
		for range rng.IntN(4) {
			views[rng.IntN(len(views))].Count = rng.IntN(3)
		}
		p := &pages[rng.IntN(1+step%len(pages))]
		state := map[string]any{"cards": append([]cardView(nil), views...), "blanks": "b"}
		h.lighten(map[string]any{"state": state}, 7, "b", p.mark)
		if state["since"] == true {
			light++
			if sent := len(state["cards"].([]cardView)); sent > 20 {
				t.Errorf("step %d: %d cards sent as changed", step, sent)
			}
		}
		p.take(state)
		want := map[int64]cardView{}
		for _, v := range views {
			if v.Count > 0 {
				want[v.ID] = v
			}
		}
		if !reflect.DeepEqual(p.cards, want) {
			t.Fatalf("step %d: the page has %d cards, want %d as held", step, len(p.cards), len(want))
		}
	}
	if light < 200 {
		t.Errorf("only %d of 400 states were lightened", light)
	}
}

func TestLightenSendsNothingUnchanged(t *testing.T) {
	h := &handler{Options: Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}}
	ask := func(playerID int64, known, mine string) map[string]any {
		state := map[string]any{"cards": []cardView{{ID: 1, Count: 1}, {ID: 2}}, "blanks": "b"}
		h.lighten(state, playerID, known, mine)
		return state
	}
	mark := ask(7, "b", "")["mine"].(string)
	same := ask(7, "b", mark)
	if body, _ := json.Marshal(same["cards"]); string(body) != "[]" || same["since"] != true {
		t.Errorf("an unchanged state sent %s, since %v", body, same["since"])
	}
	if other := ask(8, "b", mark); other["since"] != nil || len(other["cards"].([]cardView)) != 1 {
		t.Errorf("another player's mark was taken: %v", other)
	}
	if old := ask(7, "old", mark); old["since"] != nil || len(old["cards"].([]cardView)) != 2 {
		t.Errorf("with another catalog the page got %v, want every card", old)
	}
}

func TestSentStatesAreBounded(t *testing.T) {
	var sent sentStates
	for id := range int64(sentPlayers + 50) {
		for mark := range sentPerPlayer + 2 {
			sent.remember(id, sentCards{mark: fmt.Sprint(mark)})
		}
	}
	if len(sent.byPlayer) != sentPlayers {
		t.Errorf("%d players remembered, want %d", len(sent.byPlayer), sentPlayers)
	}
	last := int64(sentPlayers + 49)
	if _, ok := sent.find(last, fmt.Sprint(sentPerPlayer+1)); !ok || len(sent.byPlayer[last]) != sentPerPlayer {
		t.Errorf("the last player has %d states, want the newest %d", len(sent.byPlayer[last]), sentPerPlayer)
	}
}

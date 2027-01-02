package cards

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"strconv"
	"sync"
)

// The cards held, a thousand or more for most who play, were sent whole on
// every opening: the largest part of all the bot sends, on a host that
// gives 5 GB a month. So the page keeps them under a mark and sends it, and
// gets only the cards that changed since. What was sent is remembered here
// in memory alone: a mark not remembered, as after a restart, brings them
// all once more.

// sentPerPlayer is how many states a player's pages may be behind: a phone
// and a computer, and an answer lost on the way. sentPlayers bounds the
// memory, some 20 KB a state.
const (
	sentPerPlayer = 3
	sentPlayers   = 500
)

// sentCards is the cards held as a page was sent them: the sum of each as
// the page shows it, by id.
type sentCards struct {
	mark string
	sums map[int64]uint64
}

// sentStates remembers the states last sent, by player, the newest last.
type sentStates struct {
	mu       sync.Mutex
	byPlayer map[int64][]sentCards
}

// find gives the player's state with the mark, if it is remembered.
func (s *sentStates) find(playerID int64, mark string) (sentCards, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sent := range s.byPlayer[playerID] {
		if sent.mark == mark {
			return sent, true
		}
	}
	return sentCards{}, false
}

func (s *sentStates) remember(playerID int64, state sentCards) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byPlayer == nil {
		s.byPlayer = map[int64][]sentCards{}
	}
	states, known := s.byPlayer[playerID]
	if !known && len(s.byPlayer) >= sentPlayers {
		for other := range s.byPlayer { // any one: they get all their cards once
			delete(s.byPlayer, other)
			break
		}
	}
	kept := make([]sentCards, 0, sentPerPlayer)
	for _, sent := range states {
		if sent.mark != state.mark {
			kept = append(kept, sent)
		}
	}
	if len(kept) == sentPerPlayer {
		kept = kept[1:]
	}
	s.byPlayer[playerID] = append(kept, state)
}

// sentOf sums the cards held, in the catalog's order.
func sentOf(held []cardView) (sentCards, error) {
	sums, all := make(map[int64]uint64, len(held)), fnv.New64a()
	for _, v := range held {
		body, err := json.Marshal(v)
		if err != nil {
			return sentCards{}, err
		}
		sum := fnv.New64a()
		_, _ = sum.Write(body)
		sums[v.ID] = sum.Sum64()
		fmt.Fprintln(all, v.ID, sums[v.ID])
	}
	return sentCards{mark: strconv.FormatUint(all.Sum64(), 36), sums: sums}, nil
}

// changedSince is the cards held that are not as they were sent, and the
// ids of those sent that are held no more.
func changedSince(sent sentCards, held []cardView, now sentCards) ([]cardView, []int64) {
	changed, gone := []cardView{}, []int64{}
	for _, v := range held {
		if sum, ok := sent.sums[v.ID]; !ok || sum != now.sums[v.ID] {
			changed = append(changed, v)
		}
	}
	for id := range sent.sums {
		if _, ok := now.sums[id]; !ok {
			gone = append(gone, id)
		}
	}
	return changed, gone
}

// lighten leaves out of a state, or of an answer that brings one, what the
// page that asked already keeps: the catalog's blank cards, under the mark
// known, and the cards held that are as they were under the mark mine.
func (h *handler) lighten(result any, playerID int64, known, mine string) {
	answer, ok := result.(map[string]any)
	if !ok {
		return
	}
	if state, ok := answer["state"]; ok {
		h.lighten(state, playerID, known, mine)
	}
	views, ok := answer["cards"].([]cardView)
	if !ok || answer["blanks"] == nil {
		return
	}
	held := make([]cardView, 0, len(views))
	for _, v := range views {
		if v.Count > 0 {
			held = append(held, v)
		}
	}
	now, err := sentOf(held)
	if err != nil {
		h.Logger.Error("could not sum the cards held", "user_id", playerID, "error", err)
		return
	}
	sent, remembered := h.sent.find(playerID, mine)
	h.sent.remember(playerID, now)
	answer["mine"] = now.mark
	if answer["blanks"] != known {
		return
	}
	answer["cards"], answer["held_only"] = held, true
	if remembered {
		answer["cards"], answer["gone"] = changedSince(sent, held, now)
		answer["since"] = true
	}
}

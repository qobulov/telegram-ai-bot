package cards

import (
	"encoding/csv"
	"fmt"
	"math"
	"math/rand"
	"os"
	"slices"
	"sort"
	"strconv"
	"testing"

	"telegram-ai-bot/internal/arena"
	"telegram-ai-bot/internal/storage"
)

// simCatalog reads the cards of a CSV of id, rarity, attack, health, anime
// and name, as card_catalog gives them.
func simCatalog(t *testing.T, path string) []storage.Card {
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	cards := make([]storage.Card, 0, len(rows))
	for _, r := range rows {
		id, _ := strconv.ParseInt(r[0], 10, 64)
		rarity, _ := strconv.Atoi(r[1])
		attack, _ := strconv.Atoi(r[2])
		health, _ := strconv.Atoi(r[3])
		cards = append(cards, storage.Card{ID: id, Rarity: rarity, Attack: attack, Health: health, Anime: r[4], Name: r[5]})
	}
	return cards
}

// simLeague plays random ★5 teams of pool against each other, each card's
// numbers scaled by scale, the sturdiest two in front, and gives each
// card's share of battles won.
func simLeague(pool []storage.Card, scale map[int64]float64, battles int, seed int64) map[int64]float64 {
	rng := rand.New(rand.NewSource(seed))
	fighters := make([]arena.Fighter, len(pool))
	for i, c := range pool {
		attack, health := Boosted(c, MaxStars)
		s := scale[c.ID]
		if s == 0 {
			s = 1
		}
		fighters[i] = fighterOf(c.ID, c.Name, c.Rarity, MaxStars, int(float64(attack)*s), int(float64(health)*s))
	}
	team := func() ([5]int, arena.Team) {
		var idx [5]int
		copy(idx[:], rng.Perm(len(pool))[:5])
		sort.Slice(idx[:], func(a, b int) bool {
			fa, fb := fighters[idx[a]], fighters[idx[b]]
			return fa.Health*fb.Attack > fb.Health*fa.Attack
		})
		f := func(i int) arena.Fighter { return fighters[idx[i]] }
		return idx, arena.Team{Front: [2]arena.Fighter{f(0), f(1)}, Back: [3]arena.Fighter{f(2), f(3), f(4)}}
	}
	won, played := make([]float64, len(pool)), make([]float64, len(pool))
	for range battles {
		ia, a := team()
		id, d := team()
		r := arena.Battle(a, d, rng.Int63())
		for _, i := range ia {
			played[i]++
			if r.AttackerWon {
				won[i]++
			}
		}
		for _, i := range id {
			played[i]++
			if !r.AttackerWon {
				won[i]++
			}
		}
	}
	rates := make(map[int64]float64, len(pool))
	for i, c := range pool {
		rates[c.ID] = won[i] / max(played[i], 1)
	}
	return rates
}

// simGroups logs the win rate of pool's cards grouped by what name says
// of each.
func simGroups(t *testing.T, title string, pool []storage.Card, rates map[int64]float64, name func(arena.Fighter) string) {
	sum, n := map[string]float64{}, map[string]float64{}
	for _, c := range pool {
		f := fighterOf(c.ID, c.Name, c.Rarity, MaxStars, c.Attack, c.Health)
		k := name(f)
		sum[k] += rates[c.ID]
		n[k]++
	}
	keys := make([]string, 0, len(sum))
	for k := range sum {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	line := title + ":"
	for _, k := range keys {
		line += fmt.Sprintf(" %s %.1f%% (%d)", k, 100*sum[k]/n[k], int(n[k]))
	}
	t.Log(line)
}

// TestSimCatalogBalance plays, with SIM_CATALOG naming a CSV of the
// catalog's Mythics and Legendaries, leagues of random ★5 Mythic teams and
// of Legendary ones, the stats at work; with SIM_TUNE it then scales each
// Mythic, round by round, toward winning half its battles, and logs the
// scales.
func TestSimCatalogBalance(t *testing.T) {
	path := os.Getenv("SIM_CATALOG")
	if path == "" {
		t.Skip("SIM_CATALOG=catalog.csv to run")
	}
	roles = handPicked
	t.Cleanup(func() { roles = nil })
	var mythics, legends []storage.Card
	for _, c := range simCatalog(t, path) {
		if slices.Contains(storage.ArchivedCards, c.ID) {
			continue
		}
		if c.Rarity == int(Mythic) {
			mythics = append(mythics, c)
		} else {
			legends = append(legends, c)
		}
	}
	battles, _ := strconv.Atoi(os.Getenv("SIM_BATTLES"))
	if battles == 0 {
		battles = 30000
	}
	specName := func(f arena.Fighter) string { return strconv.Itoa(int(arena.FighterStats(f).Specialty)) }
	for _, league := range []struct {
		name string
		pool []storage.Card
	}{{"mythic", mythics}, {"legendary", legends}} {
		rates := simLeague(league.pool, nil, battles, 1)
		simGroups(t, league.name+" class", league.pool, rates, func(f arena.Fighter) string { return strconv.Itoa(int(f.Class)) })
		simGroups(t, league.name+" skill", league.pool, rates, func(f arena.Fighter) string { return strconv.Itoa(int(f.Skill)) })
		simGroups(t, league.name+" specialty", league.pool, rates, specName)
		simGroups(t, league.name+" type", league.pool, rates, func(f arena.Fighter) string { return strconv.Itoa(int(arena.FighterStats(f).Type)) })
		if league.name == "mythic" {
			simGroups(t, "mythic passive", league.pool, rates, func(f arena.Fighter) string { return strconv.Itoa(int(f.Kit.Passive.Kind)) })
		}
		lo, hi := 1.0, 0.0
		for _, r := range rates {
			lo, hi = min(lo, r), max(hi, r)
		}
		t.Logf("%s cards: %.1f%% to %.1f%%", league.name, 100*lo, 100*hi)
	}
	if os.Getenv("SIM_TUNE") == "" {
		return
	}
	simTune(t, "mythic", mythics, battles)
	simTune(t, "legendary", legends, battles)
}

// simEventWin is what an event's Mythic wins of random Mythic teams'
// battles: the owners asked on 2026-11-30 that Dragon Ball's be the
// strongest there are, winning 63-73%, and Bleach's as strong.
const simEventWin = 0.68

// simTarget is the share of battles card id is tuned to win.
func simTarget(id int64) float64 {
	if slices.Contains(storage.DragonBallCards, id) || slices.Contains(storage.BleachCards, id) || slices.Contains(storage.NarutoCards, id) ||
		slices.Contains(storage.ChainedSoldierCards, id) || slices.Contains(storage.HighSchoolDxDCards, id) ||
		slices.Contains(storage.OnePieceCards, id) {
		return simEventWin
	}
	return 0.5
}

// simTune scales each card of pool, round by round, toward winning half its
// battles in random ★5 teams of pool, the pool as strong as before on the
// whole, and logs the scales.
func simTune(t *testing.T, name string, pool []storage.Card, battles int) {
	scale := map[int64]float64{}
	for _, c := range pool {
		scale[c.ID] = 1
	}
	for round := 1; round <= 14; round++ {
		rates := simLeague(pool, scale, battles, int64(round+10))
		worst := 0.0
		for id, r := range rates {
			worst = max(worst, math.Abs(r-simTarget(id)))
			scale[id] *= math.Pow(simTarget(id)/max(r, 0.05), 0.35)
		}
		// the cards not of an event as strong as before on the whole
		mean, n := 0.0, 0.0
		for id, s := range scale {
			if simTarget(id) == 0.5 {
				mean, n = mean+s, n+1
			}
		}
		mean /= n
		for id := range scale {
			scale[id] /= mean
		}
		t.Logf("%s round %d: worst %.1f%% off", name, round, 100*worst)
		if worst < 0.025 {
			break
		}
	}
	final := simLeague(pool, scale, battles*2, 99)
	sorted := slices.Clone(pool)
	sort.Slice(sorted, func(a, b int) bool { return scale[sorted[a].ID] < scale[sorted[b].ID] })
	for _, c := range sorted {
		t.Logf("SCALE %s %d %.4f %.1f%% %s", name, c.ID, scale[c.ID], 100*final[c.ID], c.Name)
	}
}

// TestSimCatalogMatchesCode logs, with SIM_CATALOG, the cards whose
// numbers in the catalog are not CardOf's.
func TestSimCatalogMatchesCode(t *testing.T) {
	path := os.Getenv("SIM_CATALOG")
	if path == "" {
		t.Skip("SIM_CATALOG=catalog.csv to run")
	}
	roles = handPicked
	t.Cleanup(func() { roles = nil })
	off := 0
	for _, c := range simCatalog(t, path) {
		want := CardOf(c.ID, c.Name, c.Anime, "", 0, Rarity(c.Rarity))
		if want.Attack != c.Attack || want.Health != c.Health {
			off++
			t.Logf("OFF %d r%d catalog %d/%d code %d/%d %s", c.ID, c.Rarity, c.Attack, c.Health, want.Attack, want.Health, c.Name)
		}
	}
	t.Logf("%d cards off", off)
}

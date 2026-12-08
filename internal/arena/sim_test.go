package arena

import (
	"math/rand"
	"os"
	"testing"
)

// battleWith is Battle with the stats at work or not, for the simulation.
func battleWith(a, d Team, seed int64, stats bool) bool {
	f := newFight(a, d, seed, stats)
	f.run()
	switch {
	case f.living(1) == 0:
		return f.living(0) > 0
	case f.living(0) > 0:
		return f.health(0) > f.health(1)
	}
	return false
}

// simCard is a Legendary of a random role, power and id, at stars.
func simCard(rng *rand.Rand, stars int) Fighter {
	mult := [6]float64{0, 1, 1.2, 1.45, 1.7, 2}[stars]
	power := 2000 + rng.Float64()*400
	ratio := []float64{5, 3.4, 2.6, 3.8}[rng.Intn(4)]
	attack := power / (1 + ratio/4)
	f := FighterOf(rng.Int63n(1_000_000), "s", 3, stars, int(attack*mult), int(attack*ratio*mult))
	if ratio == 3.8 {
		f.Class = ClassHealer
	}
	return f
}

// arrange puts a team's sturdiest two in front.
func arrange(cards []Fighter) Team {
	c := append([]Fighter(nil), cards...)
	for i := range c {
		for j := i + 1; j < len(c); j++ {
			if c[j].Health*c[i].Attack > c[i].Health*c[j].Attack {
				c[i], c[j] = c[j], c[i]
			}
		}
	}
	return Team{Front: [2]Fighter{c[0], c[1]}, Back: [3]Fighter{c[2], c[3], c[4]}}
}

func pick(rng *rand.Rand, pool []Fighter) []Fighter {
	idx := rng.Perm(len(pool))[:5]
	out := make([]Fighter, 5)
	for i, j := range idx {
		out[i] = pool[j]
	}
	return out
}

func winRate(a, d Team, seeds []int64, stats bool) float64 {
	won := 0
	for _, s := range seeds {
		if battleWith(a, d, s, stats) {
			won++
		}
	}
	return float64(won) / float64(len(seeds))
}

// TestSimKnowledgeBeatsStars measures, with SIM=1, how often a player of
// fifteen ★lo cards, picking the team that fares best against a random
// ★hi team it can see, beats it, and how often a random team of theirs
// does; with the stats and without.
func TestSimKnowledgeBeatsStars(t *testing.T) {
	if os.Getenv("SIM") == "" {
		t.Skip("SIM=1 to run")
	}
	rng := rand.New(rand.NewSource(7))
	for _, stars := range [][2]int{{3, 5}, {4, 5}, {5, 5}} {
		for _, stats := range []bool{false, true} {
			smart, random := 0.0, 0.0
			const trials = 120
			for range trials {
				foe := arrange(pick(rng, func() []Fighter {
					p := make([]Fighter, 5)
					for i := range p {
						p[i] = simCard(rng, stars[1])
					}
					return p
				}()))
				pool := make([]Fighter, 15)
				for i := range pool {
					pool[i] = simCard(rng, stars[0])
				}
				train := []int64{rng.Int63(), rng.Int63(), rng.Int63(), rng.Int63(), rng.Int63(), rng.Int63()}
				test := make([]int64, 30)
				for i := range test {
					test[i] = rng.Int63()
				}
				best, bestRate := Team{}, -1.0
				for range 150 {
					cand := arrange(pick(rng, pool))
					if r := winRate(cand, foe, train, stats); r > bestRate {
						best, bestRate = cand, r
					}
				}
				smart += winRate(best, foe, test, stats)
				random += winRate(arrange(pick(rng, pool)), foe, test, stats)
			}
			t.Logf("★%d vs ★%d stats=%v: smart %.0f%%, random %.0f%%", stars[0], stars[1], stats, 100*smart/trials, 100*random/trials)
		}
	}
}

// TestSimNothingDominates logs, with SIM=1, the win rate of random ★5
// teams by each role and specialty they hold, the stats at work.
func TestSimNothingDominates(t *testing.T) {
	if os.Getenv("SIM") == "" {
		t.Skip("SIM=1 to run")
	}
	rng := rand.New(rand.NewSource(11))
	var classWon, classAll [4]float64
	var specWon, specAll [8]float64
	var typeWon, typeAll [2]float64
	team := func() Team {
		p := make([]Fighter, 5)
		for i := range p {
			p[i] = simCard(rng, 5)
		}
		return arrange(p)
	}
	for range 20000 {
		a, d := team(), team()
		won := battleWith(a, d, rng.Int63(), os.Getenv("SIM") != "off")
		for side, tm := range [2]Team{a, d} {
			w := 0.0
			if won == (side == 0) {
				w = 1
			}
			for _, f := range tm.slots() {
				s := FighterStats(f)
				classWon[f.Class] += w
				classAll[f.Class]++
				specWon[s.Specialty] += w
				specAll[s.Specialty]++
				typeWon[s.Type] += w
				typeAll[s.Type]++
			}
		}
	}
	for c := range classAll {
		t.Logf("class %d: %.1f%%", c, 100*classWon[c]/classAll[c])
	}
	for s := range specAll {
		t.Logf("specialty %d: %.1f%%", s, 100*specWon[s]/specAll[s])
	}
	for s := range typeAll {
		t.Logf("type %d: %.1f%%", s, 100*typeWon[s]/typeAll[s])
	}
}

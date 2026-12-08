package arena

import (
	"math"
	"testing"
)

// Resistances multiply, as in Souls: 71% and 20% make 76.8%.
func TestResistMultiplies(t *testing.T) {
	if got := resist(0.71, 0.20); math.Abs(got-0.768) > 1e-9 {
		t.Errorf("resist(71%%, 20%%) = %v, want 0.768", got)
	}
	if got := resist(); got != 0 {
		t.Errorf("no source resists %v", got)
	}
	if got := resist(1.5); got != 1 {
		t.Errorf("a source past 100%% resists %v", got)
	}
}

// A card's stats come from its role and its id alone, the same at any stars.
func TestStatsOf(t *testing.T) {
	tank := StatsOf(ClassTank, 5) // id 5: SpecPhysRes
	if tank.Type != Physical || tank.Specialty != SpecPhysRes || tank.Defense != 0.15 {
		t.Errorf("tank 5 = %+v", tank)
	}
	if want := resist(0.10, SpecValues[SpecPhysRes]); math.Abs(tank.PhysRes-want) > 1e-9 {
		t.Errorf("tank 5's physical resist = %v, want the role's and the specialty's multiplied, %v", tank.PhysRes, want)
	}
	if s := StatsOf(ClassSupport, 3); s.Type != Magic || s.Speed != 120 || s.CritRes != SpecValues[SpecCritRes] {
		t.Errorf("support 3 = %+v", s)
	}
	if StatsOf(ClassDealer, 0).Type != Magic || StatsOf(ClassDealer, 8).Type != Physical {
		t.Error("a dealer's damage type is not by its id")
	}
	for id := int64(-9); id < 40; id++ {
		if s := StatsOf(ClassHealer, id); s.Specialty != Specialties[((id%8)+8)%8] {
			t.Errorf("id %d's specialty = %v", id, s.Specialty)
		}
	}
	mythic := Fighter{CardID: 0, Class: ClassDealer, Kit: &Kit{Passive: Passive{Kind: Crit, Value: 0.2}}}
	if s := FighterStats(mythic); math.Abs(s.Crit-0.45) > 1e-9 || s.CritDamage != CritFactor-1 {
		t.Errorf("a Crit passive gives %+v", s)
	}
}

// statFight is a fight of one attacker against one defender in round 1,
// the stats at work and set by hand.
func statFight(seed int64, from, to Stats) (*fight, *unit, *unit) {
	a := Team{Front: [2]Fighter{{CardID: 1, Attack: 1000, Health: 100000, Class: ClassDealer}}}
	d := Team{Front: [2]Fighter{{CardID: 2, Attack: 1000, Health: 100000, Class: ClassDealer}}}
	f := newFight(a, d, seed, true)
	f.round = 1
	u, v := f.teams[0][0], f.teams[1][0]
	u.Stats, v.Stats = from, to
	return f, u, v
}

// Defense less penetration, then the resistance of the damage's type.
func TestMitigation(t *testing.T) {
	f, u, v := statFight(1, Stats{Type: Magic, Penetration: 0.5}, Stats{Defense: 0.4, PhysRes: 0.9, MagicRes: 0.5})
	f.hit(u, v, 1, KindHit)
	e := lastOf(f.events, KindHit)
	// 1000 × spread × (1 - 0.4×0.5) × (1 - 0.5): 360 to 440.
	if e.Amount < 360 || e.Amount > 440 {
		t.Errorf("magic hit through defense and magic resist = %d, want 360-440", e.Amount)
	}
}

// A sure crit is stopped by a sure crit resist; a sure dodge is undone by a
// sure accuracy; each lands alone.
func TestCountersComeSecond(t *testing.T) {
	cases := []struct {
		from, to     Stats
		crit, dodged bool
		lo, hi       int
	}{
		{Stats{Crit: 1, CritDamage: 0.5}, Stats{}, true, false, 1350, 1650},
		{Stats{Crit: 1, CritDamage: 0.5}, Stats{CritRes: 1}, false, false, 900, 1100},
		{Stats{}, Stats{Dodge: 1}, false, true, 450, 550},
		{Stats{Accuracy: 1}, Stats{Dodge: 1}, false, false, 900, 1100},
		{Stats{Crit: 2, CritDamage: 0.5}, Stats{Dodge: 1.5}, true, true, 675, 825}, // past 100% counts as 100%
	}
	for i, c := range cases {
		for seed := int64(1); seed < 20; seed++ {
			f, u, v := statFight(seed, c.from, c.to)
			f.hit(u, v, 1, KindHit)
			e := f.events[0]
			if e.Crit != c.crit || e.Dodged != c.dodged || e.Amount < c.lo || e.Amount > c.hi {
				t.Fatalf("case %d seed %d: %+v, want crit %v dodged %v amount %d-%d", i, seed, e, c.crit, c.dodged, c.lo, c.hi)
			}
		}
	}
}

// A sure control resist shakes off a stun; without the stats, as against a
// boss, nothing does.
func TestControlResist(t *testing.T) {
	f, _, v := statFight(1, Stats{}, Stats{ControlRes: 1})
	f.stun(v, 1)
	if v.stun != 0 || lastOf(f.events, KindResist).Kind != KindResist {
		t.Errorf("stun %d, events %+v", v.stun, f.events)
	}
	f.stats = false
	f.stun(v, 1)
	if v.stun != 1 {
		t.Errorf("without the stats the stun = %d", v.stun)
	}
}

// The faster card moves first, whatever its class.
func TestSpeedOrders(t *testing.T) {
	f, u, v := statFight(1, Stats{Speed: 80}, Stats{Speed: 130})
	u.Class, v.Class = ClassSupport, ClassTank
	if order := f.order(); order[0] != v {
		t.Errorf("the faster tank does not go first: %v first", order[0].Class)
	}
}

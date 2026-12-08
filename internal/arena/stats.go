package arena

// Stats, as the owners asked on 2026-12-08 after the hero stats of Souls:
// a card's stars raise its attack and health, but these come from its role
// and its specialty, so that a team built against its foe can beat one of
// more stars. Every counter stat is checked after the stat it counters: a
// hit first crits by the attacker's Crit, then the defender's CritRes may
// stop it; a hit is first dodged by the defender's Dodge, then the
// attacker's Accuracy may land it whole. The page works them out the same
// way.

// DamageType is the kind of damage a fighter deals: Physical resisted by
// PhysRes, Magic by MagicRes.
type DamageType int

const (
	Physical DamageType = iota
	Magic
)

// Stats are a fighter's battle stats, every share 0 to 1.
type Stats struct {
	Type DamageType
	// Defense takes its share off every hit; Penetration ignores that share
	// of the target's Defense.
	Defense, Penetration float64
	// Crit is the chance of a critical hit, CritDamage the share it adds,
	// CritRes the chance of stopping one.
	Crit, CritDamage, CritRes float64
	// Dodge is the chance of taking a hit at DodgeTaken of its damage,
	// Accuracy the chance of landing it whole after all.
	Dodge, Accuracy float64
	// PhysRes and MagicRes take their share off damage of their type: each
	// source of them multiplies, (1-a)(1-b), never adds.
	PhysRes, MagicRes float64
	// ControlRes is the chance of shaking off a stun.
	ControlRes float64
	// Speed orders the turns: the higher first.
	Speed int
	// Specialty is what the card is best at, by its id.
	Specialty Specialty
}

// Specialty is a card's own strength, on top of its role's.
type Specialty int

const (
	SpecPenetration Specialty = iota
	SpecAccuracy
	SpecCrit
	SpecCritRes
	SpecDodge
	SpecPhysRes
	SpecMagicRes
	SpecControlRes
)

// Specialties are the specialties by card id, id%8 picking one; the page
// works it out the same way.
var Specialties = [8]Specialty{SpecPenetration, SpecAccuracy, SpecCrit, SpecCritRes, SpecDodge, SpecPhysRes, SpecMagicRes, SpecControlRes}

// The numbers of the stats.
const (
	DodgeTaken     = 0.5  // a dodged hit does this share of its damage, as in Souls
	BaseCritDamage = 0.5  // a critical hit does this much more, as in Souls
	SpecCritValue  = 0.25 // the Crit a crit specialty adds, with as much CritDamage
	// SpecControlSpeed is the Speed a control resist specialty adds besides.
	SpecControlSpeed = 15
)

// SpecValues are the share each specialty adds to its stat (the crit one's
// is SpecCritValue), tuned on 2026-12-08 by simulating random ★5 teams of
// the catalog's Mythics and Legendaries until each specialty won 47-53%.
var SpecValues = [8]float64{
	SpecPenetration: 0.7,
	SpecAccuracy:    0.5,
	SpecCritRes:     0.5,
	SpecDodge:       0.4,
	SpecPhysRes:     0.4,
	SpecMagicRes:    0.4,
	SpecControlRes:  0.6,
}

// resist stacks sources of a resistance as Souls does: multiplied, so that
// 71% and 20% make 76.8%, not 91%.
func resist(sources ...float64) float64 {
	left := 1.0
	for _, s := range sources {
		left *= 1 - min(max(s, 0), 1)
	}
	return 1 - left
}

// specialtyOf is card id's specialty.
func specialtyOf(id int64) Specialty {
	n := int64(len(Specialties))
	return Specialties[((id%n)+n)%n]
}

// damageTypeOf is the damage a card of class c and id deals: a Tank's
// physical, a Support's and a Healer's magic, a Dealer's physical but one
// in four by its id, so that either kind is about as common.
func damageTypeOf(c Class, id int64) DamageType {
	switch c {
	case ClassTank:
		return Physical
	case ClassSupport, ClassHealer:
		return Magic
	}
	if ((id/8)%4+4)%4 == 0 {
		return Magic
	}
	return Physical
}

// StatsOf are the stats of a card of class c and id: its role's, then its
// specialty's, a resistance of it counting as a source of its own.
func StatsOf(c Class, id int64) Stats {
	s := Stats{Type: damageTypeOf(c, id), CritDamage: BaseCritDamage, Specialty: specialtyOf(id)}
	var physRole, magicRole float64
	switch c {
	case ClassTank:
		s.Defense, s.CritRes, s.ControlRes, s.Speed = 0.15, 0.10, 0.20, 80
		physRole, magicRole = 0.10, 0.10
	case ClassDealer:
		s.Penetration, s.Crit, s.Accuracy, s.Speed = 0.25, 0.25, 0.15, 100
	case ClassSupport:
		s.Dodge, s.Accuracy, s.Crit, s.Speed = 0.15, 0.15, 0.10, 120
	case ClassHealer:
		s.Defense, s.ControlRes, s.Speed = 0.10, 0.20, 90
		physRole, magicRole = 0.10, 0.25
	}
	var physSpec, magicSpec float64
	v := SpecValues[s.Specialty]
	switch s.Specialty {
	case SpecPenetration:
		s.Penetration += v
	case SpecAccuracy:
		s.Accuracy += v
	case SpecCrit:
		s.Crit += SpecCritValue
		s.CritDamage += SpecCritValue
	case SpecCritRes:
		s.CritRes += v
	case SpecDodge:
		s.Dodge += v
	case SpecPhysRes:
		physSpec = v
	case SpecMagicRes:
		magicSpec = v
	case SpecControlRes:
		s.ControlRes += v
		s.Speed += SpecControlSpeed
	}
	s.PhysRes, s.MagicRes = resist(physRole, physSpec), resist(magicRole, magicSpec)
	return s
}

// chance is a roll at p, a share past 1 counting as 1, as Souls caps them.
func (f *fight) chance(p float64) bool {
	return p > 0 && f.rng.Float64() < min(p, 1)
}

// mitigated is dmg after to's Defense, less from's Penetration of it, and
// to's resistance to from's type of damage.
func mitigated(dmg float64, from, to *unit) float64 {
	def := to.Stats.Defense * (1 - min(from.Stats.Penetration, 1))
	res := to.Stats.PhysRes
	if from.Stats.Type == Magic {
		res = to.Stats.MagicRes
	}
	return dmg * (1 - def) * (1 - res)
}

// FighterStats are f's stats in a fight: its class's and id's, a Mythic's
// Crit passive adding its chance to Crit and making its crits CritFactor
// strong at least, and its Armor passive adding to its Defense, so that
// they too meet the target's CritRes and the attacker's Penetration.
func FighterStats(f Fighter) Stats {
	s := StatsOf(f.Class, f.CardID)
	if f.Kit == nil {
		return s
	}
	switch p := f.Kit.Passive; p.Kind {
	case Crit:
		s.Crit += p.Value
		s.CritDamage = max(s.CritDamage, CritFactor-1)
	case Armor:
		s.Defense = resist(s.Defense, p.Value)
	}
	return s
}

// stun stuns u for turns unless, the stats at work, its ControlRes shakes
// it off, which is recorded as KindResist.
func (f *fight) stun(u *unit, turns int) {
	if f.stats && !u.boss && !u.stunGuard && f.chance(u.Stats.ControlRes) {
		f.record(KindResist, u, u, 0, false)
		return
	}
	u.stunFor(turns)
}

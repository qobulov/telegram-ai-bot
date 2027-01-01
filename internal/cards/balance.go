package cards

import (
	"math"

	"telegram-ai-bot/internal/arena"
)

// tier is how strong a Mythic's character is in its story: its arena power
// (attack and a quarter of its health) is the tier's, shaped by its class.
type tier int

const (
	tierB tier = iota // the clever, the healers, the best loved
	tierA             // the great fighters
	tierS             // the strongest there are
)

// tierPower is each tier's arena power at ★1: close enough that a team of
// the lowest can still beat one of the highest, and on the whole as strong as
// the Mythics were before (9485 on average), so that they stand no further
// above the rest.
var tierPower = [...]int{tierB: 8760, tierA: 9460, tierS: 10160}

// classShape is each role's health to attack: a Tank much life and little
// attack, a Support the other way round, a Healer, standing long, between.
var classShape = map[arena.Class]float64{arena.ClassTank: 5.0, arena.ClassDealer: 3.4, arena.ClassSupport: 2.8, arena.ClassHealer: 3.8}

// classPower and skillPower scale a Mythic's power by its role, as the
// owners asked on 2026-11-22 that Mythics of one tier not all be as strong.
// They were found by simulating 40000 battles of random Mythic teams, so that
// each of Souls' four roles and each skill wins about half its battles (all
// within 49-51.5%): a Healer, dealing little, needs more power for it.
var (
	classPower = map[arena.Class]float64{arena.ClassTank: 1.02, arena.ClassDealer: 0.99, arena.ClassSupport: 0.99, arena.ClassHealer: 1.04}
	skillPower = map[arena.Skill]float64{
		arena.Stun: 1.02, arena.Heal: 1.03, arena.Shield: 1.00, arena.Provoke: 0.99, arena.Poison: 1.02, arena.Strike: 0.985,
	}
)

// mythicSpread is how far either way a Mythic's own power may lie from its
// tier and role's: those of one tier and class are spread evenly across it,
// by their ids, so that no two are alike.
const mythicSpread = 0.045

// mythicTiers are the Mythics' tiers, as the owners asked on 2026-11-22 that
// each be as strong as its character and no one by the luck of its id.
var mythicTiers = map[int64]tier{
	73935: tierS, 246: tierS, 127691: tierS, 149220: tierS, 128130: tierS, 341936: tierS, // Saitama, Goku, Gojo, Yoriichi, Imu, Joy Boy
	40: tierS, 17: tierS, 5: tierS, 129928: tierS, 90202: tierS, 72921: tierS, 40882: tierS, // Luffy, Naruto, Ichigo, Jinwoo, Escanor, Meliodas, Eren
	141918: tierA, 129132: tierA, 141694: tierA, 130050: tierA, 129131: tierA, 126071: tierA, // Kokushibo, Muzan, Akaza, Giyu, Zenitsu, Tanjiro
	203633: tierA, 265209: tierA, 249281: tierA, 422: tierA, 4003: tierA, 11: tierA, // Qin Shi Huang, Lancelot, Tristan, Guts, Jotaro, Edward
	28: tierA, 27: tierA, 30: tierA, 45627: tierA, 40881: tierA, 176754: tierA, 137080: tierA, // Kurapika, Killua, Gon, Levi, Mikasa, Frieren, Makima
	123285: tierA, 123284: tierA, 124435: tierA, 124522: tierA, 124440: tierA, // Asta, Yuno, Julius, Mereoleona, Yami
	913: tierA, 4945: tierS, // Vegeta, Broly
	146259: tierS, 9000913: tierS, 9002093: tierS, 9000914: tierS, // Grand Zeno, Vegeta Destroyer, Beast Gohan, Orange Piccolo
	68537: tierS, 9000005: tierS, 9001086: tierS, 9005726: tierS, // Yhwach, Vasto Lorde Ichigo, Aizen (Hogyoku), Yamamoto (Bankai)
	9000017: tierS, 9000013: tierS, 9053901: tierS, 9000014: tierS, 9003149: tierS, 126069: tierS, // Naruto's event six
	9162524: tierS, 170335: tierS, 170330: tierS, 9162432: tierS, 266759: tierS, 9192783: tierS, // Chained Soldier's event six
	9050389: tierS, 9051347: tierS, 9051341: tierS, 9051337: tierS, 199919: tierS, 88080: tierS, // High School DxD's event six
	9000040: tierS, 9000062: tierS, 9000727: tierS, 9016342: tierS, 9176840: tierS, 46109: tierS, // One Piece's event six
	417: tierB, 80: tierB, 1: tierB, 90169: tierB, 126824: tierB, 34470: tierB, 88572: tierB, // Lelouch, Light, Spike, Violet, Maomao, Kurisu, Emilia
	127222: tierB, 298761: tierB, 127518: tierB, 124381: tierB, 123283: tierB, // Mai, Satoko, Nezuko, Zero Two, Noelle
}

// mythicPower is a tiered Mythic's power at ★1: its tier's, scaled by its
// role and spread among those of its tier and class.
func mythicPower(id int64, t tier, r role) float64 {
	boost := mythicBoost[id]
	if boost == 0 {
		boost = 1
	}
	return float64(tierPower[t]) * classPower[r.class] * skillPower[r.skill] * (1 + mythicSpreadOf(id, t, r)) * boost
}

// mythicBoost scales each Mythic's power so that, with its kit (its own
// Passive and Ultimate, since 2026-11-25), it wins as much as the others:
// round by round of simulating 4000 random Mythic teams at ★5, 60 battles
// each, every Mythic's power was moved against how far its teams won above
// or below the average, until all were within 2% of it (they were 34% apart
// with the kits alone, Imu's Domination and Lelouch's Geass above, Light and
// Kurapika below). On the whole Mythics are as strong as before the kits.
// (Before the kits, on 2026-11-25 too, it raised only those below.)
// On 2026-12-08, with the battle stats of Souls (arena.StatsOf), as the
// owners asked that all Mythics and Legendaries be balanced, each was moved
// again by simulating 50000 battles of random ★5 Mythic teams a round
// (TestSimCatalogBalance), the events' toward winning 68% and the rest
// toward 50%: the rest won 46-49% of them, the events' 63-64%, where before
// the rest ran from 39% to 79%.
var mythicBoost = map[int64]float64{
	// Dragon Ball's event Mythics, made the strongest there are at the owners'
	// asking on 2026-11-30, and all six alike (power about 12 700) on
	// 2026-12-01, as the owners asked that each can counter another: their
	// kits were tuned so that each wins 63-73% of random Mythic teams'
	// battles at ★5, and among lineups of five of them no card weighs much
	// more than another (lineups without a card win 45-53% against the rest)
	// and the best lineup still loses to about one in six others. On
	// 2026-12-07 the owners found them far too strong: they and Bleach's
	// four were brought down to win about 52% (migration 185).
	913:  1.42,  // Vegeta
	246:  1.189, // Gokuu Son
	4945: 1.223, // Broly
	// and its four of 2026-12-01 beside them.
	146259:  1.348, // Grand Zeno
	9000913: 1.330, // Vegeta Destroyer
	9002093: 1.148, // Beast Gohan
	9000914: 1.149, // Orange Piccolo
	// Bleach's event Mythics of 2026-12-05, as strong as Dragon Ball's,
	// each by its role as the Dragon Ball four of the same role are.
	68537:   1.231, // Yhwach
	9000005: 1.293, // Vasto Lorde Ichigo
	9001086: 1.146, // Aizen (Hogyoku)
	9005726: 0.981, // Yamamoto (Bankai)
	// Naruto's event Mythics of 2026-12-12, as strong as Bleach's: each
	// wins 63-66% of random Mythic teams' battles at ★5, Bleach's 58-69%.
	// Their numbers follow the anime, as the owners asked when Itachi's
	// Attack was the highest of them: Naruto, Madara and Kaguya the
	// strongest, Itachi's strength in his genjutsu (his kit) rather than
	// his numbers, Obito a tank's.
	9000017: 1.319, // Naruto (Six Paths)
	9000013: 1.194, // Sasuke (Rinnegan)
	9053901: 1.351, // Madara (Rikudō)
	9000014: 0.981, // Itachi (Mangekyō)
	9003149: 0.890, // Obito (Ten-Tails)
	126069:  1.234, // Kaguya Ōtsutsuki
	// Chained Soldier's event Mythics of 2026-12-18, as strong as Naruto's:
	// simulated with them (TestSimCatalogBalance), each wins about as many
	// random Mythic teams' battles at ★5 as Naruto's six.
	9162524: 1.294, // Kyouka Uzen
	170335:  1.285, // Himari Azuma
	170330:  1.162, // Shushu Suruga
	9162432: 1.177, // Tenka Izumo
	266759:  1.075, // Kuusetsu
	9192783: 1.073, // Ren Yamashiro
	// High School DxD's event Mythics of 2026-12-22, as strong as Chained
	// Soldier's: simulated with them (TestSimCatalogBalance), each wins about
	// as many random Mythic teams' battles at ★5.
	9050389: 1.354, // Rias Gremory
	9051347: 1.105, // Akeno Himejima
	9051341: 1.266, // Rossweisse
	9051337: 1.436, // Xenovia Quarta
	199919:  1.2,   // Ingvild Leviathan
	88080:   1.215, // Kuroka
	// One Piece's event Mythics of 2027-01-01, as strong as High School
	// DxD's: simulated with them (TestSimCatalogBalance).
	9000040: 1.396, // Luffy (Gear 5)
	9000062: 1.390, // Roronoa Zoro
	9000727: 1.186, // Shanks
	9016342: 1.182, // Boa Hancock
	9176840: 1.321, // Yamato
	46109:   1.002, // Kaido
	34470:   1.416, // Kurisu Makise
	80:      1.245, // Light Yagami
	11:      1.216, // Edward Elric
	422:     1.018, // Guts
	1:       1.294, // Spike Spiegel
	90169:   1.247, // Violet Evergarden
	123283:  1.232, // Noelle Silva
	124381:  1.137, // Zero Two
	28:      1.152, // Kurapika
	88572:   1.016, // Emilia
	127222:  1.033, // Mai Sakurajima
	30:      1.123, // Gon Freecss
	298761:  1.119, // Satoko Kirigaya
	5:       1.081, // Ichigo Kurosaki
	45627:   1.145, // Levi
	176754:  1.092, // Frieren
	40881:   1.143, // Mikasa Ackerman
	126824:  1.108, // Maomao
	4003:    1.108, // Joutarou Kuujou
	124440:  1.128, // Yami Sukehiro
	40882:   0.969, // Eren Yeager
	127518:  1.043, // Nezuko Kamado
	123284:  1.120, // Yuno
	126071:  1.107, // Tanjirou Kamado
	141918:  1.097, // Kokushibo
	137080:  1.025, // Makima
	40:      1.080, // Luffy Monkey
	27:      1.082, // Killua Zoldyck
	17:      1.070, // Naruto Uzumaki
	249281:  1.063, // Tristan Liones
	141694:  1.090, // Akaza
	124522:  1.066, // Mereoleona Vermillion
	127691:  0.993, // Satoru Gojou
	129928:  1.013, // Jin-U Seong
	123285:  0.702, // Asta
	341936:  0.887, // Joy Boy
	73935:   0.962, // Saitama
	203633:  0.914, // Qin Shi Huang
	265209:  1.080, // Lancelot
	90202:   1.004, // Escanor
	129132:  1.036, // Muzan Kibutsuji
	130050:  1.059, // Giyuu Tomioka
	129131:  1.079, // Zenitsu Agatsuma
	72921:   1.024, // Meliodas
	149220:  0.998, // Yoriichi Tsugikuni
	124435:  0.964, // Julius Novachrono
	417:     0.986, // Lelouch Lamperouge
	128130:  0.733, // Imu
}

// mythicSpreadOf is where id lies among the Mythics of tier t and r's class,
// from -mythicSpread for the lowest id to +mythicSpread for the highest.
func mythicSpreadOf(id int64, t tier, r role) float64 {
	if unspread[id] {
		return 0
	}
	below, all := 0, 0
	for other, ot := range mythicTiers {
		if ot != t || roles[other].class != r.class || unspread[other] {
			continue
		}
		all++
		if other < id {
			below++
		}
	}
	if all < 2 {
		return 0
	}
	return mythicSpread * (2*float64(below)/float64(all-1) - 1)
}

// unspread are Mythics left out of the spread, neither spread nor counted,
// so that adding them moved no other Mythic's numbers: Dragon Ball's four
// of 2026-12-01, whose power mythicBoost sets.
var unspread = map[int64]bool{146259: true, 9000913: true, 9002093: true, 9000914: true,
	68537: true, 9000005: true, 9001086: true, 9005726: true,
	9000017: true, 9000013: true, 9053901: true, 9000014: true, 9003149: true, 126069: true,
	9162524: true, 170335: true, 170330: true, 9162432: true, 266759: true, 9192783: true,
	9050389: true, 9051347: true, 9051341: true, 9051337: true, 199919: true, 88080: true,
	9000040: true, 9000062: true, 9000727: true, 9016342: true, 9176840: true, 46109: true}

// mythicStats are a tiered Mythic's attack and health at ★1, its power
// shaped by its hand-picked class; ok is false for any other card.
func mythicStats(id int64) (attack, health int, ok bool) {
	t, ok := mythicTiers[id]
	r, picked := roles[id]
	if !ok || !picked {
		return 0, 0, false
	}
	shape := classShape[r.class]
	a := mythicPower(id, t, r) / (1 + shape/4)
	return rounded(int(a)), rounded(int(a * shape)), true
}

// legendaryBoost scales each Legendary's attack and health, as the owners
// asked on 2026-12-08 that all Legendaries be balanced with the battle
// stats: their numbers were drawn at random within the rarity's range, so
// that some won 30% of random ★5 Legendary teams' battles and others 74%;
// simulated 50000 battles a round (TestSimCatalogBalance), each was moved
// until all won 48.5-51.6%, the Legendaries as strong as before on the whole.
var legendaryBoost = map[int64]float64{
	12:     0.879, // Alphonse Elric
	13:     0.950, // Sasuke Uchiha
	14:     1.219, // Itachi Uchiha
	31:     1.168, // Hisoka Morow
	61:     0.896, // Robin Nico
	62:     1.099, // Zoro Roronoa
	68:     0.960, // Roy Mustang
	71:     1.215, // L Lawliet
	75:     0.937, // Ryuk
	85:     0.899, // Kakashi Hatake
	86:     0.718, // Rei Ayanami
	89:     1.028, // Shinji Ikari
	94:     1.136, // Asuka Langley Souryuu
	162:    0.779, // Vash the Stampede
	305:    1.131, // Sanji
	310:    1.098, // Hanamichi Sakuragi
	497:    1.123, // Artoria Pendragon
	601:    1.043, // Alucard
	672:    1.282, // Gintoki Sakata
	723:    0.947, // Nami
	727:    0.990, // Shanks
	729:    1.024, // Yuusuke Urameshi
	2072:   1.109, // Ace Portgas
	2075:   1.039, // Kamina
	2257:   0.961, // Simon
	2423:   0.954, // Jiraiya
	2535:   1.177, // Minato Namikaze
	4004:   1.162, // Dio Brando
	5187:   0.931, // Natsu Dragneel
	6356:   0.939, // Joseph Joestar
	10138:  1.208, // Thorfinn Karlsefni
	10529:  1.115, // Giorno Giovanna
	13020:  0.922, // Askeladd
	13767:  0.987, // Law Trafalgar
	22037:  1.009, // Hitagi Senjougahara
	35252:  0.822, // Rintarou Okabe
	36828:  1.161, // Asuna Yuuki
	38005:  0.967, // Homura Akemi
	46494:  1.011, // Armin Arlert
	46496:  0.995, // Erwin Smith
	53901:  0.878, // Madara Uchiha
	64769:  1.144, // Shouyou Hinata
	64771:  0.929, // Tobio Kageyama
	67065:  0.952, // Hachiman Hikigaya
	77605:  1.036, // Ban
	84677:  0.835, // Yato
	87275:  1.129, // Ken Kaneki
	88573:  1.083, // Subaru Natsuki
	88575:  0.966, // Rem
	88892:  0.979, // Katsuki Bakugou
	89028:  0.967, // Izuku Midoriya
	89198:  0.993, // Osamu Dazai
	89220:  1.054, // Shouto Todoroki
	89334:  1.058, // Arataka Reigen
	89361:  0.929, // Megumin
	89616:  1.071, // Shigeo Kageyama
	90107:  0.995, // Kusuo Saiki
	120649: 0.914, // Kaguya Shinomiya
	123212: 0.880, // Kiyotaka Ayanokouji
	123962: 1.138, // Rimuru Tempest
	124142: 0.805, // Senkuu Ishigami
	126635: 1.081, // Megumi Fushiguro
	126851: 1.006, // Mael (Estarossa)
	127212: 0.892, // Yuuji Itadori
	129130: 0.936, // Inosuke Hashibira
	129133: 1.154, // Kyoujurou Rengoku
	130102: 0.784, // Denji
	131559: 1.153, // Zeldris
	133676: 0.926, // Marin Kitagawa
	133700: 0.998, // Nobara Kugisaki
	133701: 1.023, // Sukuna
	133704: 1.047, // Kento Nanami
	137079: 0.973, // Power
	138100: 0.769, // Anya Forger
	138101: 1.016, // Loid Forger
	138102: 0.837, // Yor Forger
	140636: 0.960, // Brunhilde
	140638: 1.002, // Thor
	140640: 0.909, // Zeus
	140641: 0.990, // Poseidon
	140645: 1.086, // Lu Bu
	140646: 0.833, // Kojirou Sasaki
	140650: 1.151, // Shiva
	156052: 0.888, // Heracles
	168999: 1.107, // Raiden Tameemon
	206212: 0.940, // Percival
	252553: 0.907, // Hades
	252554: 0.865, // Beelzebub
	257562: 0.973, // Hitori Gotou
	282753: 0.984, // Gawain
	284632: 1.028, // Nikola Tesla
	341135: 1.062, // Leonidas
}

// legendaryStats are a Legendary's attack and health, scaled by its boost.
func legendaryStats(id int64, attack, health int) (int, int) {
	b, ok := legendaryBoost[id]
	if !ok {
		return attack, health
	}
	return rounded(int(math.Round(float64(attack) * b))), rounded(int(math.Round(float64(health) * b)))
}

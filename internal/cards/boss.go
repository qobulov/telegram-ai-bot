package cards

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"time"

	"telegram-ai-bot/internal/arena"
	"telegram-ai-bot/internal/miniapp"
	"telegram-ai-bot/internal/storage"
)

// The boss, as the owners asked on 2026-11-23: a foe that grows stronger.
// Each week, Monday to Monday in Tashkent, one Mythic of the catalog is the
// boss of everyone. The player's saved arena team fights it until the team
// falls, or after BossRounds (arena.MaxRounds until 2026-11-25, when the
// owners found most fights ended by the clock, the boss's growth hardly
// mattering and the best teams all stuck at levels 13-14; with the clock out
// of the way the boss's own growth ends them, holding out counts and the
// best spread to 15). Since 2026-11-24, as the owners asked,
// each fight starts it at level 1: each level has its health, BossHP at the
// first and BossHPGrowth times the one before after, and spent, the boss goes
// up a level with BossAttackGrowth times the attack; what counts is the
// level reached, then the damage dealt. It hits one card of the team at
// random each turn (every card until 2026-11-24). A player holds up to
// BossTickets fights, one coming back every BossTicketEvery (three a day
// until 2026-11-24, when the owners asked for these); each fight gives arena coins by its damage, and the week's table
// ranks the best levels.
const (
	BossTickets      = 10
	BossTicketEvery  = time.Hour
	BossAttack       = 3000
	BossHP           = 50_000
	BossHPGrowth     = 1.15
	BossAttackGrowth = 1.2
	BossRounds       = 100 // only a guard: no team simulated lasted near it
	BossCoinsBase    = 5
	BossCoinsPer     = 25_000
	BossCoinsMost    = 40
)

// bossLevels are how the boss grows in a fight.
var bossLevels = arena.BossLevels{HP: BossHP, HPGrowth: BossHPGrowth, AttackGrowth: BossAttackGrowth, Rounds: BossRounds}

// BossWeekPrizes are the boss's weekly prizes, as the owners asked on
// 2026-11-23: on Monday at 00:00 in Tashkent the players of the week's best
// fights get card tokens, and the top 3 diamond boxes, in the mail.
var BossWeekPrizes = []storage.ArenaPrize{
	{From: 1, To: 1, Tokens: 60, Boxes: 2, Box: arenaWeekBox},
	{From: 2, To: 2, Tokens: 45, Boxes: 1, Box: arenaWeekBox},
	{From: 3, To: 3, Tokens: 30, Boxes: 1, Box: arenaWeekBox},
	{From: 4, To: 5, Tokens: 20},
	{From: 6, To: 10, Tokens: 15},
	{From: 11, To: 30, Tokens: 10},
	{From: 31, To: 50, Tokens: 5},
}

// BossWeekPayer pays a boss week.
type BossWeekPayer interface {
	PayBossWeek(ctx context.Context, week time.Time, prizes []storage.ArenaPrize, note func(place int) string) (int, bool, error)
}

// PayBossWeek pays the boss's last week ended by now, if it is not paid
// yet, and gives the players paid.
func PayBossWeek(ctx context.Context, store BossWeekPayer, now time.Time) (int, error) {
	players, _, err := store.PayBossWeek(ctx, arenaWeekStart(now).AddDate(0, 0, -7), BossWeekPrizes, bossWeekNote)
	return players, err
}

func bossWeekNote(place int) string {
	return fmt.Sprintf("👹 Boss haftalik mukofoti: %d-o'rin", place)
}

// payBossWeek pays the boss week that ended the first time anyone opens the
// boss after Monday's midnight; the daily cron pays it too, if no one came.
func (h *handler) payBossWeek(ctx context.Context) {
	week := arenaWeekStart(h.Now()).Unix()
	if h.paidBossWeek.Load() == week {
		return
	}
	if _, err := PayBossWeek(ctx, h.Store, h.Now()); err != nil {
		h.Logger.Warn("could not pay the boss week", "error", err)
		return
	}
	h.paidBossWeek.Store(week)
}

// bossCoins are the arena coins a fight dealing damage gives.
func bossCoins(damage int) int { return min(BossCoinsBase+damage/BossCoinsPer, BossCoinsMost) }

// bossCard is the week's boss: a card of the highest rarity in the catalog,
// not a limited one, picked by the week's date; ok is false for none.
func bossCard(catalog []storage.Card, week time.Time) (storage.Card, bool) {
	var pool []storage.Card
	top := 0
	for _, c := range catalog {
		if storage.CardLimited(c.ID) || c.Attack <= 0 || c.Rarity < top {
			continue
		}
		if c.Rarity > top {
			top, pool = c.Rarity, nil
		}
		pool = append(pool, c)
	}
	if len(pool) == 0 {
		return storage.Card{}, false
	}
	slices.SortFunc(pool, func(a, b storage.Card) int { return int(a.ID - b.ID) })
	h := fnv.New32a()
	fmt.Fprintf(h, "boss:%s", week.Format(time.DateOnly))
	return pool[h.Sum32()%uint32(len(pool))], true
}

// bossFighter is the boss of card at level 1: the card's role, by its stats
// at the most stars, with the boss's attack and health and no skill.
func bossFighter(c storage.Card) (arena.Fighter, fighterView) {
	attack, health := Boosted(c, MaxStars)
	f := fighterOf(c.ID, c.Name, c.Rarity, MaxStars, attack, health)
	// the boss fights with neither skill nor kit: its passive (a dodge, an
	// armour) would make one week's boss far harder than another's
	f.Attack, f.Health, f.Skill, f.Kit = BossAttack, BossHP, arena.NoSkill, nil
	view := fighterView{ID: c.ID, Name: c.Name, Image: c.ImageURL, Rarity: c.Rarity, Stars: MaxStars,
		Attack: f.Attack, Health: f.Health, Class: classNames[f.Class], Anime: Franchise(c.Anime), Boss: true}
	return f, view
}

// bossSeed is a boss fight's seed, from the player, the day and its fight
// that day, so that a fight is the same however it is asked for.
func bossSeed(userID int64, day time.Time, try int) int64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "boss:%d:%s:%d", userID, day.Format(time.DateOnly), try)
	return int64(h.Sum64())
}

// boss is what the boss's page and fight need.
type boss struct {
	rules   storage.BossRules
	player  storage.BossPlayer
	total   int64
	fighter arena.Fighter
	view    fighterView
	hasBoss bool
	mine    fighters
	hasTeam bool
	// ownTeam is a team saved for the boss, not the arena team.
	ownTeam bool
}

func (h *handler) bossOf(ctx context.Context, userID int64) (boss, error) {
	if err := h.catalog.Ensure(ctx); err != nil {
		return boss{}, fmt.Errorf("fill the card catalog: %w", err)
	}
	catalog, err := h.shownCatalog(ctx)
	if err != nil {
		return boss{}, fmt.Errorf("read the card catalog: %w", err)
	}
	now := h.Now()
	b := boss{rules: storage.BossRules{Week: arenaWeekStart(now), Day: DayStart(now), Now: now,
		Tickets: BossTickets, TicketEvery: BossTicketEvery, Unlimited: h.unlimited(userID)}}
	if card, ok := bossCard(catalog, b.rules.Week); ok {
		b.fighter, b.view = bossFighter(card)
		b.hasBoss = true
	}
	err = h.sideBySide("card boss", []step{
		{"week", func() (err error) {
			b.total, err = h.Store.BossWeek(ctx, b.rules.Week)
			return err
		}},
		{"player", func() (err error) {
			b.player, err = h.Store.BossPlayerOf(ctx, userID, b.rules)
			return err
		}},
		{"team", func() (err error) {
			b.mine, b.hasTeam, b.ownTeam, err = h.modeSaved(ctx, userID, teamBoss, "")
			return err
		}},
	})
	if err != nil {
		return boss{}, err
	}
	return b, nil
}

// bossView is the week's boss for the player.
func (h *handler) bossView(ctx context.Context, user miniapp.User) (any, failure) {
	b, err := h.bossOf(ctx, user.ID)
	if err != nil {
		h.Logger.Error("could not read the boss", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	view := map[string]any{
		"boss": nil, "week_damage": b.total,
		"levels":  map[string]any{"hp": BossHP, "hp_growth": BossHPGrowth, "attack_growth": int(math.Round((BossAttackGrowth - 1) * 100))},
		"tickets": b.player.Tickets, "tickets_max": BossTickets, "next_ticket_in": b.player.NextTicket.Milliseconds(),
		"best": b.player.Best, "best_level": b.player.BestLevel, "unlimited": h.unlimited(user.ID),
		"coins": map[string]any{"base": BossCoinsBase, "per": BossCoinsPer, "most": BossCoinsMost},
		"ends":  b.rules.Week.AddDate(0, 0, 7).UnixMilli(), "team": nil, "power": 0, "own_team": b.ownTeam,
	}
	if b.hasBoss {
		view["boss"] = b.view
	}
	if b.hasTeam {
		view["team"], view["power"] = b.mine.views, b.mine.team.Power()
	}
	_, place, _, err := h.Store.BossPlace(ctx, b.rules.Week, user.ID, false)
	if err != nil {
		h.Logger.Error("could not read a boss place", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	prize := arenaWeekPrize(BossWeekPrizes, place)
	view["week"] = map[string]any{"place": place, "prize": prize.Tokens, "boxes": prize.Boxes, "prizes": BossWeekPrizes}
	return view, failure{}
}

// bossFight fights the week's boss with the player's saved team. A fight
// refused says why: "no_team", "no_boss" (the catalog has none) or
// "no_tries" (no ticket left).
func (h *handler) bossFight(ctx context.Context, user miniapp.User) (any, failure) {
	b, err := h.bossOf(ctx, user.ID)
	if err != nil {
		h.Logger.Error("could not read the boss", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	switch {
	case !b.hasTeam:
		return map[string]any{"refused": "no_team"}, failure{}
	case !b.hasBoss:
		return map[string]any{"refused": "no_boss"}, failure{}
	case !b.rules.Unlimited && b.player.Tickets < 1:
		return map[string]any{"refused": "no_tries"}, failure{}
	}
	result := arena.BossBattle(b.mine.team, b.fighter, bossLevels, bossSeed(user.ID, b.rules.Day, b.player.Tries))
	b.rules.Coins = bossCoins(result.Damage)
	out, err := h.Store.RecordBossFight(ctx, user.ID, int64(result.Damage), result.Level, b.rules)
	switch {
	case errors.Is(err, storage.ErrBossNoTries):
		return map[string]any{"refused": "no_tries"}, failure{}
	case err != nil:
		h.Logger.Error("could not record a boss fight", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	return map[string]any{
		"boss": true, "won": false, "damage": result.Damage, "level": result.Level, "best_level": max(b.player.BestLevel, result.Level),
		"levels": map[string]any{"hp": BossHP, "hp_growth": BossHPGrowth}, "best": max(b.player.Best, int64(result.Damage)),
		"events": eventViews(result.Events), "attacker": b.mine.views, "defender": []fighterView{b.view},
		"tickets": out.Tickets, "tickets_max": BossTickets, "next_ticket_in": out.NextTicket.Milliseconds(),
		"unlimited": h.unlimited(user.ID), "coins_won": b.rules.Coins, "coins": out.Coins,
	}, failure{}
}

// bossTop is the week's boss table: the players of the best fights, or,
// byTotal, of the most damage, the player's own place, and when the week
// ends.
func (h *handler) bossTop(ctx context.Context, user miniapp.User, byTotal bool) (any, failure) {
	week := arenaWeekStart(h.Now())
	top, err := h.Store.BossTop(ctx, week, topSize, byTotal)
	if err != nil {
		h.Logger.Error("could not read the boss table", "error", err)
		return nil, errUnavailable
	}
	rows := make([]map[string]any, len(top))
	for i, r := range top {
		rows[i] = map[string]any{"name": r.Name, "best": r.Best, "level": r.Level, "sum": r.Total, "me": r.UserID == user.ID}
	}
	me, place, total, err := h.Store.BossPlace(ctx, week, user.ID, byTotal)
	if err != nil {
		h.Logger.Error("could not read a boss place", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	// the prizes go by the best level, whichever chip the table shows
	prizePlace := place
	if byTotal {
		if _, prizePlace, _, err = h.Store.BossPlace(ctx, week, user.ID, false); err != nil {
			h.Logger.Error("could not read a boss place", "user_id", user.ID, "error", err)
			return nil, errUnavailable
		}
	}
	prize := arenaWeekPrize(BossWeekPrizes, prizePlace)
	return map[string]any{
		"top": rows, "by_total": byTotal, "ends": week.AddDate(0, 0, 7).UnixMilli(),
		"me":   map[string]any{"place": place, "total": total, "name": me.Name, "best": me.Best, "level": me.Level, "sum": me.Total},
		"week": map[string]any{"place": prizePlace, "prize": prize.Tokens, "boxes": prize.Boxes, "prizes": BossWeekPrizes, "ends": week.AddDate(0, 0, 7).UnixMilli()},
	}, failure{}
}

package raid

import (
	"context"
	crand "crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"telegram-ai-bot/internal/game"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/visits"
)

// maxBodyBytes bounds a request, which is a session and a few numbers.
const maxBodyBytes = 8 << 10

// topSize is how many of a chat's members the page shows, most damage
// first.
const topSize = 8

// Sessions reads the session a press of Play opened the page with.
type Sessions interface {
	Session(token string) (game.Player, string, error)
	AvatarPath(userID int64) string
}

// Store keeps the raids.
type Store interface {
	RaidState(ctx context.Context, chatID, userID int64, rules storage.RaidRules, seed uint32, top int) (storage.RaidBoss, storage.RaidHero, storage.RaidMember, []storage.RaidMember, error)
	HitRaid(ctx context.Context, chatID, userID int64, name string, taps int, now time.Time, rules storage.RaidRules, seed uint32) (storage.RaidHit, error)
	UpgradeRaidHero(ctx context.Context, userID int64, item string, cost func(level int) int64, most int, seed uint32) (storage.RaidHero, error)
	ChangeRaidHero(ctx context.Context, userID int64, seed uint32, change func(hero *storage.RaidHero) error) (storage.RaidHero, error)
	RaidRanks(ctx context.Context, chatID, userID int64, level, limit int) (levelRank, totalRank int, top []storage.RaidMember, err error)
	RaidTotals(ctx context.Context, chatID int64, userIDs []int64) (map[int64]int64, error)
}

// Telegram sets a member's score on their game message, and tells a
// group its boss was killed.
type Telegram interface {
	// ForceGameScore sets a score lower than the one there too: a total
	// only grows unless a recalculation corrected it, as migration 54 did
	// to totals Telegram's tables still showed.
	ForceGameScore(ctx context.Context, game telegram.GameMessage, score int) (changed bool, err error)
	// CorrectGameScore does so without touching the message, for a table's
	// many rows at once; GetGameHighScores reads the table around a player.
	CorrectGameScore(ctx context.Context, game telegram.GameMessage, score int) error
	GetGameHighScores(ctx context.Context, game telegram.GameMessage) ([]telegram.GameHighScore, error)
	SendMessage(ctx context.Context, msg telegram.Outgoing) (int64, error)
}

// Options configures the handler. Now and Seed default to the clock and
// crypto/rand.
type Options struct {
	Sessions Sessions
	Store    Store
	Telegram Telegram
	Logger   *slog.Logger
	// Visits records where users open the app from; nil records nothing.
	Visits *visits.Recorder
	Now    func() time.Time
	Seed   func() uint32
}

type handler struct{ Options }

// NewHandler serves Dev jangi's page: "state" is the chat's boss, the
// player's hero and the chat's top members; "hit" counts taps; "upgrade"
// buys a level of an upgrade.
func NewHandler(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Seed == nil {
		opts.Seed = newSeed
	}
	return &handler{opts}
}

type request struct {
	Session string `json:"session"`
	Action  string `json:"action"`
	Taps    int    `json:"taps"`
	Item    string `json:"item"`
	Skill   string `json:"skill"`
	Quest   int    `json:"quest"`
	// Solo, from a group's game, fights the player's own boss in place of
	// the group's.
	Solo bool `json:"solo"`
	// Opened marks a page's first state: its player's score is set on the
	// game's message then, without waiting for a hit.
	Opened bool `json:"opened"`
}

type failure struct {
	status int
	code   string
}

var (
	errMethod      = failure{http.StatusMethodNotAllowed, "method"}
	errBadRequest  = failure{http.StatusBadRequest, "bad_request"}
	errSession     = failure{http.StatusUnauthorized, "session"}
	errCoins       = failure{http.StatusConflict, "coins"}
	errMax         = failure{http.StatusConflict, "max"}
	errCooldown    = failure{http.StatusConflict, "cooldown"}
	errNotDone     = failure{http.StatusConflict, "not_done"}
	errClaimed     = failure{http.StatusConflict, "claimed"}
	errUnavailable = failure{http.StatusBadGateway, "unavailable"}
)

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	result, fail := h.serve(r)
	if fail != (failure{}) {
		w.WriteHeader(fail.status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": fail.code})
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}

func (h *handler) serve(r *http.Request) (any, failure) {
	if r.Method != http.MethodPost {
		return nil, errMethod
	}
	var req request
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes)).Decode(&req); err != nil {
		return nil, errBadRequest
	}
	player, name, err := h.Sessions.Session(req.Session)
	if err != nil || name != game.BossShortName {
		return nil, errSession
	}
	h.Visits.See(r.Context(), player.UserID, r)
	switch req.Action {
	case "state":
		return h.state(r.Context(), player, req.Solo, req.Opened)
	case "hit":
		return h.hit(r.Context(), player, req.Taps, req.Solo)
	case "upgrade":
		return h.upgrade(r.Context(), player, req.Item)
	case "skill":
		return h.change(r.Context(), player, UseSkill(req.Skill, h.Now()))
	case "claim":
		return h.change(r.Context(), player, Claim(req.Quest, h.Now()))
	}
	return nil, errBadRequest
}

func (h *handler) state(ctx context.Context, p game.Player, solo, opened bool) (any, failure) {
	chatID := arena(p, solo)
	boss, hero, me, top, err := h.Store.RaidState(ctx, chatID, p.UserID, Rules, h.Seed(), topSize)
	if err != nil {
		h.Logger.Error("could not read a raid", "user_id", p.UserID, "error", err)
		return nil, errUnavailable
	}
	levelRank, totalRank, topTotal, err := h.Store.RaidRanks(ctx, chatID, p.UserID, boss.Level, topSize)
	if err != nil {
		h.Logger.Error("could not read a raid's ranks", "user_id", p.UserID, "error", err)
		return nil, errUnavailable
	}
	if opened && !solo {
		h.setScore(ctx, p, me.Total)
	}
	if opened {
		h.correctTable(ctx, p)
	}
	now := h.Now()
	var gift int64
	if !hero.StreakDay.Equal(Day(now)) {
		if hero, err = h.Store.ChangeRaidHero(ctx, p.UserID, h.Seed(), Daily(now, &gift)); err != nil {
			h.Logger.Error("could not give a raid's daily gift", "user_id", p.UserID, "error", err)
			return nil, errUnavailable
		}
	}
	return map[string]any{
		"boss": bossView(boss), "hero": heroView(hero, now), "me": memberView(me), "gift": gift,
		"top": h.topView(top, p.UserID), "top_total": h.topView(topTotal, p.UserID), "avatar": h.Sessions.AvatarPath(p.UserID),
		"rank":            map[string]int{"level": levelRank, "total": totalRank},
		"taps_per_second": TapsPerSecond, "crit_times": critTimes,
		"group": chatOf(p) < 0, "solo": chatID == p.UserID,
	}, failure{}
}

// hit counts the taps, then sets the member's total as their Telegram
// score when it is due and tells a group its boss was killed; neither
// keeps the hit from counting if Telegram fails. A boss fought alone from a
// group's game sets no score there: the group's table is for its boss.
func (h *handler) hit(ctx context.Context, p game.Player, taps int, solo bool) (any, failure) {
	chatID := arena(p, solo)
	hit, err := h.Store.HitRaid(ctx, chatID, p.UserID, p.Name, taps, h.Now(), Rules, h.Seed())
	if err != nil {
		h.Logger.Error("could not count a raid hit", "user_id", p.UserID, "error", err)
		return nil, errUnavailable
	}
	if hit.ScoreDue && chatID == chatOf(p) {
		h.setScore(ctx, p, hit.Member.Total)
	}
	view := map[string]any{
		"boss": bossView(hit.Boss), "hero": heroView(hit.Hero, h.Now()), "me": memberView(hit.Member),
		"counted": hit.Counted, "damage": hit.Damage,
	}
	if hit.Killed != nil {
		view["killed"] = killView(*hit.Killed, p.UserID)
		if chatID < 0 {
			h.announce(ctx, chatID, *hit.Killed)
		}
	}
	return view, failure{}
}

// setScore sets the member's total as their score on the game's message, a
// lower one too, which is how a corrected total replaces the old one. A
// failure keeps nothing from going on. One who never hit has no score to show.
func (h *handler) setScore(ctx context.Context, p game.Player, total int64) {
	if total <= 0 {
		return
	}
	if _, err := h.Telegram.ForceGameScore(ctx, message(p), int(min(total, math.MaxInt32))); err != nil {
		h.Logger.Warn("could not set a raid score", "user_id", p.UserID, "error", err)
	}
}

// correctTable brings down the scores on the game's table that no total in the
// chat backs, which Telegram keeps for good: a recalculation or a reset leaves
// them there, for players who may never come back, and no bot can empty a table.
// Telegram shows the top of it and the player's neighbours, so that each round
// bares the next rows; a score is never above its total otherwise. A failure
// keeps nothing from going on, and the next player to open it goes on from there.
func (h *handler) correctTable(ctx context.Context, p game.Player) {
	if p.ChatID == 0 {
		return
	}
	for range tableRounds {
		rows, err := h.Telegram.GetGameHighScores(ctx, message(p))
		if err != nil {
			h.Logger.Warn("could not read a raid's table", "chat_id", p.ChatID, "error", err)
			return
		}
		ids := make([]int64, len(rows))
		for i, row := range rows {
			ids[i] = row.User.ID
		}
		totals, err := h.Store.RaidTotals(ctx, p.ChatID, ids)
		if err != nil {
			h.Logger.Warn("could not read a raid's totals", "chat_id", p.ChatID, "error", err)
			return
		}
		corrected := false
		for _, row := range rows {
			total := int(min(totals[row.User.ID], math.MaxInt32))
			if row.Score <= total {
				continue
			}
			target := message(p)
			target.UserID = row.User.ID
			if err := h.Telegram.CorrectGameScore(ctx, target, total); err != nil {
				h.Logger.Warn("could not correct a raid score", "chat_id", p.ChatID, "user_id", row.User.ID, "error", err)
				return
			}
			corrected = true
		}
		if !corrected {
			return
		}
	}
}

// tableRounds is how many times one opening reads a table: a table of twenty
// takes about seven, and whoever opens it next goes on.
const tableRounds = 10

func (h *handler) upgrade(ctx context.Context, p game.Player, item string) (any, failure) {
	if Most(item) == 0 {
		return nil, errBadRequest
	}
	hero, err := h.Store.UpgradeRaidHero(ctx, p.UserID, item, func(level int) int64 { return Cost(item, level) }, Most(item), h.Seed())
	switch {
	case errors.Is(err, storage.ErrRaidCoins):
		return nil, errCoins
	case errors.Is(err, storage.ErrRaidMax):
		return nil, errMax
	case err != nil:
		h.Logger.Error("could not upgrade a raid hero", "user_id", p.UserID, "error", err)
		return nil, errUnavailable
	}
	return map[string]any{"hero": heroView(hero, h.Now())}, failure{}
}

// change makes a change to the player's hero, a skill used or a quest's
// reward taken, and gives the hero after it.
func (h *handler) change(ctx context.Context, p game.Player, change func(*storage.RaidHero) error) (any, failure) {
	hero, err := h.Store.ChangeRaidHero(ctx, p.UserID, h.Seed(), change)
	switch {
	case errors.Is(err, ErrCooldown), errors.Is(err, ErrUncharged):
		return nil, errCooldown
	case errors.Is(err, ErrNotDone):
		return nil, errNotDone
	case errors.Is(err, ErrClaimed):
		return nil, errClaimed
	case errors.Is(err, ErrNoSkill), errors.Is(err, ErrNoQuest):
		return nil, errBadRequest
	case err != nil:
		h.Logger.Error("could not change a raid hero", "user_id", p.UserID, "error", err)
		return nil, errUnavailable
	}
	return map[string]any{"hero": heroView(hero, h.Now())}, failure{}
}

// announce tells the group its boss was killed, by whom, and what comes
// next.
func (h *handler) announce(ctx context.Context, chatID int64, kill storage.RaidKill) {
	var b strings.Builder
	fmt.Fprintf(&b, "⚔️ %s (%d-daraja) yengildi!\n\n🏆 Eng ko'p urganlar:\n", bossNames[kind(kill.Level)], kill.Level)
	medals := []string{"🥇", "🥈", "🥉"}
	for i, f := range kill.Fighters[:min(len(kill.Fighters), 5)] {
		medal := "▫️"
		if i < len(medals) {
			medal = medals[i]
		}
		fmt.Fprintf(&b, "%s %s — %s zarba (+%d 💰)\n", medal, plain(f.Name), short(f.Damage), f.Reward)
	}
	if more := len(kill.Fighters) - 5; more > 0 {
		fmt.Fprintf(&b, "…va yana %d kishi\n", more)
	}
	fmt.Fprintf(&b, "\nKeyingisi: %s (%d-daraja). Jangga: /boss", bossNames[kind(kill.Level+1)], kill.Level+1)
	if _, err := h.Telegram.SendMessage(ctx, telegram.Outgoing{ChatID: chatID, Text: b.String()}); err != nil {
		h.Logger.Warn("could not announce a raid kill", "chat_id", chatID, "error", err)
	}
}

// bossNames are the bosses, taken in turn by level.
var bossNames = [Kinds]string{"Ko'k dev", "Qizil dev", "Bir ko'zli dev", "Ajdar", "Muz devi", "Tosh dev", "Yalmog'iz kampir", "Qora dev"}

func kind(level int) int {
	return (level - 1) % Kinds
}

// chatOf is the chat whose boss the player hits: a game sent inline has
// none, so its player fights their own.
func chatOf(p game.Player) int64 {
	if p.ChatID != 0 {
		return p.ChatID
	}
	return p.UserID
}

// arena is the chat whose boss the player hits: their own when they ask
// for it, else the game's chat's. A player's own boss is kept as their
// private chat's, the same one they fight from the bot's chat.
func arena(p game.Player, solo bool) int64 {
	if solo {
		return p.UserID
	}
	return chatOf(p)
}

func message(p game.Player) telegram.GameMessage {
	return telegram.GameMessage{UserID: p.UserID, ChatID: p.ChatID, MessageID: p.MessageID, InlineMessageID: p.InlineMessageID}
}

func bossView(b storage.RaidBoss) map[string]any {
	return map[string]any{"level": b.Level, "hp": b.HP, "max_hp": b.MaxHP, "kind": kind(b.Level), "chief": Chief(b.Level)}
}

// heroView is the hero as the page shows it at now: skills by how long
// until each is ready and how long each lasts, in milliseconds, so that
// the page's clock does not matter, and the day's quests.
func heroView(h storage.RaidHero, now time.Time) map[string]any {
	left := func(t time.Time) int64 { return max(t.Sub(now).Milliseconds(), 0) }
	quests := make([]map[string]any, len(Quests))
	for i, q := range Quests {
		quests[i] = map[string]any{
			"key": q.Key, "goal": q.Goal, "progress": min(QuestProgress(h, i, now), q.Goal),
			"reward": QuestReward(h, i), "claimed": QuestClaimed(h, i, now),
		}
	}
	return map[string]any{
		"skills": map[string]any{
			"buff": map[string]int64{"ready_in": left(h.BuffReady), "active_for": left(h.BuffUntil), "times": buffTimes, "every": buffEvery.Milliseconds()},
			"ult":  map[string]any{"charge": h.UltCharge, "need": ultTaps, "armed": h.UltArmed, "times": ultTimes},
		},
		"quests": quests, "streak": h.Streak, "taps_left": TapsLeft(h, now), "daily_taps": DailyTaps,
		"coins": h.Coins, "sword": h.Sword, "crit": h.Crit, "seed": h.Seed, "taps": h.Taps,
		"tap_damage": TapDamage(h.Sword), "crit_chance": CritChance(h.Crit),
		"next": map[string]any{
			"tap_damage": TapDamage(h.Sword + 1), "crit_chance": CritChance(h.Crit + 1),
		},
		"costs": map[string]int64{"sword": Cost("sword", h.Sword), "crit": Cost("crit", h.Crit)},
		"max":   map[string]bool{"sword": h.Sword >= maxSword, "crit": h.Crit >= maxCrit},
	}
}

func memberView(m storage.RaidMember) map[string]any {
	return map[string]any{"damage": m.Damage, "total": m.Total, "title": Title(m.Total)}
}

func (h *handler) topView(top []storage.RaidMember, userID int64) []map[string]any {
	rows := make([]map[string]any, 0, len(top))
	for _, m := range top {
		rows = append(rows, map[string]any{"id": m.UserID, "name": m.Name, "damage": m.Damage, "total": m.Total, "title": Title(m.Total), "me": m.UserID == userID,
			"avatar": h.Sessions.AvatarPath(m.UserID)})
	}
	return rows
}

func killView(k storage.RaidKill, userID int64) map[string]any {
	fighters := make([]map[string]any, 0, len(k.Fighters))
	for _, f := range k.Fighters[:min(len(k.Fighters), topSize)] {
		fighters = append(fighters, map[string]any{"name": f.Name, "damage": f.Damage, "reward": f.Reward, "me": f.UserID == userID})
	}
	var reward int64
	for _, f := range k.Fighters {
		if f.UserID == userID {
			reward = f.Reward
		}
	}
	return map[string]any{"level": k.Level, "kind": kind(k.Level), "fighters": fighters, "reward": reward}
}

// plain is a name with the characters that would make a message rich
// taken out.
func plain(name string) string {
	name = strings.NewReplacer("*", "", "_", "", "`", "", "[", "", "]", "").Replace(name)
	if name == "" {
		return "?"
	}
	return name
}

// short writes damage the way the page does: 52.3k, 1.24M.
func short(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.2fB", float64(n)/1e9)
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1e6)
	case n >= 10_000:
		return fmt.Sprintf("%dk", n/1000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

func newSeed() uint32 {
	var b [4]byte
	_, _ = crand.Read(b[:])
	return binary.LittleEndian.Uint32(b[:]) | 1
}

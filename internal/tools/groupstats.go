package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"telegram-ai-bot/internal/storage"
)

const (
	// statsListed is how many top writers and swearers are named.
	statsListed       = 10
	statsBusiestHours = 3
	statsWeek         = 7 * 24 * time.Hour
	statsOutputBytes  = 6000
	// statsWeeksBack keeps to the 90 days the log is kept for.
	statsWeeksBack = 12
)

const (
	statsNotInAGroup = "this works only in a group"
	statsUnavailable = "the group's statistics could not be read just now; try again later"
	statsNote        = "Counted from the messages you logged here: those written while you were muted, before you joined or older than your log are not counted, and your own are left out. " +
		"The MVP is the top writer. Give the numbers as they are, briefly and in the asker's language; name swearers only when asked about swearing."
	pastWeekNote = "The first in each nomination of that whole week, Monday to Sunday, as the Monday post \"Haftaning nominatsiyalari\" names them; one left out had nobody. " +
		"Only the first is known, not the rest of a ranking. Give the ones asked about, or all when asked for every one, briefly, with the dates, in the asker's language. " +
		"With none at all, say you have nothing logged for that week."
)

// StatsReader counts a group's logged messages.
type StatsReader interface {
	GroupStats(ctx context.Context, chatID, botID int64, since time.Time, timeZone string, limit int) (storage.GroupStats, error)
	WeekAwards(ctx context.Context, chatID int64, since, until time.Time, location *time.Location) (storage.WeekAwards, error)
}

// GroupStatsOptions configures the group_stats tool. Store is required.
type GroupStatsOptions struct {
	Store StatsReader
	// BotID is the bot's own user ID, whose messages are not counted.
	BotID int64
	// Location is the time zone of "today" and of the hours.
	Location *time.Location
	// NotLucky are the owners, whose cards are often given, not drawn.
	NotLucky map[int64]bool
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

type groupStatsArgs struct {
	Period   string `json:"period"`
	WeeksAgo int    `json:"weeks_ago"`
}

type statsEntry struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type groupStatsResult struct {
	Period   string       `json:"period"`
	Since    string       `json:"since"`
	Messages int          `json:"messages"`
	Members  int          `json:"members_who_wrote"`
	Top      []statsEntry `json:"top_writers"`
	Busiest  []statsEntry `json:"busiest_hours,omitempty"`
	Swearers []statsEntry `json:"most_caught_swearing,omitempty"`
	Note     string       `json:"note"`
}

// pastWeekResult is a whole week's nominations.
type pastWeekResult struct {
	Week       string      `json:"week"`
	Talker     *statsEntry `json:"most_messages,omitempty"`
	Owl        *statsEntry `json:"most_messages_at_night,omitempty"`
	Laugher    *statsEntry `json:"laughed_most,omitempty"`
	Muted      *statsEntry `json:"muted_most,omitempty"`
	Lucky      string      `json:"luckiest,omitempty"`
	LuckyCard  string      `json:"luckiest_card,omitempty"`
	LuckyAnime string      `json:"luckiest_card_anime,omitempty"`
	Note       string      `json:"note"`
}

// GroupStatsTool tells anyone in a group how it talked today or this week:
// who wrote the most, the busiest hours and whom the swear guard caught, or
// a past week's nominations.
// The group is the one the turn is in, never one the model names.
func GroupStatsTool(opts GroupStatsOptions) Tool {
	return Tool{
		Name: "group_stats",
		Description: "This group's statistics for today or the last 7 days: messages, how many members wrote, the top writers (the MVP is the first), the busiest hours and whom the swear guard caught the most. " +
			"With weeks_ago, a whole past week's nominations instead: who wrote the most, wrote the most at night, laughed the most, was muted the most and had the luckiest card (\"o'tgan hafta kim g'olib\", \"14-21 dekabrda kim edi\"). " +
			"Use it when someone asks who is the most active, the group's MVP, top or rating, or how much the group wrote (\"eng faol kim\", \"guruh MVP si\", \"кто больше всех пишет\").",
		Schema:         json.RawMessage(`{"type": "object", "properties": {"period": {"type": "string", "enum": ["today", "week"], "description": "today, the default, or the last 7 days."}, "weeks_ago": {"type": "integer", "minimum": 1, "maximum": 12, "description": "a whole week from Monday to Sunday: 1 is last week, 2 the one before; count it from the dates asked about. period is then ignored."}}, "additionalProperties": false}`),
		GroupOnly:      true,
		MaxOutputBytes: statsOutputBytes,
		Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			return groupStats(ctx, opts, raw)
		},
	}
}

func groupStats(ctx context.Context, opts GroupStatsOptions, raw json.RawMessage) (any, error) {
	var args groupStatsArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	caller, ok := CallerFrom(ctx)
	if !ok || caller.ChatID >= 0 {
		return nil, &DeniedError{Message: statsNotInAGroup}
	}
	location := opts.location()
	if args.WeeksAgo != 0 {
		return pastWeek(ctx, opts, caller.ChatID, args.WeeksAgo)
	}
	since, err := StatsSince(args.Period, opts.now().In(location))
	if err != nil {
		return nil, err
	}
	stats, err := opts.Store.GroupStats(ctx, caller.ChatID, opts.BotID, since, location.String(), statsListed)
	if err != nil {
		return nil, &InternalError{Err: err, Message: statsUnavailable}
	}
	return groupStatsResult{
		Period:   cmp.Or(args.Period, "today"),
		Since:    since.Format("2 Jan 15:04"),
		Messages: stats.Messages,
		Members:  stats.Members,
		Top:      statsEntries(stats.Top),
		Busiest:  busiestHours(stats.Hours),
		Swearers: statsEntries(stats.Swearers),
		Note:     statsNote,
	}, nil
}

// pastWeek is the nominations of the group's whole week weeksAgo weeks ago.
func pastWeek(ctx context.Context, opts GroupStatsOptions, chatID int64, weeksAgo int) (any, error) {
	if weeksAgo < 1 || weeksAgo > statsWeeksBack {
		return nil, &ArgumentError{Message: fmt.Sprintf("weeks_ago must be from 1 to %d", statsWeeksBack)}
	}
	now := opts.now().In(opts.location())
	monday := time.Date(now.Year(), now.Month(), now.Day()-(int(now.Weekday())+6)%7, 0, 0, 0, 0, now.Location())
	since := monday.AddDate(0, 0, -7*weeksAgo)
	until := since.AddDate(0, 0, 7)
	w, err := opts.Store.WeekAwards(ctx, chatID, since, until, now.Location())
	if err != nil {
		return nil, &InternalError{Err: err, Message: statsUnavailable}
	}
	result := pastWeekResult{
		Week:    since.Format("2 Jan") + " - " + until.AddDate(0, 0, -1).Format("2 Jan"),
		Talker:  nominee(w.Talker),
		Owl:     nominee(w.Owl),
		Laugher: nominee(w.Laugher),
		Muted:   nominee(w.Muted),
		Note:    pastWeekNote,
	}
	if w.Lucky.UserID != 0 && !opts.NotLucky[w.Lucky.UserID] {
		result.Lucky, result.LuckyCard, result.LuckyAnime = statsName(w.Lucky.Name), w.Lucky.Card, w.Lucky.Anime
	}
	return result, nil
}

// nominee is nil when the week had none.
func nominee(n storage.WeekNominee) *statsEntry {
	if n.UserID == 0 {
		return nil
	}
	return &statsEntry{Name: statsName(n.Name), Count: n.Count}
}

// StatsSince is when a period of the group's statistics starts: "today",
// the default, at today's midnight, or "week" a week ago. The dashboard
// counts the same periods.
func StatsSince(period string, now time.Time) (time.Time, error) {
	switch period {
	case "", "today":
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), nil
	case "week":
		return now.Add(-statsWeek), nil
	}
	return time.Time{}, &ArgumentError{Message: "period must be today or week"}
}

func statsEntries(counts []storage.AuthorCount) []statsEntry {
	entries := make([]statsEntry, 0, len(counts))
	for _, c := range counts {
		entries = append(entries, statsEntry{Name: statsName(c.Name), Count: c.Count})
	}
	return entries
}

// statsName is a member's first name only: the log's "Ann @ann" written
// back would tag the whole top ten.
func statsName(logged string) string {
	name, _, _ := strings.Cut(logged, " @")
	return cutRunes(strings.TrimPrefix(name, "@"), maxAdminNameRunes)
}

// busiestHours are the hours with the most messages, as "13:00", the
// busiest first.
func busiestHours(hours [24]int) []statsEntry {
	var busy []statsEntry
	for hour, count := range hours {
		if count > 0 {
			busy = append(busy, statsEntry{Name: fmt.Sprintf("%02d:00", hour), Count: count})
		}
	}
	slices.SortStableFunc(busy, func(a, b statsEntry) int { return b.Count - a.Count })
	return busy[:min(len(busy), statsBusiestHours)]
}

func (opts GroupStatsOptions) now() time.Time {
	if opts.Now != nil {
		return opts.Now()
	}
	return time.Now()
}

func (opts GroupStatsOptions) location() *time.Location {
	if opts.Location == nil {
		return time.UTC
	}
	return opts.Location
}

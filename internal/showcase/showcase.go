// Package showcase ranks everyone the bot knows by what they show on their
// Telegram profiles alone: how old their accounts are, as guessed from
// their IDs, their public birthdays by zodiac sign, and the gifts on their
// profile pages. Nothing kept of where or on what people open the bot's
// apps is used.
package showcase

import (
	"context"
	"log/slog"
	"sort"
	"strconv"
	"sync"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/tgage"
)

// Store keeps what the members' profiles showed.
type Store interface {
	ShowcaseEveryone(ctx context.Context, limit int) ([]storage.ShowcaseMember, error)
	KeepShowcase(ctx context.Context, userID int64, sc storage.Showcase) error
}

// Reader reads a person's Telegram profile: their birthday and the gifts
// on their profile page.
type Reader interface {
	GetChat(ctx context.Context, chatID int64) (telegram.Chat, error)
	UserGifts(ctx context.Context, userID int64, offset string) (telegram.OwnedGifts, error)
}

const (
	// MaxPeople is the most people the tables look at.
	MaxPeople = 20000
	// fresh is how long what a profile showed is used before Telegram is
	// asked again.
	fresh = 24 * time.Hour
	// perRound bounds how many profiles a round asks Telegram about, and
	// workers how many at once; the rest are asked by the next round.
	perRound   = 50
	workers    = 4
	roundLimit = 2 * time.Minute
	// giftPages bounds the pages of 100 gifts read of one person.
	giftPages = 3
)

// Refresher asks Telegram about the profiles not read lately.
type Refresher struct {
	Store  Store
	Reader Reader
	Now    func() time.Time
	Logger *slog.Logger
}

// Keep reads, every interval until ctx ends, the profiles not read within
// a day, a round at a time.
func (r Refresher) Keep(ctx context.Context, every time.Duration) {
	for {
		r.round(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// round reads up to perRound of the profiles read longest ago.
func (r Refresher) round(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, roundLimit)
	defer cancel()
	people, err := r.Store.ShowcaseEveryone(ctx, perRound)
	if err != nil {
		r.Logger.Warn("could not list the profiles to read", "error", err)
		return
	}
	if left := r.Refresh(ctx, people); left > 0 {
		r.Logger.Info("profiles left to read this round", "left", left)
	}
}

// Refresh asks Telegram about the people whose profiles were not read
// within a day, those never read first, up to perRound, and keeps and
// fills in what it says. It returns how many are left to ask. A nil Reader asks
// nothing.
func (r Refresher) Refresh(ctx context.Context, members []storage.ShowcaseMember) int {
	if r.Reader == nil {
		return 0
	}
	now := r.Now()
	var stale []int
	for i, m := range members {
		if now.Sub(m.CheckedAt) >= fresh {
			stale = append(stale, i)
		}
	}
	sort.SliceStable(stale, func(a, b int) bool {
		return members[stale[a]].CheckedAt.Before(members[stale[b]].CheckedAt)
	})
	chosen := stale[:min(len(stale), perRound)]
	work := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range min(workers, len(chosen)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				sc, ok := r.read(ctx, members[i].UserID)
				if !ok {
					continue
				}
				if err := r.Store.KeepShowcase(ctx, members[i].UserID, sc); err != nil {
					r.Logger.Warn("could not keep a profile's showcase", "user_id", members[i].UserID, "error", err)
				}
				mu.Lock()
				members[i].Birthdate, members[i].Gifts, members[i].CheckedAt = sc.Birthdate, sc.Gifts, now
				done++
				mu.Unlock()
			}
		}()
	}
	for _, i := range chosen {
		if ctx.Err() != nil {
			break
		}
		work <- i
	}
	close(work)
	wg.Wait()
	return len(stale) - done
}

// read is what userID's profile shows. ok is false when the time ran out;
// someone Telegram does not tell of shows nothing.
func (r Refresher) read(ctx context.Context, userID int64) (storage.Showcase, bool) {
	var sc storage.Showcase
	chat, err := r.Reader.GetChat(ctx, userID)
	if ctx.Err() != nil {
		return sc, false
	}
	if err != nil {
		return sc, true
	}
	if b := chat.Birthdate; b != nil {
		sc.Birthdate = storage.Birthdate{Day: b.Day, Month: b.Month, Year: b.Year}
	}
	offset := ""
	for range giftPages {
		page, err := r.Reader.UserGifts(ctx, userID, offset)
		if ctx.Err() != nil {
			return sc, false
		}
		if err != nil {
			break
		}
		sc.Gifts.Count = page.TotalCount
		addGifts(&sc.Gifts, page.Gifts)
		if offset = page.NextOffset; offset == "" {
			break
		}
	}
	return sc, true
}

// addGifts counts a page of gifts into g: the Stars of the regular ones,
// and the unique ones with the rarest of them.
func addGifts(g *storage.Gifts, gifts []telegram.OwnedGift) {
	for _, owned := range gifts {
		regular, unique := owned.Kind()
		if regular != nil {
			g.Stars += regular.StarCount
			continue
		}
		g.Unique++
		if r := unique.Model.RarityPerMille; r > 0 && (g.RarestPerMille == 0 || r < g.RarestPerMille) {
			g.RarestPerMille = r
			g.Rarest = unique.BaseName + " #" + strconv.Itoa(unique.Number)
		}
	}
}

// Elder is a member with when their account was made, as guessed from
// their ID.
type Elder struct {
	Member storage.ShowcaseMember
	Since  time.Time
}

// Elders are the members whose account dates can be guessed, the oldest
// first.
func Elders(members []storage.ShowcaseMember) []Elder {
	var elders []Elder
	for _, m := range members {
		if since, ok := tgage.Estimate(m.UserID); ok {
			elders = append(elders, Elder{m, since})
		}
	}
	sort.SliceStable(elders, func(a, b int) bool { return elders[a].Since.Before(elders[b].Since) })
	return elders
}

// Born are the members with a public birthday.
func Born(members []storage.ShowcaseMember) []storage.ShowcaseMember {
	var born []storage.ShowcaseMember
	for _, m := range members {
		if m.Birthdate.Known() {
			born = append(born, m)
		}
	}
	return born
}

// signStarts are the first days of the twelve signs, month*100+day, in the
// order of the year with Capricorn first: 0 Capricorn, 1 Aquarius,
// 2 Pisces, 3 Aries, 4 Taurus, 5 Gemini, 6 Cancer, 7 Leo, 8 Virgo,
// 9 Libra, 10 Scorpio, 11 Sagittarius.
var signStarts = [12]int{1222, 120, 219, 321, 420, 521, 621, 723, 823, 923, 1023, 1122}

// SignOf is the sign of a birthday, 0 (Capricorn) to 11 (Sagittarius).
func SignOf(b storage.Birthdate) int {
	at := b.Month*100 + b.Day
	if at >= signStarts[0] {
		return 0
	}
	found := 0
	for i := 1; i < len(signStarts); i++ {
		if at >= signStarts[i] {
			found = i
		}
	}
	return found
}

// SeasonOf is the season of a month: 0 winter, 1 spring, 2 summer,
// 3 autumn.
func SeasonOf(month int) int { return month % 12 / 3 }

// Collectors are the members with gifts on their profiles, unique ones
// first, then by count and the Stars of the others.
func Collectors(members []storage.ShowcaseMember) []storage.ShowcaseMember {
	var owners []storage.ShowcaseMember
	for _, m := range members {
		if m.Gifts.Count > 0 {
			owners = append(owners, m)
		}
	}
	sort.SliceStable(owners, func(a, b int) bool {
		x, y := owners[a].Gifts, owners[b].Gifts
		if x.Unique != y.Unique {
			return x.Unique > y.Unique
		}
		if x.Count != y.Count {
			return x.Count > y.Count
		}
		return x.Stars > y.Stars
	})
	return owners
}

// Rarest is the collector with the rarest unique gift; ok is false when
// none has one.
func Rarest(collectors []storage.ShowcaseMember) (storage.ShowcaseMember, bool) {
	var best storage.ShowcaseMember
	for _, m := range collectors {
		if r := m.Gifts.RarestPerMille; r > 0 && (best.Gifts.RarestPerMille == 0 || r < best.Gifts.RarestPerMille) {
			best = m
		}
	}
	return best, best.Gifts.RarestPerMille > 0
}

package miniapp

import (
	"context"
	"sort"
	"time"

	"telegram-ai-bot/internal/showcase"
	"telegram-ai-bot/internal/storage"
)

const (
	// ratingTable is the most people a table lists.
	ratingTable = 10
	// ratingBirthdays is how many coming birthdays are named.
	ratingBirthdays = 3
)

// ratingsView is the ratings of everyone the bot knows, from what they show
// on their Telegram profiles alone. Rows name people, never their IDs; Me
// marks the viewer's own.
type ratingsView struct {
	// People is how many the bot knows.
	People int        `json:"people"`
	Elders []elderRow `json:"elders"`
	Newest *elderRow  `json:"newest,omitempty"`
	Signs  signsView  `json:"signs"`
	Gifts  []giftRow  `json:"gifts"`
	Rarest *rarestRow `json:"rarest,omitempty"`
	// Pending is how many profiles are still to be read, in the
	// background: the tables fill in as they are.
	Pending int `json:"pending,omitempty"`
}

type elderRow struct {
	Place int    `json:"place"`
	Name  string `json:"name"`
	// Since is the month the account was made, guessed: YYYY-MM.
	Since string `json:"since"`
	Me    bool   `json:"me,omitempty"`
}

type signsView struct {
	// People is how many show their birthday.
	People int       `json:"people"`
	Signs  []signRow `json:"signs"`
	// Seasons counts the birthdays in winter, spring, summer and autumn.
	Seasons [4]int `json:"seasons"`
	// Next are the coming birthdays, today's first: a day and month, never
	// a year.
	Next []nextBirthday `json:"next"`
}

type signRow struct {
	// Sign is 0 (Capricorn) to 11 (Sagittarius).
	Sign  int  `json:"sign"`
	Count int  `json:"count"`
	Me    bool `json:"me,omitempty"`
}

type nextBirthday struct {
	Name  string `json:"name"`
	Day   int    `json:"day"`
	Month int    `json:"month"`
}

type giftRow struct {
	Place  int    `json:"place"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
	Unique int    `json:"unique,omitempty"`
	Stars  int    `json:"stars,omitempty"`
	Me     bool   `json:"me,omitempty"`
}

type rarestRow struct {
	Name     string `json:"name"`
	Gift     string `json:"gift"`
	PerMille int    `json:"per_mille"`
}

// ratings answers the page's ratings of everyone the bot knows. The
// profiles are read in the background; this only ranks what is kept.
func (h *meHandler) ratings(ctx context.Context, viewer int64) (any, failure) {
	view := ratingsView{Elders: []elderRow{}, Gifts: []giftRow{}, Signs: signsView{Signs: []signRow{}, Next: []nextBirthday{}}}
	if h.opts.Ratings == nil {
		return view, failure{}
	}
	people, err := h.opts.Ratings.ShowcaseEveryone(ctx, showcase.MaxPeople)
	if err != nil {
		h.opts.Logger.Error("profile page could not read the ratings", "error", err)
		return nil, errUnavailable
	}
	view.People = len(people)
	for _, p := range people {
		if p.CheckedAt.IsZero() {
			view.Pending++
		}
	}
	view.Elders, view.Newest = elderRows(showcase.Elders(people), viewer)
	view.Signs = signsOf(showcase.Born(people), viewer, h.opts.Now())
	view.Gifts, view.Rarest = giftRows(showcase.Collectors(people), viewer)
	return view, failure{}
}

// elderRows are the ten oldest accounts, the viewer's own place under them
// when they are not among them, and the newest account when it is not.
func elderRows(elders []showcase.Elder, viewer int64) ([]elderRow, *elderRow) {
	row := func(i int) elderRow {
		e := elders[i]
		return elderRow{Place: i + 1, Name: e.Member.Name, Since: e.Since.Format("2006-01"), Me: e.Member.UserID == viewer}
	}
	rows := []elderRow{}
	for i := range elders {
		if i < ratingTable || elders[i].Member.UserID == viewer {
			rows = append(rows, row(i))
		}
	}
	if len(elders) <= ratingTable {
		return rows, nil
	}
	newest := row(len(elders) - 1)
	return rows, &newest
}

// signsOf counts the public birthdays by sign, the commonest first, and by
// season, marks the viewer's sign, and names the coming birthdays.
func signsOf(born []storage.ShowcaseMember, viewer int64, today time.Time) signsView {
	view := signsView{People: len(born), Signs: []signRow{}, Next: []nextBirthday{}}
	bySign := make([]signRow, 12)
	for i := range bySign {
		bySign[i].Sign = i
	}
	for _, m := range born {
		i := showcase.SignOf(m.Birthdate)
		bySign[i].Count++
		bySign[i].Me = bySign[i].Me || m.UserID == viewer
		view.Seasons[showcase.SeasonOf(m.Birthdate.Month)]++
	}
	for _, s := range bySign {
		if s.Count > 0 {
			view.Signs = append(view.Signs, s)
		}
	}
	sort.SliceStable(view.Signs, func(a, b int) bool { return view.Signs[a].Count > view.Signs[b].Count })
	coming := append([]storage.ShowcaseMember(nil), born...)
	sort.SliceStable(coming, func(a, b int) bool { return daysTo(coming[a].Birthdate, today) < daysTo(coming[b].Birthdate, today) })
	for _, m := range coming[:min(len(coming), ratingBirthdays)] {
		view.Next = append(view.Next, nextBirthday{Name: m.Name, Day: m.Birthdate.Day, Month: m.Birthdate.Month})
	}
	return view
}

// daysTo is how many days from today, today counted as 0, to the next b.
// 29 February falls on 1 March in a year without it.
func daysTo(b storage.Birthdate, today time.Time) int {
	start := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	on := time.Date(start.Year(), time.Month(b.Month), b.Day, 0, 0, 0, 0, time.UTC)
	if on.Before(start) {
		on = on.AddDate(1, 0, 0)
	}
	return int(on.Sub(start).Hours() / 24)
}

// giftRows are the ten greatest collectors, the viewer's own place under
// them when they are not among them, and the rarest unique gift.
func giftRows(collectors []storage.ShowcaseMember, viewer int64) ([]giftRow, *rarestRow) {
	rows := []giftRow{}
	for i, m := range collectors {
		if i < ratingTable || m.UserID == viewer {
			rows = append(rows, giftRow{Place: i + 1, Name: m.Name, Count: m.Gifts.Count, Unique: m.Gifts.Unique,
				Stars: m.Gifts.Stars, Me: m.UserID == viewer})
		}
	}
	rarest, ok := showcase.Rarest(collectors)
	if !ok {
		return rows, nil
	}
	return rows, &rarestRow{Name: rarest.Name, Gift: rarest.Gifts.Rarest, PerMille: rarest.Gifts.RarestPerMille}
}

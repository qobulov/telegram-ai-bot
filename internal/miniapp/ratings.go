package miniapp

import (
	"context"
	"strconv"
	"time"

	"telegram-ai-bot/internal/showcase"
	"telegram-ai-bot/internal/storage"
)

// RatingStore keeps the groups a person is in, their members, and what the
// members' profiles showed.
type RatingStore interface {
	showcase.Store
	UserGroups(ctx context.Context, userID int64, limit int) ([]storage.UserGroup, error)
}

const (
	// ratingGroups is the most groups the page offers.
	ratingGroups = 20
	// ratingTable is the most members a table lists.
	ratingTable = 10
	// ratingNames is the most names shown under one sign.
	ratingNames = 6
)

// ratingsView is the ratings of one of the viewer's groups, from what its
// members show on their Telegram profiles alone. Rows name members, never
// their IDs; Me marks the viewer's own.
type ratingsView struct {
	Groups []ratingGroup `json:"groups"`
	Group  string        `json:"group,omitempty"`
	Elders []elderRow    `json:"elders"`
	Newest *elderRow     `json:"newest,omitempty"`
	Signs  signsView     `json:"signs"`
	Gifts  []giftRow     `json:"gifts"`
	Rarest *rarestRow    `json:"rarest,omitempty"`
	// Pending is how many members' profiles are still to be read: the
	// tables fill in as the page is opened again.
	Pending int `json:"pending,omitempty"`
}

type ratingGroup struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type elderRow struct {
	Place int    `json:"place"`
	Name  string `json:"name"`
	// Since is the month the account was made, guessed: YYYY-MM.
	Since string `json:"since"`
	Me    bool   `json:"me,omitempty"`
}

type signsView struct {
	// People is how many members show their birthday.
	People int       `json:"people"`
	Signs  []signRow `json:"signs"`
	// Seasons counts the birthdays in winter, spring, summer and autumn.
	Seasons [4]int `json:"seasons"`
	// Next is whose birthday comes next: a day and month, never a year.
	Next *nextBirthday `json:"next,omitempty"`
}

type signRow struct {
	// Sign is 0 (Capricorn) to 11 (Sagittarius).
	Sign  int      `json:"sign"`
	Count int      `json:"count"`
	Names []string `json:"names"`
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

// ratings answers the page's ratings of one of the viewer's groups: asked
// for a group they are not in, it shows the one they were last seen in.
func (h *meHandler) ratings(ctx context.Context, viewer int64, asked string) (any, failure) {
	view := ratingsView{Groups: []ratingGroup{}, Elders: []elderRow{}, Gifts: []giftRow{}, Signs: signsView{Signs: []signRow{}}}
	if h.opts.Ratings == nil {
		return view, failure{}
	}
	groups, err := h.opts.Ratings.UserGroups(ctx, viewer, ratingGroups)
	if err != nil {
		h.opts.Logger.Error("profile page could not list a viewer's groups", "user_id", viewer, "error", err)
		return nil, errUnavailable
	}
	var chatID int64
	for i, g := range groups {
		id := strconv.FormatInt(g.ChatID, 10)
		view.Groups = append(view.Groups, ratingGroup{ID: id, Title: g.Title})
		if i == 0 || id == asked {
			chatID, view.Group = g.ChatID, id
		}
	}
	if chatID == 0 {
		return view, failure{}
	}
	members, err := h.opts.Ratings.ShowcaseMembers(ctx, chatID, showcase.MaxMembers)
	if err != nil {
		h.opts.Logger.Error("profile page could not read a group's members", "chat_id", chatID, "error", err)
		return nil, errUnavailable
	}
	view.Pending = showcase.Refresher{Store: h.opts.Ratings, Reader: h.opts.Profiles, Now: h.opts.Now, Logger: h.opts.Logger}.
		Refresh(ctx, members)
	view.Elders, view.Newest = elderRows(showcase.Elders(members), viewer)
	view.Signs = signsOf(showcase.Born(members), h.opts.Now())
	view.Gifts, view.Rarest = giftRows(showcase.Collectors(members), viewer)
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

// signsOf counts the public birthdays by sign, the most first, and by
// season, and finds whose comes next from today.
func signsOf(born []storage.ShowcaseMember, today time.Time) signsView {
	view := signsView{People: len(born), Signs: []signRow{}}
	bySign := make([]signRow, 12)
	for _, m := range born {
		i := showcase.SignOf(m.Birthdate)
		bySign[i].Sign, bySign[i].Count = i, bySign[i].Count+1
		if len(bySign[i].Names) < ratingNames {
			bySign[i].Names = append(bySign[i].Names, m.Name)
		}
		view.Seasons[showcase.SeasonOf(m.Birthdate.Month)]++
	}
	for _, s := range bySign {
		if s.Count > 0 {
			view.Signs = append(view.Signs, s)
		}
	}
	sortSigns(view.Signs)
	if len(born) > 0 {
		next := born[0]
		best := 400
		for _, m := range born {
			if d := daysTo(m.Birthdate, today); d < best {
				next, best = m, d
			}
		}
		view.Next = &nextBirthday{Name: next.Name, Day: next.Birthdate.Day, Month: next.Birthdate.Month}
	}
	return view
}

// sortSigns puts the commonest signs first, in the order of the year among
// equals.
func sortSigns(signs []signRow) {
	for i := 1; i < len(signs); i++ {
		for j := i; j > 0 && signs[j].Count > signs[j-1].Count; j-- {
			signs[j], signs[j-1] = signs[j-1], signs[j]
		}
	}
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

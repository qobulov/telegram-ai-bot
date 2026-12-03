package cards

import (
	"context"
	"time"

	"telegram-ai-bot/internal/miniapp"
)

// Poll asks the players one question in the app until Ends. Its words are
// the app's, under Key; Options is how many answers it offers.
type Poll struct {
	Key     string
	Options int
	Ends    time.Time
}

// Polls are the questions asked. The owners asked (2026-12-03) whether
// time-limited cards should become seasonal, reset each season.
var Polls = []Poll{
	{Key: "seasonal-limited", Options: 3, Ends: time.Date(2026, 12, 10, 23, 59, 0, 0, Location)},
}

// runningPoll is the poll asked at now, if any.
func runningPoll(now time.Time) (Poll, bool) {
	for _, p := range Polls {
		if now.Before(p.Ends) {
			return p, true
		}
	}
	return Poll{}, false
}

// pollView is a poll with its votes so far and the player's choice.
func (h *handler) pollView(ctx context.Context, userID int64, now time.Time) (map[string]any, error) {
	p, ok := runningPoll(now)
	if !ok {
		return nil, nil
	}
	counts, mine, err := h.Store.CardPollTally(ctx, p.Key, userID, p.Options)
	if err != nil {
		return nil, err
	}
	return map[string]any{"key": p.Key, "counts": counts, "mine": mine, "ends_in": p.Ends.Sub(now).Milliseconds()}, nil
}

// pollVote records the player's choice in the running poll named key.
func (h *handler) pollVote(ctx context.Context, user miniapp.User, key string, choice int) (any, failure) {
	now := h.Now()
	p, ok := runningPoll(now)
	if !ok || p.Key != key || choice < 0 || choice >= p.Options {
		return nil, errBadRequest
	}
	if err := h.Store.VoteCardPoll(ctx, p.Key, user.ID, choice); err != nil {
		h.Logger.Error("could not record a poll vote", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	view, err := h.pollView(ctx, user.ID, now)
	if err != nil {
		h.Logger.Error("could not tally a poll", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	return map[string]any{"poll": view}, failure{}
}

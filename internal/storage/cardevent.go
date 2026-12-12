package storage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrCardEventOver is an event pull asked for once the event has ended.
var ErrCardEventOver = errors.New("storage: the card event is over")

// CardTokensError is a player with too few tokens for an event's pulls:
// they hold Tokens and the pulls take Need.
type CardTokensError struct{ Tokens, Need int }

func (e *CardTokensError) Error() string { return "storage: too few tokens" }

// CardEvent is cards offered for a time: each pull costs Price tokens, Roll
// picks its rarity, and a Mythic is one of the event's Cards when Pick says
// so, any other Mythic when not. The Pity-th pull in a row without one of
// Cards gives one, of those the player lacks if any; Key names the count.
// A Once event's card is held once at most: one who has it gets other cards,
// the pity no longer counting. An AtRarity event's cards come at the rarity
// rolled, any of them, not only a Mythic: Pick says whether a pull of a
// rarity it has cards of is one of them. Sure, when given, are the cards
// the pity counts and gives, else Cards. Extra are cards no draw gives that
// the event's pulls give at their rarity like any other. Others are animes
// whose cards the event's pulls never give, other events' own.
type CardEvent struct {
	Key      string
	Cards    []int64
	Once     bool
	AtRarity bool
	Sure     []int64
	Extra    []int64
	Others   []string
	// Anime is the event's own anime, whose cards no other draw gives
	// (EventAnimes) but its pulls do.
	Anime string
	Ends  time.Time
	Pity  int
	Price int
	Roll  CardRoll
	Pick  func() bool
}

// sure are the cards the event's pity counts and gives.
func (ev CardEvent) sure() []int64 {
	if len(ev.Sure) > 0 {
		return ev.Sure
	}
	return ev.Cards
}

// fireflyEvent is the first event's key: it counts its pulls in
// card_players.event_pulls, where it began; later events count theirs in
// card_event_pulls.
const fireflyEvent = "firefly"

// eventPulls is the player's pulls of the event in a row without its cards.
func eventPulls(ctx context.Context, tx pgx.Tx, userID int64, key string) (int, error) {
	var pulls int
	if key == fireflyEvent {
		err := tx.QueryRow(ctx, `SELECT coalesce((SELECT event_pulls FROM card_players WHERE user_id = $1), 0)`, userID).Scan(&pulls)
		return pulls, err
	}
	err := tx.QueryRow(ctx, `SELECT coalesce((SELECT pulls FROM card_event_pulls WHERE user_id = $1 AND event = $2), 0)`, userID, key).Scan(&pulls)
	return pulls, err
}

// saveEventPulls keeps the player's pulls of the event in a row and counts
// n more in all, giving the pulls in all; the Firefly event counts none.
func saveEventPulls(ctx context.Context, tx pgx.Tx, userID int64, key string, pulls, n int) (int, error) {
	if key == fireflyEvent {
		_, err := tx.Exec(ctx, `UPDATE card_players SET event_pulls = $2 WHERE user_id = $1`, userID, pulls)
		return 0, err
	}
	var total int
	err := tx.QueryRow(ctx, `
		INSERT INTO card_event_pulls (user_id, event, pulls, total) VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, event) DO UPDATE SET pulls = $3, total = card_event_pulls.total + $4
		RETURNING total`, userID, key, pulls, n).Scan(&total)
	return total, err
}

// EventPulls are a player's pulls of an event: InRow since its cards, which
// its pity counts, and Total in all.
type EventPulls struct{ InRow, Total int }

// EventOpening is an opening of event pulls, and the pulls in a row since
// the event's card after it.
type EventOpening struct {
	CardOpening
	Pulls int
	// Total is the player's pulls of the event in all, these with them.
	Total int
}

// OpenEventCards pulls n cards of the event for the player's tokens, the
// day's tokens given first; each counts as any draw does, in points, cards
// and the waits for a rare card. Once ev ends it returns ErrCardEventOver,
// and with too few tokens it pulls none and returns a *CardTokensError.
// The n pulls count toward quest.
func (s *Store) OpenEventCards(ctx context.Context, userID int64, name string, n int, ev CardEvent, day CardDay, now time.Time, quest CardQuest) (EventOpening, error) {
	if !now.Before(ev.Ends) {
		return EventOpening{}, ErrCardEventOver
	}
	var open EventOpening
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		open = EventOpening{}
		player, err := lockCardPlayer(ctx, tx, userID, name)
		if err != nil {
			return err
		}
		if open.Given, err = giveDayTokens(ctx, tx, userID, day, player); err != nil {
			return err
		}
		player.tokens += open.Given
		if price := n * ev.Price; price > player.tokens {
			return &CardTokensError{Tokens: player.tokens, Need: price}
		}
		if open.Pulls, err = eventPulls(ctx, tx, userID, ev.Key); err != nil {
			return err
		}
		held := false
		if ev.Once {
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM card_owned WHERE user_id = $1 AND card_id = ANY($2))`, userID, ev.Cards).Scan(&held); err != nil {
				return err
			}
		}
		draws, taken := make([]CardDraw, 0, n), make([]int64, 0, n)
		for range n {
			card, sure, err := eventCard(ctx, tx, userID, ev, open.Pulls+1, player, held, taken)
			if err != nil {
				return err
			}
			draws, taken = append(draws, CardDraw{Card: card, Guaranteed: sure}), append(taken, card.ID)
			open.Pulls++
			if slices.Contains(ev.sure(), card.ID) {
				open.Pulls = 0
				held = ev.Once
			}
			if held {
				open.Pulls = 0
			}
		}
		if err := addCards(ctx, tx, userID, name, player, draws); err != nil {
			return err
		}
		open.Draws = draws
		if err := countQuest(ctx, tx, userID, quest, n); err != nil {
			return err
		}
		if open.Total, err = saveEventPulls(ctx, tx, userID, ev.Key, open.Pulls, n); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			UPDATE card_players SET tokens = tokens - $2, last_draw_at = $3
			WHERE user_id = $1 RETURNING tokens, shards, points`, userID, n*ev.Price, now).
			Scan(&open.Tokens, &open.Shards, &open.Points)
	})
	var few *CardTokensError
	if errors.As(err, &few) {
		return EventOpening{}, few
	}
	if err != nil {
		return EventOpening{}, fmt.Errorf("storage: open event cards: %w", err)
	}
	return open, nil
}

// eventCard is the card of an event's pull, the pull-th in a row without
// the event's cards, and whether the pity made it sure; a player who holds a
// Once event's card already gets another. taken are the cards the pulls before
// it in the batch gave, held as if they were already.
func eventCard(ctx context.Context, tx pgx.Tx, userID int64, ev CardEvent, pull int, player cardPlayerRow, held bool, taken []int64) (Card, bool, error) {
	if !held && pull >= ev.Pity {
		c, err := pickEventCard(ctx, tx, userID, ev.sure(), -1, taken)
		return c, true, err
	}
	rarity, raised := ev.Roll(player.sinceLegendary, player.sinceMythic)
	if (ev.AtRarity || rarity == mythicRarity) && !held && ev.Pick() {
		of := -1
		if ev.AtRarity {
			of = rarity
		}
		c, err := pickEventCard(ctx, tx, userID, ev.Cards, of, taken)
		if !errors.Is(err, pgx.ErrNoRows) {
			return c, raised, err
		}
	}
	c, err := randomEventCard(ctx, tx, rarity, ev)
	return c, raised, err
}

// randomEventCard is a card of rarity at random, as randomCard picks one,
// but that the event's Extra, cards no draw gives, may be among them; never
// one of its Cards nor one of an anime of its Others.
func randomEventCard(ctx context.Context, tx pgx.Tx, rarity int, ev CardEvent) (Card, error) {
	cards, err := cachedCatalog(ctx, tx)
	if err != nil {
		return Card{}, err
	}
	undrawn := undrawnCardIDs()
	return pickCard(cards, func(c Card) bool {
		if c.Rarity != rarity || slices.Contains(ev.Cards, c.ID) || animeOf(c.Anime, ev.Others) {
			return false
		}
		if slices.Contains(ev.Extra, c.ID) {
			return true
		}
		return !slices.Contains(undrawn, c.ID) && (!animeOf(c.Anime, EventAnimes) || ev.Anime != "" && animeOf(c.Anime, []string{ev.Anime}))
	})
}

// animeOf is whether anime is one of animes or a season or film of one,
// whatever its case ("BLEACH: Thousand-Year Blood War" is Bleach).
func animeOf(anime string, animes []string) bool {
	anime = strings.ToLower(anime)
	return slices.ContainsFunc(animes, func(a string) bool { return strings.HasPrefix(anime, strings.ToLower(a)) })
}

// pickEventCard is one of an event's cards at random, of rarity or of any
// when it is negative, of those the player lacks while there are, the
// rarest first, taken counting as held; pgx.ErrNoRows when the event has none
// of that rarity.
func pickEventCard(ctx context.Context, tx pgx.Tx, userID int64, cards []int64, rarity int, taken []int64) (Card, error) {
	var c Card
	err := tx.QueryRow(ctx, `
		SELECT c.id, c.name, c.anime, c.image_url, c.favourites, c.rarity, c.attack, c.health, c.value, c.collection
		FROM card_catalog c WHERE c.id = ANY($1) AND ($3::int < 0 OR c.rarity = $3::int)
		ORDER BY c.id = ANY(coalesce($4::bigint[], '{}')) OR EXISTS (SELECT 1 FROM card_owned o WHERE o.user_id = $2 AND o.card_id = c.id AND o.count > 0), c.rarity DESC, random()
		LIMIT 1`, cards, userID, rarity, taken).
		Scan(&c.ID, &c.Name, &c.Anime, &c.ImageURL, &c.Favourites, &c.Rarity, &c.Attack, &c.Health, &c.Value, &c.Collection)
	return c, err
}

// catalogCard is the card of the catalog by its ID.
func catalogCard(ctx context.Context, tx pgx.Tx, id int64) (Card, error) {
	var c Card
	err := tx.QueryRow(ctx, `
		SELECT id, name, anime, image_url, favourites, rarity, attack, health, value, collection
		FROM card_catalog WHERE id = $1`, id).
		Scan(&c.ID, &c.Name, &c.Anime, &c.ImageURL, &c.Favourites, &c.Rarity, &c.Attack, &c.Health, &c.Value, &c.Collection)
	return c, err
}

// CardEventPulls is the player's pulls of the event key, in a row since one
// of its cards and in all, and its cards from the catalog, in their order.
func (s *Store) CardEventPulls(ctx context.Context, userID int64, key string, cards []int64) (EventPulls, []Card, error) {
	var pulls EventPulls
	found := make([]Card, 0, len(cards))
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if pulls.InRow, err = eventPulls(ctx, tx, userID, key); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT total FROM card_event_pulls WHERE user_id = $1 AND event = $2), 0)`, userID, key).Scan(&pulls.Total); err != nil {
			return err
		}
		for _, id := range cards {
			c, err := catalogCard(ctx, tx, id)
			if err != nil {
				return err
			}
			found = append(found, c)
		}
		return nil
	})
	if err != nil {
		return EventPulls{}, nil, fmt.Errorf("storage: read a player's event pulls: %w", err)
	}
	return pulls, found, nil
}

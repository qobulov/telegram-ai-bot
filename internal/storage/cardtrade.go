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

// Errors of passing cards between players.
var (
	// ErrCardNotHeld is a card the player who would give it does not hold.
	ErrCardNotHeld = errors.New("storage: card not held")
	// ErrCardNoPlayer is a player to receive a card who has never drawn one.
	ErrCardNoPlayer = errors.New("storage: not a card player")
	// ErrCardTradeOver is a trade already done, called off, too old, or
	// offered to another player.
	ErrCardTradeOver = errors.New("storage: card trade over")
	// ErrCardFused is a card raised above ★1 offered or traded, spare
	// copies or none: its stars stay with its holder, and it never moves.
	ErrCardFused = errors.New("storage: fused card")
	// ErrCardOfferGone is an offer on the market whose player no longer
	// holds the card offered; it is called off.
	ErrCardOfferGone = errors.New("storage: card offer gone")
	// ErrCardOfferOwn is a player taking their own offer.
	ErrCardOfferOwn = errors.New("storage: own card offer")
	// ErrCardTradeUneven is a trade of cards more than tradeRarityGap
	// rarities apart: a Common for a Mythic was how one player's cards went
	// to another's.
	ErrCardTradeUneven = errors.New("storage: cards of rarities too far apart")
	// ErrCardLimited is a limited card given, offered, wanted or traded: it
	// stays with the player who drew it.
	ErrCardLimited = errors.New("storage: limited card")
)

// limitedCards are the cards the owners made limited, one of a kind: none
// of them changes hands, by gift, offer or trade.
var limitedCards = map[int64]bool{
	298761: true, // Satoko Kirigaya, LIMITED No.000001
}

// CardLimited reports whether the card is limited and so never changes
// hands.
func CardLimited(id int64) bool { return limitedCards[id] }

// DemonSlayerCards are the Demon Slayer event's Mythics (Giyu, Zenitsu,
// Kokushibo, Yoriichi, Muzan and Akaza), which only that event gives, as the
// owners asked on 2026-11-21: no draw, pack or other event does.
var DemonSlayerCards = []int64{130050, 129131, 141918, 149220, 129132, 141694}

// BlackCloverCards are Black Clover's six Mythics, Asta, Yuno, Julius,
// Mereoleona, Yami and Noelle, which only its event is to give, as the
// owners asked on 2026-11-22: no draw, pack or other event gives them.
var BlackCloverCards = []int64{123285, 123284, 124435, 124522, 124440, 123283}

// DragonBallCards are Dragon Ball's Mythics, Goku, Vegeta and Broly, which
// only its event gives, as the owners asked on 2026-11-30: no draw, pack or
// other event does (migration 156 took them from every holder); and Grand
// Zeno, Vegeta Destroyer, Beast Gohan and Orange Piccolo, added on
// 2026-12-01 (migration 159), the last three forms with their own cards
// (9 000 000 and the character's own ID, far above AniList's). Vegeta gave
// his place to Vegeta Destroyer the same day (ArchivedCards).
var DragonBallCards = []int64{246, 4945, 146259, 9000913, 9002093, 9000914}

// ArchivedCards are cards put away: nothing gives them any more and no one
// holds them. Vegeta (Majin Super Saiyan), as the owners asked on
// 2026-12-01: his holders' copies became Vegeta Destroyer's (migration 161).
// Sasuke Uchiha, Itachi Uchiha, Madara Uchiha, Tobi and Naruto Uzumaki, as
// the owners asked on 2026-12-12 with the Naruto event: their Rinnegan,
// Mangekyō, Rikudō, Ten-Tails and Six Paths forms (NarutoCards) take their
// place (Naruto's holders were paid in tokens by migration 194). Kyouka
// Uzen, Tenka Izumo and Ren Yamashiro, as the owners asked on 2026-12-18
// with the Chained Soldier event: their event forms (ChainedSoldierCards)
// take their place, and their holders were paid in tokens (migration 202).
// Rias, Akeno, Rossweisse and Xenovia, as the owners
// asked on 2026-12-22 with the High School DxD event: their event cards
// (HighSchoolDxDCards) take their place, and their holders were paid in
// tokens (migration 206). Luffy, Zoro, Shanks, Boa Hancock and Yamato, as
// the owners asked on 2027-01-01 with the One Piece event: their event cards
// (OnePieceCards) take their place, and their holders were paid in tokens
// (migration 211).
var ArchivedCards = []int64{913, 13, 14, 53901, 3149, 17, 162524, 162432, 192783, 50389, 51347, 51341, 51337, 40, 62, 727, 16342, 176840}

// CardArchived reports whether the card is put away (ArchivedCards): the
// app shows it nowhere, so that its anime does not list it beside the form
// that took its place, as the owners saw with Naruto's on 2026-12-12.
func CardArchived(id int64) bool { return slices.Contains(ArchivedCards, id) }

// BleachCards are the Bleach event's Mythics, as the owners asked on
// 2026-12-05 with the pictures they sent: Yhwach (AniList's 68537), and
// Vasto Lorde Ichigo, Aizen fused with the Hogyoku and Yamamoto in his
// Bankai, forms with their own cards (9 000 000 and the character's ID),
// so that Ichigo's, Aizen's and Yamamoto's cards stay with their holders.
// Only the event gives them.
var BleachCards = []int64{68537, 9000005, 9001086, 9005726}

// NarutoCards are the Naruto event's Mythics, as the owners asked on
// 2026-12-12 with the pictures they sent: Naruto in Six Paths Sage Mode,
// Sasuke with the Rinnegan, Madara as the Ten-Tails' jinchūriki (Rikudō),
// Itachi with the Mangekyō, Obito as the Ten-Tails' jinchūriki, forms with
// their own cards (9 000 000 and the character's ID), and Kaguya Ōtsutsuki
// (AniList's 126069). Only the event gives them.
var NarutoCards = []int64{9000017, 9000013, 9053901, 9000014, 9003149, 126069}

// ChainedSoldierCards are the Chained Soldier event's Mythics, as the owners
// asked on 2026-12-18: Kyouka Uzen, Tenka Izumo and Ren Yamashiro as forms
// with their own cards (9 000 000 and the character's ID), and Himari
// Azuma, Shushu Suruga and Kuusetsu (AniList's IDs, not in the catalog
// before). Only the event gives them.
var ChainedSoldierCards = []int64{9162524, 170335, 170330, 9162432, 266759, 9192783}

// HighSchoolDxDCards are the High School DxD event's Mythics, as the owners
// asked on 2026-12-22, of girls only: Rias Gremory, Akeno Himejima,
// Rossweisse, Xenovia Quarta, Ingvild Leviathan and Kuroka, event cards of
// their own (9 000 000 and the character's ID; Ingvild and Kuroka, who had no card
// before, their own IDs). Only the event gives them.
var HighSchoolDxDCards = []int64{9050389, 9051347, 9051341, 9051337, 199919, 88080}

// OnePieceCards are the One Piece event's Mythics, as the owners asked on
// 2027-01-01: Luffy in Gear 5, Roronoa Zoro, Shanks, Boa Hancock and Yamato,
// event cards of their own (9 000 000 and the character's ID), and Kaido,
// who had no card before, by his own (AniList's 46109). Only the event gives
// them.
var OnePieceCards = []int64{9000040, 9000062, 9000727, 9016342, 9176840, 46109}

// BleachClosed are Bleach's other cards, which the owners closed to draws
// on 2026-12-07 as its event began, taking them from all who held them for
// tokens (migration 181): only the Bleach event's pulls give them, at their
// rarity like any card (cards.Events).
var BleachClosed = []int64{
	5, 210, 909, 1081, 6, 245, 907, 908, 1080, 1086, 7, 564, 575, 904, 905, 906,
	910, 911, 1084, 1087, 1088, 1089, 1095, 1151, 1168, 3100, 3212, 3217, 3845, 4730, 5726, 39609,
}

// BlackCloverClosed are Black Clover's thirteen other cards, which the
// owners closed to draws on 2026-11-22: only the Black Clover event's pulls
// give them, as the owners asked on 2026-11-26 (cards.Events), and no
// collection needs them.
var BlackCloverClosed = []int64{
	124449, 126948, 124459, 124436, 124447, 124438, 124433, 124434, 187268, 124439,
	192196, 124521, 124442,
}

// CardEventOnly reports whether no draw gives the card: only an event, or,
// for a card closed, nothing for now.
func CardEventOnly(id int64) bool {
	return slices.Contains(DemonSlayerCards, id) || slices.Contains(BlackCloverCards, id) || slices.Contains(BlackCloverClosed, id) ||
		slices.Contains(DragonBallCards, id) || slices.Contains(BleachCards, id) || slices.Contains(BleachClosed, id) || slices.Contains(NarutoCards, id) ||
		slices.Contains(ChainedSoldierCards, id) || slices.Contains(HighSchoolDxDCards, id) || slices.Contains(OnePieceCards, id) ||
		slices.Contains(ArchivedCards, id)
}

// EventAnimes are the animes of the events (cards.Event.Anime): no draw but
// its own event's pulls gives a card of one, as the owners asked on
// 2026-12-07, so that the event's anime is its own.
var EventAnimes = []string{"Demon Slayer", "Black Clover", "Dragon Ball", "Bleach", "Naruto", "Chained Soldier", "High School DxD", "One Piece"}

// CardClosed is whether no ordinary draw gives c: a card only an event
// gives, or one of an event's anime.
func CardClosed(c Card) bool {
	return CardEventOnly(c.ID) || animeOf(c.Anime, EventAnimes)
}

// undrawnCardIDs are the cards no draw gives: the limited ones and those
// only an event gives.
func undrawnCardIDs() []int64 {
	ids := append(limitedCardIDs(), DemonSlayerCards...)
	ids = append(ids, BlackCloverCards...)
	ids = append(ids, DragonBallCards...)
	ids = append(ids, BleachCards...)
	ids = append(ids, BleachClosed...)
	ids = append(ids, NarutoCards...)
	ids = append(ids, ChainedSoldierCards...)
	ids = append(ids, HighSchoolDxDCards...)
	ids = append(ids, OnePieceCards...)
	ids = append(ids, ArchivedCards...)
	return append(ids, BlackCloverClosed...)
}

// limitedCardIDs are the limited cards' IDs, for a query to leave them out.
func limitedCardIDs() []int64 {
	ids := make([]int64, 0, len(limitedCards))
	for id := range limitedCards {
		ids = append(ids, id)
	}
	return ids
}

// CardOffersError is a player with as many offers on the market as they may
// have open.
type CardOffersError struct{ Limit int }

func (e *CardOffersError) Error() string { return "storage: card offers at the limit" }

// CardTrade is a trade done: the card From gave To and the card To gave
// back.
type CardTrade struct {
	ID       int64
	From, To int64
	Give     Card
	Take     Card
}

// CardTradeRules are what passing a card needs to know: the time it is done,
// and for taking a market offer, Daily, how many a player may take from
// Since, the start of their day; 0 for as many as they like.
type CardTradeRules struct {
	Now   time.Time
	Daily int
	Since time.Time
}

// CardDailyError is a market offer or take refused as the player has made
// Limit of them today.
type CardDailyError struct{ Limit int }

func (e *CardDailyError) Error() string { return "storage: card market moves at the daily limit" }

// likeMarks are what ILIKE would read in a name as other than itself.
var likeMarks = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

func scanCard(row pgx.CollectableRow) (Card, error) {
	var c Card
	err := row.Scan(&c.ID, &c.Name, &c.Anime, &c.ImageURL, &c.Favourites, &c.Rarity, &c.Attack, &c.Health, &c.Value, &c.Collection)
	return c, err
}

// CallOffCardTrade calls off the open trade, by either of its players, and
// reports whether it was open.
func (s *Store) CallOffCardTrade(ctx context.Context, id, by int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE card_trades SET status = 'off', done_at = now()
		WHERE id = $1 AND status = 'open' AND $2 IN (from_id, to_id)`, id, by)
	if err != nil {
		return false, fmt.Errorf("storage: call off a card trade: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// lockTraders locks both players' rows, in one order so that two trades
// between them wait for each other; the one to receive must have drawn.
func lockTraders(ctx context.Context, tx pgx.Tx, from, to int64) error {
	rows, err := tx.Query(ctx, `SELECT user_id, draws FROM card_players WHERE user_id IN ($1, $2) ORDER BY user_id FOR UPDATE`, from, to)
	if err != nil {
		return err
	}
	draws := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return err
		}
		draws[id] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if _, ok := draws[from]; !ok {
		return ErrCardNotHeld
	}
	if draws[to] == 0 {
		return ErrCardNoPlayer
	}
	return nil
}

// tradeRarityGap is how many rarities apart a trade's two cards may be:
// one, an Epic goes for a Rare, an Epic or a Legendary, never two apart.
const tradeRarityGap = 1

// checkEven refuses a trade of two cards more than tradeRarityGap
// rarities apart, or of a limited card.
func checkEven(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, give, take int64) error {
	if CardLimited(give) || CardLimited(take) {
		return ErrCardLimited
	}
	var gap int
	err := q.QueryRow(ctx, `
		SELECT abs((SELECT rarity FROM card_catalog WHERE id = $1) - (SELECT rarity FROM card_catalog WHERE id = $2))`,
		give, take).Scan(&gap)
	if err != nil {
		return err
	}
	if gap > tradeRarityGap {
		return ErrCardTradeUneven
	}
	return nil
}

// checkFair refuses a trade between two players of uneven cards.
func checkFair(ctx context.Context, tx pgx.Tx, trade CardTrade) error {
	return checkEven(ctx, tx, trade.Give.ID, trade.Take.ID)
}

// moveCard moves one copy of the card, not melted, from one player to the
// other: the giver loses its points only with their last copy, and the
// other gains them only when it is new to them. A player giving their last
// copy not melted no longer holds the card; the used-up ones are gone with
// it. A card raised above ★1 keeps its stars with its holder, so it never
// moves, spare copies or none, ErrCardFused; a limited card never moves,
// ErrCardLimited: every trade comes this way.
func moveCard(ctx context.Context, tx pgx.Tx, from, to, cardID int64) error {
	if CardLimited(cardID) {
		return ErrCardLimited
	}
	var count, melted, stars, value int
	err := tx.QueryRow(ctx, `
		SELECT o.count, o.melted, o.stars, c.value FROM card_owned o JOIN card_catalog c ON c.id = o.card_id
		WHERE o.user_id = $1 AND o.card_id = $2 FOR UPDATE OF o`, from, cardID).Scan(&count, &melted, &stars, &value)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCardNotHeld
	}
	if err != nil {
		return err
	}
	if stars > 1 {
		return ErrCardFused
	}
	lost := 0
	if count-melted <= 1 {
		lost = 1
		_, err = tx.Exec(ctx, `DELETE FROM card_owned WHERE user_id = $1 AND card_id = $2`, from, cardID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE card_owned SET count = count - 1 WHERE user_id = $1 AND card_id = $2`, from, cardID)
	}
	if err != nil {
		return err
	}
	var received int
	if err := tx.QueryRow(ctx, `
		INSERT INTO card_owned (user_id, card_id) VALUES ($1, $2)
		ON CONFLICT (user_id, card_id) DO UPDATE SET count = card_owned.count + 1
		RETURNING count`, to, cardID).Scan(&received); err != nil {
		return err
	}
	gained := 0
	if received == 1 {
		gained = 1
	}
	_, err = tx.Exec(ctx, `
		UPDATE card_players SET
			points = CASE WHEN user_id = $1 THEN greatest(points - $3::bigint * $4, 0) ELSE points + $3::bigint * $5 END,
			cards = cards + CASE WHEN user_id = $1 THEN -$4::int ELSE $5::int END
		WHERE user_id IN ($1, $2)`, from, to, value, lost, gained)
	return err
}

// readCards fills the cards from the catalog by their IDs.
func readCards(ctx context.Context, tx pgx.Tx, cards ...*Card) error {
	for _, c := range cards {
		err := tx.QueryRow(ctx, `
			SELECT id, name, anime, image_url, favourites, rarity, attack, health, value, collection
			FROM card_catalog WHERE id = $1`, c.ID).
			Scan(&c.ID, &c.Name, &c.Anime, &c.ImageURL, &c.Favourites, &c.Rarity, &c.Attack, &c.Health, &c.Value, &c.Collection)
		if err != nil {
			return err
		}
	}
	return nil
}

// tradeError wraps err, keeping the errors a player is told as they are.
func tradeError(what string, err error) error {
	var offers *CardOffersError
	var daily *CardDailyError
	switch {
	case err == nil, errors.Is(err, ErrCardNotHeld), errors.Is(err, ErrCardNoPlayer), errors.Is(err, ErrCardTradeOver),
		errors.Is(err, ErrCardFused), errors.Is(err, ErrCardOfferGone), errors.Is(err, ErrCardOfferOwn),
		errors.Is(err, ErrCardTradeUneven), errors.Is(err, ErrCardLimited),
		errors.As(err, &offers), errors.As(err, &daily):
		return err
	}
	return fmt.Errorf("storage: %s: %w", what, err)
}

package storage

import (
	"context"
	"slices"
	"testing"
	"time"
)

// An event of several cards counts its own pulls apart from the Firefly
// event's; a Mythic the pick names is one of its cards, those the player
// lacks first, and a holder still gets them (it is not Once); its pity gives
// one too. No other pull gives a card only an event gives, a Black Clover
// one included.
func TestAnEventOfSeveralCards(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	const player, other = int64(77), int64(78)
	giyu, zenitsu := DemonSlayerCards[0], DemonSlayerCards[1]
	for _, q := range []string{`DELETE FROM card_pictures`, `DELETE FROM card_catalog`} {
		if _, err := store.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	asta := BlackCloverCards[0]
	catalog := []Card{
		{ID: asta, Name: "Asta", Anime: "Black Clover", Rarity: 4, Value: 4000},
		{ID: giyu, Name: "Giyu", Anime: "Demon Slayer", Rarity: 4, Value: 4000},
		{ID: zenitsu, Name: "Zenitsu", Anime: "Demon Slayer", Rarity: 4, Value: 4000},
		{ID: 1, Name: "Gojo", Anime: "JJK", Rarity: 4, Value: 4000},
		{ID: 2, Name: "Levi", Anime: "AoT", Rarity: 0, Value: 100},
	}
	if err := store.SaveCardCatalog(ctx, catalog); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{player, other} {
		if _, err := store.pool.Exec(ctx, `INSERT INTO card_players (user_id, name, tokens, event_pulls) VALUES ($1, 'Ann', 100, 9)`, id); err != nil {
			t.Fatal(err)
		}
	}
	end := time.Date(2026, 11, 28, 20, 0, 0, 0, time.UTC)
	now := end.Add(-time.Hour)
	pick := true
	ev := CardEvent{Key: "demon-slayer", Cards: []int64{giyu, zenitsu}, Ends: end, Pity: 300, Price: 1,
		Roll: rarity(4), Pick: func() bool { return pick }}

	open, err := store.OpenEventCards(ctx, player, "Ann", 2, ev, CardDay{}, now, CardQuest{})
	if err != nil {
		t.Fatal(err)
	}
	got := []int64{open.Draws[0].Card.ID, open.Draws[1].Card.ID}
	slices.Sort(got)
	want := []int64{giyu, zenitsu}
	slices.Sort(want)
	if !slices.Equal(got, want) || open.Pulls != 0 {
		t.Fatalf("two picked Mythics = %v, pulls %d; want one of each, the lacking first", got, open.Pulls)
	}
	if open, err = store.OpenEventCards(ctx, player, "Ann", 1, ev, CardDay{}, now, CardQuest{}); err != nil || !slices.Contains(ev.Cards, open.Draws[0].Card.ID) {
		t.Fatalf("a holder's picked Mythic = %+v %v", open, err)
	}

	pick = false
	if open, err = store.OpenEventCards(ctx, player, "Ann", 10, ev, CardDay{}, now, CardQuest{}); err != nil {
		t.Fatal(err)
	}
	for _, d := range open.Draws {
		if d.Card.ID != 1 {
			t.Fatalf("an unpicked Mythic = %+v, want Gojo, never an event card", d.Card)
		}
	}
	// 10 in a row since the last of its cards, 13 in all: 2, 1 and 10.
	if got, cards, err := store.CardEventPulls(ctx, player, "demon-slayer", ev.Cards); err != nil || got != (EventPulls{InRow: 10, Total: 13}) || open.Pulls != 10 || open.Total != 13 || len(cards) != 2 || cards[0].Name != "Giyu" {
		t.Fatalf("the event's pulls = %+v %d %d %+v %v, want 10 in a row, 13 in all", got, open.Pulls, open.Total, cards, err)
	}
	var fireflyPulls int
	if err := store.pool.QueryRow(ctx, `SELECT event_pulls FROM card_players WHERE user_id = $1`, player).Scan(&fireflyPulls); err != nil || fireflyPulls != 9 {
		t.Fatalf("the Firefly event's pulls = %d %v, want them untouched at 9", fireflyPulls, err)
	}

	if _, err := store.pool.Exec(ctx, `UPDATE card_event_pulls SET pulls = 299 WHERE user_id = $1`, player); err != nil {
		t.Fatal(err)
	}
	if open, err = store.OpenEventCards(ctx, player, "Ann", 1, ev, CardDay{}, now, CardQuest{}); err != nil || !open.Draws[0].Guaranteed || !slices.Contains(ev.Cards, open.Draws[0].Card.ID) || open.Pulls != 0 {
		t.Fatalf("the 300th pull = %+v %v, want a sure event card", open, err)
	}

	drawn, err := store.OpenCards(ctx, other, "Bob", 20, rarity(4), 0, CardDay{}, now, CardQuest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range drawn.Draws {
		if CardEventOnly(d.Card.ID) {
			t.Fatalf("a draw gave %+v, which only its event gives", d.Card)
		}
	}
}

// An event whose cards come at the rarity rolled gives one of its cards of
// that rarity when the pick says so, and another card when it has none of
// it; only its sure card resets the pity, which gives it.
func TestAnEventAtTheRarityRolled(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	const player = int64(91)
	asta, yuno := BlackCloverCards[0], BlackCloverCards[3]
	for _, q := range []string{`DELETE FROM card_pictures`, `DELETE FROM card_catalog`} {
		if _, err := store.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	catalog := []Card{
		{ID: asta, Name: "Asta", Anime: "Black Clover", Rarity: 3, Value: 2000},
		{ID: yuno, Name: "Yuno", Anime: "Black Clover", Rarity: 0, Value: 100},
		{ID: 1, Name: "Levi", Anime: "AoT", Rarity: 0, Value: 100},
		{ID: 2, Name: "Gojo", Anime: "JJK", Rarity: 4, Value: 4000},
	}
	if err := store.SaveCardCatalog(ctx, catalog); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, `INSERT INTO card_players (user_id, name, tokens) VALUES ($1, 'Ann', 100)`, player); err != nil {
		t.Fatal(err)
	}
	end := time.Date(2026, 12, 5, 19, 30, 0, 0, time.UTC)
	now := end.Add(-time.Hour)
	roll, pick := 0, true
	ev := CardEvent{Key: "black-clover", Cards: []int64{asta, yuno}, AtRarity: true, Sure: []int64{asta}, Ends: end, Pity: 100, Price: 1,
		Roll: func(int, int) (int, bool) { return roll, false }, Pick: func() bool { return pick }}

	open, err := store.OpenEventCards(ctx, player, "Ann", 3, ev, CardDay{}, now, CardQuest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range open.Draws {
		if d.Card.ID != yuno {
			t.Fatalf("a picked Common = %+v, want Yuno, the event's Common", d.Card)
		}
	}
	if open.Pulls != 3 {
		t.Errorf("pulls = %d, want 3: a Common of the event is not its sure card", open.Pulls)
	}
	roll = 4
	if open, err = store.OpenEventCards(ctx, player, "Ann", 1, ev, CardDay{}, now, CardQuest{}); err != nil || open.Draws[0].Card.ID != 2 {
		t.Fatalf("a picked Mythic = %+v %v, want Gojo, the event having no Mythic", open, err)
	}
	roll, pick = 3, true
	if open, err = store.OpenEventCards(ctx, player, "Ann", 1, ev, CardDay{}, now, CardQuest{}); err != nil || open.Draws[0].Card.ID != asta || open.Pulls != 0 {
		t.Fatalf("a picked Legendary = %+v %v, want Asta and the pity begun again", open, err)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE card_event_pulls SET pulls = 99 WHERE user_id = $1`, player); err != nil {
		t.Fatal(err)
	}
	roll, pick = 0, false
	if open, err = store.OpenEventCards(ctx, player, "Ann", 1, ev, CardDay{}, now, CardQuest{}); err != nil || open.Draws[0].Card.ID != asta || !open.Draws[0].Guaranteed {
		t.Fatalf("the 100th pull = %+v %v, want a sure Asta", open, err)
	}
}

// An event's pull never gives a card of another event's anime, even one a
// draw gives: a Dragon Ball pull gave Tanjiro, a Demon Slayer Mythic no
// event keeps, as the owners saw on 2026-12-07.
func TestAnEventGivesNoOtherEventsAnime(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	const player = int64(79)
	for _, q := range []string{`DELETE FROM card_pictures`, `DELETE FROM card_catalog`} {
		if _, err := store.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	goku := DragonBallCards[0]
	catalog := []Card{
		{ID: goku, Name: "Goku", Anime: "Dragon Ball Super", Rarity: 4, Value: 4000},
		{ID: 1, Name: "Tanjiro", Anime: "Demon Slayer: Kimetsu no Yaiba", Rarity: 4, Value: 4000},
		{ID: 2, Name: "Ichigo", Anime: "Bleach", Rarity: 4, Value: 4000},
		{ID: 3, Name: "Gojo", Anime: "JUJUTSU KAISEN", Rarity: 4, Value: 4000},
	}
	if err := store.SaveCardCatalog(ctx, catalog); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, `INSERT INTO card_players (user_id, name, tokens) VALUES ($1, 'Ann', 100)`, player); err != nil {
		t.Fatal(err)
	}
	end := time.Date(2026, 12, 7, 17, 0, 0, 0, time.UTC)
	ev := CardEvent{Key: "dragon-ball", Cards: []int64{goku}, Others: []string{"Demon Slayer", "Bleach"}, Ends: end, Pity: 300, Price: 1,
		Roll: rarity(4), Pick: func() bool { return false }}
	open, err := store.OpenEventCards(ctx, player, "Ann", 30, ev, CardDay{}, end.Add(-time.Hour), CardQuest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range open.Draws {
		if d.Card.ID != 3 {
			t.Fatalf("an unpicked Mythic = %+v, want Gojo, never another event's anime", d.Card)
		}
	}
}

// A card of an event's anime comes from no ordinary draw, only from its
// own event's pulls, as the owners asked on 2026-12-07.
func TestAnEventsAnimeIsClosedToOrdinaryDraws(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.pool.Exec(ctx, `INSERT INTO card_catalog (id, name, anime, rarity, attack, health, value) VALUES
		(701, 'Bulma', 'Dragon Ball Z', 0, 1, 1, 10), (702, 'Mumen Rider', 'One-Punch Man', 0, 1, 1, 10)`); err != nil {
		t.Fatal(err)
	}
	forgetCatalog()
	t.Cleanup(forgetCatalog)
	for range 40 {
		c, err := drawCard(ctx, store.pool, 0, "", nil, nil)
		if err != nil || CardClosed(c) {
			t.Fatalf("an ordinary draw = %+v, %v", c, err)
		}
	}
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// A pull is any of the catalog's Commons alike, some 900 of them, so the
	// pulls are as many as to miss Bulma once in e^40 runs, not in 30 as
	// 3000 did.
	catalog, err := cachedCatalog(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for range 40 * len(catalog) {
		c, err := randomEventCard(ctx, tx, 0, CardEvent{Anime: "Dragon Ball", Others: []string{"Bleach"}})
		if err != nil {
			t.Fatal(err)
		}
		if seen = c.ID == 701; seen {
			break
		}
	}
	if !seen {
		t.Error("the Dragon Ball event's pulls never gave Bulma")
	}
	for range 3000 {
		if c, _ := randomEventCard(ctx, tx, 0, CardEvent{Anime: "Bleach", Others: []string{"Dragon Ball"}}); c.ID == 701 {
			t.Fatal("the Bleach event gave Bulma")
		}
	}
	if !CardClosed(Card{ID: 701, Anime: "Dragon Ball Z"}) || CardClosed(Card{ID: 702, Anime: "One-Punch Man"}) {
		t.Error("CardClosed")
	}
}

// One Piece's old cards stay with their holders, as the owners asked on
// 2027-01-01: the app shows them still, and only the event's pulls give them.
func TestOnePiecesOldCardsStay(t *testing.T) {
	for _, id := range []int64{40, 62, 727, 16342, 176840, 128130, 341936} {
		if CardArchived(id) || CardEventOnly(id) || !CardClosed(Card{ID: id, Anime: "ONE PIECE"}) {
			t.Errorf("card %d is put away or open to ordinary draws", id)
		}
	}
}

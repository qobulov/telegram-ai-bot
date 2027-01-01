package cards

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"

	"telegram-ai-bot/internal/miniapp"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/visits"
)

// Store keeps Kartalar for the Mini App.
type Store interface {
	CatalogStore
	VoteCardPoll(ctx context.Context, poll string, userID int64, choice int) error
	CardPollTally(ctx context.Context, poll string, userID int64, options int) ([]int, int, error)
	CardCatalog(ctx context.Context) ([]storage.Card, error)
	CardCatalogStamp(ctx context.Context) (string, error)
	OwnedCards(ctx context.Context, userID int64, rarity int) ([]storage.OwnedCard, error)
	OwnedCardsOf(ctx context.Context, userID int64, ids []int64) ([]storage.OwnedCard, error)
	OwnedCopiesOf(ctx context.Context, userID int64, ids []int64) ([]storage.OwnedCopy, error)
	OwnedCopies(ctx context.Context, userID int64) ([]storage.OwnedCopy, error)
	OwnedCounts(ctx context.Context, userID int64, ids []int64) (map[int64]int, error)
	CardPlayerOf(ctx context.Context, userID int64) (storage.CardPlayer, time.Time, error)
	OpenCards(ctx context.Context, userID int64, name string, n int, roll storage.CardRoll, cost int, day storage.CardDay, now time.Time, quest storage.CardQuest) (storage.CardOpening, error)
	GiveDayTokens(ctx context.Context, userID int64, name string, day storage.CardDay) (int, error)
	CardTop(ctx context.Context, limit int) ([]storage.CardPlayer, error)
	ArenaWeekPayer
	CardPlace(ctx context.Context, userID int64) (storage.CardPlayer, int, int, error)
	CardWallet(ctx context.Context, userID int64) (shards int, err error)
	OfferCard(ctx context.Context, from, give, want int64, rules storage.CardMarketRules) (int64, error)
	CardMarket(ctx context.Context, viewer int64, rules storage.CardMarketRules, limit int) ([]storage.CardOffer, error)
	TakeCardOffer(ctx context.Context, id, by int64, rules storage.CardTradeRules, keep time.Duration, quest storage.CardQuest) (storage.CardTrade, error)
	CallOffCardTrade(ctx context.Context, id, by int64) (bool, error)
	CatalogCardsNamed(ctx context.Context, name string, limit int) ([]storage.Card, error)
	CatalogCards(ctx context.Context, page storage.CatalogPage) ([]storage.Card, bool, error)
	BuyCardTokens(ctx context.Context, userID int64, name string, tokens, price int) (storage.CardOpening, error)
	OpenCardPack(ctx context.Context, userID int64, name string, n int, roll storage.CardRoll, price int, now time.Time, quest storage.CardQuest) (storage.CardOpening, error)
	FuseCard(ctx context.Context, userID, cardID int64, cost []int, quest storage.CardQuest) (stars int, err error)
	ResetCardStars(ctx context.Context, userID, cardID int64, cost []int) (free int, err error)
	OpenEventCards(ctx context.Context, userID int64, name string, n int, ev storage.CardEvent, day storage.CardDay, now time.Time, quest storage.CardQuest) (storage.EventOpening, error)
	CardEventPulls(ctx context.Context, userID int64, key string, cards []int64) (storage.EventPulls, []storage.Card, error)
	SaveArenaTeam(ctx context.Context, userID int64, front [2]int64, back [3]int64, power int) error
	ArenaTeam(ctx context.Context, userID int64) (front [2]int64, back [3]int64, ok bool, err error)
	SaveModeTeam(ctx context.Context, userID int64, mode string, front [2]int64, back [3]int64) error
	ModeTeam(ctx context.Context, userID int64, mode string) (front [2]int64, back [3]int64, ok bool, err error)
	ArenaPlayerOf(ctx context.Context, userID int64, rules storage.ArenaRules) (storage.ArenaPlayer, error)
	ArenaOpponents(ctx context.Context, userID int64, n int) ([]storage.ArenaPlayer, error)
	ArenaCanFight(ctx context.Context, userID int64) (bool, error)
	RecordArenaBattle(ctx context.Context, attacker, defender, seed int64, attackerWon bool, rules storage.ArenaRules, quest storage.CardQuest) (storage.ArenaOutcome, error)
	ArenaBattles(ctx context.Context, userID int64, limit int) ([]storage.ArenaBattle, error)
	ArenaTop(ctx context.Context, limit int) ([]storage.ArenaPlayer, error)
	ArenaPlace(ctx context.Context, userID int64) (place, total int, err error)
	ArenaWeekPlace(ctx context.Context, userID int64, since time.Time) (int, error)
	BuyArenaToken(ctx context.Context, userID int64, name string, price, daily int, day time.Time) (coins, tokens int, err error)
	BuyArenaTicket(ctx context.Context, userID int64, price, count int, rules storage.ArenaRules) (coins, tickets int, next time.Duration, err error)
	TowerPlayerOf(ctx context.Context, userID int64, day time.Time) (storage.TowerPlayer, error)
	RecordTowerFight(ctx context.Context, userID int64, name string, floor int, won bool, rules storage.TowerRules) (storage.TowerOutcome, error)
	TowerTop(ctx context.Context, limit int) ([]storage.TowerRow, error)
	TowerPlace(ctx context.Context, userID int64) (storage.TowerRow, int, int, error)
	BossWeek(ctx context.Context, week time.Time) (int64, error)
	BossPlayerOf(ctx context.Context, userID int64, rules storage.BossRules) (storage.BossPlayer, error)
	RecordBossFight(ctx context.Context, userID int64, damage int64, level int, rules storage.BossRules) (storage.BossOutcome, error)
	BossTop(ctx context.Context, week time.Time, limit int, byTotal bool) ([]storage.BossRow, error)
	BossPlace(ctx context.Context, week time.Time, userID int64, byTotal bool) (storage.BossRow, int, int, error)
	PayBossWeek(ctx context.Context, week time.Time, prizes []storage.ArenaPrize, note func(place int) string) (int, bool, error)
	OpenArenaPack(ctx context.Context, userID int64, name string, n int, roll storage.CardRoll, price int, now time.Time, quest storage.CardQuest) (storage.CardOpening, int, error)
	CardSpares(ctx context.Context, userID int64) (storage.SpareCards, error)
	SalvageCards(ctx context.Context, userID int64, name string, rarity, per int) (copies, materials int, err error)
	OpenMaterialBox(ctx context.Context, userID int64, name string, roll storage.CardRoll, price int, now time.Time, quest storage.CardQuest) (storage.CardOpening, int, error)
	CardQuests(ctx context.Context, userID int64, day time.Time) (map[string]storage.QuestProgress, error)
	ClaimCardQuest(ctx context.Context, userID int64, quest storage.CardQuest, reward int, now time.Time) error
	AnimeRewardsClaimed(ctx context.Context, userID int64) ([]string, error)
	CardInbox(ctx context.Context, userID int64) (boxes, unclaimed int, err error)
	CardBoxes(ctx context.Context, userID int64) (map[string]int, error)
	CardMailbox(ctx context.Context, userID int64, limit int) ([]storage.CardMail, error)
	GiveEventGift(ctx context.Context, key string, m storage.CardMail) (bool, error)
	ClaimCardMail(ctx context.Context, userID int64, name string, id int64) (storage.CardMail, storage.CardOpening, bool, error)
	ClaimAllCardMail(ctx context.Context, userID int64, name string) (storage.CardMail, storage.CardOpening, int, error)
	OpenCardBox(ctx context.Context, userID int64, name, box string, crystals int) (shards, left int, err error)
	OpenAllCardBoxes(ctx context.Context, userID int64, name, box string, draw func() int) (won []int, shards int, err error)
	ClaimAnimeReward(ctx context.Context, userID int64, name, anime string, tokens int) (after int, claimed bool, err error)
}

// Invoices makes links to invoices in Stars, for crystals bought in the app.
type Invoices interface {
	CreateInvoiceLink(ctx context.Context, inv telegram.Invoice) (string, error)
}

// Options configures the Mini App's API.
type Options struct {
	BotToken string
	Store    Store
	// HTTPClient and AniList fill the catalog the first time; nil and ""
	// mean a short-timeout client and AniList's own address.
	HTTPClient *http.Client
	AniList    string
	Logger     *slog.Logger
	Now        func() time.Time
	// Roll draws a rarity; nil draws by the odds.
	Roll func() Rarity
	// Notify tells a player in their private chat of a card given them;
	// nil tells no one.
	Notify func(ctx context.Context, userID int64, text string) error
	// Invoices sells crystals for Stars; nil sells none.
	Invoices Invoices
	// EventRoll draws an event pull's rarity, and EventPick whether its
	// Mythic is one of the event's cards; nil draws by the event's odds.
	EventRoll func() Rarity
	EventPick func() bool
	// BoxRoll draws a box's prize, 0 to n-1; nil is math/rand.
	BoxRoll func(n int) int
	// Unlimited reports a player the game's daily limits do not bind, the
	// bot's owners, as they asked on 2026-11-24; nil binds everyone.
	Unlimited func(userID int64) bool
	// Visits records where players open the app from; nil records nothing.
	Visits *visits.Recorder
}

// unlimited reports whether userID plays without the daily limits.
func (h *handler) unlimited(userID int64) bool {
	return h.Unlimited != nil && h.Unlimited(userID)
}

const (
	// initDataAge is how long the Mini App's init data stays good: a page
	// left open keeps drawing for a day.
	initDataAge  = 24 * time.Hour
	maxBodyBytes = 16 << 10
	topSize      = 20
	// OffersOpen is how many offers a player may have on the market, 0 for
	// as many as they like (the owners lifted the limit of 5 on 2026-11-19),
	// and OfferKeep how long one stays there.
	OffersOpen = 0
	// MarketDaily is how many offers a player may place on the market a day,
	// and how many they may take, from midnight in Tashkent, as the owners
	// asked on 2026-12-07 to ease the load (20 at first, 5 the same day;
	// half the players made at most 4 offers and 2 takes a day before).
	MarketDaily = 5
	OfferKeep   = 7 * 24 * time.Hour
	// marketShown is the most offers the market lists, and catalogShown the
	// most cards a search of the catalog finds; catalogPage is how many of a
	// rarity each page of the card wanted lists.
	marketShown  = 60
	catalogShown = 12
	catalogPage  = 10
)

type handler struct {
	Options
	catalog *Catalog
	// paidWeek is the start, in Unix seconds, of the arena week this
	// instance last saw paid, so that it asks no more until the next.
	paidWeek atomic.Int64
	// paidBossWeek is paidWeek for the boss's weekly prizes.
	paidBossWeek atomic.Int64
	// offered is, by player, the opponents their arena last offered them.
	offered sync.Map
	// cached is the card catalog as last read, its stamp, and when the
	// stamp was last checked: see cardCatalog.
	cacheMu     sync.Mutex
	cached      []storage.Card
	cachedStamp string
	cachedAt    time.Time
}

// catalogKeep is how long a catalog read is used before its stamp is
// checked again. It changes only when cards are added or reworked, and
// reading its 2000 cards whole, on each request and then every five
// minutes, was most of the database's traffic, as the owners saw on
// 2026-11-23 and 2026-11-24.
const catalogKeep = 5 * time.Minute

// ownedCards are the player's cards of rarity (all at -1), as
// Store.OwnedCards gives them, the rarest and most loved first, but read by
// id alone and filled from the cached catalog; a card the catalog read does
// not have yet sends it to Store.OwnedCards.
func (h *handler) ownedCards(ctx context.Context, userID int64, rarity int) ([]storage.OwnedCard, error) {
	catalog, err := h.cardCatalog(ctx)
	if err != nil {
		return nil, err
	}
	copies, err := h.Store.OwnedCopies(ctx, userID)
	if err != nil {
		return nil, err
	}
	at := make(map[int64]int, len(catalog))
	for i, c := range catalog {
		at[c.ID] = i
	}
	owned := make([]storage.OwnedCard, 0, len(copies))
	for _, c := range copies {
		i, ok := at[c.CardID]
		if !ok {
			return h.Store.OwnedCards(ctx, userID, rarity)
		}
		if rarity >= 0 && catalog[i].Rarity != rarity {
			continue
		}
		owned = append(owned, storage.OwnedCard{Card: catalog[i], Count: c.Count, Melted: c.Melted, Stars: c.Stars, Serial: c.Serial, Got: c.Got})
	}
	// the catalog's own order: the rarest, then the most loved, first
	slices.SortStableFunc(owned, func(a, b storage.OwnedCard) int { return at[a.ID] - at[b.ID] })
	return owned, nil
}

// ownedCardsOf are the player's cards of ids, as Store.OwnedCardsOf gives
// them, but read by id alone and filled from the cached catalog, as
// ownedCards; a card the catalog read does not have sends it to the store.
func (h *handler) ownedCardsOf(ctx context.Context, userID int64, ids []int64) ([]storage.OwnedCard, error) {
	catalog, err := h.cardCatalog(ctx)
	if err != nil {
		return nil, err
	}
	copies, err := h.Store.OwnedCopiesOf(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	at := make(map[int64]int, len(catalog))
	for i, c := range catalog {
		at[c.ID] = i
	}
	owned := make([]storage.OwnedCard, 0, len(copies))
	for _, c := range copies {
		i, ok := at[c.CardID]
		if !ok {
			return h.Store.OwnedCardsOf(ctx, userID, ids)
		}
		owned = append(owned, storage.OwnedCard{Card: catalog[i], Count: c.Count, Melted: c.Melted, Stars: c.Stars, Serial: c.Serial, Got: c.Got})
	}
	return owned, nil
}

// catalogByID is the cached catalog by card id, read anew when an offer
// names a card it does not have yet.
func (h *handler) catalogByID(ctx context.Context, offers []storage.CardOffer) (map[int64]storage.Card, error) {
	index := func(catalog []storage.Card) map[int64]storage.Card {
		byID := make(map[int64]storage.Card, len(catalog))
		for _, c := range catalog {
			byID[c.ID] = c
		}
		return byID
	}
	catalog, err := h.cardCatalog(ctx)
	if err != nil {
		return nil, err
	}
	byID := index(catalog)
	for _, o := range offers {
		if _, ok := byID[o.Give.ID]; !ok {
			return index(h.freshCatalog(ctx, catalog)), nil
		}
		if _, ok := byID[o.Want.ID]; !ok {
			return index(h.freshCatalog(ctx, catalog)), nil
		}
	}
	return byID, nil
}

// freshCatalog reads the catalog again and keeps it, or gives stale back
// when it cannot be read.
func (h *handler) freshCatalog(ctx context.Context, stale []storage.Card) []storage.Card {
	stamp, err := h.Store.CardCatalogStamp(ctx)
	if err != nil {
		h.Logger.Warn("could not read the card catalog's stamp again", "error", err)
		return stale
	}
	catalog, err := h.Store.CardCatalog(ctx)
	if err != nil {
		h.Logger.Warn("could not read the card catalog again", "error", err)
		return stale
	}
	h.cacheMu.Lock()
	h.cached, h.cachedStamp, h.cachedAt = catalog, stamp, time.Now()
	h.cacheMu.Unlock()
	return catalog
}

// cardCatalog is the card catalog. Once every catalogKeep only its stamp
// is read, and the catalog itself only when the stamp changed, so that a
// card reworked in the database shows within catalogKeep.
func (h *handler) cardCatalog(ctx context.Context) ([]storage.Card, error) {
	h.cacheMu.Lock()
	defer h.cacheMu.Unlock()
	if h.cached != nil && time.Since(h.cachedAt) < catalogKeep {
		return h.cached, nil
	}
	stamp, err := h.Store.CardCatalogStamp(ctx)
	if err != nil {
		return nil, err
	}
	if h.cached != nil && stamp == h.cachedStamp {
		h.cachedAt = time.Now()
		return h.cached, nil
	}
	catalog, err := h.Store.CardCatalog(ctx)
	if err != nil {
		return nil, err
	}
	h.cached, h.cachedStamp, h.cachedAt = catalog, stamp, time.Now()
	return catalog, nil
}

// shownCatalog is the card catalog as the app shows it: without the cards
// of events not shown yet (unrevealed).
func (h *handler) shownCatalog(ctx context.Context) ([]storage.Card, error) {
	catalog, err := h.cardCatalog(ctx)
	if err != nil {
		return nil, err
	}
	return shownCards(catalog, h.Now()), nil
}

// shownCards are cards without those unrevealed at now.
func shownCards(cards []storage.Card, now time.Time) []storage.Card {
	return slices.DeleteFunc(slices.Clone(cards), func(c storage.Card) bool { return unrevealed(c.ID, now) })
}

// NewHandler serves the Kartalar Mini App: "state" is the catalog, with
// the names and pictures of only the cards the player holds, their points
// and their tokens; "open" opens one card or Batch; "top" is the table.
// Each request is the player's by the init data Telegram signs.
func NewHandler(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Roll == nil {
		opts.Roll = RollRandom
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &handler{Options: opts, catalog: &Catalog{Store: opts.Store, Client: opts.HTTPClient, AniList: opts.AniList, Logger: opts.Logger}}
}

type request struct {
	InitData string `json:"init_data"`
	Action   string `json:"action"`
	// Known is the mark of the catalog the page keeps (blanksMark), or "".
	Known string `json:"known"`
	// Query is the name searched for, for "catalog"; Card is the card
	// offered, for "offer", or raised, for "fuse".
	Query string `json:"query"`
	Card  int64  `json:"card"`
	// Want is the card wanted for Card, for "offer"; Offer is the offer
	// taken or called off, for "take" and "unoffer".
	Want  int64 `json:"want"`
	Offer int64 `json:"offer"`
	// Rarity and Offset page "catalog" through the cards of one rarity, but
	// Card; without Rarity it searches the whole catalog by Query. Rarity is
	// also the spare copies "salvage_do" breaks.
	Rarity *int `json:"rarity"`
	Offset int  `json:"offset"`
	// Count is how many cards "open" opens: 1, Batch or BigBatch, or "event_open" of
	// the event Event names, by its key; for "poll_vote" it is the choice in
	// the poll Event names; for "arena_shop" it is how many tickets to buy,
	// 1 to ArenaTickets.
	Count int    `json:"count"`
	Event string `json:"event"`
	// Shown is the opponents the arena shows now, for "arena": a refresh
	// offers others while there are.
	Shown []int64 `json:"shown"`
	// Item is what "buy" buys, of ShopItems, "arena_shop" of
	// ArenaShopItems, "material_box" of MaterialBoxes, or "invoice" sells,
	// of CrystalPacks.
	Item string `json:"item"`
	// Front and Back are the cards of the team "arena_team" saves, two and
	// three; Opponent is the player "arena_attack" attacks.
	Front    []int64 `json:"front"`
	Back     []int64 `json:"back"`
	Opponent int64   `json:"opponent"`
	// Quest is the daily quest "quest_claim" claims.
	Quest string `json:"quest"`
	// Mode is whose team "arena_team" saves: "" or "arena" for the arena,
	// "boss" or "tower" for theirs.
	Mode string `json:"mode"`
}

type failure struct {
	status int
	code   string
}

var (
	errMethod      = failure{http.StatusMethodNotAllowed, "method"}
	errBadRequest  = failure{http.StatusBadRequest, "bad_request"}
	errForged      = failure{http.StatusUnauthorized, "forged"}
	errStale       = failure{http.StatusUnauthorized, "stale"}
	errUnavailable = failure{http.StatusBadGateway, "unavailable"}
)

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	result, known, fail := h.serve(r)
	if fail != (failure{}) {
		w.WriteHeader(fail.status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": fail.code})
		return
	}
	writeJSON(w, r, withoutBlanks(result, known))
}

// gzipFrom is the size from which an answer is sent compressed: the state,
// with the whole catalog, is some 110 KB, on every opening.
const gzipFrom = 2 << 10

// writeJSON sends v, compressed when it is large and the phone takes gzip.
func writeJSON(w http.ResponseWriter, r *http.Request, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Vary", "Accept-Encoding")
	if len(body) < gzipFrom || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		_, _ = w.Write(body)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	z, _ := gzip.NewWriterLevel(w, gzip.BestSpeed) // the level is a valid one
	_, _ = z.Write(body)
	_ = z.Close()
}

// serve answers the request, and gives the catalog's mark the page sent.
func (h *handler) serve(r *http.Request) (any, string, failure) {
	if r.Method != http.MethodPost {
		return nil, "", errMethod
	}
	var req request
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes)).Decode(&req); err != nil {
		return nil, "", errBadRequest
	}
	result, fail := h.act(r, req)
	return result, req.Known, fail
}

// blanksMark marks the catalog as the state's blank cards show it, so that
// a page that keeps them asks for them once, not on every opening.
func blanksMark(catalog []storage.Card) string {
	sum := fnv.New64a()
	for _, c := range catalog {
		fmt.Fprintln(sum, c.ID, c.Rarity, c.Collection, storage.CardLimited(c.ID))
	}
	return strconv.FormatUint(sum.Sum64(), 36)
}

// withoutBlanks is a state, or an answer that brings one, with only the
// cards held when the page knows the rest by their mark: the catalog's
// 110 KB was a seventh of all that the bot sent, too much for a free host
// that gives 5 GB a month.
func withoutBlanks(result any, known string) any {
	answer, ok := result.(map[string]any)
	if !ok || known == "" {
		return result
	}
	if state, ok := answer["state"]; ok {
		answer["state"] = withoutBlanks(state, known)
	}
	views, ok := answer["cards"].([]cardView)
	if !ok || answer["blanks"] != known {
		return result
	}
	held := make([]cardView, 0, len(views))
	for _, v := range views {
		if v.Count > 0 {
			held = append(held, v)
		}
	}
	answer["cards"], answer["held_only"] = held, true
	return answer
}

func (h *handler) act(r *http.Request, req request) (any, failure) {
	opened, err := miniapp.Validate(req.InitData, h.BotToken, h.Now(), initDataAge)
	switch {
	case errors.Is(err, miniapp.ErrStale):
		return nil, errStale
	case err != nil:
		return nil, errForged
	}
	ctx := r.Context()
	// How long each action takes: the request log has only the one address.
	defer func(start time.Time) {
		h.Logger.Info("card request", "action", req.Action, "count", req.Count, "ms", time.Since(start).Milliseconds())
	}(time.Now())
	switch req.Action {
	case "state":
		h.Visits.See(ctx, opened.User.ID, r)
		h.Visits.SeeName(ctx, opened.User.ID, opened.User.Name())
		return h.state(ctx, opened.User)
	case "events":
		return h.events(ctx, opened.User)
	case "event_open":
		return h.eventOpen(ctx, opened.User, req.Event, req.Count)
	case "shop":
		return map[string]any{"items": ShopItems, "packs": CrystalPacks, "stars": h.Invoices != nil}, failure{}
	case "buy":
		return h.buy(ctx, opened.User, req.Item)
	case "invoice":
		return h.invoice(ctx, opened.User, req.Item)
	case "open":
		return h.open(ctx, opened.User, req.Count)
	case "top":
		return h.top(ctx, opened.User)
	case "tower_top":
		return h.towerTop(ctx, opened.User)
	case "market":
		return h.market(ctx, opened.User)
	case "catalog":
		if req.Rarity != nil {
			return h.catalogPage(ctx, storage.CatalogPage{Rarity: *req.Rarity, Name: req.Query, Except: req.Card, Offset: req.Offset, Limit: catalogPage})
		}
		return h.catalogSearch(ctx, req.Query)
	case "animes":
		return h.animes(ctx, opened.User)
	case "anime_claim":
		return h.animeClaim(ctx, opened.User, req.Query)
	case "inbox":
		res, fail := h.inbox(ctx, opened.User)
		return withPage(res, fail, "salvage", func() (any, failure) { return h.salvageView(ctx, opened.User) })
	case "poll_vote":
		return h.pollVote(ctx, opened.User, req.Event, req.Count)
	case "mail_claim":
		return h.mailClaim(ctx, opened.User, req.Offer)
	case "mail_claim_all":
		return h.mailClaimAll(ctx, opened.User)
	case "box_open":
		return h.boxOpen(ctx, opened.User, req.Item)
	case "box_open_all":
		return h.boxOpenAll(ctx, opened.User, req.Item)
	case "offer":
		return h.offer(ctx, opened.User, req.Card, req.Want)
	case "take":
		return h.take(ctx, opened.User, req.Offer)
	case "unoffer":
		return h.unoffer(ctx, opened.User, req.Offer)
	case "reset_stars":
		return h.resetStars(ctx, opened.User, req.Card)
	case "fuse":
		return h.fuse(ctx, opened.User, req.Card)
	case "arena":
		h.payArenaWeek(ctx)
		return h.arenaView(ctx, opened.User, req.Shown)
	case "arena_team":
		return h.arenaTeam(ctx, opened.User, req.Mode, req.Front, req.Back)
	case "arena_attack":
		h.payArenaWeek(ctx)
		res, fail := h.arenaAttack(ctx, opened.User, req.Opponent)
		return withPage(res, fail, "page", func() (any, failure) { return h.arenaView(ctx, opened.User, nil) })
	case "tower":
		return h.towerView(ctx, opened.User)
	case "tower_fight":
		res, fail := h.towerFight(ctx, opened.User)
		return withPage(res, fail, "page", func() (any, failure) { return h.towerView(ctx, opened.User) })
	case "boss":
		h.payBossWeek(ctx)
		return h.bossView(ctx, opened.User)
	case "boss_fight":
		h.payBossWeek(ctx)
		res, fail := h.bossFight(ctx, opened.User)
		return withPage(res, fail, "page", func() (any, failure) { return h.bossView(ctx, opened.User) })
	case "boss_top":
		h.payBossWeek(ctx)
		return h.bossTop(ctx, opened.User, req.Query == "total")
	case "arena_shop":
		return h.arenaShop(ctx, opened.User, req.Item, req.Count)
	case "salvage":
		return h.salvageView(ctx, opened.User)
	case "salvage_do":
		res, fail := h.salvage(ctx, opened.User, req.Rarity)
		return withPage(res, fail, "state", func() (any, failure) { return h.state(ctx, opened.User) })
	case "material_box":
		return h.materialBoxOpen(ctx, opened.User, req.Item)
	case "quests":
		return h.quests(ctx, opened.User)
	case "quest_claim":
		return h.claimQuest(ctx, opened.User, req.Quest)
	}
	return nil, errBadRequest
}

// withPage adds to an action's answer, under key, the page it changed, so
// that the mini app need not ask for that page again: one request where
// there were two (2026-12-09). A page that cannot be read leaves the answer
// as it was, and the app asks for the page itself.
func withPage(result any, fail failure, key string, page func() (any, failure)) (any, failure) {
	if fail != (failure{}) {
		return result, fail
	}
	view, pageFail := page()
	if pageFail != (failure{}) {
		return result, fail
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return result, fail
	}
	out := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&out); err != nil {
		return result, fail
	}
	out[key] = view
	return out, fail
}

// cardView is a card as the page shows it; one not held is only its
// rarity, so that the page holds no secret to peek at.
type cardView struct {
	ID     int64  `json:"id"`
	Rarity int    `json:"rarity"`
	Set    string `json:"set"`
	Name   string `json:"name,omitempty"`
	Anime  string `json:"anime,omitempty"`
	// Franchise is the anime a card counts as, seasons and sequels as one
	// (the anime list only).
	Franchise string `json:"franchise,omitempty"`
	Image     string `json:"image,omitempty"`
	Attack    int    `json:"attack,omitempty"`
	Health    int    `json:"health,omitempty"`
	Value     int    `json:"value,omitempty"`
	Count     int    `json:"count"`
	// Limited is a card that is never traded.
	Limited bool `json:"limited,omitempty"`
	// EventOnly is a card only an event gives, which no anime's collection
	// needs.
	EventOnly bool `json:"event_only,omitempty"`
	// Stars are a card held's, which raise its Attack and Health; Free are
	// its copies beyond the one kept and those used up, Fuse the free copies
	// its next star needs (0 at the most stars), and NextAttack and
	// NextHealth its numbers then.
	Stars      int `json:"stars,omitempty"`
	Free       int `json:"free,omitempty"`
	Fuse       int `json:"fuse,omitempty"`
	NextAttack int `json:"next_attack,omitempty"`
	NextHealth int `json:"next_health,omitempty"`
	// Serial is a limited card's number for its holder, which holder of it
	// they are; 0 for others.
	Serial int `json:"serial,omitempty"`
	// Got is when a card held was first got, in seconds since 1970, by
	// which the page puts the newest first on its tier's shelf.
	Got int64 `json:"got,omitempty"`
	// Class and Skill are a card's role picked by hand (roles), so
	// that the page shows it as the arena fights it; empty for the others,
	// which the page works out as arena.FighterOf does.
	Class string `json:"class,omitempty"`
	Skill string `json:"skill,omitempty"`
	// Kit is a Mythic's own Passive and Ultimate, in place of Skill.
	Kit *kitView `json:"kit,omitempty"`
	// Stats are its battle stats in the arena and the tower.
	Stats *statsView `json:"stats,omitempty"`
}

func (h *handler) held(c storage.Card, count int) cardView {
	v := cardView{ID: c.ID, Rarity: c.Rarity, Set: c.Collection, Name: c.Name, Anime: c.Anime, Image: c.ImageURL, Attack: c.Attack, Health: c.Health, Value: c.Value, Count: count, Limited: storage.CardLimited(c.ID), EventOnly: storage.CardClosed(c)}
	v.Class, v.Skill = roleNames(c.ID, c.Rarity)
	v.Kit = kitViewOf(c.ID, c.Rarity)
	v.Stats = statsViewOf(fighterOf(c.ID, c.Name, c.Rarity, 1, c.Attack, c.Health))
	return v
}

// owned is a card the player holds, with its stars and what fusing it
// next costs and gives.
func (h *handler) owned(o storage.OwnedCard) cardView {
	v := h.held(o.Card, o.Count)
	v.Stars = min(max(o.Stars, 1), MaxStars)
	v.Free = max(o.Count-1-o.Melted, 0)
	v.Serial, v.Got = o.Serial, o.Got
	v.Attack, v.Health = Boosted(o.Card, v.Stars)
	if v.Stars < MaxStars {
		v.Fuse = FuseCost[v.Stars]
		v.NextAttack, v.NextHealth = Boosted(o.Card, v.Stars+1)
	}
	v.Stats = statsViewOf(fighterOf(o.ID, o.Name, o.Rarity, v.Stars, v.Attack, v.Health))
	return v
}

func (h *handler) state(ctx context.Context, user miniapp.User) (any, failure) {
	if err := h.catalog.Ensure(ctx); err != nil {
		h.Logger.Error("could not fill the card catalog", "error", err)
		return nil, errUnavailable
	}
	catalog, err := h.cardCatalog(ctx)
	if err != nil {
		h.Logger.Error("could not read the card catalog", "error", err)
		return nil, errUnavailable
	}
	now := h.Now()
	var (
		owned            []storage.OwnedCard
		given            int
		player           storage.CardPlayer
		shards           int
		done, ready      int
		boxes, unclaimed int
		poll             map[string]any
	)
	// The reads wait for nothing of each other's, so they go side by side:
	// one after another the opening took 2.5 s, as the owners saw it go
	// slowly. Each step's time is logged.
	err = h.sideBySide("card state", []step{
		{"cards", func() (err error) {
			owned, err = h.ownedCards(ctx, user.ID, -1)
			return err
		}},
		// Opening the app gives the day's tokens, so that the page shows
		// them: the player is read once they are given.
		{"player", func() (err error) {
			if given, err = h.Store.GiveDayTokens(ctx, user.ID, name(user), Today(now)); err != nil {
				return err
			}
			player, _, err = h.Store.CardPlayerOf(ctx, user.ID)
			return err
		}},
		{"shards", func() (err error) {
			shards, err = h.Store.CardWallet(ctx, user.ID)
			return err
		}},
		{"quests", func() (err error) {
			_, done, ready, err = h.questList(ctx, user.ID, now)
			return err
		}},
		// The event's gift goes into the bag before the bag is counted.
		{"inbox", func() (err error) {
			h.giveEventGifts(ctx, user, now)
			boxes, unclaimed, err = h.Store.CardInbox(ctx, user.ID)
			return err
		}},
		{"poll", func() error {
			var err error
			if poll, err = h.pollView(ctx, user.ID, now); err != nil {
				h.Logger.Error("could not tally a poll", "user_id", user.ID, "error", err)
			}
			return nil
		}},
	})
	if err != nil {
		h.Logger.Error("could not read the card state", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	byID := make(map[int64]storage.OwnedCard, len(owned))
	for _, o := range owned {
		byID[o.ID] = o
	}
	views := make([]cardView, len(catalog))
	for i, c := range catalog {
		if o, ok := byID[c.ID]; ok && o.Count > 0 {
			o.Card = c
			views[i] = h.owned(o)
		} else {
			views[i] = cardView{ID: c.ID, Rarity: c.Rarity, Set: c.Collection, Limited: storage.CardLimited(c.ID)}
		}
	}
	return map[string]any{
		"poll":  poll,
		"cards": views, "blanks": blanksMark(catalog), "points": player.Points, "held": len(owned),
		"tokens": Tokens(player, now), "given": given, "per_day": PerDay, "card_cost": CardCost, "batch": Batch, "big_batch": BigBatch,
		"next_token_in": Today(now).Next().Sub(now).Milliseconds(),
		"pity":          pityView(player.SinceLegendary, player.SinceMythic),
		"shards":        shards,
		"quests":        map[string]any{"done": done, "ready": ready, "total": len(Quests(now)), "reset_in": questsResetIn(now)},
		"inbox":         map[string]any{"boxes": boxes, "mail": unclaimed},
	}, failure{}
}

// step is a named part of a request's reading.
type step struct {
	name string
	run  func() error
}

// sideBySide runs the steps at once and logs, as what, how long each took;
// its error is the first to fail, named.
func (h *handler) sideBySide(what string, steps []step) error {
	var group errgroup.Group
	took := make([]int64, len(steps))
	for i, s := range steps {
		group.Go(func() error {
			start := time.Now()
			err := s.run()
			took[i] = time.Since(start).Milliseconds()
			if err != nil {
				return fmt.Errorf("%s: %w", s.name, err)
			}
			return nil
		})
	}
	err := group.Wait()
	times := make([]any, 0, 2*len(steps))
	for i, s := range steps {
		times = append(times, s.name+"_ms", took[i])
	}
	h.Logger.Info(what, times...)
	return err
}

// open opens 1, Batch or BigBatch cards, each for a token or, with none left, for
// CardCost crystals; with too few of both it says what the player has.
func (h *handler) open(ctx context.Context, user miniapp.User, n int) (any, failure) {
	if n != 1 && n != Batch && n != BigBatch {
		return nil, errBadRequest
	}
	if err := h.catalog.Ensure(ctx); err != nil {
		h.Logger.Error("could not fill the card catalog", "error", err)
		return nil, errUnavailable
	}
	now := h.Now()
	opened, err := h.Store.OpenCards(ctx, user.ID, name(user), n, WithPity(h.Roll), CardCost, Today(now), now, questOf(QuestOpen, now))
	var few *storage.CardFundsError
	switch {
	case errors.As(err, &few):
		return map[string]any{"short": few.Need - few.Shards, "tokens": few.Tokens, "shards": few.Shards}, failure{}
	case err != nil:
		h.Logger.Error("could not open cards", "user_id", user.ID, "count", n, "error", err)
		return nil, errUnavailable
	}
	drawn := make([]map[string]any, len(opened.Draws))
	for i, d := range opened.Draws {
		drawn[i] = map[string]any{"card": h.held(d.Card, d.Count), "new": d.New, "serial": d.Serial, "sure": d.Guaranteed}
	}
	last := opened.Draws[len(opened.Draws)-1]
	return map[string]any{
		"drawn": drawn, "points": opened.Points, "tokens": opened.Tokens, "shards": opened.Shards, "given": opened.Given,
		"pity": pityView(last.SinceLegendary, last.SinceMythic),
	}, failure{}
}

// appLanguage is "uz", "ru" or "en" for a Telegram language code, as the
// bot answers in.
func appLanguage(code string) string {
	code, _, _ = strings.Cut(strings.ToLower(code), "-")
	switch code {
	case "", "uz":
		return "uz"
	case "ru", "uk", "be", "kk", "ky", "tg":
		return "ru"
	}
	return "en"
}

func (h *handler) top(ctx context.Context, user miniapp.User) (any, failure) {
	top, err := h.Store.CardTop(ctx, topSize)
	if err != nil {
		h.Logger.Error("could not read the card table", "error", err)
		return nil, errUnavailable
	}
	rows := make([]map[string]any, len(top))
	for i, p := range top {
		rows[i] = map[string]any{"name": p.Name, "points": p.Points, "cards": p.Cards, "me": p.UserID == user.ID}
	}
	me, place, total, err := h.Store.CardPlace(ctx, user.ID)
	if err != nil {
		h.Logger.Error("could not read a card place", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	mine := map[string]any{"place": place, "total": total, "name": me.Name, "points": me.Points, "cards": me.Cards}
	return map[string]any{"top": rows, "me": mine}, failure{}
}

// towerTop is the tower's table: the players highest in it, and the
// player's own place.
func (h *handler) towerTop(ctx context.Context, user miniapp.User) (any, failure) {
	top, err := h.Store.TowerTop(ctx, topSize)
	if err != nil {
		h.Logger.Error("could not read the tower table", "error", err)
		return nil, errUnavailable
	}
	rows := make([]map[string]any, len(top))
	for i, r := range top {
		rows[i] = map[string]any{"name": r.Name, "floor": r.Floor, "me": r.UserID == user.ID}
	}
	me, place, total, err := h.Store.TowerPlace(ctx, user.ID)
	if err != nil {
		h.Logger.Error("could not read a tower place", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	return map[string]any{"top": rows, "me": map[string]any{"place": place, "total": total, "name": me.Name, "floor": me.Floor}}, failure{}
}

// name is how the player is named on the table: their first name, else
// their username.
func name(user miniapp.User) string {
	if first := strings.TrimSpace(user.FirstName); first != "" {
		return first
	}
	return user.Username
}

// nameMarks are what Telegram's formatting would read in a name as a mark.
var nameMarks = strings.NewReplacer("*", "", "`", "", "[", "(", "]", ")")

func marketRules(userID int64, now time.Time) storage.CardMarketRules {
	return storage.CardMarketRules{Open: OffersOpen, Keep: OfferKeep, Now: now, Daily: marketDaily(userID), Since: dayStart(now)}
}

// marketFree are the players MarketDaily does not bind: @yuzareha, as the
// owner asked on 2027-01-01.
var marketFree = map[int64]bool{8378520213: true}

// marketDaily is the player's MarketDaily, 0 for as many as they like.
func marketDaily(userID int64) int {
	if marketFree[userID] {
		return 0
	}
	return MarketDaily
}

// dayStart is the midnight in Location that began now's day.
func dayStart(now time.Time) time.Time {
	local := now.In(Location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, Location)
}

// offerView is an offer on the market as the page shows it.
type offerView struct {
	ID   int64    `json:"id"`
	Who  string   `json:"who"`
	Give cardView `json:"give"`
	Want cardView `json:"want"`
	Can  bool     `json:"can"`
	// Starred is an offer the player cannot take as their copy of the card
	// it wants is raised above ★1, and so never traded.
	Starred bool `json:"starred,omitempty"`
	Mine    bool `json:"mine"`
}

// market is the offers open: the player's own, which they may call off, and
// the others', each saying whether the player holds the card it wants.
func (h *handler) market(ctx context.Context, user miniapp.User) (any, failure) {
	offers, err := h.Store.CardMarket(ctx, user.ID, marketRules(user.ID, h.Now()), marketShown)
	if err != nil {
		h.Logger.Error("could not read the card market", "error", err)
		return nil, errUnavailable
	}
	byID, err := h.catalogByID(ctx, offers)
	if err != nil {
		h.Logger.Error("could not read the card catalog", "error", err)
		return nil, errUnavailable
	}
	views := make([]offerView, 0, len(offers))
	for _, o := range offers {
		give, okGive := byID[o.Give.ID]
		want, okWant := byID[o.Want.ID]
		if !okGive || !okWant {
			continue
		}
		views = append(views, offerView{ID: o.ID, Who: o.FromName, Give: h.held(give, 0), Want: h.held(want, 0), Can: o.Can, Starred: o.Starred, Mine: o.Mine})
	}
	return map[string]any{"offers": views, "open_limit": OffersOpen}, failure{}
}

// animes is the whole catalog with every card's name, picture and anime as
// players know it, so that a player may look through each anime's cards,
// held or not, with the animes whose collection reward they took and the
// reward's rule.
func (h *handler) animes(ctx context.Context, user miniapp.User) (any, failure) {
	if err := h.catalog.Ensure(ctx); err != nil {
		h.Logger.Error("could not fill the card catalog", "error", err)
		return nil, errUnavailable
	}
	catalog, err := h.shownCatalog(ctx)
	if err != nil {
		h.Logger.Error("could not read the card catalog", "error", err)
		return nil, errUnavailable
	}
	views := make([]cardView, 0, len(catalog))
	for _, c := range catalog {
		if storage.CardArchived(c.ID) {
			continue
		}
		v := h.held(c, 0)
		v.Franchise = Franchise(c.Anime)
		views = append(views, v)
	}
	claimed, err := h.Store.AnimeRewardsClaimed(ctx, user.ID)
	if err != nil {
		h.Logger.Error("could not read a player's anime rewards", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	return map[string]any{
		"cards": views, "claimed": claimed, "reward": map[string]int{"tokens": AnimeRewardTokens, "least": AnimeRewardLeast},
	}, failure{}
}

// catalogSearch finds the cards of the catalog by name, for the card a
// player wants: a name searched for is shown, held or not.
func (h *handler) catalogSearch(ctx context.Context, query string) (any, failure) {
	if strings.TrimSpace(query) == "" {
		return map[string]any{"cards": []cardView{}}, failure{}
	}
	found, err := h.Store.CatalogCardsNamed(ctx, query, catalogShown)
	if err != nil {
		h.Logger.Error("could not search the card catalog", "error", err)
		return nil, errUnavailable
	}
	found = shownCards(found, h.Now())
	views := make([]cardView, len(found))
	for i, c := range found {
		views[i] = h.held(c, 0)
	}
	return map[string]any{"cards": views}, failure{}
}

// catalogPage is a page of the cards of one rarity a player may want for
// theirs, and whether another page follows.
func (h *handler) catalogPage(ctx context.Context, page storage.CatalogPage) (any, failure) {
	if page.Rarity < 0 || page.Rarity >= len(Rarities) || page.Offset < 0 {
		return nil, errBadRequest
	}
	found, more, err := h.Store.CatalogCards(ctx, page)
	if err != nil {
		h.Logger.Error("could not read a catalog page", "error", err)
		return nil, errUnavailable
	}
	found = shownCards(found, h.Now())
	views := make([]cardView, len(found))
	for i, c := range found {
		views[i] = h.held(c, 0)
	}
	return map[string]any{"cards": views, "more": more}, failure{}
}

// offer puts the player's card up on the market for the card they want. An
// offer refused says why: "not_held", "limit", "same", "uneven" or
// "limited" or "fused".
func (h *handler) offer(ctx context.Context, user miniapp.User, give, want int64) (any, failure) {
	switch {
	case give == 0 || want == 0:
		return nil, errBadRequest
	case give == want:
		return map[string]any{"refused": "same"}, failure{}
	}
	_, err := h.Store.OfferCard(ctx, user.ID, give, want, marketRules(user.ID, h.Now()))
	var many *storage.CardOffersError
	var daily *storage.CardDailyError
	switch {
	case errors.Is(err, storage.ErrCardNotHeld):
		return map[string]any{"refused": "not_held"}, failure{}
	case errors.Is(err, storage.ErrCardTradeUneven):
		return map[string]any{"refused": "uneven"}, failure{}
	case errors.Is(err, storage.ErrCardLimited):
		return map[string]any{"refused": "limited"}, failure{}
	case errors.Is(err, storage.ErrCardFused):
		return map[string]any{"refused": "fused"}, failure{}
	case errors.As(err, &many):
		return map[string]any{"refused": "limit", "limit": many.Limit}, failure{}
	case errors.As(err, &daily):
		return map[string]any{"refused": "daily", "limit": daily.Limit}, failure{}
	case err != nil:
		h.Logger.Error("could not offer a card", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	return h.market(ctx, user)
}

// take takes an offer: its player and this one each give the other their
// card, and its player is told. An offer refused says why: "over",
// "gone", "not_held", "own", "uneven", "limited" or "fused".
func (h *handler) take(ctx context.Context, user miniapp.User, id int64) (any, failure) {
	if id == 0 {
		return nil, errBadRequest
	}
	now := h.Now()
	rules := storage.CardTradeRules{Now: now, Daily: marketDaily(user.ID), Since: dayStart(now)}
	trade, err := h.Store.TakeCardOffer(ctx, id, user.ID, rules, OfferKeep, questOf(QuestMarket, now))
	var daily *storage.CardDailyError
	switch {
	case errors.As(err, &daily):
		return map[string]any{"refused": "daily", "limit": daily.Limit}, failure{}
	case errors.Is(err, storage.ErrCardTradeOver):
		return map[string]any{"refused": "over"}, failure{}
	case errors.Is(err, storage.ErrCardOfferGone):
		return map[string]any{"refused": "gone"}, failure{}
	case errors.Is(err, storage.ErrCardOfferOwn):
		return map[string]any{"refused": "own"}, failure{}
	case errors.Is(err, storage.ErrCardNotHeld):
		return map[string]any{"refused": "not_held"}, failure{}
	case errors.Is(err, storage.ErrCardTradeUneven):
		return map[string]any{"refused": "uneven"}, failure{}
	case errors.Is(err, storage.ErrCardLimited):
		return map[string]any{"refused": "limited"}, failure{}
	case errors.Is(err, storage.ErrCardFused):
		return map[string]any{"refused": "fused"}, failure{}
	case err != nil:
		h.Logger.Error("could not take a card offer", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	if h.Notify != nil {
		text := strings.NewReplacer("{who}", nameMarks.Replace(name(user)), "{got}", nameMarks.Replace(trade.Take.Name), "{gave}", nameMarks.Replace(trade.Give.Name)).
			Replace(takenTexts[appLanguage(user.Language)])
		if err := h.Notify(ctx, trade.From, text); err != nil {
			h.Logger.Info("could not tell a player of a trade", "user_id", trade.From, "error", err)
		}
	}
	state, fail := h.state(ctx, user)
	if fail != (failure{}) {
		return nil, fail
	}
	result := state.(map[string]any)
	result["got"] = h.held(trade.Give, 1)
	return result, failure{}
}

// resetStars takes the player's card back to ★1 for free, its stars' copies
// free again, and gives the state with "reset", its free copies now. A reset
// refused says why: "not_fused" or "not_held".
func (h *handler) resetStars(ctx context.Context, user miniapp.User, cardID int64) (any, failure) {
	if cardID == 0 {
		return nil, errBadRequest
	}
	free, err := h.Store.ResetCardStars(ctx, user.ID, cardID, FuseCost[:])
	switch {
	case errors.Is(err, storage.ErrCardNotFused):
		return map[string]any{"refused": "not_fused"}, failure{}
	case errors.Is(err, storage.ErrCardNotHeld):
		return map[string]any{"refused": "not_held"}, failure{}
	case err != nil:
		h.Logger.Error("could not reset a card's stars", "user_id", user.ID, "card_id", cardID, "error", err)
		return nil, errUnavailable
	}
	state, fail := h.state(ctx, user)
	if fail != (failure{}) {
		return nil, fail
	}
	result := state.(map[string]any)
	result["reset"] = free
	return result, failure{}
}

// fuse raises the player's card one star with its free copies, and gives
// the state with "fused", its stars now. A fusion refused says why: "max",
// "few" or "not_held".
func (h *handler) fuse(ctx context.Context, user miniapp.User, cardID int64) (any, failure) {
	if cardID == 0 {
		return nil, errBadRequest
	}
	stars, err := h.Store.FuseCard(ctx, user.ID, cardID, FuseCost[:], questOf(QuestFuse, h.Now()))
	switch {
	case errors.Is(err, storage.ErrCardMaxStars):
		return map[string]any{"refused": "max"}, failure{}
	case errors.Is(err, storage.ErrCardFewCopies):
		return map[string]any{"refused": "few"}, failure{}
	case errors.Is(err, storage.ErrCardNotHeld):
		return map[string]any{"refused": "not_held"}, failure{}
	case err != nil:
		h.Logger.Error("could not fuse a card", "user_id", user.ID, "card_id", cardID, "error", err)
		return nil, errUnavailable
	}
	state, fail := h.state(ctx, user)
	if fail != (failure{}) {
		return nil, fail
	}
	result := state.(map[string]any)
	result["fused"] = stars
	return result, failure{}
}

// unoffer calls off the player's own offer.
func (h *handler) unoffer(ctx context.Context, user miniapp.User, id int64) (any, failure) {
	if _, err := h.Store.CallOffCardTrade(ctx, id, user.ID); err != nil {
		h.Logger.Error("could not call off a card offer", "user_id", user.ID, "error", err)
		return nil, errUnavailable
	}
	return h.market(ctx, user)
}

var takenTexts = map[string]string{
	"uz": "🔄 {who} taklifingizni qabul qildi: siz **{got}** oldingiz, **{gave}** berdingiz.\nKolleksiyangiz: /card",
	"ru": "🔄 {who} принял ваше предложение: вы получили **{got}** и отдали **{gave}**.\nВаша коллекция: /card",
	"en": "🔄 {who} took your offer: you got **{got}** and gave **{gave}**.\nYour collection: /card",
}

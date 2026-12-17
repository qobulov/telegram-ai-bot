package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"telegram-ai-bot/internal/cards"
	"telegram-ai-bot/internal/config"
	"telegram-ai-bot/internal/farosat"
	"telegram-ai-bot/internal/game"
	"telegram-ai-bot/internal/geoip"
	"telegram-ai-bot/internal/kassa"
	"telegram-ai-bot/internal/mafia"
	"telegram-ai-bot/internal/miniapp"
	"telegram-ai-bot/internal/raid"
	"telegram-ai-bot/internal/showcase"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/visits"
)

// The pages WEBAPP_URL serves, from public/: the group dashboard Mini App,
// the games, the Kartalar Mini App and Kassa, the cash book.
const (
	statsPath = "/stats/"
	// mePath is the profile page: anyone's own Telegram profile and phone,
	// and for the owners everyone who opened the bot's apps.
	mePath = "/me/"
	// peoplePath is the owners' page of everyone who opened the bot's
	// apps, which only their /me answer links.
	peoplePath = "/people/"
	gamePath   = "/game/"
	cardsPath  = "/kartalar/"
	kassaPath  = "/kassa/"
	// globePath is the After Hours globe: "I love you" in 189 languages,
	// each on its country.
	globePath = "/globe/"
	// farosatPath is the Farosat Mini App: a member's galaxies and the
	// shop where farosat is bought with Stars.
	farosatPath = "/farosat/"
)

// farosatPage is the Farosat Mini App's page, "" when WEBAPP_URL is not set.
func farosatPage(cfg config.Config) string {
	if cfg.WebAppURL == "" {
		return ""
	}
	return cfg.WebAppURL + farosatPath
}

// NewFarosat builds the Farosat Mini App's API: a member's farosat in a
// group, the galaxies it opens and the invoices for its packs.
func NewFarosat(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Endpoint, error) {
	return onOwnStore(ctx, cfg, logger, NewFarosatOn)
}

// NewFarosatOn is NewFarosat on a store the caller keeps open.
func NewFarosatOn(ctx context.Context, cfg config.Config, store *storage.Store, logger *slog.Logger) (*Endpoint, error) {
	if cfg.WebAppURL == "" {
		return nil, errNoPages
	}
	if err := store.CheckSchema(ctx); err != nil {
		return nil, err
	}
	client := telegram.NewClient(telegram.Options{Token: cfg.TelegramToken, BaseURL: cfg.TelegramAPIURL, Logger: logger})
	handler := farosat.NewHandler(farosat.Options{BotToken: cfg.TelegramToken, Store: store, Invoices: client, Visits: newVisits(store, logger), Logger: logger})
	return &Endpoint{Handler: handler, Close: leaveStore}, nil
}

// kassaPage is the Kassa Mini App's page, "" when WEBAPP_URL is not set.
func globePage(cfg config.Config) string {
	if cfg.WebAppURL == "" {
		return ""
	}
	return cfg.WebAppURL + globePath
}

func kassaPage(cfg config.Config) string {
	if cfg.WebAppURL == "" {
		return ""
	}
	return cfg.WebAppURL + kassaPath
}

// NewKassa builds the Kassa Mini App's API: each user's cash book, kept in
// the database.
func NewKassa(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Endpoint, error) {
	return onOwnStore(ctx, cfg, logger, NewKassaOn)
}

// NewKassaOn is NewKassa on a store the caller keeps open.
func NewKassaOn(ctx context.Context, cfg config.Config, store *storage.Store, logger *slog.Logger) (*Endpoint, error) {
	if cfg.WebAppURL == "" {
		return nil, errNoPages
	}
	if err := store.CheckSchema(ctx); err != nil {
		return nil, err
	}
	handler := kassa.NewHandler(kassa.Options{BotToken: cfg.TelegramToken, Store: store, Sessions: newGame(cfg), Visits: newVisits(store, logger), Logger: logger})
	return &Endpoint{Handler: handler, Close: leaveStore}, nil
}

// cardsPage is the Kartalar Mini App's page, "" when WEBAPP_URL is not set.
func cardsPage(cfg config.Config) string {
	if cfg.WebAppURL == "" {
		return ""
	}
	return cfg.WebAppURL + cardsPath
}

// NewCards builds the Kartalar Mini App's API: the player's collection,
// draws and the table, kept in the database.
func NewCards(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Endpoint, error) {
	return onOwnStore(ctx, cfg, logger, NewCardsOn)
}

// NewCardsOn is NewCards on a store the caller keeps open.
func NewCardsOn(ctx context.Context, cfg config.Config, store *storage.Store, logger *slog.Logger) (*Endpoint, error) {
	if cfg.WebAppURL == "" {
		return nil, errNoPages
	}
	if err := store.CheckSchema(ctx); err != nil {
		return nil, err
	}
	client := telegram.NewClient(telegram.Options{Token: cfg.TelegramToken, BaseURL: cfg.TelegramAPIURL, Logger: logger})
	notify := func(ctx context.Context, userID int64, text string) error {
		_, err := client.SendMessage(ctx, telegram.Outgoing{ChatID: userID, Text: text})
		return err
	}
	handler := cards.NewHandler(cards.Options{BotToken: cfg.TelegramToken, Store: store, Logger: logger, Notify: notify, Invoices: client,
		Unlimited: func(userID int64) bool { return cfg.OwnerIDs[userID] }, Visits: newVisits(store, logger)})
	return &Endpoint{Handler: handler, Close: leaveStore}, nil
}

// mePage is the profile page, "" when WEBAPP_URL is not set.
func mePage(cfg config.Config) string {
	if cfg.WebAppURL == "" {
		return ""
	}
	return cfg.WebAppURL + mePath
}

// peoplePage is the owners' people page, "" when WEBAPP_URL is not set.
func peoplePage(cfg config.Config) string {
	if cfg.WebAppURL == "" {
		return ""
	}
	return cfg.WebAppURL + peoplePath
}

// statsPage is the dashboard's page, "" when WEBAPP_URL is not set.
func statsPage(cfg config.Config) string {
	if cfg.WebAppURL == "" {
		return ""
	}
	return cfg.WebAppURL + statsPath
}

// newGame is the game whose page WEBAPP_URL serves, nil when it is not set.
func newGame(cfg config.Config) *game.Game {
	if cfg.WebAppURL == "" {
		return nil
	}
	return game.New(cfg.TelegramToken, cfg.WebAppURL+gamePath, nil)
}

// MenuAppSetter sets what the private chats' menu button opens.
type MenuAppSetter interface {
	SetChatMenuCommands(ctx context.Context, chatID int64) error
	SetMenuCommands(ctx context.Context) error
}

// SetMenuApp puts every private chat's menu button to the commands, the
// owners' too: their dashboard button is gone, as the owners asked on
// 2026-11-21 (/stats still opens the dashboard). It logs a failure.
func SetMenuApp(ctx context.Context, setter MenuAppSetter, cfg config.Config, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, commandsTimeout)
	defer cancel()
	if err := setter.SetMenuCommands(ctx); err != nil {
		logger.Warn("could not put the menu button back to the commands", "error", err)
	}
	for ownerID := range cfg.OwnerIDs {
		if err := setter.SetChatMenuCommands(ctx, ownerID); err != nil {
			logger.Warn("could not put an owner's menu button back to the commands", "user_id", ownerID, "error", err)
		}
	}
}

// Endpoint is one of the pages' API functions.
type Endpoint struct {
	Handler http.Handler
	// Close releases what the endpoint holds. Built on a store it was
	// given, it holds nothing to release: the store is its caller's.
	Close func()
}

// leaveStore is the Close of what is built on a store it was given. A
// serverless instance gives every handler it builds its one store, and
// closes a handler a minute after the owners' settings replace it, while
// the new one still uses the store.
func leaveStore() {}

// onOwnStore builds a page's endpoint on a store of its own, which the
// endpoint's Close closes. Without WEBAPP_URL it refuses before it
// connects.
func onOwnStore(ctx context.Context, cfg config.Config, logger *slog.Logger, build func(context.Context, config.Config, *storage.Store, *slog.Logger) (*Endpoint, error)) (*Endpoint, error) {
	if cfg.WebAppURL == "" {
		return nil, errNoPages
	}
	store, err := storage.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	endpoint, err := build(ctx, cfg, store, logger)
	if err != nil {
		store.Close()
		return nil, err
	}
	endpoint.Close = closeBoth(endpoint.Close, store.Close)
	return endpoint, nil
}

// closeBoth closes first, then second.
func closeBoth(first, second func()) func() {
	return func() {
		first()
		second()
	}
}

// errNoPages is why the pages' functions do not start without WEBAPP_URL:
// nothing would open them.
var errNoPages = errors.New("WEBAPP_URL is required for the dashboard and the game")

// NewStats builds the dashboard's API: it checks the schema and asks
// Telegram who the bot is, whose own messages are not counted.
func NewStats(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Endpoint, error) {
	return onOwnStore(ctx, cfg, logger, NewStatsOn)
}

// NewStatsOn is NewStats on a store the caller keeps open.
func NewStatsOn(ctx context.Context, cfg config.Config, store *storage.Store, logger *slog.Logger) (*Endpoint, error) {
	if cfg.WebAppURL == "" {
		return nil, errNoPages
	}
	if err := store.CheckSchema(ctx); err != nil {
		return nil, err
	}
	bot, err := Connect(ctx, cfg, logger)
	if err != nil {
		return nil, err
	}
	handler, err := miniapp.NewHandler(miniapp.Options{
		BotToken: cfg.TelegramToken,
		BotID:    bot.User.ID,
		Store:    store,
		Telegram: bot.Client,
		Owners:   cfg.OwnerIDs,
		Location: cfg.Location,
		Visits:   newVisits(store, logger),
		Logger:   logger,
	})
	if err != nil {
		return nil, err
	}
	return &Endpoint{Handler: handler, Close: leaveStore}, nil
}

// NewMe builds the profile page's API.
func NewMe(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Endpoint, error) {
	return onOwnStore(ctx, cfg, logger, NewMeOn)
}

// NewMeOn is NewMe on a store the caller keeps open.
func NewMeOn(ctx context.Context, cfg config.Config, store *storage.Store, logger *slog.Logger) (*Endpoint, error) {
	if cfg.WebAppURL == "" {
		return nil, errNoPages
	}
	if err := store.CheckSchema(ctx); err != nil {
		return nil, err
	}
	bot, err := Connect(ctx, cfg, logger)
	if err != nil {
		return nil, err
	}
	showcaseOnce.Do(func() {
		refresher := showcase.Refresher{Store: store, Reader: bot.Client, Now: time.Now, Logger: logger}
		go refresher.Keep(context.Background(), showcaseEvery)
	})
	handler, err := miniapp.NewMeHandler(miniapp.MeOptions{
		BotToken: cfg.TelegramToken,
		Store:    store,
		Telegram: bot.Client,
		Avatars:  bot.Client,
		Emojis:   bot.Client,
		Ratings:  store,
		Owners:   cfg.OwnerIDs,
		Visits:   newVisits(store, logger),
		Logger:   logger,
	})
	if err != nil {
		return nil, err
	}
	return &Endpoint{Handler: handler, Close: leaveStore}, nil
}

// NewGame builds the games' API: Telegram keeps each game message's
// scores, and the database each player's in each game and chat.
func NewGame(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Endpoint, error) {
	return onOwnStore(ctx, cfg, logger, NewGameOn)
}

// NewGameOn is NewGame on a store the caller keeps open.
func NewGameOn(ctx context.Context, cfg config.Config, store *storage.Store, logger *slog.Logger) (*Endpoint, error) {
	if newGame(cfg) == nil {
		return nil, errNoPages
	}
	if err := store.CheckSchema(ctx); err != nil {
		return nil, err
	}
	return &Endpoint{Handler: gameHandler(cfg, store, logger), Close: leaveStore}, nil
}

// gameHandler is the games' API for the pages WEBAPP_URL serves, recording
// the plays, and where players open the games from, in store.
func gameHandler(cfg config.Config, store *storage.Store, logger *slog.Logger) http.Handler {
	client := telegram.NewClient(telegram.Options{Token: cfg.TelegramToken, BaseURL: cfg.TelegramAPIURL, Logger: logger})
	return newGame(cfg).Handler(client, store, newVisits(store, logger), logger)
}

// NewRaid builds Dev jangi's API: it keeps the bosses and heroes in the
// database, opens its page with the sessions the game's Play presses get,
// and sets scores and tells groups of their kills through Telegram.
func NewRaid(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Endpoint, error) {
	return onOwnStore(ctx, cfg, logger, NewRaidOn)
}

// NewRaidOn is NewRaid on a store the caller keeps open.
func NewRaidOn(ctx context.Context, cfg config.Config, store *storage.Store, logger *slog.Logger) (*Endpoint, error) {
	sessions := newGame(cfg)
	if sessions == nil {
		return nil, errNoPages
	}
	if err := store.CheckSchema(ctx); err != nil {
		return nil, err
	}
	client := telegram.NewClient(telegram.Options{Token: cfg.TelegramToken, BaseURL: cfg.TelegramAPIURL, Logger: logger})
	handler := raid.NewHandler(raid.Options{Sessions: sessions, Store: store, Telegram: client, Visits: newVisits(store, logger), Logger: logger})
	return &Endpoint{Handler: handler, Close: leaveStore}, nil
}

// NewMafia builds Mafia's API: it keeps each group's game in the database,
// opens its page with the sessions the game's Play presses get, tells the
// group how the game goes and pays the winners in Dev jangi's coins.
func NewMafia(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Endpoint, error) {
	return onOwnStore(ctx, cfg, logger, NewMafiaOn)
}

// NewMafiaOn is NewMafia on a store the caller keeps open.
func NewMafiaOn(ctx context.Context, cfg config.Config, store *storage.Store, logger *slog.Logger) (*Endpoint, error) {
	sessions := newGame(cfg)
	if sessions == nil {
		return nil, errNoPages
	}
	if err := store.CheckSchema(ctx); err != nil {
		return nil, err
	}
	client := telegram.NewClient(telegram.Options{Token: cfg.TelegramToken, BaseURL: cfg.TelegramAPIURL, Logger: logger})
	handler := mafia.NewHandler(mafia.Options{Sessions: sessions, Store: store, Telegram: client, Visits: newVisits(store, logger), Logger: logger})
	return &Endpoint{Handler: handler, Close: leaveStore}, nil
}

// newVisits records, into store, where users open the app it is given to
// from, every app of the process sharing one locator; nil, recording
// nothing, without a store.
func newVisits(store *storage.Store, logger *slog.Logger) *visits.Recorder {
	if store == nil {
		return nil
	}
	locator := sharedLocator(logger)
	backfillOnce.Do(func() { go backfill(store, locator, logger) })
	return visits.New(store, locator.Lookup, logger)
}

var backfillOnce sync.Once

// showcaseOnce starts reading everyone's profiles for the ratings, a round
// every showcaseEvery, once a process serves the profile page: 50 a round
// reads some 1 300 people in a little over two hours, and each again a day
// later.
var showcaseOnce sync.Once

const showcaseEvery = 5 * time.Minute

// backfill locates, once the IP databases are in, the addresses recorded
// before they were: a restart downloads them again, and visits in the
// meantime are kept with only their network.
func backfill(store *storage.Store, locator *geoip.Locator, logger *slog.Logger) {
	<-locator.Loaded()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	n, err := visits.Backfill(ctx, store, locator.Lookup)
	if err != nil {
		logger.Error("could not locate kept addresses", "error", err)
		return
	}
	logger.Info("kept addresses located", "located", n)
}

var (
	locatorOnce sync.Once
	locator     *geoip.Locator
)

// sharedLocator fetches the IP databases into the temporary directory in
// the background, once a process: about 70 MB that the image does not
// carry. Until they are in, or if they never come, users' addresses are
// recorded without where they are.
func sharedLocator(logger *slog.Logger) *geoip.Locator {
	locatorOnce.Do(func() {
		dir := filepath.Join(os.TempDir(), "geoip")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			logger.Error("could not make the IP databases' directory", "error", err)
		}
		locator = geoip.Load(context.Background(), &http.Client{Timeout: 5 * time.Minute}, dir, time.Now(), logger)
	})
	return locator
}

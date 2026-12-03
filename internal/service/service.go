// Package service turns Telegram updates into replies. It decides which
// updates to accept, limits how fast users and groups may send, runs
// commands, and hands ordinary messages to the agent.
package service

import (
	"cmp"
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"telegram-ai-bot/internal/agent"
	"telegram-ai-bot/internal/ai"
	"telegram-ai-bot/internal/cards"
	"telegram-ai-bot/internal/config"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

const (
	noticeQueueSize = 64
	// backgroundTranscriptions bounds voice messages transcribed at once
	// for the group log while polling.
	backgroundTranscriptions = 2
	sendTimeout              = 15 * time.Second
	muteLookupTimeout        = 5 * time.Second
)

// Sender delivers messages and returns the ID Telegram gave them.
type Sender interface {
	SendMessage(ctx context.Context, msg telegram.Outgoing) (messageID int64, err error)
	SendPhoto(ctx context.Context, photo telegram.Photo) (messageID int64, err error)
	SendMediaGroup(ctx context.Context, album telegram.Album) (messageID int64, err error)
}

// Replier answers a user's message.
type Replier interface {
	Reply(ctx context.Context, req agent.Request) (agent.Answer, error)
}

// Members answers whether a user administers a group.
type Members interface {
	IsGroupAdmin(ctx context.Context, chatID, userID int64) (bool, error)
	// GroupCreator is the user ID of whoever created a group, 0 when
	// Telegram does not say.
	GroupCreator(ctx context.Context, chatID int64) (int64, error)
	// AdminRights says whether a user administers a group and the admin
	// rights Telegram gives them there, by their Bot API names.
	AdminRights(ctx context.Context, chatID, userID int64) (admin bool, rights []string, err error)
}

// Muter stores whether the bot is muted in a chat.
type Muter interface {
	SetMuted(ctx context.Context, chatID int64, muted bool, by int64) error
}

// MuteStore looks up whether the bot is muted in a chat. It is used where
// the mute state cannot be kept in memory between updates.
type MuteStore interface {
	IsMuted(ctx context.Context, chatID int64) (bool, error)
}

// BotReplyQuota counts replies to other bots per chat.
type BotReplyQuota interface {
	ReserveBotReply(ctx context.Context, chatID, botID int64, since time.Time, limit int) (bool, error)
}

// Recorder stores the Telegram message ID of an answer after it was sent.
type Recorder interface {
	SetSentMessageID(ctx context.Context, answerID, telegramMessageID int64) error
}

// GroupReplyQuota counts the bot's answers to people in groups. It has to
// live outside the process: on serverless hosting each update may run in a
// different instance, and a count kept in memory would limit nothing.
type GroupReplyQuota interface {
	ReserveGroupReply(ctx context.Context, q storage.ReplyQuota) (id int64, granted bool, err error)
	ReleaseGroupReply(ctx context.Context, id int64) error
}

// OwnerPresence finds the member of a group known by a username.
type OwnerPresence interface {
	AuthorByUsername(ctx context.Context, chatID int64, username string) (int64, error)
}

// ActiveCounter counts the people seen writing in a group lately.
type ActiveCounter interface {
	ActiveMembers(ctx context.Context, chatID int64, since time.Time) (int, error)
}

// ButtonAnswerer answers a button press and replaces the message it was
// under.
type ButtonAnswerer interface {
	AnswerCallbackQuery(ctx context.Context, id, text string, alert bool) error
	EditMessageText(ctx context.Context, chatID, messageID int64, text string) error
	EditMessageMenu(ctx context.Context, chatID, messageID int64, text string, buttons [][]telegram.Button) error
}

// ChannelMembers tells whether a user has joined a channel.
type ChannelMembers interface {
	ChannelMember(ctx context.Context, channel string, userID int64) (telegram.ChatMember, error)
}

// SkipLog records a message addressed to the bot that it did not answer.
type SkipLog interface {
	NoteSkip(ctx context.Context, skip storage.Skip) error
}

// PrivateQuota counts the answers each user gets in private chats in a day.
// Like GroupReplyQuota it lives in the database, which every instance shares.
type PrivateQuota interface {
	ReservePrivateMessage(ctx context.Context, q storage.DailyQuota) (id int64, allowed, notify bool, err error)
	ReleasePrivateMessage(ctx context.Context, id int64) error
}

// Reactor sets the bot's emoji reaction on a message.
type Reactor interface {
	SetMessageReaction(ctx context.Context, chatID, messageID int64, emoji string) error
}

// ChatActor shows a status, such as "typing", in a chat, in the forum topic
// threadID unless it is 0.
type ChatActor interface {
	SendChatAction(ctx context.Context, chatID, threadID int64, action string) error
}

// AnswerLog tells whom a message of the bot's answered, from the stored
// conversations.
type AnswerLog interface {
	AnsweredAuthor(ctx context.Context, chatID, botMessageID int64) (storage.Author, error)
}

// RuleBook keeps the owners' standing rules, among them whom not to answer.
// They live apart from the conversation, so /mute leaves them.
type RuleBook interface {
	GroupRules(ctx context.Context, chatID int64) ([]storage.GroupRule, error)
	SetGroupRule(ctx context.Context, r storage.GroupRule) (int64, error)
	RemoveIgnore(ctx context.Context, chatID, userID int64) (bool, error)
}

// Options configures a Service. A field may be left nil when its comment
// says what nil, or leaving it unset, does; lists may be empty. The other
// fields are required.
type Options struct {
	Sender   Sender
	Replier  Replier
	Recorder Recorder
	Members  Members
	Muter    Muter
	Media    Media
	// Transcriber turns voice messages into text; nil means the bot cannot
	// listen to them.
	Transcriber Transcriber
	// ChatLog stores the groups' messages; nil turns the log off.
	ChatLog ChatLog
	// Groups records the bot being added to or removed from groups; nil
	// ignores those updates.
	Groups GroupRegistry
	// Profiles holds what each person asked to be remembered about talking
	// to them; nil holds nothing.
	Profiles ProfileBook
	// Places tells roughly where each person is, from where they last
	// opened one of the bot's apps or games, for the weather and local
	// questions; nil tells nothing. It never holds their address.
	Places PlaceBook
	// Devices tells what device each person last opened one of the bot's
	// apps or games on: its model and system; nil tells nothing.
	Devices DeviceBook
	// Exchanges reads a person's talks with the bot in other chats, and
	// MemberCount how many members a group has: together they let a chat
	// that only the person and the bot can read recall those talks.
	Exchanges   ExchangeBook
	MemberCount MemberCounter
	// Bots counts the other bots a group has, which MemberCount includes.
	Bots BotTally
	// MinGroupMembers is the smallest group whose members are answered as a
	// group's; a smaller one only as PrivateChats allows. 0 is no minimum.
	MinGroupMembers int
	// MinActiveMembers is how many people must have written in a group
	// within ActiveWindow, as ActiveCounter counts, for the bot to answer
	// there; in a quieter group only owners are answered. 0 answers any.
	MinActiveMembers int
	ActiveWindow     time.Duration
	ActiveCounter    ActiveCounter
	// Roster keeps the members seen in each group; nil keeps none.
	Roster MemberBook
	// Invites keeps who brought whom into each group, for /invites; nil
	// keeps none.
	Invites InviteBook
	// Showcase keeps what members show on their Telegram profiles, read
	// with ProfileReader, for /oqsoqollar, /burjlar and /sovgalar; a nil
	// Showcase turns them off, a nil ProfileReader shows only what is kept.
	Showcase      ShowcaseBook
	ProfileReader ProfileReader
	// Words counts the words members write, for /words; nil turns it off.
	Words WordBook
	// Teams keeps the groups' MLBB team lobbies, for /teams; nil turns it
	// off.
	Teams TeamLobbyBook
	// Ranks keeps the moderators' ranks, 1 to 5; nil turns them off.
	Ranks RankBook
	// BanList lists those the bot banned, for /banlist; nil turns it off.
	BanList BanList
	// BanVotes keeps the groups' votes to ban a member, for /voteban; nil
	// turns it off.
	BanVotes BanVoteBook
	// Crystals keeps crystals bought for Stars in the cards app; nil sells
	// none. Extras keeps reputation and a group's settings; nil turns them
	// off.
	Crystals CrystalBook
	// Mail sends the owners' /gift to the cards app's mailbox; nil turns
	// /gift off.
	Mail CardMailer
	// BoxRoll draws a diamond box's prize (0 to n-1); nil is math/rand.
	BoxRoll func(n int) int
	Extras  GroupExtras
	// Farosat keeps the farosat game; nil leaves /farosat and /top out.
	Farosat FarosatStore
	// Reports keeps the members' reports, and WarnList their warnings, for
	// /reports and /warns; nil turns each off.
	Reports  ReportBook
	WarnList WarnList
	// MemberLinks and LinkMaker give each member their own invite link,
	// /mylink; nil turns it off.
	MemberLinks MemberLinks
	LinkMaker   LinkMaker
	Logger      *slog.Logger
	// Model is the model name shown by /model.
	Model string
	// Workers is how many messages are processed at once.
	Workers int
	// QueueSize is how many updates may wait for each worker.
	QueueSize     int
	RatePerMinute int
	MaxInputChars int
	// TurnTimeout bounds the handling of one update, excluding sending the reply.
	TurnTimeout time.Duration
	// IsAdmin reports the bot's own administrators (ADMIN_USER_IDS).
	IsAdmin       func(userID int64) bool
	AdminCommands map[string]bool

	// Bot is the bot's own account; group messages are matched against it.
	Bot Identity
	// DisplayName is the character's name.
	DisplayName string
	// The ways of addressing the bot in a group that it reacts to.
	MentionTrigger  bool
	ReplyTrigger    bool
	WakeWordTrigger bool
	// WakeWords are the names the bot answers to, in lower case.
	WakeWords []string
	// AmbientMessages is how many of a group's recent messages are given to
	// the model with a question. Zero turns the group log off.
	AmbientMessages int
	// Location is the time zone of the times shown to the model: the turn
	// header's date and the group log's times. Nil is UTC.
	Location *time.Location
	// Now is the clock of the turn header and of the log's window; nil is
	// time.Now.
	Now func() time.Time
	// BotRights tells the turn header which admin rights the bot holds in a
	// group; nil leaves them unknown.
	BotRights BotRightsSource
	// AllowedBots are other bots answered in groups, lower case; "*" means
	// any bot. BotReplies counts those replies, at most BotRepliesPer10Min
	// per chat.
	AllowedBots        []string
	BotReplies         BotReplyQuota
	BotRepliesPer10Min int
	// OwnerUsernames are the bot owners' Telegram usernames, lower case,
	// without @. Owners' messages are marked for the model and owners may
	// manage the bot in any group.
	OwnerUsernames []string
	// OwnerIDs, when not empty, replace OwnerUsernames in deciding who is an
	// owner: only these Telegram user IDs are owners.
	OwnerIDs map[int64]bool
	// MutedChats are the groups where the bot starts muted.
	MutedChats []int64
	// MuteStore, when set, is asked about a group's mute state every time
	// instead of the copy kept in memory. Serverless deployments need this:
	// each request may run in a different instance, so memory cannot be
	// trusted to know about a /mute handled elsewhere.
	MuteStore MuteStore
	// GroupReplies counts answers to people in groups: at most
	// GroupRatePerMinute per group in a minute, across all its members, and
	// MemberRepliesPer10Min to one member in 10 minutes. Nil does not limit.
	GroupReplies          GroupReplyQuota
	GroupRatePerMinute    int
	MemberRepliesPer10Min int
	// Skips records the messages addressed to the bot that it did not
	// answer, and why. Nil records nothing.
	Skips SkipLog
	// AILimits counts each chat's replies lost to the AI's credits or quota
	// running out, so that it is told only a few times. Nil counts in this
	// process alone.
	AILimits AILimitLog
	// Failures counts each chat's replies lost to an error, a timeout or
	// an overloaded model, so that it is told with a joke only a few times.
	// Nil counts in this process alone.
	Failures FailureLog
	// PrivateQuota counts the answers each user gets in private chats: at
	// most PrivateDailyLimit a day, from midnight in Location. Owners are not
	// counted. Nil, or a limit of 0, does not limit.
	PrivateQuota      PrivateQuota
	PrivateDailyLimit int
	// Payments and Premium sell premium in private chats, PremiumPrice
	// Telegram Stars for PremiumDays days of PremiumDailyLimit answers a
	// day; see premium.go. With either nil, or a price of 0, none is sold,
	// though premium bought before still counts while Premium is set.
	Payments Payments
	Premium  PremiumBook
	// Cards keeps Kartalar, the anime card collection, which /card opens
	// in its Mini App, whose catalog comes from AniList at CardsAPI, empty for
	// AniList's own address. Nil turns it off.
	Cards    CardBook
	CardsAPI string
	// CardsURL is the page of Kartalar's Mini App, which /card and its
	// buttons open; "" for none.
	CardsURL string
	// FarosatURL is the page of the Farosat Mini App, its galaxies and shop,
	// opened from under /farosat and /topfarosat; "" leaves its button out.
	FarosatURL string
	// KassaURL is the page of Kassa, the cash book Mini App, which /kassa
	// opens; "" for none.
	KassaURL          string
	PremiumPrice      int
	PremiumDays       int
	PremiumDailyLimit int
	// PrivateChats is whom private chats are answered for: "off" nobody,
	// "owners" the owners only; anything else, everyone.
	PrivateChats string
	// RequiredChannels, when set, are the channels a member must have
	// joined, as Channels tells, to be answered in a private chat; owners
	// need not.
	RequiredChannels []string
	Channels         ChannelMembers
	// Buttons answers presses of the check button under the notice to
	// join the required channels; without it the button is a link that
	// sends "/start check".
	Buttons ButtonAnswerer
	// OwnerPresence finds an owner's username among a group's members, to
	// tell the model whom it may tag there; nil tags no owner.
	OwnerPresence OwnerPresence
	// QuickAnswers answers a private chat's small talk and common questions
	// without the model; see faq.go.
	QuickAnswers bool
	// OwnerMenu is the command menu an owner sees in a group, with the
	// commands only owners have, which MenuSetter sets the first time they
	// write there; with either missing owners see the admins' menu.
	OwnerMenu  []telegram.BotCommand
	MenuSetter MenuSetter
	// RankMenu is the menu of a moderator of rank in a group whose creator
	// set overrides, which MenuSetter sets when they are given a rank and
	// when they write there; nil leaves them the members' menu.
	RankMenu func(rank int, overrides map[string]int) []telegram.BotCommand
	// AdminMenu is the menu a group's admins see there, from the rights the
	// bot holds in it, which AdminMenuSetter sets when the bot's membership
	// changes and, once a day, when someone writes there; with either nil
	// they see the menu for every group's admins.
	AdminMenu       func(rights []string) []telegram.BotCommand
	AdminMenuSetter AdminMenuSetter
	// Settings keeps the owners' settings over the environment's, which
	// CheckSetting checks before they are saved and Getenv reads; with
	// Settings nil, /set and /settings do nothing.
	Settings     SettingsBook
	CheckSetting func(setting config.Setting, value string) error
	Getenv       func(name string) string
	// Reactor sets emoji reactions, the bot's answer to applause and the
	// model's when it reacts instead of writing; nil means it never reacts.
	Reactor Reactor
	// ChatActor shows "typing" while the model works on an answer; nil
	// shows nothing.
	ChatActor ChatActor
	// Rules keeps the owners' standing rules and the ignore list; nil means
	// there are none, and /ignore and /unignore are unknown commands.
	Rules RuleBook
	// Strikes, AdminList and Restrictor run the swear guard an owner may
	// turn on in a group; with any of them nil it never acts.
	Strikes    SwearStrikes
	AdminList  AdminLister
	Restrictor Restrictor
	// Guards and GroupModerator run the spam, link and picture guards an
	// owner may turn on in a group; with either nil they never act.
	Guards         Guards
	GroupModerator GroupModerator
	// PictureJudge is the model asked whether a picture is nude when
	// Sightengine cannot say; nil leaves such a picture unjudged.
	// PictureVerdicts keeps every picture's verdict for good; nil keeps
	// them for verdictMemory, in this instance only.
	PictureJudge    PictureJudge
	PictureVerdicts PictureVerdicts
	// VoiceTranscripts keeps each voice message's transcript by its file;
	// nil transcribes it every time it is read.
	VoiceTranscripts VoiceTranscripts
	// Judge is the model asked whom a message the guard caught is aimed at.
	Judge InsultJudge
	// Sworn tells whether the swear guard caught a message already, so that
	// editing it is no second swear; nil counts every edit that swears.
	Sworn SwearRecord
	// Joins keeps the requests to join a group that wait for their button,
	// and JoinGate answers them; with either nil, or Buttons nil, join
	// requests are left to the groups' admins. See joins.go.
	Joins    JoinBook
	JoinGate JoinGate
	// Boosts keeps the boosts given to groups, each thanked for once; nil
	// thanks for none.
	Boosts BoostBook
	// Stickers picks the sticker the model asked for, StickerSender sends
	// it, and StickerImporter brings packs in for /import_stickers; with any
	// nil, no sticker is sent or imported.
	Stickers        StickerPicker
	StickerSender   StickerSender
	StickerImporter StickerImporter
	// GIFs finds the GIF the model asked for, AnimationSender sends it and
	// MediaSlots spaces it with the stickers; with any nil, a GIF becomes a
	// sticker of the same category.
	GIFs            GIFSearcher
	AnimationSender AnimationSender
	MediaSlots      MediaSlots
	// PraiseGIFs are the bot's own GIFs a praise of it is answered with,
	// [gif praised]; none falls back to a search.
	PraiseGIFs []string
	// AudioSender sends the sounds a tool found, such as a song's preview;
	// nil sends none.
	// ClipSender sends the clips the guard answers a swear at the bot with;
	// without it the first swear is left to the model.
	ClipSender  ClipSender
	AudioSender AudioSender
	// Files sends the files a tool made, such as a document; nil sends
	// none, and the answer's text goes alone.
	Files FileSender
	// Tools runs the model's tools for the private keyboard's buttons that
	// need no model; nil leaves every button to the model.
	Tools ToolRunner
	// Inline answers inline queries, "@bot words" typed in any chat; nil
	// leaves them unanswered.
	Inline InlineAnswerer
	// Answers tells whom one of the bot's answers in a group answered, so
	// that "don't answer him", replying to it, means that member; nil means
	// it is never known.
	Answers AnswerLog
	// MaxGroupReplyChars is the longest answer posted in a group, in UTF-16
	// code units as Telegram counts them.
	MaxGroupReplyChars int
	// StatsURL is the page of the group dashboard Mini App, which /stats
	// opens; "" makes /stats an unknown command. See webapp.go.
	StatsURL string
	// MeURL is the profile page Mini App, which /me opens in a private
	// chat; "" makes /me an unknown command.
	MeURL string
	// PeopleURL is the owners' page of everyone who opened the bot's apps,
	// which /me offers the owners alone.
	PeopleURL string
	// Game makes the page the game's Play button opens, and GameTable sends
	// the game for /woodcutter, /boss and /mafia and answers the press;
	// with either nil there is no game.
	Game      GameLinks
	GameTable GameTable

	// MaxMediaBytes is the largest file downloaded for the model to see.
	MaxMediaBytes int64
	// MaxVoiceSeconds is the longest voice message passed on.
	MaxVoiceSeconds int
	// AudioInput is true when the model provider can hear voice messages.
	AudioInput bool
	// FootballEnabled is true when the model has the football tool; /help
	// offers football results only then.
	FootballEnabled bool

	// Business keeps the owners' Telegram Business accounts, and
	// BusinessLookup asks Telegram about one the bot has no record of; with
	// Business nil, business updates are ignored and /business is unknown.
	// BusinessDailyLimit is how many answers each customer of a business
	// account gets in a day, from midnight in Location; 0 does not limit.
	// See business.go.
	Business           BusinessBook
	BusinessLookup     BusinessLookup
	BusinessDailyLimit int
}

// Service processes updates on a fixed pool of workers.
//
// Each private chat, and each group, is always served by the same worker.
// That gives three things at once: the messages of one conversation are
// handled one at a time and in order, the number of concurrent turns never
// exceeds Workers, and no goroutine is started per update. When a worker's
// queue is full, new updates for it are refused with a "busy" reply instead
// of piling up.
//
// In groups only messages addressed to the bot are queued. The others are
// at most remembered briefly, in memory, as context for the next answer.
type Service struct {
	// cardsCatalog fills Kartalar's catalog, made once by cardCatalog.
	cardsOnce    sync.Once
	cardsCatalog *cards.Catalog

	opts        Options
	aiLimits    AILimitLog
	failures    FailureLog
	userLimiter *limiter
	ambient     *ambient
	queues      []chan incoming
	notices     chan incoming
	closing     atomic.Bool
	workers     sync.WaitGroup
	// background tracks voice messages being transcribed for the group log
	// while polling; transcribing bounds how many run at once.
	background   sync.WaitGroup
	transcribing chan struct{}
	// inlines bounds the inline queries answered at once while polling.
	inlines  chan struct{}
	notifier sync.WaitGroup

	mutedMu sync.RWMutex
	muted   map[int64]bool
	// mutes and members remember what the database said lately; see
	// recently.go.
	mutes   *recently[int64, bool]
	members *recently[memberKey, memberName]
	// subscribers are users lately found in the required channel.
	subscribers *recently[int64, bool]
	// actives are groups' counts of active members, lately read, and
	// ownersHere the owners lately found in each group.
	actives *recently[int64, int]
	// settings are groups' own settings, lately read.
	settings *recently[int64, map[string]string]
	// ownerMenus are the groups and owners whose menu was set lately.
	ownerMenus *recently[[2]int64, bool]
	// rankMenus are the groups' members whose rank was lately read for
	// their menu, with that rank.
	rankMenus *recently[[2]int64, int]
	// adminMenus are the groups whose admins' menu was set lately.
	adminMenus *recently[int64, bool]
	ownersHere *recently[int64, []string]
	// creators are the groups' creators, by group, for limits they are
	// spared.
	creators *recently[int64, int64]
	// aiChats keeps whether each group may talk with the model, and
	// aiOffTold the groups lately told they may not.
	aiChats   *recently[int64, bool]
	aiOffTold *recently[int64, bool]
	// answeredAbout are the members' messages the bot's answers in
	// groups replied about, by group and answer, for orders replying to
	// the answer.
	answeredAbout *recently[[2]int64, *telegram.Message]
	// guardSets are the guards on in each group, and spamVerdicts,
	// linkVerdicts and pictureVerdicts what the outside services lately
	// said; see protect.go.
	guardSets    *recently[int64, guardSet]
	spamVerdicts *recently[int64, verdict]
	linkVerdicts *recently[string, verdict]
	// pictureVerdicts are keyed by a file's unique ID.
	pictureVerdicts *recently[string, verdict]
	// premiumNudges are the senders past the day's limit reminded of
	// /premium within the last premiumNudgeEvery.
	premiumNudges *recently[int64, bool]
	// resting are the outside services lately failed, by name, which are
	// not asked again for a while.
	resting *recently[string, bool]

	// typingInterval is how often "typing" is shown again while a turn
	// runs: typingRefresh, shortened by tests; typingDelay is how long a
	// turn runs before it is first shown: typingWait, zero in tests.
	typingInterval time.Duration
	typingDelay    time.Duration
	// inlineDeadline bounds the work before an inline answer:
	// inlineDeadline, shortened by tests.
	inlineDeadline time.Duration
	// joinSweep is when this instance last declined late join requests, in
	// Unix seconds.
	joinSweep atomic.Int64
}

// incoming is an accepted update, reduced to what handling it needs.
type incoming struct {
	updateID int64
	msg      *telegram.Message
	// scope is the conversation: the user's own in a private chat, the
	// group's shared one in a group.
	scope storage.Scope
	// userID is who sent the message, in private chats and groups alike.
	userID int64
	// fromBot is true for a message from another bot.
	fromBot bool
	group   bool
	// trigger is how a group message addressed the bot.
	trigger trigger
	// text is the user's text, trimmed, without the part addressing the bot.
	text string
	// described is text with the message's media described in front of it,
	// a voice message's transcript included. Filled in by process in a
	// group, and by ask in a private chat.
	described string
	// groupReply is the answer taken from the group's quota for this
	// message, to give back if the turn answers nothing; 0 when none was.
	groupReply int64
	// aiOff marks a group message where the model may not be asked.
	aiOff bool
	// unanswered marks a private message PRIVATE_CHATS does not answer: it
	// gets a reaction, chosen in code, and nothing else.
	unanswered bool
	// replyTo, when set, is the message answers reply to instead of the
	// one being handled: a member's message the asker replied to, when the
	// answer speaks to that member.
	replyTo int64
	// business is, for a customer's message to an owner's business account,
	// that account, on whose behalf the answer is sent; nil elsewhere.
	business *businessChat
}

// businessConnectionID is the business connection answers are sent
// through, or "" outside a business chat.
func (in incoming) businessConnectionID() string {
	if in.business == nil {
		return ""
	}
	return in.business.connectionID
}

// replyTarget is the message an answer should reply to: the original message
// in a group, so the answer is attached to the question, and none in a
// private chat.
func (in incoming) replyTarget() int64 {
	if in.group {
		return cmp.Or(in.replyTo, in.msg.MessageID)
	}
	return 0
}

// queueKey decides which worker handles the update. Everything from one
// group goes to one worker, so its shared conversation stays in order.
func (in incoming) queueKey() uint64 {
	if in.group {
		return uint64(in.scope.ChatID)
	}
	return uint64(in.userID)
}

// callerContext is a fresh context whose model requests are recorded as
// made for this chat and member.
func (in incoming) callerContext() context.Context {
	return ai.WithCaller(context.Background(), ai.Caller{ChatID: in.scope.ChatID, UserID: in.userID})
}

// New starts the workers and returns the Service. Call Close to stop it.
func New(opts Options) *Service {
	if opts.Location == nil {
		opts.Location = time.UTC
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	s := &Service{
		opts:            opts,
		userLimiter:     newLimiter(opts.RatePerMinute),
		ambient:         newAmbient(opts.ChatLog, opts.AmbientMessages, opts.Location, opts.Logger),
		muted:           make(map[int64]bool, len(opts.MutedChats)),
		mutes:           newRecently[int64, bool](muteMemory, opts.Now),
		members:         newRecently[memberKey, memberName](memberMemory, opts.Now),
		subscribers:     newRecently[int64, bool](subscriberMemory, opts.Now),
		actives:         newRecently[int64, int](activeMemory, opts.Now),
		settings:        newRecently[int64, map[string]string](settingsMemory, opts.Now),
		ownerMenus:      newRecently[[2]int64, bool](ownerMenuMemory, opts.Now),
		rankMenus:       newRecently[[2]int64, int](ownerMenuMemory, opts.Now),
		adminMenus:      newRecently[int64, bool](ownerMenuMemory, opts.Now),
		ownersHere:      newRecently[int64, []string](activeMemory, opts.Now),
		creators:        newRecently[int64, int64](creatorMemory, opts.Now),
		aiChats:         newRecently[int64, bool](aiMemory, opts.Now),
		aiOffTold:       newRecently[int64, bool](aiOffNoticeEvery, opts.Now),
		answeredAbout:   newRecently[[2]int64, *telegram.Message](time.Hour, opts.Now),
		guardSets:       newRecently[int64, guardSet](guardsMemory, opts.Now),
		spamVerdicts:    newRecently[int64, verdict](verdictMemory, opts.Now),
		linkVerdicts:    newRecently[string, verdict](verdictMemory, opts.Now),
		pictureVerdicts: newRecently[string, verdict](verdictMemory, opts.Now),
		premiumNudges:   newRecently[int64, bool](premiumNudgeEvery, opts.Now),
		resting:         newRecently[string, bool](serviceRest, opts.Now),
		queues:          make([]chan incoming, opts.Workers),
		notices:         make(chan incoming, noticeQueueSize),
		transcribing:    make(chan struct{}, backgroundTranscriptions),
		inlines:         make(chan struct{}, inlineSlots),
		typingInterval:  typingRefresh,
		typingDelay:     typingWait,
		inlineDeadline:  inlineDeadline,
	}
	s.ambient.logs = s.groupAIOn
	for _, chatID := range opts.MutedChats {
		s.muted[chatID] = true
	}
	for i := range s.queues {
		queue := make(chan incoming, opts.QueueSize)
		s.queues[i] = queue
		s.workers.Go(func() { s.work(queue) })
	}
	s.notifier.Go(s.sendBusyNotices)
	s.failures = opts.Failures
	if s.failures == nil {
		s.failures = &memoryFailures{}
	}
	s.aiLimits = opts.AILimits
	if s.aiLimits == nil {
		s.aiLimits = &memoryAILimits{}
	}
	return s
}

// Handle accepts an update for processing and returns immediately. Updates
// the bot should not react to are dropped here. Handle must not be called
// after Close.
func (s *Service) Handle(update telegram.Update) {
	if s.handledApart(update) {
		return
	}
	if update.InlineQuery != nil {
		s.handleInline(update.InlineQuery)
		return
	}
	if s.paymentUpdate(update) {
		return
	}
	in, ok := s.accept(update)
	if !ok {
		return
	}
	queue := s.queues[in.queueKey()%uint64(len(s.queues))]
	select {
	case queue <- in:
	default:
		s.opts.Logger.Warn("worker queue full; dropping update",
			"user_id", in.userID, "chat_id", in.scope.ChatID, "update_id", in.updateID)
		s.notifyBusy(in)
	}
}

// HandleNow processes one update on the calling goroutine and returns when
// the reply, if any, has been sent and recorded. It is for callers that
// cannot leave work running after they return, such as a webhook on
// serverless hosting. Unlike Handle it does not use the workers, so it gives
// no ordering between updates that arrive at the same time.
func (s *Service) HandleNow(update telegram.Update) {
	// Nothing runs between updates here, so they are what notice that a
	// join request's time is up.
	defer s.sweepJoins()
	if s.handledApart(update) {
		return
	}
	if update.InlineQuery != nil {
		s.answerInline(update.InlineQuery)
		return
	}
	if s.paymentUpdate(update) {
		return
	}
	if in, ok := s.accept(update); ok {
		s.process(in)
	}
}

// handledApart handles, at once and off the workers, an update that is no
// message to answer, and reports whether update was one: a change of
// membership, a button press, an edited message, which only the guards
// look at, a request to join a group, a business account connecting
// the bot, or a boost, which is thanked for.
func (s *Service) handledApart(update telegram.Update) bool {
	switch {
	case update.MyChatMember != nil:
		s.recordMembership(update.MyChatMember)
		s.adminMenuChanged(update.MyChatMember)
	case update.ChatMember != nil:
		s.recordMember(update.ChatMember)
	case update.CallbackQuery != nil:
		s.pressed(update.CallbackQuery)
	case update.EditedMessage != nil:
		s.guardEdited(update)
	case update.ChatJoinRequest != nil:
		s.requestedJoin(update.ChatJoinRequest)
	case update.BusinessConnection != nil:
		s.recordBusinessConnection(update.BusinessConnection)
	case update.ChatBoost != nil:
		s.thankBoost(update.ChatBoost)
	default:
		return false
	}
	return true
}

// GroupRegistry keeps the list of groups the bot is in, and of channels it
// is an admin of.
type GroupRegistry interface {
	RecordGroup(ctx context.Context, g storage.GroupStatus) error
	RecordChannel(ctx context.Context, c storage.GroupStatus) error
}

// recordMembership notes the bot being added to, promoted in or removed from
// a group or a channel, so its owners' lists stay true even for quiet groups,
// and for channels, whose posts the bot never hears.
func (s *Service) recordMembership(change *telegram.ChatMemberUpdated) {
	if s.opts.Groups == nil {
		return
	}
	record := s.opts.Groups.RecordGroup
	switch change.Chat.Type {
	case telegram.ChatTypeGroup, telegram.ChatTypeSupergroup:
	case telegram.ChatTypeChannel:
		record = s.opts.Groups.RecordChannel
	default:
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	err := record(ctx, storage.GroupStatus{
		ChatID:    change.Chat.ID,
		Title:     change.Chat.Title,
		Username:  change.Chat.Username,
		BotStatus: change.NewChatMember.Status,
		Rights:    change.NewChatMember.Rights(),
	})
	if err != nil {
		s.opts.Logger.Warn("could not record membership", "chat_id", change.Chat.ID, "type", change.Chat.Type, "error", err)
		return
	}
	s.opts.Logger.Info("bot membership changed", "chat_id", change.Chat.ID, "type", change.Chat.Type, "status", change.NewChatMember.Status)
	s.greetGroup(change)
}

// MemberBook keeps the members seen in each group. The Bot API cannot list
// them, so this is what the group_members tool reads.
type MemberBook interface {
	SeeMember(ctx context.Context, m storage.GroupMember) error
	KnowMember(ctx context.Context, m storage.GroupMember) error
}

// recordMember notes another member's change in a group, which Telegram
// reports where the bot is an admin: joined, left, banned, promoted.
func (s *Service) recordMember(change *telegram.ChatMemberUpdated) {
	isGroup := change.Chat.Type == telegram.ChatTypeGroup || change.Chat.Type == telegram.ChatTypeSupergroup
	if isGroup {
		s.seeMember(change.Chat.ID, change.NewChatMember.User, change.NewChatMember.Status)
		if was, is := change.OldChatMember.IsMember(), change.NewChatMember.IsMember(); was != is {
			s.markInvitee(change.Chat.ID, change.NewChatMember.User, is)
		}
		s.noteJoin(change)
	}
}

// noteMembers notes the people a group message shows: its sender, who is
// there, the sender of the message it replies to, and anyone it says joined
// or left.
func (s *Service) noteMembers(msg *telegram.Message) {
	s.seeMember(msg.Chat.ID, msg.From, "")
	if replied := msg.ReplyToMessage; replied != nil && replied.SenderChat == nil && replied.Date > 0 {
		s.knowMember(msg.Chat.ID, replied.From, time.Unix(replied.Date, 0))
	}
	for i := range msg.NewChatMembers {
		s.seeMember(msg.Chat.ID, &msg.NewChatMembers[i], "member")
		s.markInvitee(msg.Chat.ID, &msg.NewChatMembers[i], true)
	}
	s.noteAdded(msg)
	if msg.LeftChatMember != nil {
		s.seeMember(msg.Chat.ID, msg.LeftChatMember, "left")
		s.markInvitee(msg.Chat.ID, msg.LeftChatMember, false)
	}
}

// seeMember records one member. The bot itself is not one of them. A
// failure is logged: the list is a convenience, not something a reply needs.
func (s *Service) seeMember(chatID int64, user *telegram.User, status string) {
	if s.opts.Roster == nil || user == nil || user.ID == s.opts.Bot.ID {
		return
	}
	// A member who only wrote again, under the same name, is recorded
	// already; a join, leave or ban always is.
	key, name := memberKey{chatID, user.ID}, memberName{user.FirstName, user.Username}
	if seen, ok := s.members.get(key); ok && status == "" && seen == name {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	err := s.opts.Roster.SeeMember(ctx, storage.GroupMember{
		ChatID: chatID, UserID: user.ID, FirstName: user.FirstName, Username: user.Username, IsBot: user.IsBot, Status: status,
	})
	if err != nil {
		s.opts.Logger.Warn("could not record a group member", "chat_id", chatID, "error", err)
		return
	}
	s.members.set(key, name)
}

// knowMember records a member a message shows without them writing it, as
// seen when they last wrote, wrote: a member who never writes is otherwise
// never on the list, nor found by @username. Known already under the same
// name, they are not written again.
func (s *Service) knowMember(chatID int64, user *telegram.User, wrote time.Time) {
	if s.opts.Roster == nil || user == nil || user.ID == s.opts.Bot.ID {
		return
	}
	key, name := memberKey{chatID, user.ID}, memberName{user.FirstName, user.Username}
	if seen, ok := s.members.get(key); ok && seen == name {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	err := s.opts.Roster.KnowMember(ctx, storage.GroupMember{
		ChatID: chatID, UserID: user.ID, FirstName: user.FirstName, Username: user.Username, IsBot: user.IsBot, LastSeen: wrote,
	})
	if err != nil {
		s.opts.Logger.Warn("could not record a group member", "chat_id", chatID, "error", err)
		return
	}
	s.members.set(key, name)
}

// accept keeps messages from a person, sent either in a private chat or, in
// a group, addressed to the bot. The sender's ID from the update is the
// identity used for permissions from here on.
func (s *Service) accept(update telegram.Update) (incoming, bool) {
	if update.BusinessMessage != nil {
		return s.acceptBusiness(update)
	}
	msg := update.Message
	if msg == nil || msg.From == nil || !s.acceptsSender(msg) {
		return incoming{}, false
	}
	// Posts made on behalf of a chat have no person behind them to keep a
	// conversation with: channel posts forwarded into a linked group, and
	// messages sent as a channel or as the group itself.
	if msg.SenderChat != nil || msg.IsAutomaticForward {
		return incoming{}, false
	}
	msg = withoutTopicReply(msg)
	in := incoming{updateID: update.UpdateID, msg: msg, userID: msg.From.ID, fromBot: msg.From.IsBot}
	switch msg.Chat.Type {
	case telegram.ChatTypePrivate:
		in.scope = storage.Scope{ChatID: msg.Chat.ID, UserID: msg.From.ID}
		if !s.answersPrivately(msg.From) {
			in.unanswered = true
			return in, true
		}
		text, _ := msg.Content() // the caption, for a photo
		in.text = strings.TrimSpace(text)
		return in, true
	case telegram.ChatTypeGroup, telegram.ChatTypeSupergroup:
		s.noteMembers(msg)
		s.showOwnerMenu(msg)
		s.showRankMenu(msg)
		s.showAdminMenu(msg.Chat.ID)
		in.scope = storage.Scope{ChatID: msg.Chat.ID} // shared by the group
		in.group = true
		if len(msg.NewChatMembers) > 0 {
			s.welcome(in, s.guardJoiners(in))
		}
		return s.acceptGroup(in)
	default:
		return incoming{}, false
	}
}

// answersPrivately reports whether a private message from user is answered
// at all under PrivateChats. One that is not gets nothing: no reply, no
// notice, no model call.
func (s *Service) answersPrivately(user *telegram.User) bool {
	switch s.opts.PrivateChats {
	case "off":
		return false
	case "owners":
		return s.isOwner(user)
	}
	return true
}

// withoutTopicReply drops the reply Telegram puts on every message in a forum
// topic (see telegram.Message.ImplicitTopicReply), so that it is not taken
// for one: the log would say every line answers the topic's creator, and the
// model would be shown the topic's first message as a quote. The update's
// own message is left as it was.
func withoutTopicReply(msg *telegram.Message) *telegram.Message {
	if !msg.ImplicitTopicReply() {
		return msg
	}
	plain := *msg
	plain.ReplyToMessage = nil
	return &plain
}

// acceptGroup queues a group message that is addressed to the bot. Any other
// message is only remembered as recent chatter, and not even that while the
// group is muted.
//
// Whether a muted group's message is dropped is decided later, when a worker
// takes it from the queue (see process). Deciding here would be wrong: the
// /mute or /unmute that changes the answer may still be waiting in that same
// queue, ahead of this message.
func (s *Service) acceptGroup(in incoming) (incoming, bool) {
	// What the spam, link and picture guards caught is deleted, unanswered.
	if s.protected(in) {
		return incoming{}, false
	}
	// A service message the group asked to be cleaned is deleted.
	if s.cleanedService(in.msg) {
		return incoming{}, false
	}
	// "+" or "rahmat" to a member gives them a point, unanswered.
	if s.thanked(in) {
		if s.ambient.enabled() {
			s.remember(in.msg)
		}
		return incoming{}, false
	}
	// Swearing in a guarded group is handled in code and not answered.
	if s.guardedSwearing(in.msg, in.updateID) {
		if s.ambient.enabled() {
			s.remember(in.msg)
		}
		return incoming{}, false
	}
	text, how := s.address(in.msg)
	if in.fromBot && strings.HasPrefix(text, "/") {
		how = triggerNone // bots do not run commands
	}
	if how == triggerNone {
		// Checked in this order so that, with the buffer off, an ordinary
		// group message costs no mute lookup at all. A muted group's chatter
		// is still logged, for its statistics, but plainly: no transcription
		// or model call for a group the bot is not answering, and the bot
		// never reads it back (GroupContextSince starts at the unmute).
		if s.ambient.enabled() {
			if s.isMutedLately(in.scope.ChatID) {
				s.rememberPlainly(in.msg)
			} else {
				s.remember(in.msg)
			}
		}
		return incoming{}, false
	}
	in.text, in.trigger = text, how
	return in, true
}

func isMuteCommand(text string) bool {
	command := commandName(text)
	return command == "/mute" || command == "/unmute"
}

// remember logs a group message as context for the bot's next answer in
// that group. Photos and stickers are only noted; a voice message is
// transcribed, so that "what did she say?" can be answered later, except in
// a group too small for her to answer its members: that would be a call to
// the model for nobody.
func (s *Service) remember(msg *telegram.Message) {
	m, isMedia := s.mediaOf(msg)
	if isMedia && m.audio && s.isSmallGroup(context.Background(), msg.Chat.ID) {
		s.logUnheard(msg, m)
		return
	}
	if isMedia && m.audio && len(s.queues) > 0 {
		s.rememberInBackground(msg)
		return
	}
	s.logMessage(msg)
}

// rememberPlainly logs a message as its text, or a photo, sticker or voice
// message by its label: nothing is asked of a model.
func (s *Service) rememberPlainly(msg *telegram.Message) {
	if m, isMedia := s.mediaOf(msg); isMedia {
		s.logUnheard(msg, m)
		return
	}
	content, _ := msg.Content()
	s.logFrom(msg, withForward(msg, content))
}

// logUnheard logs a voice message by its label alone, untranscribed.
func (s *Service) logUnheard(msg *telegram.Message, m media) {
	content, _ := msg.Content()
	s.logFrom(msg, withForward(msg, withMediaLabel(m, content)))
}

func (s *Service) logMessage(msg *telegram.Message) {
	ctx, cancel := context.WithTimeout(context.Background(), transcribeTimeout+mediaTimeout)
	defer cancel()
	content, _ := msg.Content()
	s.logFrom(msg, s.describe(ctx, msg, content))
}

// logFrom adds a message from a member, or from an allowed bot, to the
// group's log, as text: the one place where the log's member lines are made.
func (s *Service) logFrom(msg *telegram.Message, text string) {
	s.countWords(msg)
	s.ambient.addMessage(msg, s.taggedLabel(msg.From, msg.SenderTag), s.logText(msg, text))
}

// logText is how a message is written in the log. A reply first says whom it
// answers, "(to Ann @ann) no way", so that the log shows who is talking to
// whom; the bot is "You", as in its own lines. A reply to another bot also
// gives the start of what that bot said, "(to Mira @mira «…») like this",
// as Telegram never shows a bot another bot's messages: on 2026-11-21 Maria
// was asked to rate the members "like this" after Mira did, and could not
// see what. A message with no text stays empty and so is not logged.
func (s *Service) logText(msg *telegram.Message, text string) string {
	replied := msg.ReplyToMessage
	if text == "" || replied == nil || replied.From == nil {
		return text
	}
	addressee := plainLabel(replied.From)
	switch {
	case s.isFromBot(replied):
		addressee = botAuthor
	case replied.From.IsBot:
		if said := otherBotSaid(replied); said != "" {
			addressee += " «" + said + "»"
		}
	}
	return "(to " + addressee + ") " + text
}

// otherBotSaidRunes is how much of another bot's message a reply to it
// keeps in the log.
const otherBotSaidRunes = 300

// otherBotSaid is the start of another bot's message, on one line, cut at
// otherBotSaidRunes.
func otherBotSaid(msg *telegram.Message) string {
	said := strings.Join(strings.Fields(cmp.Or(msg.Text, msg.Caption)), " ")
	if runes := []rune(said); len(runes) > otherBotSaidRunes {
		said = string(runes[:otherBotSaidRunes]) + "…"
	}
	return said
}

// rememberInBackground transcribes off the polling loop, which must not wait
// seconds for a model. When too many are already running, the voice message
// is logged without its words rather than queued.
func (s *Service) rememberInBackground(msg *telegram.Message) {
	select {
	case s.transcribing <- struct{}{}:
	default:
		m, _ := s.mediaOf(msg)
		s.logUnheard(msg, m)
		return
	}
	s.background.Go(func() {
		defer func() { <-s.transcribing }()
		s.logMessage(msg)
	})
}

// ownerNotice tells the model, in a private chat, that the owner is writing.
// The persona's owner note quotes it exactly; change both together.
const ownerNotice = "[This message is from your owner.]"

// acceptsSender keeps people, and in groups the other bots on the allow
// list. The bot never answers itself.
func (s *Service) acceptsSender(msg *telegram.Message) bool {
	from := msg.From
	if !from.IsBot {
		return true
	}
	if from.ID == s.opts.Bot.ID || msg.Chat.Type == telegram.ChatTypePrivate {
		return false
	}
	for _, allowed := range s.opts.AllowedBots {
		if allowed == "*" || strings.EqualFold(allowed, from.Username) {
			return true
		}
	}
	return false
}

// isOwner reports whether the sender is the bot's owner. Both checks use what
// Telegram sets and nobody can type in. With OwnerIDs it compares the account
// ID, because a username can be given up and then taken by someone else;
// without them it compares the username.
func (s *Service) isOwner(user *telegram.User) bool {
	if user == nil {
		return false
	}
	if len(s.opts.OwnerIDs) > 0 {
		return s.opts.OwnerIDs[user.ID]
	}
	if user.Username == "" {
		return false
	}
	for _, owner := range s.opts.OwnerUsernames {
		if strings.EqualFold(user.Username, owner) {
			return true
		}
	}
	return false
}

// The marks label puts after an owner's name and another bot's.
const (
	ownerMark = " [owner]"
	botMark   = " [bot]"
)

// label names a sender in a group: their first name and @username, with
// [owner] after an owner's. authorLabel strips square brackets from names,
// so nobody else can carry the mark.
func (s *Service) label(user *telegram.User) string {
	return s.taggedLabel(user, "")
}

// taggedLabel is label with the tag the group shows by the sender's name,
// a member's tag or an admin's title, in «»: "Ali @ali «Pro»".
func (s *Service) taggedLabel(user *telegram.User, tag string) string {
	label := withUsername(authorLabel(user.FirstName), user.Username)
	if tag = memberTagLabel(tag); tag != "" {
		label += " «" + tag + "»"
	}
	switch {
	case s.isOwner(user):
		label += ownerMark
	case user.IsBot:
		label += botMark
	}
	return label
}

// memberTagLabel is a sender's tag as a label carries it: on one line,
// without the brackets of a mark or the guillemets around it, and no
// longer than Telegram allows.
func memberTagLabel(tag string) string {
	tag = strings.Join(strings.Fields(strings.NewReplacer("[", "", "]", "", "«", "", "»", "").Replace(tag)), " ")
	if runes := []rune(tag); len(runes) > 16 {
		tag = string(runes[:16])
	}
	return tag
}

// unlabel undoes label for a name stored with a turn: the name without its
// mark, and whether the mark said owner or bot.
func unlabel(label string) (name string, owner, bot bool) {
	if name, owner := strings.CutSuffix(label, ownerMark); owner {
		return name, true, false
	}
	name, bot = strings.CutSuffix(label, botMark)
	return name, false, bot
}

// someone stands in, mid-sentence, for a person Telegram did not name. At
// the start of a line, in front of what they said, label writes
// unknownAuthor instead.
const someone = "someone"

// plainLabel names a user inside a line rather than in front of what they
// said: in a quote's header, "(to Ann @ann)" or "<Ann joined the group>". It
// is the first name and @username without label's marks, which only mean
// something in front of a message. A nil user, or one whose name was nothing
// authorLabel keeps, is someone.
func plainLabel(user *telegram.User) string {
	if user == nil {
		return someone
	}
	name := authorLabel(user.FirstName)
	if name == unknownAuthor {
		name = someone
	}
	return withUsername(name, user.Username)
}

// withUsername adds the user's @username, if they have one, after name.
func withUsername(name, username string) string {
	if at := usernameLabel(username); at != "" {
		return name + " " + at
	}
	return name
}

// silenced reports a message from a muted group that is not one of the
// commands controlling the mute. The bot posts nothing at all in reply to
// such a message, not even a notice.
func (s *Service) silenced(in incoming) bool {
	return in.group && s.isMuted(in.scope.ChatID) && !isMuteCommand(in.text) && !s.isModCommand(in)
}

func (s *Service) isMuted(chatID int64) bool {
	if s.opts.MuteStore != nil {
		return s.lookUpMuted(chatID)
	}
	s.mutedMu.RLock()
	defer s.mutedMu.RUnlock()
	return s.muted[chatID]
}

// isMutedLately is isMuted for what only decides whether chatter is logged,
// where an answer up to muteMemory old does no harm: every message of a busy
// group would otherwise cost a query. Whether the bot speaks is always asked
// afresh, as another instance may have just muted or unmuted it.
func (s *Service) isMutedLately(chatID int64) bool {
	if s.opts.MuteStore == nil {
		return s.isMuted(chatID)
	}
	if muted, ok := s.mutes.get(chatID); ok {
		return muted
	}
	muted := s.lookUpMuted(chatID)
	s.mutes.set(chatID, muted)
	return muted
}

// lookUpMuted asks the store. If the answer cannot be had, the bot stays
// quiet: speaking in a group that asked for silence is worse than missing
// one message. The mute commands themselves are not affected by this.
func (s *Service) lookUpMuted(chatID int64) bool {
	ctx, cancel := context.WithTimeout(context.Background(), muteLookupTimeout)
	defer cancel()
	muted, err := s.opts.MuteStore.IsMuted(ctx, chatID)
	if err != nil {
		s.opts.Logger.Error("mute lookup failed; staying quiet", "chat_id", chatID, "error", err)
		return true
	}
	s.mutes.set(chatID, muted)
	return muted
}

func (s *Service) markMuted(chatID int64, muted bool) {
	s.mutes.set(chatID, muted)
	s.mutedMu.Lock()
	defer s.mutedMu.Unlock()
	if muted {
		s.muted[chatID] = true
		return
	}
	delete(s.muted, chatID)
}

// notifyBusy queues a "busy" reply without blocking the polling loop. If even
// that queue is full the notice is dropped: the bot is overloaded. A message
// that would not be answered anyway gets none, nor does a business
// account's customer, who is never sent a notice from it.
func (s *Service) notifyBusy(in incoming) {
	if s.silenced(in) || in.unanswered || in.business != nil {
		return
	}
	select {
	case s.notices <- in:
	default:
	}
}

func (s *Service) sendBusyNotices() {
	for in := range s.notices {
		s.reply(in, textBusy.to(in))
	}
}

func (s *Service) work(queue <-chan incoming) {
	for in := range queue {
		if s.closing.Load() {
			if !s.silenced(in) && !in.unanswered && in.business == nil {
				s.reply(in, textBusy.to(in))
			}
			continue
		}
		s.process(in)
	}
}

// Close shuts the service down. The turn each worker is busy with is allowed
// to finish, bounded by TurnTimeout. Updates still waiting in a queue are not
// run: their senders get the "busy" reply, so that shutdown takes about one
// turn at most and nobody is left without an answer.
func (s *Service) Close() {
	s.closing.Store(true)
	s.stop()
}

// stop closes the queues and waits for the workers to empty them.
func (s *Service) stop() {
	for _, queue := range s.queues {
		close(queue)
	}
	s.workers.Wait()
	s.background.Wait()
	close(s.notices)
	s.notifier.Wait()
}

// reply sends text to the chat the message came from and returns the sent
// message's ID, or 0 when sending failed. It uses its own deadline, separate
// from the turn's: a turn that used up its whole time budget must still be
// able to tell the user so.
func (s *Service) reply(in incoming, text string) int64 {
	return s.replyWithButtons(in, text, nil)
}

// replyWithButtons is reply with link buttons under the text.
func (s *Service) replyWithButtons(in incoming, text string, buttons [][]telegram.Button) int64 {
	return s.send(in, telegram.Outgoing{Text: text, Buttons: buttons})
}

// send is reply with whatever else msg carries, such as a keyboard. It goes
// to the chat the message came from, as its reply where answers are.
func (s *Service) send(in incoming, msg telegram.Outgoing) int64 {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	msg.ChatID, msg.ReplyToMessageID = in.msg.Chat.ID, in.replyTarget()
	msg.BusinessConnectionID = in.businessConnectionID()
	if msg.KeyboardHint == "" {
		msg.KeyboardHint = hintFor(in, msg.Keyboard)
	}
	sentID, err := s.opts.Sender.SendMessage(ctx, msg)
	if err != nil {
		s.opts.Logger.Error("send message failed", "chat_id", in.msg.Chat.ID, "error", err)
		return 0
	}
	return sentID
}

// react sets an emoji reaction on the message being handled. A reaction is
// a gesture, not an answer anyone waits for, so a failure is only logged at
// debug level. Like reply, it has its own deadline.
func (s *Service) react(in incoming, emoji string) {
	if s.opts.Reactor == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	if err := s.opts.Reactor.SetMessageReaction(ctx, in.msg.Chat.ID, in.msg.MessageID, emoji); err != nil {
		s.opts.Logger.Debug("reaction failed", "chat_id", in.msg.Chat.ID, "emoji", emoji, "error", err)
	}
}

// typingRefresh is how often "typing" is shown again while a turn runs.
// Telegram clears it after about 5 seconds.
const typingRefresh = 4 * time.Second

// typingWait is how long a turn runs before "typing" is shown. A quick
// answer, which is what a reaction instead of words usually is, comes
// before it: "typing" followed by no text but an emoji looked like a
// message that went missing.
const typingWait = 2 * time.Second

// showTyping shows "typing" in the chat once the turn has run typingDelay,
// and again every typingInterval, until stop is called or ctx ends: a turn
// can take many seconds, and without a sign of life people ask again. stop
// waits for the
// goroutine, so that no "typing" is sent after the answer, where it would
// hang over a finished reply. Like a reaction, it is a gesture, so failures
// are only logged at debug level, and not at all once the turn is over: a
// send cut off by stop is expected.
func (s *Service) showTyping(ctx context.Context, msg *telegram.Message) (stop func()) {
	if s.opts.ChatActor == nil {
		return func() {}
	}
	chatID, threadID := msg.Chat.ID, int64(0)
	if msg.IsTopicMessage {
		threadID = msg.MessageThreadID // where the answer goes, as a reply
	}
	ctx, cancel := context.WithCancel(ctx)
	var typing sync.WaitGroup
	typing.Go(func() {
		wait := time.NewTimer(s.typingDelay)
		defer wait.Stop()
		select {
		case <-ctx.Done():
			return
		case <-wait.C:
		}
		ticker := time.NewTicker(s.typingInterval)
		defer ticker.Stop()
		// The loop condition, not the select, ends it, so that no send starts
		// once the turn is over: stop may come before the first one, and
		// select may pick the ticker even when ctx is already done.
		for ctx.Err() == nil {
			err := s.opts.ChatActor.SendChatAction(ctx, chatID, threadID, "typing")
			if err != nil && ctx.Err() == nil {
				s.opts.Logger.Debug("typing indicator failed", "chat_id", chatID, "error", err)
			}
			select {
			case <-ctx.Done():
			case <-ticker.C:
			}
		}
	})
	return func() {
		cancel()
		typing.Wait()
	}
}

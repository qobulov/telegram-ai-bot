// Package telegram is a small client for the Telegram Bot API: long polling
// for updates, sending messages, and the few admin actions the bot takes.
package telegram

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Update is one incoming event: a message, or a change to the bot's own or
// another member's membership in a chat. Each kind the update is not is nil.
type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message"`
	// EditedMessage is the new version of a message someone edited.
	EditedMessage *Message           `json:"edited_message"`
	MyChatMember  *ChatMemberUpdated `json:"my_chat_member"`
	ChatMember    *ChatMemberUpdated `json:"chat_member"`
	// CallbackQuery is a press of a button under one of the bot's messages.
	CallbackQuery *CallbackQuery `json:"callback_query"`
	// InlineQuery is someone typing "@bot words" in a chat, for the bot to
	// answer with something to post.
	InlineQuery *InlineQuery `json:"inline_query"`
	// PreCheckoutQuery is Telegram asking, before it takes a payment for
	// one of the bot's invoices, whether to go ahead.
	PreCheckoutQuery *PreCheckoutQuery `json:"pre_checkout_query"`
	// ChatJoinRequest is someone asking to join a group whose admins approve
	// new members. Telegram sends it only where the bot may invite users.
	ChatJoinRequest *ChatJoinRequest `json:"chat_join_request"`
	// BusinessConnection is a Telegram Business account connecting the bot
	// as its chatbot, changing what it may do, or disconnecting it.
	BusinessConnection *BusinessConnection `json:"business_connection"`
	// BusinessMessage is a message in a chat of a connected business
	// account: one a customer wrote to it, or one its owner wrote there.
	BusinessMessage *Message `json:"business_message"`
	// ChatBoost is a boost added to, or changed in, a chat where the bot
	// is an admin.
	ChatBoost *ChatBoostUpdated `json:"chat_boost"`
}

// ChatBoostUpdated is a boost given to a chat, or one given before that
// changed, such as by being renewed: Telegram sends one boost again then.
type ChatBoostUpdated struct {
	Chat  Chat      `json:"chat"`
	Boost ChatBoost `json:"boost"`
}

// ChatBoost is one boost. Its ID tells a new boost from one sent again.
type ChatBoost struct {
	BoostID string          `json:"boost_id"`
	Source  ChatBoostSource `json:"source"`
}

// ChatBoostSource is where a boost came from: "premium", a member's own;
// "gift_code" or "giveaway", one given to them. User is who holds it, and
// is nil for a giveaway nobody won.
type ChatBoostSource struct {
	Source string `json:"source"`
	User   *User  `json:"user"`
}

// ChatJoinRequest is a request to join a group: who asks, and the private
// chat with them, which the bot may write to for a few minutes though they
// never started it.
type ChatJoinRequest struct {
	Chat       Chat  `json:"chat"`
	From       *User `json:"from"`
	UserChatID int64 `json:"user_chat_id"`
	// Date is when they asked, in Unix seconds.
	Date int64 `json:"date"`
}

// CallbackQuery is a press of a button with callback data: who pressed it,
// under which message, and the button's data. A press of a game's Play
// button has the game's short name instead of data, and, for a game sent in
// inline mode, the inline message's ID instead of the message.
type CallbackQuery struct {
	ID              string   `json:"id"`
	From            *User    `json:"from"`
	Message         *Message `json:"message"`
	InlineMessageID string   `json:"inline_message_id"`
	Data            string   `json:"data"`
	GameShortName   string   `json:"game_short_name"`
}

// ChatMemberUpdated reports that the bot, or another member, was added to,
// promoted in, demoted in, restricted in or removed from a chat.
type ChatMemberUpdated struct {
	Chat Chat `json:"chat"`
	// From is who made the change.
	From          *User      `json:"from"`
	OldChatMember ChatMember `json:"old_chat_member"`
	NewChatMember ChatMember `json:"new_chat_member"`
	// InviteLink is the link a member joined by, when they did; Telegram
	// gives it to a bot that is an admin.
	InviteLink *ChatInviteLink `json:"invite_link,omitempty"`
	// ViaJoinRequest is a member let in on asking, From being the admin
	// who let them in.
	ViaJoinRequest bool `json:"via_join_request,omitempty"`
}

// ChatInviteLink is a group's invite link and who made it.
type ChatInviteLink struct {
	InviteLink string `json:"invite_link"`
	Creator    *User  `json:"creator,omitempty"`
	// Name is the link's name, which the bot's own links for members carry
	// the member's ID in.
	Name string `json:"name,omitempty"`
}

// Message is an incoming chat message. Text is empty for photos, stickers,
// documents and other non-text content; a photo or document may carry a
// Caption instead.
type Message struct {
	MessageID int64 `json:"message_id"`
	// Date is when it was sent, in Unix seconds.
	Date            int64           `json:"date"`
	From            *User           `json:"from"`
	Chat            Chat            `json:"chat"`
	Text            string          `json:"text"`
	Entities        []MessageEntity `json:"entities"`
	Caption         string          `json:"caption"`
	CaptionEntities []MessageEntity `json:"caption_entities"`
	// ViaBot is the bot whose inline answer the member sent, if any: a
	// card, a game or a share, which look alike each time.
	ViaBot *User `json:"via_bot,omitempty"`
	// ReplyToMessage is the message this one replies to, if any. In a forum
	// topic it may be only the topic's first message; see
	// ImplicitTopicReply.
	// SenderTag is the sender's tag, or an admin's title, as the group shows
	// it by their name; supergroups only.
	SenderTag      string   `json:"sender_tag,omitempty"`
	ReplyToMessage *Message `json:"reply_to_message"`
	// MessageThreadID is, for a message in a forum topic, the topic: the ID
	// of the service message that created it.
	MessageThreadID int64 `json:"message_thread_id"`
	// IsTopicMessage marks a message sent in a forum topic.
	IsTopicMessage bool `json:"is_topic_message"`
	// SenderChat is set when the message was sent on behalf of a chat: a
	// channel, or a group posting as itself (anonymous administrators).
	SenderChat *Chat `json:"sender_chat"`
	// IsAutomaticForward marks a channel post forwarded automatically to the
	// channel's linked discussion group.
	IsAutomaticForward bool `json:"is_automatic_forward"`
	// ForwardOrigin says where a forwarded message first came from.
	ForwardOrigin *MessageOrigin `json:"forward_origin"`
	// ReplyMarkup is the buttons under a message, such as an inline bot's
	// ad; only whether there are any is read (HasButtons).
	ReplyMarkup *MessageButtons `json:"reply_markup"`
	// BusinessConnectionID is, for a message in a chat of a business
	// account, the connection it came through, which an answer is sent on.
	BusinessConnectionID string `json:"business_connection_id"`
	// SenderBusinessBot is the bot that sent a business account's message
	// on its behalf, when a bot did.
	SenderBusinessBot *User `json:"sender_business_bot"`

	// Service messages: members who joined or left. They carry no text.
	NewChatMembers []User `json:"new_chat_members"`
	LeftChatMember *User  `json:"left_chat_member"`
	// Service is, for any other service message, the field Telegram set for
	// its kind, such as "pinned_message" (see serviceKinds), and "" for a
	// message someone wrote. Only the kind is kept.
	Service string `json:"-"`
	// SuccessfulPayment is set on the service message saying a user paid
	// one of the bot's invoices, and RefundedPayment on the one saying a
	// payment was given back.
	SuccessfulPayment *SuccessfulPayment `json:"successful_payment"`
	RefundedPayment   *RefundedPayment   `json:"refunded_payment"`

	// Media. At most one of these is set on a message, except that Telegram
	// also sets Document on a GIF, for clients that predate Animation.
	Photo     []PhotoSize `json:"photo"` // the same picture in several sizes, smallest first
	Sticker   *Sticker    `json:"sticker"`
	Animation *Animation  `json:"animation"` // a GIF, which Telegram stores as a video
	Voice     *Voice      `json:"voice"`
	Video     *Video      `json:"video"`
	VideoNote *VideoNote  `json:"video_note"` // a round video
	Document  *Document   `json:"document"`
	Audio     *Audio      `json:"audio"`
	Poll      *Poll       `json:"poll"`
}

// MessageButtons are the rows of buttons under a message.
type MessageButtons struct {
	InlineKeyboard [][]json.RawMessage `json:"inline_keyboard"`
}

// HasButtons reports a message sent with buttons under it.
func (m *Message) HasButtons() bool {
	if m.ReplyMarkup == nil {
		return false
	}
	for _, row := range m.ReplyMarkup.InlineKeyboard {
		if len(row) > 0 {
			return true
		}
	}
	return false
}

// serviceKinds are the fields that make a message a service message:
// Telegram's note that something happened in the chat, such as a pin, a new
// title or a video chat, rather than something a member wrote.
var serviceKinds = []string{
	"pinned_message", "new_chat_title", "new_chat_photo", "delete_chat_photo",
	"group_chat_created", "supergroup_chat_created", "channel_chat_created",
	"message_auto_delete_timer_changed", "migrate_to_chat_id", "migrate_from_chat_id",
	"forum_topic_created", "forum_topic_edited", "forum_topic_closed", "forum_topic_reopened",
	"general_forum_topic_hidden", "general_forum_topic_unhidden",
	"video_chat_scheduled", "video_chat_started", "video_chat_ended", "video_chat_participants_invited",
	"boost_added", "chat_background_set", "giveaway_created", "giveaway_completed",
	"proximity_alert_triggered", "write_access_allowed", "users_shared", "chat_shared",
	"successful_payment", "refunded_payment", "connected_website",
}

// UnmarshalJSON decodes a message, and notes in Service the kind of a
// service message.
func (m *Message) UnmarshalJSON(data []byte) error {
	type fields Message // without this method, so decoding does not recurse
	if err := json.Unmarshal(data, (*fields)(m)); err != nil {
		return err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	for _, kind := range serviceKinds {
		if _, ok := keys[kind]; ok {
			m.Service = kind
			break
		}
	}
	return nil
}

// IsService reports a message Telegram posted about something that
// happened, such as "Ann added Spammer" or "Boss pinned a message". Its
// author is whoever made it happen, not a member speaking.
func (m *Message) IsService() bool {
	return len(m.NewChatMembers) > 0 || m.LeftChatMember != nil || m.Service != ""
}

// ImplicitTopicReply reports a message whose ReplyToMessage is only the first
// message of the forum topic it was sent in. Telegram sets reply_to_message
// that way on every message in a topic, though nobody replied to anything.
func (m *Message) ImplicitTopicReply() bool {
	return m.IsTopicMessage && m.ReplyToMessage != nil && m.ReplyToMessage.MessageID == m.MessageThreadID
}

// MessageOrigin is where a forwarded message came from. Type is "user",
// "hidden_user" (the sender hides their account), "chat" or "channel"; only
// the fields of that type are set.
type MessageOrigin struct {
	Type           string `json:"type"`
	SenderUser     *User  `json:"sender_user"`
	SenderUserName string `json:"sender_user_name"`
	SenderChat     *Chat  `json:"sender_chat"`
	Chat           *Chat  `json:"chat"`
}

// Name is what the origin is called: a person's first name, or a group's or
// channel's title. It is empty when Telegram gave no name.
func (o *MessageOrigin) Name() string {
	switch {
	case o == nil:
		return ""
	case o.SenderUser != nil && o.SenderUser.FirstName != "":
		return o.SenderUser.FirstName
	case o.SenderUserName != "":
		return o.SenderUserName
	case o.SenderChat != nil && o.SenderChat.Title != "":
		return o.SenderChat.Title
	case o.Chat != nil:
		return o.Chat.Title
	}
	return ""
}

// PhotoSize is one size of a photo, or a thumbnail.
type PhotoSize struct {
	FileID string `json:"file_id"`
	// FileUniqueID is the same for a file however it was sent, and so names
	// one picture.
	FileUniqueID string `json:"file_unique_id"`
	FileSize     int64  `json:"file_size"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}

// Sticker is a sticker. A static sticker is a WebP image; animated (Lottie)
// and video stickers cannot be shown as an image, but have a thumbnail.
type Sticker struct {
	FileID string `json:"file_id"`
	// FileUniqueID stays the same for a sticker, unlike FileID.
	FileUniqueID string `json:"file_unique_id"`
	Emoji        string `json:"emoji"`
	// SetName is the pack the sticker is from; empty for one in no pack.
	SetName    string     `json:"set_name"`
	IsAnimated bool       `json:"is_animated"`
	IsVideo    bool       `json:"is_video"`
	FileSize   int64      `json:"file_size"`
	Thumbnail  *PhotoSize `json:"thumbnail"`
}

// StickerSet is a sticker pack.
type StickerSet struct {
	Name     string    `json:"name"`
	Title    string    `json:"title"`
	Stickers []Sticker `json:"stickers"`
}

// Animation is a GIF or a silent video clip.
type Animation struct {
	FileID    string     `json:"file_id"`
	MimeType  string     `json:"mime_type"`
	Thumbnail *PhotoSize `json:"thumbnail"`
}

// Voice is a voice message: OGG audio encoded with Opus.
type Voice struct {
	FileID string `json:"file_id"`
	// FileUniqueID is the same for one file in every chat, so a transcript
	// can be kept by it.
	FileUniqueID string `json:"file_unique_id"`
	Duration     int    `json:"duration"` // seconds
	MimeType     string `json:"mime_type"`
	FileSize     int64  `json:"file_size"`
}

// Video is a video file. Only its thumbnail can be shown as an image.
type Video struct {
	FileID    string     `json:"file_id"`
	Duration  int        `json:"duration"` // seconds
	Thumbnail *PhotoSize `json:"thumbnail"`
	FileSize  int64      `json:"file_size"`
}

// VideoNote is a round video message.
type VideoNote struct {
	FileID    string     `json:"file_id"`
	Duration  int        `json:"duration"` // seconds
	Thumbnail *PhotoSize `json:"thumbnail"`
	FileSize  int64      `json:"file_size"`
}

// Document is a file sent as a file rather than as a photo or video.
type Document struct {
	FileID       string `json:"file_id"`
	FileUniqueID string `json:"file_unique_id"`
	FileName     string `json:"file_name"`
	MimeType     string `json:"mime_type"`
	FileSize     int64  `json:"file_size"`
}

// Audio is a music file, as opposed to a Voice message.
type Audio struct {
	FileID    string `json:"file_id"`
	Duration  int    `json:"duration"` // seconds
	Title     string `json:"title"`
	Performer string `json:"performer"`
	FileSize  int64  `json:"file_size"`
}

// Poll is a poll someone posted in a chat.
type Poll struct {
	ID       string       `json:"id"`
	Question string       `json:"question"`
	Options  []PollOption `json:"options"`
	IsClosed bool         `json:"is_closed"`
	// TotalVoterCount is how many people voted, each once however many
	// answers they picked.
	TotalVoterCount int `json:"total_voter_count"`
}

// PollOption is one answer of a Poll, with the votes it has.
type PollOption struct {
	Text       string `json:"text"`
	VoterCount int    `json:"voter_count"`
}

// User is a Telegram account: the sender of a message, or the bot itself.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	// LanguageCode is the language of the user's Telegram app, as an IETF
	// tag such as "uz" or "ru-RU"; often missing.
	LanguageCode string `json:"language_code,omitempty"`
}

// ChatMember is a user's standing in a chat. Its Can fields count only for
// an administrator: a creator holds every right regardless, and a restricted
// member's fields of the same name are permissions, not rights.
type ChatMember struct {
	Status string `json:"status"`
	User   *User  `json:"user,omitempty"`
	// UntilDate is when a restriction or ban ends, in Unix seconds; zero
	// means never.
	UntilDate int64 `json:"until_date,omitempty"`
	// StillIn is true for a restricted member who is still in the chat.
	StillIn bool `json:"is_member,omitempty"`
	// CustomTitle is an admin's title in the group, shown instead of
	// "admin".
	CustomTitle string `json:"custom_title,omitempty"`
	// Tag is a regular or restricted member's tag, shown by their name.
	Tag string `json:"tag,omitempty"`
	// IsAnonymous is true for an admin who posts in the group's name, hiding
	// who they are.
	IsAnonymous bool `json:"is_anonymous,omitempty"`
	// CanBeEdited is true for an admin the bot may change: one it made.
	CanBeEdited bool `json:"can_be_edited,omitempty"`

	// ChatPermissions are a restricted member's: what they may still send.
	// can_change_info, can_invite_users, can_pin_messages and
	// can_manage_topics land in the fields below, which share their names.
	ChatPermissions

	CanDeleteMessages  bool `json:"can_delete_messages,omitempty"`
	CanRestrictMembers bool `json:"can_restrict_members,omitempty"`
	CanPinMessages     bool `json:"can_pin_messages,omitempty"`
	CanPromoteMembers  bool `json:"can_promote_members,omitempty"`
	CanChangeInfo      bool `json:"can_change_info,omitempty"`
	CanInviteUsers     bool `json:"can_invite_users,omitempty"`
	CanManageTopics    bool `json:"can_manage_topics,omitempty"`
	CanManageTags      bool `json:"can_manage_tags,omitempty"`
	// CanPostMessages is a channel admin's right to post there.
	CanPostMessages bool `json:"can_post_messages,omitempty"`
}

// Admin rights, named as in the Bot API. Moderation checks that both the
// person asking and the bot hold the right an action needs.
const (
	RightDeleteMessages  = "can_delete_messages"
	RightRestrictMembers = "can_restrict_members"
	RightPinMessages     = "can_pin_messages"
	RightPromoteMembers  = "can_promote_members"
	RightChangeInfo      = "can_change_info"
	RightInviteUsers     = "can_invite_users"
	RightManageTopics    = "can_manage_topics"
	RightManageTags      = "can_manage_tags"
	// RightPostMessages exists in channels only.
	RightPostMessages = "can_post_messages"
)

// adminRight ties a right's Bot API name to the field that holds it.
type adminRight struct {
	name string
	held func(ChatMember) bool
}

// adminRights is every right, in the order Rights reports them. Has and
// Rights both read this one table, so a new right is added in one place.
var adminRights = []adminRight{
	{RightDeleteMessages, func(m ChatMember) bool { return m.CanDeleteMessages }},
	{RightRestrictMembers, func(m ChatMember) bool { return m.CanRestrictMembers }},
	{RightPinMessages, func(m ChatMember) bool { return m.CanPinMessages }},
	{RightPromoteMembers, func(m ChatMember) bool { return m.CanPromoteMembers }},
	{RightChangeInfo, func(m ChatMember) bool { return m.CanChangeInfo }},
	{RightInviteUsers, func(m ChatMember) bool { return m.CanInviteUsers }},
	{RightManageTopics, func(m ChatMember) bool { return m.CanManageTopics }},
	{RightManageTags, func(m ChatMember) bool { return m.CanManageTags }},
	{RightPostMessages, func(m ChatMember) bool { return m.CanPostMessages }},
}

// Has reports whether the member holds an admin right. Anyone who is not
// the creator or an administrator holds none, and nobody holds a right
// that is not in adminRights.
func (m ChatMember) Has(name string) bool {
	i := slices.IndexFunc(adminRights, func(r adminRight) bool { return r.name == name })
	return i >= 0 && m.holds(adminRights[i])
}

// Rights lists the admin rights the member holds; nil when they hold none.
func (m ChatMember) Rights() []string {
	var rights []string
	for _, r := range adminRights {
		if m.holds(r) {
			rights = append(rights, r.name)
		}
	}
	return rights
}

// holds applies the status rule: a creator holds every right whatever the
// fields say, an administrator the ones granted, anyone else none.
func (m ChatMember) holds(r adminRight) bool {
	switch m.Status {
	case "creator":
		return true
	case "administrator":
		return r.held(m)
	}
	return false
}

// IsMember reports whether the user is still in the chat.
func (m ChatMember) IsMember() bool {
	return m.Status != "" && m.Status != "left" && m.Status != "kicked"
}

// Subscribed reports whether the user is in a channel: its owner, an admin,
// a member, or a restricted member still in it.
func (m ChatMember) Subscribed() bool {
	switch m.Status {
	case "creator", "administrator", "member":
		return true
	case "restricted":
		return m.StillIn
	}
	return false
}

// IsAdmin reports whether the member owns or administers the chat.
func (m ChatMember) IsAdmin() bool {
	return m.Status == "creator" || m.Status == "administrator"
}

// Chat is where a message was sent.
type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
	// Title and Username are set for groups; Username only for public ones.
	Title    string `json:"title,omitempty"`
	Username string `json:"username,omitempty"`
	// FirstName, LastName and Bio are, for a private chat, the other
	// person's; getChat alone sets Bio.
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	Bio       string `json:"bio,omitempty"`
	// Birthdate is, for a private chat from getChat, the person's birthday
	// when they set one and their privacy settings show it to the bot.
	Birthdate *Birthdate `json:"birthdate,omitempty"`
	// AccentColorID is the colour of the name, getChat alone sets it: 0 to
	// 6 are red, orange, violet, green, cyan, blue and pink; 7 to 20 are
	// two- and three-colour versions of them in the same order.
	AccentColorID *int `json:"accent_color_id,omitempty"`
	// ProfileAccentColorID is the colour of the profile's background, when
	// its owner chose one: 0 to 6 as the name's, 7 gray, 8 to 15 two-colour
	// versions of those eight in the same order.
	ProfileAccentColorID *int `json:"profile_accent_color_id,omitempty"`
	// EmojiStatusCustomEmojiID is the custom emoji beside a Premium user's
	// name, until EmojiStatusExpirationDate (Unix time, 0 for never).
	EmojiStatusCustomEmojiID  string `json:"emoji_status_custom_emoji_id,omitempty"`
	EmojiStatusExpirationDate int64  `json:"emoji_status_expiration_date,omitempty"`
	// IsForum marks a supergroup whose messages are kept in topics.
	IsForum bool `json:"is_forum,omitempty"`
	// getChat alone sets the rest: what members of a group may do by
	// default, its description, its photo, its latest pinned message, and
	// its sticker pack and whether the bot may set one.
	Permissions      *ChatPermissions `json:"permissions,omitempty"`
	Description      string           `json:"description,omitempty"`
	Photo            *ChatPhoto       `json:"photo,omitempty"`
	PinnedMessage    *Message         `json:"pinned_message,omitempty"`
	StickerSetName   string           `json:"sticker_set_name,omitempty"`
	CanSetStickerSet bool             `json:"can_set_sticker_set,omitempty"`
}

// ChatPhoto is a group's photo; BigFileID downloads it at 640×640.
type ChatPhoto struct {
	BigFileID string `json:"big_file_id"`
}

// Chat types. A channel's posts are not handled by the bot; only its
// standing there is recorded. In a group a
// message may be posted on behalf of one.
const (
	ChatTypePrivate    = "private"
	ChatTypeGroup      = "group"
	ChatTypeSupergroup = "supergroup"
	ChatTypeChannel    = "channel"
)

// Outgoing is a text message to send.
type Outgoing struct {
	ChatID int64
	Text   string
	// ReplyToMessageID makes the message a reply to that message in the same
	// chat. Zero sends an ordinary message.
	ReplyToMessageID int64
	// Buttons are link buttons under the message, in rows.
	Buttons [][]Button
	// BusinessConnectionID, when set, sends the message on behalf of the
	// business account of that connection, into one of its chats.
	BusinessConnectionID string
	// Keyboard, in a private chat, puts buttons in rows in place of the
	// phone's keyboard, each sending its own text as if typed; it stays
	// after the message. A message has Buttons or Keyboard, not both.
	Keyboard [][]string
	// KeyboardHint is the hint in the message box under Keyboard. It
	// replaces a hint an earlier Ask left there, which Telegram's apps
	// otherwise keep.
	KeyboardHint string
	// Effect is the ID of an animation played over the message, such as
	// EffectParty, which Telegram plays only in private chats.
	Effect string
	// Ask, when set, opens the reply box on the message with Ask as its
	// hint, so that what the user writes next answers it: a question the
	// bot asks.
	Ask string
	// Silent sends it without a sound.
	Silent bool
}

// EffectParty is the 🎉 message effect, one of the few Telegram offers in
// every private chat. A message whose effect Telegram refuses goes without.
const EffectParty = "5046509860389126442"

// Button is a button under a message that opens a link, or, with Data,
// tells the bot it was pressed without writing anything in the chat, or,
// with WebApp, opens a Mini App, which Telegram allows in private chats
// only.
type Button struct {
	Text   string      `json:"text"`
	URL    string      `json:"url,omitempty"`
	Data   string      `json:"callback_data,omitempty"`
	WebApp *WebAppInfo `json:"web_app,omitempty"`
}

// ChatPermissions is what a member may do in a group. Every field is always
// sent, false included, so a restriction means exactly what it says rather
// than whatever Telegram assumes for a missing field.
type ChatPermissions struct {
	CanSendMessages       bool `json:"can_send_messages"`
	CanSendAudios         bool `json:"can_send_audios"`
	CanSendDocuments      bool `json:"can_send_documents"`
	CanSendPhotos         bool `json:"can_send_photos"`
	CanSendVideos         bool `json:"can_send_videos"`
	CanSendVideoNotes     bool `json:"can_send_video_notes"`
	CanSendVoiceNotes     bool `json:"can_send_voice_notes"`
	CanSendPolls          bool `json:"can_send_polls"`
	CanSendOtherMessages  bool `json:"can_send_other_messages"`
	CanAddWebPagePreviews bool `json:"can_add_web_page_previews"`
	CanReactToMessages    bool `json:"can_react_to_messages"`
	CanChangeInfo         bool `json:"can_change_info"`
	CanInviteUsers        bool `json:"can_invite_users"`
	CanPinMessages        bool `json:"can_pin_messages"`
	CanManageTopics       bool `json:"can_manage_topics"`
}

// NoPermissions mutes a member: they may do nothing but read.
func NoPermissions() ChatPermissions {
	return ChatPermissions{}
}

// AllPermissions lifts a member's restrictions: the Bot API treats a
// restriction that allows everything as none.
func AllPermissions() ChatPermissions {
	return ChatPermissions{
		CanSendMessages:       true,
		CanSendAudios:         true,
		CanSendDocuments:      true,
		CanSendPhotos:         true,
		CanSendVideos:         true,
		CanSendVideoNotes:     true,
		CanSendVoiceNotes:     true,
		CanSendPolls:          true,
		CanSendOtherMessages:  true,
		CanAddWebPagePreviews: true,
		CanReactToMessages:    true,
		CanChangeInfo:         true,
		CanInviteUsers:        true,
		CanPinMessages:        true,
		CanManageTopics:       true,
	}
}

// NoStickers lets a member do everything but send stickers and GIFs, which
// Telegram allows or forbids together with games and inline bots.
func NoStickers() ChatPermissions {
	p := AllPermissions()
	p.CanSendOtherMessages = false
	return p
}

// Permissions is what the member may do now: everything unless Telegram
// has them restricted.
func (m ChatMember) Permissions() ChatPermissions {
	if m.Status != "restricted" {
		return AllPermissions()
	}
	p := m.ChatPermissions
	p.CanChangeInfo, p.CanInviteUsers, p.CanPinMessages, p.CanManageTopics = m.CanChangeInfo, m.CanInviteUsers, m.CanPinMessages, m.CanManageTopics
	return p
}

// Restriction sets what a member of a supergroup may do, until a time.
type Restriction struct {
	ChatID      int64
	UserID      int64
	Permissions ChatPermissions
	// Until is when the restriction ends. Zero means never.
	Until time.Time
}

// OutgoingPoll is an anonymous poll to send.
type OutgoingPoll struct {
	ChatID   int64
	Question string
	Options  []string
	// Multiple lets a voter pick more than one option.
	Multiple bool
	// Quiz makes it a quiz with one right answer, Options[Correct], and
	// Explanation shown to whoever answers.
	Quiz        bool
	Correct     int
	Explanation string
	// ReplyToMessageID makes the poll a reply to that message, which keeps
	// it in the message's forum topic. Zero replies to nothing.
	ReplyToMessageID int64
	// OpenPeriod closes the poll this many seconds after it is sent, 5 to
	// 600; zero leaves it open.
	OpenPeriod int
}

// APIError is an error returned by the Bot API.
type APIError struct {
	Code        int
	Description string
	RetryAfter  time.Duration
}

func (e *APIError) Error() string {
	return fmt.Sprintf("telegram: %d %s", e.Code, e.Description)
}

// Birthdate is a person's birthday; Year is 0 when they did not give it.
type Birthdate struct {
	Day   int `json:"day"`
	Month int `json:"month"`
	Year  int `json:"year,omitempty"`
}

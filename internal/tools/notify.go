package tools

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

const (
	// maxNoticeRunes bounds the asker's words passed on.
	maxNoticeRunes = 1000
	// threadSteps is how far back the notice follows the replies that led
	// to the asker's, and threadLineRunes cuts each; threadRead is how many
	// of the group's newest messages with the bot are looked through.
	threadSteps     = 5
	threadLineRunes = 300
	threadRead      = 400

	noticeNotInAGroup = "this works only in a group, for someone there"
	noticeNoWords     = "there is nothing in their message to pass on"
	noticeGiveReason  = "nothing was sent: they gave no reason worth an owner's time. Ask them in one short line what it is about; do not tag the owner, and never say they were called or told"
	noticeNotAnOwner  = "that is not one of my owners; I pass messages on only to my owners"
	noticeOncePerDay  = "this group already sent its one message to my owners today; it works once a day, so they can ask again tomorrow"
	noticeNotStarted  = "my owner has not started a private chat with me, so Telegram does not let me write to them; they need to send me /start in a private chat first"
	noticeUnavailable = "I could not send it just now; try again later"
	noticeSentNote    = "Their own words were sent to the owners listed in sent. Say so in one short line."
)

// NoticeQuota keeps a group to one message to its owners a day.
type NoticeQuota interface {
	ReserveOwnerNotice(ctx context.Context, chatID, requesterID int64, since time.Time) (int64, bool, error)
	ReleaseOwnerNotice(ctx context.Context, id int64) error
}

// NoticeThread reads the group's newest messages with the bot, newest
// first.
type NoticeThread interface {
	GroupThread(ctx context.Context, chatID int64, limit int) ([]storage.ThreadMessage, error)
}

// NoticeSender looks up chats, and sends and copies messages on Telegram.
type NoticeSender interface {
	GetChat(ctx context.Context, chatID int64) (telegram.Chat, error)
	SendMessage(ctx context.Context, msg telegram.Outgoing) (int64, error)
	CopyMessage(ctx context.Context, chatID, fromChatID, messageID int64, caption string) (int64, error)
}

// NotifyOptions configures the notify_owner tool. Quota, Telegram and Owners
// are required.
type NotifyOptions struct {
	Quota    NoticeQuota
	Telegram NoticeSender
	// Thread, if set, gives the notice the replies that led to the asker's.
	Thread NoticeThread
	// Owners are the owners' Telegram IDs, the only people it writes to.
	Owners []int64
	// Location is where a day begins for the daily limit.
	Location *time.Location
	Now      func() time.Time
}

type notifyArgs struct {
	Owner  string `json:"owner"`
	Goal   string `json:"goal"`
	Reason string `json:"reason"`
}

type notifyResult struct {
	Sent []string `json:"sent"`
	Note string   `json:"note"`
}

// NotifyOwnerTool lets someone in a group have a message passed to the
// bot's owners in a private chat. What is sent is the asker's own words with
// the group and their name, never text the model writes, and only to the
// owners, so it cannot be used to message anyone else. A group may send one
// such message a day, and none without a reason, as the owner asked on
// 2027-01-01, called by a bare "@pronium" under a table of the chat.
func NotifyOwnerTool(opts NotifyOptions) Tool {
	return Tool{
		Name: "notify_owner",
		Description: "Pass the asker's own message to your owners in a private chat. Use it only when someone in a group asks you to tell an owner something (\"@owner ga yoz ...\", \"egangga ayt\") and gives a clear reason worth the owner's time: a fault of yours, a payment or lost cards, a promised prize not given, fraud or serious abuse, an offer or a deal, a matter only an owner can settle. " +
			"Never for an owner's bare @username, \"call the owner\" with no reason, a greeting, a joke, boredom, a wish to chat or begging for gifts: then ask in one short line what it is about, and send nothing. " +
			"owner: the owner's @username if they named one; leave it out for all owners. goal: what the asker wants from the owner, a few plain Uzbek words (\"va'da qilingan 30 ta boxini so'rayapti\"). reason: why, only as they said it, in a few plain Uzbek words; never make one up: with none, do not call this tool. Their words and the talk before them are sent as they were written, at most once per group a day. Never say it was sent unless the tool says so.",
		Schema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"owner": {"type": "string", "description": "The owner's @username, if one is named."},
				"goal": {"type": "string", "description": "What the asker wants from the owner, a few plain Uzbek words."},
				"reason": {"type": "string", "description": "Why, as the asker said it, a few plain Uzbek words; never made up."}
			},
			"required": ["goal", "reason"],
			"additionalProperties": false
		}`),
		GroupOnly: true,
		Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			return notifyOwner(ctx, opts, raw)
		},
	}
}

func notifyOwner(ctx context.Context, opts NotifyOptions, raw json.RawMessage) (any, error) {
	var args notifyArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	caller, ok := CallerFrom(ctx)
	if !ok || !caller.Human || caller.ChatID >= 0 {
		return nil, &DeniedError{Message: noticeNotInAGroup}
	}
	words := strings.TrimSpace(caller.Words)
	if words == "" {
		return nil, &DeniedError{Message: noticeNoWords}
	}
	if !reasoned(caller, words, args) {
		return nil, &DeniedError{Message: noticeGiveReason}
	}
	owners, err := pickOwners(ctx, opts, args.Owner)
	if err != nil {
		return nil, err
	}
	id, ok, err := opts.Quota.ReserveOwnerNotice(ctx, caller.ChatID, caller.UserID, startOfDayIn(opts.now(), opts.Location))
	if err != nil {
		return nil, &InternalError{Err: err, Message: noticeUnavailable}
	}
	if !ok {
		return nil, &DeniedError{Message: noticeOncePerDay}
	}
	text := noticeText(ctx, opts, caller, words, args)
	var sent []string
	notStarted := false
	for _, owner := range owners {
		_, err := opts.Telegram.SendMessage(ctx, telegram.Outgoing{ChatID: owner.id, Text: text})
		var apiErr *telegram.APIError
		switch {
		case err == nil:
			sent = append(sent, owner.label)
			if caller.Media {
				// The text is already with them; a copy that fails leaves
				// them the link to the message.
				_, _ = opts.Telegram.CopyMessage(ctx, owner.id, caller.ChatID, caller.MessageID, "")
			}
		case errors.As(err, &apiErr) && apiErr.Code == http.StatusForbidden:
			notStarted = true
		}
	}
	if len(sent) == 0 {
		// Nothing went out, so the day's message is not spent.
		_ = opts.Quota.ReleaseOwnerNotice(context.WithoutCancel(ctx), id)
		if notStarted {
			return nil, &DeniedError{Message: noticeNotStarted}
		}
		return nil, &DeniedError{Message: noticeUnavailable}
	}
	return notifyResult{Sent: sent, Note: noticeSentNote}, nil
}

var (
	noticeTag = regexp.MustCompile(`@\w+`)
	// noReason is a reason that says there is none, or only that the owner is
	// called.
	noReason = regexp.MustCompile(`(?i)aytilma|aytma|ko['ʻ‘’]?rsatilma|sabab(?:i)?\s*(?:yo['ʻ‘’]?q|noma)|noma['ʻ‘’]?lum|не\s+(?:указ|назв|сказ)|^(?:\S+\s+){0,2}(?:chaqir|yo['ʻ‘’]?qla)\S*$`)
)

// reasoned reports whether the asker gave a reason to bother an owner. The
// model may make one up for a bare @username, so that alone, or in answer to
// the bot, is none whatever the model says.
func reasoned(caller Caller, words string, args notifyArgs) bool {
	reason := strings.Join(strings.Fields(args.Reason), " ")
	if reason == "" || noReason.MatchString(reason) {
		return false
	}
	bare := strings.Trim(noticeTag.ReplaceAllString(words, ""), " \n\t.,!?") == ""
	return !bare || caller.Target != nil && !caller.Target.IsBot
}

type ownerChat struct {
	id    int64
	label string
}

// pickOwners is the owner named by @username, or every owner. Usernames are
// matched against Telegram's own record of each owner's chat, never against
// a name anyone types: the ID is what makes an owner.
func pickOwners(ctx context.Context, opts NotifyOptions, named string) ([]ownerChat, error) {
	named = strings.TrimPrefix(strings.TrimSpace(named), "@")
	var owners []ownerChat
	for _, id := range opts.Owners {
		label := "owner"
		if chat, err := opts.Telegram.GetChat(ctx, id); err == nil && chat.Username != "" {
			label = "@" + chat.Username
			if named != "" && !strings.EqualFold(chat.Username, named) {
				continue
			}
		} else if named != "" {
			continue
		}
		owners = append(owners, ownerChat{id: id, label: label})
	}
	if len(owners) == 0 {
		return nil, &DeniedError{Message: noticeNotAnOwner}
	}
	return owners, nil
}

// noticeText is what an owner gets: the group; what the asker wants and
// why, as the model read it; then the talk as a chat reads, oldest first,
// ending with the asker's words, which 👉 marks; and a link to them in a
// supergroup. The message they answered and the replies before it come
// first, without which a reply such as "Nohaqlik" says nothing of what it
// is about (2026-11-27); the owners chose this layout from three on
// 2026-12-15, finding the labelled parts before it hard to follow. Goal and
// reason are the model's few words, cut short and kept to a line; the talk
// is only what was written.
func noticeText(ctx context.Context, opts NotifyOptions, caller Caller, words string, args notifyArgs) string {
	group := "guruh"
	if chat, err := opts.Telegram.GetChat(ctx, caller.ChatID); err == nil && chat.Title != "" {
		group = "**«" + plainMarks(chat.Title) + "»** guruhi"
	}
	var lines []string
	if replied := repliedTo(caller); replied != "" {
		lines = append(threadBefore(ctx, opts, caller), replied)
	}
	lines = append(lines, chatLine(askerMark, caller.Name, cutRunes(words, maxNoticeRunes)))
	text := "📩 " + group + "dan\n\n" +
		"🎯 **Maqsad:** " + plainMarks(summaryLine(args.Goal, noticeNoGoal)) + "\n" +
		"❓ **Sabab:** " + plainMarks(summaryLine(args.Reason, "")) + "\n\n" +
		"💬 **Dialog:**\n\n" + strings.Join(lines, "\n\n")
	if link := messageLink(caller.ChatID, caller.MessageID); link != "" {
		text += "\n\n🔗 " + link
	}
	return text
}

const (
	// summaryRunes is the most a notice's goal or reason holds.
	summaryRunes = 120
	noticeNoGoal = "sizga yozmoqchi"
)

// summaryLine is the model's goal or reason as one short line, or empty's
// stand-in.
func summaryLine(text, empty string) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return empty
	}
	return cutRunes(text, summaryRunes)
}

// A notice's talk marks each line by who said it, the name in bold and a
// blank line between lines, so that each stands apart, as the owners asked
// on 2026-12-15.
const (
	noticeBot  = "Maria"
	botMark    = "🤖"
	memberMark = "👤"
	askerMark  = "👉"
)

// repliedTo is the line of the message the caller answered, by someone
// else: their own is already in their words.
func repliedTo(caller Caller) string {
	target := caller.Target
	if target == nil || target.UserID == caller.UserID || strings.TrimSpace(target.Text) == "" {
		return ""
	}
	mark, who := memberMark, target.Name
	if target.IsBot {
		mark, who = botMark, noticeBot
	}
	return chatLine(mark, who, cutRunes(strings.TrimSpace(target.Text), threadLineRunes))
}

// chatLine is one line of a notice's talk: whose it is, their name in bold
// and what they said, its bold and code marks taken off so that nothing a
// member or the bot wrote restyles the notice; a member whose name was not
// kept is "A'zo".
func chatLine(mark, who, words string) string {
	who = plainMarks(strings.TrimSpace(who))
	if who == "" {
		who = "A'zo"
	}
	return mark + " **" + who + ":** " + plainMarks(words)
}

// plainMarks is text without the Markdown marks that would restyle a
// notice: bold, code and the collapsed quote's.
var plainMarks = strings.NewReplacer("**", "", "__", "", "`", "", telegram.QuoteMark, "").Replace

// threadBefore is the replies that led to the message the caller answered,
// oldest first, followed back through the group's thread with the bot: a
// reply such as "Hal qilmayaptida" to the bot's "@pronium is here" says
// nothing of a debt of 30 boxes three replies back (2026-12-14). A message
// that was not written to the bot is not stored, but the reply to it
// quoted it, and is read from that quote.
func threadBefore(ctx context.Context, opts NotifyOptions, caller Caller) []string {
	if opts.Thread == nil || caller.Target == nil || caller.Target.MessageID == 0 {
		return nil
	}
	thread, err := opts.Thread.GroupThread(ctx, caller.ChatID, threadRead)
	if err != nil {
		return nil
	}
	byID := make(map[int64]storage.ThreadMessage, len(thread))
	for _, m := range thread {
		if _, seen := byID[m.MessageID]; !seen {
			byID[m.MessageID] = m
		}
	}
	var lines []string
	cur, ok := byID[caller.Target.MessageID]
	for ok && cur.ReplyTo != 0 && len(lines) < threadSteps {
		parent, found := byID[cur.ReplyTo]
		if !found {
			if who, quoted := quotedMember(cur.Content); who != "" {
				lines = append(lines, threadLine(memberMark, who, quoted))
			}
			break
		}
		mark, who, words := botMark, noticeBot, parent.Content
		if !parent.Bot {
			mark, who, words = memberMark, parent.Author, ownWords(parent.Content, parent.Author)
		}
		lines = append(lines, threadLine(mark, who, words))
		cur = parent
	}
	slices.Reverse(lines)
	return lines
}

func threadLine(mark, who, words string) string {
	return chatLine(mark, who, cutRunes(strings.TrimSpace(words), threadLineRunes))
}

// ownWords is what a member wrote, from their message as stored: past the
// quote of what they answered, and without their name in front.
func ownWords(content, author string) string {
	if _, after, ok := strings.Cut(content, QuoteEnd+"\n\n"); ok {
		content = after
	}
	return strings.TrimPrefix(content, author+": ")
}

// quotedMember is the author and text of a member's message that a stored
// message quoted, or empty when it quoted none, or the bot.
func quotedMember(content string) (string, string) {
	header, rest, ok := strings.Cut(content, "\n")
	if !ok {
		return "", ""
	}
	quoted, _, ok := strings.Cut(rest, "\n"+QuoteEnd)
	if !ok {
		return "", ""
	}
	for _, format := range []string{QuoteFromMember, QuoteCalledOn} {
		before, _, _ := strings.Cut(format, "%s")
		name, ok := strings.CutPrefix(header, before)
		if !ok {
			continue
		}
		if name, _, ok = strings.Cut(name, " that the user"); ok && name != "" {
			return name, quoted
		}
	}
	return "", ""
}

// messageLink is a link to a message in a supergroup, which opens for the
// group's members; other chats have none.
func messageLink(chatID, messageID int64) string {
	id, ok := strings.CutPrefix(strconv.FormatInt(chatID, 10), "-100")
	if !ok || messageID == 0 {
		return ""
	}
	return "https://t.me/c/" + id + "/" + strconv.FormatInt(messageID, 10)
}

func (opts NotifyOptions) now() time.Time {
	if opts.Now != nil {
		return opts.Now()
	}
	return time.Now()
}

// startOfDayIn is the midnight that began the day of t in location.
func startOfDayIn(t time.Time, location *time.Location) time.Time {
	if location == nil {
		location = time.UTC
	}
	t = t.In(location)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, location)
}

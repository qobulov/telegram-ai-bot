package tools

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"telegram-ai-bot/internal/telegram"
)

const (
	// maxPostRunes is the most a post holds, within Telegram's 4096.
	maxPostRunes = 4000

	postNotOwner    = "only the bot's owners may have you post into a group"
	postNoGroup     = "name the group by its chat_id from bot_database groups"
	postNoText      = "there is no text to post: give the owner's words"
	postTooLong     = "the text is too long for one message; ask the owner for a shorter one"
	postUnavailable = "Telegram did not take the message: you may not be in that group, or may not write there"
	postSentNote    = "Posted as written. Tell the owner in one short line which group it went to, with the link if there is one."
)

// PostSender looks up a group and writes in it.
type PostSender interface {
	GetChat(ctx context.Context, chatID int64) (telegram.Chat, error)
	SendMessage(ctx context.Context, msg telegram.Outgoing) (int64, error)
}

type postArgs struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
}

type postResult struct {
	Group string `json:"group"`
	Link  string `json:"link,omitempty"`
	Note  string `json:"note"`
}

// PostToGroupTool lets the bot's owners, and only them, have a message of
// theirs posted in a group the bot is in, from anywhere, as an
// announcement: an owner asked for "gin ga ozor berishma" in another group
// on 2026-12-15 and was told the bot could not. It writes only what the
// owner gave, in a group they name by its id.
func PostToGroupTool(telegramClient PostSender) Tool {
	return Tool{
		Name: "post_to_group",
		Description: "Owners only: post a message in a group you are in, as an announcement, when an owner asks you to send, write or announce something there (\"shu gapni X guruhga jo'nat\", \"e'lon qilib qo'y\"). " +
			"chat_id: the group's id from bot_database groups, matched by its title; if two titles fit, ask the owner which. " +
			"text: exactly the words the owner gave to post, as they wrote them, without quotes around them and nothing of yours added; never post what anyone else asked for. " +
			"Never say it was posted unless the tool says so.",
		Schema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"chat_id": {"type": "integer", "description": "The group's id, from bot_database groups."},
				"text": {"type": "string", "description": "The owner's words to post, as written."}
			},
			"required": ["chat_id", "text"],
			"additionalProperties": false
		}`),
		OwnerOnly: true,
		Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			return postToGroup(ctx, telegramClient, raw)
		},
	}
}

func postToGroup(ctx context.Context, telegramClient PostSender, raw json.RawMessage) (any, error) {
	var args postArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	caller, ok := CallerFrom(ctx)
	if !ok || !caller.Owner {
		return nil, &DeniedError{Message: postNotOwner}
	}
	if args.ChatID >= 0 {
		return nil, &DeniedError{Message: postNoGroup}
	}
	text := strings.TrimSpace(args.Text)
	switch {
	case text == "":
		return nil, &DeniedError{Message: postNoText}
	case utf8.RuneCountInString(text) > maxPostRunes:
		return nil, &DeniedError{Message: postTooLong}
	}
	chat, err := telegramClient.GetChat(ctx, args.ChatID)
	if err != nil {
		return nil, &DeniedError{Message: postUnavailable}
	}
	id, err := telegramClient.SendMessage(ctx, telegram.Outgoing{ChatID: args.ChatID, Text: text})
	if err != nil {
		return nil, &DeniedError{Message: postUnavailable}
	}
	return postResult{Group: chat.Title, Link: messageLink(args.ChatID, id), Note: postSentNote}, nil
}

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"telegram-ai-bot/internal/storage"
)

const (
	// maxMembersListed bounds the list, the most recently seen first: a
	// long list costs the model more than it helps.
	maxMembersListed = 200
	// memberEntryBytes is the most a listed member takes besides the texts.
	memberEntryBytes = 150
	// memberTagBytes is the most a tag takes besides its name: the link to
	// an ID of up to 19 digits.
	memberTagBytes = 50
	// membersOutputBytes fits maxMembersListed members, each name at its
	// longest and cut with "…", written twice for a member tagged by it, and
	// the notes.
	membersOutputBytes = maxMembersListed*((2*maxAdminNameRunes+maxAdminUsernameRunes+2)*maxEncodedRuneBytes+memberEntryBytes+memberTagBytes) + 1500
	memberTimeLayout   = "2 Jan 15:04"
)

const (
	membersNotInAGroup  = "this works only in a group"
	membersUnavailable  = "the list of members I have seen could not be read just now; try again later"
	membersNote         = "These are the members I have seen in this group, most recently seen first: by their messages, by joining, or by Telegram telling me. It is not everyone: members who have not written or joined since I started keeping the list are missing. known is how many I have seen; total, when given, is how many members the group has. role marks admins; a member without a role is a regular member, except your owners, who are never regular members. Never guess about anyone not listed."
	membersNoAdminsNote = "The admins could not be checked just now, so roles are missing."
	membersCutNote      = "%d more members I have seen are left out of this list."
	// membersNotAdminNote is for an asker who is not an admin, as the owners
	// asked on 2026-11-24: calling everyone is for admins, and an answer
	// tagging more than three members for anyone else is sent with its
	// tags as plain names.
	membersNotAdminNote = "The asker is not an admin of this group: calling, waking or tagging everyone, or more than three members at once, is for admins only. If they ask for that, say so kindly in one line and tag no one; list names without @ or tags. Tagging one to three members they name is fine."
)

// MemberLister reads the members seen in a group.
type MemberLister interface {
	GroupMembers(ctx context.Context, chatID int64, limit int) ([]storage.GroupMember, int, error)
}

// GroupCounter asks Telegram for a group's size and its admins.
type GroupCounter interface {
	GetChatMemberCount(ctx context.Context, chatID int64) (int, error)
	AdminLister
}

// MembersOptions configures the group_members tool. Store and Telegram are
// required.
type MembersOptions struct {
	Store    MemberLister
	Telegram GroupCounter
	// Owners are the bot's owners by Telegram ID.
	Owners map[int64]bool
	// Location is the time zone of the times reported.
	Location *time.Location
}

type memberEntry struct {
	Name     string `json:"name,omitempty"`
	Username string `json:"username,omitempty"`
	Role     string `json:"role,omitempty"`
	Owner    bool   `json:"owner,omitempty"`
	Bot      bool   `json:"bot,omitempty"`
	LastSeen string `json:"last_seen,omitempty"`
	// Tag tags a member without a @username: written as it is, it becomes
	// their name, linked so that Telegram tells them.
	Tag string `json:"tag,omitempty"`
}

type membersResult struct {
	Known   int           `json:"known"`
	Total   int           `json:"total,omitempty"`
	Members []memberEntry `json:"members"`
	Note    string        `json:"note"`
}

// memberTag is how the model tags a member without a @username: the
// telegram client sends it as their name linked to their ID. Brackets in
// the name would end the link early, so they are dropped.
func memberTag(name string, userID int64) string {
	name = strings.NewReplacer("[", "", "]", "", "\n", " ").Replace(name)
	if strings.TrimSpace(name) == "" {
		name = "member"
	}
	return fmt.Sprintf("[%s](tg://user?id=%d)", name, userID)
}

// MembersTool lets anyone in a group ask who is in it. The Bot API cannot
// list a group's members, so the bot keeps the list of those it has seen;
// the group is the one the turn is in, never one the model names.
func MembersTool(opts MembersOptions) Tool {
	return Tool{
		Name:           "group_members",
		Description:    "The members you have seen in this group, admins marked, and the group's member count, when someone asks who is in the group or how many (group_admins lists only the admins). Also for one of your owners who wants members called or tagged, or an admin who wants everyone called (\"hammani chaqir\" or \"botlarni chaqir\" to a game is everyone, \"bot\" being gamers' word for a weak player, tagged in one invitation), never for a member who wants another one called, who can write the @username themselves: tag them by the @username listed, or one without it by writing their tag exactly as listed, such as [Mayor](tg://user?id=123).",
		Schema:         json.RawMessage(`{"type": "object", "properties": {}, "additionalProperties": false}`),
		GroupOnly:      true,
		MaxOutputBytes: membersOutputBytes,
		Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			return listMembers(ctx, opts, raw)
		},
	}
}

func listMembers(ctx context.Context, opts MembersOptions, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	caller, ok := CallerFrom(ctx)
	if !ok || caller.ChatID >= 0 {
		return nil, &DeniedError{Message: membersNotInAGroup}
	}
	members, known, err := opts.Store.GroupMembers(ctx, caller.ChatID, maxMembersListed)
	if err != nil {
		return nil, &InternalError{Err: err, Message: membersUnavailable}
	}
	// Telegram's answers only add to the list: without them it still stands.
	total, _ := opts.Telegram.GetChatMemberCount(ctx, caller.ChatID)
	admins, adminErr := opts.Telegram.GetChatAdministrators(ctx, caller.ChatID)
	roles := map[int64]string{}
	unseen := map[int64]bool{}
	for _, admin := range admins {
		if admin.User != nil && !admin.IsAnonymous {
			roles[admin.User.ID] = admin.Status
			unseen[admin.User.ID] = true
		}
	}
	location := opts.Location
	if location == nil {
		location = time.UTC
	}
	result := membersResult{Known: known, Total: total, Members: make([]memberEntry, 0, len(members))}
	for _, m := range members {
		entry := memberEntry{
			Name:     cutRunes(strings.TrimSpace(m.FirstName), maxAdminNameRunes),
			Role:     roles[m.UserID],
			Owner:    opts.Owners[m.UserID],
			Bot:      m.IsBot,
			LastSeen: m.LastSeen.In(location).Format(memberTimeLayout),
		}
		if m.Username != "" {
			entry.Username = cutRunes("@"+m.Username, maxAdminUsernameRunes)
		} else if !m.IsBot {
			entry.Tag = memberTag(entry.Name, m.UserID)
		}
		result.Members = append(result.Members, entry)
		delete(unseen, m.UserID)
	}
	// Admins who never wrote are members all the same, bots such as this one
	// aside. When the list is cut, one missing from it may be among those
	// left out, so none is added.
	for _, admin := range admins {
		if admin.User == nil || admin.IsAnonymous || admin.User.IsBot || !unseen[admin.User.ID] || known > len(members) || len(result.Members) >= maxMembersListed {
			continue
		}
		entry := memberEntry{Name: cutRunes(strings.TrimSpace(admin.User.FirstName), maxAdminNameRunes), Role: admin.Status,
			Owner: opts.Owners[admin.User.ID], Bot: admin.User.IsBot}
		if admin.User.Username != "" {
			entry.Username = cutRunes("@"+admin.User.Username, maxAdminUsernameRunes)
		}
		result.Members = append(result.Members, entry)
		result.Known++
	}
	notes := []string{membersNote}
	if adminErr != nil {
		notes = append(notes, membersNoAdminsNote)
	} else if roles[caller.UserID] == "" && !caller.Owner && !opts.Owners[caller.UserID] {
		notes = append(notes, membersNotAdminNote)
	}
	if leftOut := known - len(members); leftOut > 0 {
		notes = append(notes, fmt.Sprintf(membersCutNote, leftOut))
	}
	result.Note = strings.Join(notes, " ")
	return result, nil
}

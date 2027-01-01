package service

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// labelMarks are what would break the tag's [label](link).
var labelMarks = strings.NewReplacer("[", "", "]", "", "(", "", ")", "", "\n", " ", "*", "", "`", "")

// mentionMember tags a member by ID, which reaches them with or without a
// @username: their first name, without the @username the log adds.
func mentionMember(userID int64, name string) string {
	if at := strings.Index(name, " @"); at >= 0 {
		name = name[:at]
	}
	name = strings.TrimSpace(labelMarks.Replace(name))
	if utf8.RuneCountInString(name) > 32 {
		name = string([]rune(name)[:32])
	}
	if name == "" {
		name = "👤"
	}
	return "[" + name + "](tg://user?id=" + strconv.FormatInt(userID, 10) + ")"
}

// maxMemberTags is how many members an answer may tag for someone who is
// not an admin, as the owners asked on 2026-11-24: calling everyone is for
// the group's admins, the bot's admins and its owners.
const maxMemberTags = 3

var (
	usernameTag = regexp.MustCompile(`(^|[^\w@])@([A-Za-z][A-Za-z0-9_]{3,31})\b`)
	idTag       = regexp.MustCompile(`\[([^\]\n]*)\]\(tg://user\?id=\d+\)`)
)

// memberTags counts the members text tags, by @username or by ID.
func memberTags(text string) int {
	seen := map[string]bool{}
	for _, m := range usernameTag.FindAllStringSubmatch(text, -1) {
		seen[strings.ToLower(m[2])] = true
	}
	for _, m := range idTag.FindAllString(text, -1) {
		seen[m] = true
	}
	return len(seen)
}

// untagged is text with its tags written as plain names, which tell no one.
func untagged(text string) string {
	text = idTag.ReplaceAllString(text, "$1")
	return usernameTag.ReplaceAllString(text, "$1$2")
}

// withoutMassTags is the answer for the group, with its tags written as
// plain names when it tags more than maxMemberTags members for someone who
// is not an admin.
func (s *Service) withoutMassTags(ctx context.Context, in incoming, text string) string {
	if !in.group || memberTags(text) <= maxMemberTags || s.opts.IsAdmin(in.userID) || s.isOwner(in.msg.From) || s.isAdminAsking(ctx, in) {
		return text
	}
	s.opts.Logger.Info("an answer's tags were removed: tagging many is for admins", "user_id", in.userID, "chat_id", in.scope.ChatID)
	return untagged(text)
}

// Asked to call someone, the bot does not, as the owners asked on
// 2026-12-29: the asker can write the @username themselves. The model is
// told so; what follows holds when it tags all the same.
var (
	callWords = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:chaqir|chakir|чақир|чакир|uyg['ʻ‘’]?ot|уйғот|позов|[oa]tmet|[оа]тмет|(?:teg|tag|тег)\s*(?:qil|qb|qiv|қил|кил|қив|кив|ни))`)
	// nameWords are "call me Boss", which is about a name: "Boss deb chaqir".
	nameWords = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:deb|db|деб|дб)\s+(?:chaqir|chakir|чақир|чакир)`)
	everyone  = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:hamma|barcha|ҳамма|хамма|барча|всех|everyone)`)
	// summons is an answer that speaks to the one called.
	summons = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:sizni|sizga|seni|senga|сизни|сизга|сени|сенга|вас|вам|тебя|you)(?:[^\p{L}]|$)`)
)

var textCallThemYourself = localText{
	uz: "O'zingiz @username'ini yozib chaqirib qo'ya qoling 🙂",
	ru: "Позовите сами, просто напишите @username 🙂",
	en: "You can call them yourself, just write their @username 🙂",
}

// asksToCall reports a request to call or tag someone.
func asksToCall(text string) bool {
	return callWords.MatchString(text) && !nameWords.MatchString(text)
}

// withoutCalls is the answer to a member who asked to call someone, without
// what would: a tag, or a reply to that member's message. A summons becomes
// textCallThemYourself, and any other answer keeps its words. The bot's
// owners are obeyed, a group's admin may have everyone called, and an owner
// of the bot may be tagged, as asking for them has rules of its own.
func (s *Service) withoutCalls(ctx context.Context, in incoming, out outcome) outcome {
	if !in.group || !asksToCall(in.text) || !(out.toReplied || s.tagsNonOwner(out.text)) || s.isOwner(in.msg.From) {
		return out
	}
	if everyone.MatchString(in.text) && (s.opts.IsAdmin(in.userID) || s.isAdminAsking(ctx, in)) {
		return out
	}
	s.opts.Logger.Info("an answer's call was removed: members call each other themselves", "user_id", in.userID, "chat_id", in.scope.ChatID)
	out.toReplied, out.toName = false, ""
	if summons.MatchString(out.text) {
		out.text = textCallThemYourself.to(in)
	} else {
		out.text = untagged(out.text)
	}
	return out
}

// withoutStaffTags is the answer to a member who is no staff, with the tags
// of the group's admins and moderators written as plain names, as the owners
// asked on 2026-12-29, and the owners' with them, as they asked on
// 2027-01-01. When they cannot be listed, no tag is left.
func (s *Service) withoutStaffTags(ctx context.Context, in incoming, text string) string {
	if !in.group || memberTags(text) == 0 || s.opts.AdminList == nil || s.isStaff(ctx, in) {
		return text
	}
	staff, err := s.staff(ctx, in.scope.ChatID)
	if err != nil {
		s.opts.Logger.Warn("could not list the staff; an answer's tags were removed", "chat_id", in.scope.ChatID, "error", err)
		return untagged(text)
	}
	usernames, links := map[string]bool{}, map[string]bool{}
	for _, owner := range s.opts.OwnerUsernames {
		usernames[strings.ToLower(owner)] = true
	}
	for _, m := range staff {
		if m.username != "" {
			usernames[strings.ToLower(m.username)] = true
		}
		links["(tg://user?id="+strconv.FormatInt(m.id, 10)+")"] = true
	}
	text = idTag.ReplaceAllStringFunc(text, func(tag string) string {
		if links[tag[strings.LastIndex(tag, "("):]] {
			return untagged(tag)
		}
		return tag
	})
	return usernameTag.ReplaceAllStringFunc(text, func(tag string) string {
		if usernames[strings.ToLower(tag[strings.Index(tag, "@")+1:])] {
			return untagged(tag)
		}
		return tag
	})
}

// tagsNonOwner reports a tag in text of anyone but the bot's owners.
func (s *Service) tagsNonOwner(text string) bool {
	if idTag.MatchString(text) {
		return true
	}
	for _, m := range usernameTag.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(s.opts.OwnerUsernames, strings.ToLower(m[2])) {
			return true
		}
	}
	return false
}

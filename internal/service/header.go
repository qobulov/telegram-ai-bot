package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// BotRightsSource tells which admin rights the bot holds in a group, by
// their Bot API names; none when it is not an admin there.
type BotRightsSource interface {
	BotRights(ctx context.Context, chatID int64) ([]string, error)
}

const (
	// headerDateLayout is how the header gives the time, in words a model
	// cannot misread as another date format.
	headerDateLayout = "Monday 2 January 2006, 15:04"
	// groupAbilities tells the model, every group turn, what it can and
	// cannot do. Without it the model claimed things it has no means to do
	// or know: messages "sent to all groups", groups "joined", photos "seen".
	// It once said the bot remembers nothing older than the group's recent
	// lines, which its own replayed conversation contradicts; that is
	// marked with the hours or days that passed in it instead.
	groupAbilities = "You can reply here, react with one emoji, and use your tools. You cannot see read receipts, who is online or the full member list (group_admins lists the admins, group_members the members you have seen, catch_up the day's messages for a recap, group_stats who wrote the most), read other chats or private chats except through your tools, open links or join groups. Your earlier talk here comes back to you as the conversation before this message, marked where hours or days passed in it; anything older you know only from a rule or a tool."
	rightsUnknown  = "Your admin rights here are unknown."
	notAnAdmin     = "You are not an admin here."
	// noToolRights is said of a bot that is an admin, but holds none of the
	// rights its tools use.
	noToolRights = "You are an admin here, without the rights to delete messages, ban and mute members or pin messages."
	// rightsLookupTimeout bounds learning the bot's rights, which may mean
	// asking Telegram. Past it the header says they are unknown rather than
	// hold up the answer.
	rightsLookupTimeout = 5 * time.Second
)

// chatHeader is the first part of a turn's context: where the model is, the
// time there, and in a group what it may do. It is given for this turn only
// and never stored, so the time and the rights are always the current ones.
func (s *Service) chatHeader(ctx context.Context, in incoming) string {
	now := s.opts.Now().In(s.opts.Location)
	date := "Now: " + now.Format(headerDateLayout) + " (" + s.opts.Location.String() + ")."
	if !in.group {
		return "[" + date + "]"
	}
	return `[About this chat: the group "` + inQuotes(in.msg.Chat.Title) + `". ` + date + "\n" +
		s.rightsLine(ctx, in.scope.ChatID) + "\n" +
		groupAbilities + "]"
}

// inQuotes folds text that the header puts inside double quotes, a group's
// title or an owner's form of address, onto one line. Admins, and members
// where the group allows it, can rename a group: a double quote in the title
// would close the quote and let the rest pass for the header's own words,
// such as admin rights the bot does not hold. So double quotes become single
// ones.
func inQuotes(text string) string {
	return strings.ReplaceAll(oneLine(text), `"`, "'")
}

// rightsLine says which admin rights the bot holds in the group. When they
// cannot be learned it says so rather than guess: the model must neither
// promise an action it cannot take nor refuse one it can.
func (s *Service) rightsLine(ctx context.Context, chatID int64) string {
	if s.opts.BotRights == nil {
		return rightsUnknown
	}
	ctx, cancel := context.WithTimeout(ctx, rightsLookupTimeout)
	defer cancel()
	rights, err := s.opts.BotRights.BotRights(ctx, chatID)
	if err != nil {
		s.opts.Logger.Warn("could not learn the bot's admin rights", "chat_id", chatID, "error", err)
		return rightsUnknown
	}
	words := rightsInWords(rights)
	switch {
	case len(rights) == 0:
		return notAnAdmin
	case words == "":
		return noToolRights
	}
	return "Your admin rights here: " + words + "."
}

const (
	rulesOpening = "[Standing rules from your owners for this group:"
	// ruleDayLayout dates an instruction; ruleTimeLayout, an ignore, which
	// is often for hours rather than days.
	ruleDayLayout  = "2 Jan"
	ruleTimeLayout = "2 Jan 15:04"
)

// rulesHeader follows chatHeader: the owners' standing rules for a group,
// its instructions and then the members not to answer. It is "" when there
// are none. Rules are given with every turn, so the model cannot forget
// them as it forgets what scrolled out of the log.
func (s *Service) rulesHeader(rules []storage.GroupRule, in incoming) string {
	var parts []string
	if in.group {
		if lines := s.ruleLines(rules); len(lines) > 0 {
			parts = append(parts, rulesOpening+"\n"+strings.Join(lines, "\n")+"]")
		}
	}
	return strings.Join(parts, "\n")
}

// ProfileBook reads what each person asked the bot to remember about
// talking to them.
type ProfileBook interface {
	Profile(ctx context.Context, userID int64) (storage.UserProfile, error)
}

// profileLine tells the model how to talk to the person writing: by the
// call name on their users row, in every chat, which for an owner is the
// form of address they asked for; "siz", for everyone, is the persona's, even for someone
// who swore at the bot, as the owners decided on 2026-11-21. The name says
// how to call them, not that every reply must: told it as a must, the model
// opened or ended most replies with it. It is "" when there is nothing to tell.
func (s *Service) profileLine(ctx context.Context, in incoming) string {
	if in.fromBot {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, logTimeout)
	defer cancel()
	var lines []string
	if name := s.callName(ctx, in.userID); name != "" {
		lines = append(lines, s.nameLine(name, in))
	}
	lines = append(lines, s.othersNames(ctx, in)...)
	if place := s.placeOf(ctx, in); place != "" {
		lines = append(lines, `[The person writing is roughly in "`+inQuotes(place)+`", judged from where they last opened one of the bot's apps or games. When they ask about the weather, the time or anything local without naming a place, answer for this place, passing its town to get_weather. Do not bring it up otherwise. You do not know their IP address or any address of theirs: never give or guess one.]`)
	}
	if device := s.deviceOf(ctx, in); device != "" {
		lines = append(lines, `[The person writing last opened one of the bot's apps or games on "`+inQuotes(device)+`". Use it when they ask about their phone or device, or for advice that depends on it; do not bring it up otherwise.]`)
	}
	return strings.Join(lines, "\n")
}

// PlaceBook tells roughly where a person is: a town, region and country,
// never an address.
type PlaceBook interface {
	UserPlace(ctx context.Context, userID int64) (storage.UserPlace, bool, error)
}

// placeOf is where the person writing is, as "town, region, country" with
// the parts known, or "" when it is not known or cannot be read.
func (s *Service) placeOf(ctx context.Context, in incoming) string {
	if s.opts.Places == nil {
		return ""
	}
	p, ok, err := s.opts.Places.UserPlace(ctx, in.userID)
	if err != nil {
		s.opts.Logger.Warn("could not read where a person is", "user_id", in.userID, "error", err)
		return ""
	}
	if !ok {
		return ""
	}
	var parts []string
	for _, part := range []string{p.City, p.Region, p.Country} {
		if part != "" && !slices.Contains(parts, part) {
			parts = append(parts, oneLine(part))
		}
	}
	return strings.Join(parts, ", ")
}

// DeviceBook tells what device a person last opened the bot's apps on.
type DeviceBook interface {
	UserDevice(ctx context.Context, userID int64) (storage.UserDevice, bool, error)
}

// deviceOf is the device of the person writing, as "model, system", or ""
// when it is not known or cannot be read.
func (s *Service) deviceOf(ctx context.Context, in incoming) string {
	if s.opts.Devices == nil {
		return ""
	}
	d, ok, err := s.opts.Devices.UserDevice(ctx, in.userID)
	if err != nil {
		s.opts.Logger.Warn("could not read a person's device", "user_id", in.userID, "error", err)
		return ""
	}
	if !ok {
		return ""
	}
	var parts []string
	for _, part := range []string{d.Model, d.OS} {
		if part != "" {
			parts = append(parts, oneLine(part))
		}
	}
	return strings.Join(parts, ", ")
}

// callName is the name the person writing asked to be called, "" when they
// asked for none or it cannot be read.
func (s *Service) callName(ctx context.Context, userID int64) string {
	if s.opts.Profiles == nil {
		return ""
	}
	p, err := s.opts.Profiles.Profile(ctx, userID)
	if err != nil {
		s.opts.Logger.Warn("could not read a profile", "user_id", userID, "error", err)
		return ""
	}
	return p.CallName
}

// maxOthersNamed is how many people other than the writer a turn tells the
// call names of.
const maxOthersNamed = 3

// othersNames tells the model the call names of the people the message is
// about: the author of the message it replies to (or, for a reply to the
// bot's own answer, whom that answer was to) and the members it tags
// without a @username. Told only the writer's, the model called Yashnar by
// his Telegram name when an owner, replying to him, asked for a poem for
// him, and asked "why otam?" about its answer to him it made up a meaning
// (2026-12-10).
func (s *Service) othersNames(ctx context.Context, in incoming) []string {
	var lines []string
	for _, p := range s.peopleSpokenOf(ctx, in) {
		name := s.callName(ctx, p.id)
		if name == "" {
			continue
		}
		lines = append(lines, `[`+inQuotes(p.label)+` is called "`+inQuotes(name)+`": if you name them, use that, never their Telegram name.]`)
	}
	return lines
}

// spokenOf is a person a message is about, and how the model sees them.
type spokenOf struct {
	id    int64
	label string
}

// peopleSpokenOf are the people a message is about, the writer, bots and
// repeats left out, at most maxOthersNamed.
func (s *Service) peopleSpokenOf(ctx context.Context, in incoming) []spokenOf {
	var candidates []spokenOf
	if replied := in.msg.ReplyToMessage; replied != nil && replied.From != nil {
		if replied.From.IsBot {
			candidates = append(candidates, s.answeredBy(ctx, in, replied.MessageID)...)
		} else {
			candidates = append(candidates, spokenOf{replied.From.ID, personLabel(replied.From)})
		}
	}
	for _, e := range append(in.msg.Entities, in.msg.CaptionEntities...) {
		if e.Type == "text_mention" && e.User != nil && !e.User.IsBot {
			candidates = append(candidates, spokenOf{e.User.ID, personLabel(e.User)})
		}
	}
	var people []spokenOf
	for _, p := range candidates {
		if p.id == 0 || p.id == in.userID || len(people) == maxOthersNamed {
			continue
		}
		if !slices.ContainsFunc(people, func(q spokenOf) bool { return q.id == p.id }) {
			people = append(people, p)
		}
	}
	return people
}

// answeredBy is the person the bot's message botMessageID answered in the
// group, none when it is not known.
func (s *Service) answeredBy(ctx context.Context, in incoming, botMessageID int64) []spokenOf {
	if !in.group || s.opts.Answers == nil {
		return nil
	}
	author, err := s.opts.Answers.AnsweredAuthor(ctx, in.scope.ChatID, botMessageID)
	if err != nil {
		if !errors.Is(err, storage.ErrUnknownAuthor) {
			s.opts.Logger.Warn("could not find whom an answer was to", "chat_id", in.scope.ChatID, "error", err)
		}
		return nil
	}
	return []spokenOf{{author.ID, author.Name}}
}

// personLabel is how a member is shown to the model: their name and
// @username, as the chat log shows them.
func personLabel(user *telegram.User) string {
	label := strings.TrimSpace(user.FirstName)
	if user.Username != "" {
		label = strings.TrimSpace(label + " @" + user.Username)
	}
	return label
}

// guardLines tell the model what a guard on in the group does without it.
var guardLines = map[string]string{
	storage.RuleSpamGuard:   "Known spammers (CAS, lols.bot) are banned here in code, not by you.",
	storage.RuleLinkGuard:   "Links to malware or phishing (Google Safe Browsing, URLhaus) are deleted here in code, not by you.",
	storage.RuleImageGuard:  "Nude pictures are deleted here in code, from anyone, not by you, even as a sticker, GIF or file; other stickers and GIFs are allowed.",
	storage.RuleJoinCaptcha: "People asking to join are sent a button in private, in code, not by you: pressed within 10 minutes it lets them in, and otherwise they are declined.",
	storage.RuleFloodGuard:  "A member who floods the group, sending many messages within seconds or the same one again and again, has them deleted and is muted here in code, not by you: 10 minutes, then an hour, then a day.",
}

// ruleLines lists the instructions, then the ignored members. Each is folded
// onto one line without square brackets, so that it cannot close the rules'
// bracket and pass for something else.
func (s *Service) ruleLines(rules []storage.GroupRule) []string {
	var instructions, ignores []string
	for _, r := range rules {
		switch r.Kind {
		case storage.RuleInstruction:
			line := fmt.Sprintf("- (#%d) %s", r.ID, oneLine(r.Text))
			if r.UserID != 0 && r.UserName != "" {
				line = fmt.Sprintf("- (#%d) About %s: %s", r.ID, oneLine(r.UserName), oneLine(r.Text))
			}
			if !r.ExpiresAt.IsZero() {
				line += " (until " + r.ExpiresAt.In(s.opts.Location).Format(ruleDayLayout) + ")"
			}
			instructions = append(instructions, line)
		case storage.RuleSwearGuard:
			calls := "the group's creator"
			if r.UserName != "" {
				calls = oneLine(r.UserName)
			}
			instructions = append(instructions, "- Swearing is watched here in code, not by you: a member's first insult gets a warning, the next within a day a 1-hour mute that tags "+calls+". Never swear back at anyone in this group, and never mute anyone for swearing yourself.")
		case storage.RuleSwearPunishment, storage.RulePicturePunishment:
			instructions = append(instructions, s.punishmentLine(r))
		case storage.RuleSpamGuard, storage.RuleLinkGuard, storage.RuleImageGuard, storage.RuleJoinCaptcha, storage.RuleFloodGuard:
			instructions = append(instructions, "- "+guardLines[r.Kind])
		case storage.RuleIgnore:
			line := "- Do not answer " + oneLine(r.UserName)
			if !r.ExpiresAt.IsZero() {
				line += "; ignored until " + r.ExpiresAt.In(s.opts.Location).Format(ruleTimeLayout)
			}
			ignores = append(ignores, line+".")
		}
	}
	return append(instructions, ignores...)
}

// punishmentLine tells the model an owners' punishment is carried out in
// code, so that it neither does it itself nor promises it.
func (s *Service) punishmentLine(r storage.GroupRule) string {
	who, what := "anyone", "swearing at you"
	if r.UserID != 0 {
		who = oneLine(r.UserName)
	}
	if r.Kind == storage.RulePicturePunishment {
		what = "a nude picture"
	}
	does := "banned"
	if p, ok := storage.ParsePunishment(r.Text); ok && !p.Ban() {
		does = fmt.Sprintf("muted for %d hours", p.MuteHours)
	}
	return fmt.Sprintf("- (#%d) Ordered by the owners or the group's creator, carried out here in code, not by you: if %s commits %s, they will be %s. It is a warning in force until %s, not a punishment done: nobody is muted or banned by it now, so never say they are.",
		r.ID, who, what, does, r.ExpiresAt.In(s.opts.Location).Format(ruleDayLayout))
}

// nameLine gives the call name of the person writing: an owner's is the
// form of address they asked for, which may be "sen" (see the agent's
// senAllowed); anyone else's is the name to use if one is used.
func (s *Service) nameLine(name string, in incoming) string {
	if s.isOwner(in.msg.From) {
		return `[Address the owner who is writing as: "` + inQuotes(name) + `".]`
	}
	return `[If you use the name of the person writing, in any chat, it is "` + inQuotes(name) + `", never their Telegram name; most replies use no name, and never open or end one with it.]`
}

// rightWords names each admin right the way the header lists it, in the
// order it lists them. Only the rights a tool uses are listed: told she may
// add admins or change the group's info, the model offered to, and no tool
// can.
var rightWords = []struct{ right, words string }{
	{telegram.RightDeleteMessages, "delete messages"},
	{telegram.RightRestrictMembers, "ban and mute members"},
	{telegram.RightPinMessages, "pin messages"},
}

// rightsInWords renders rights, given by their Bot API names, as plain words
// joined by commas, always in the same order. Rights no tool uses are left
// out; with none left, it returns "".
func rightsInWords(rights []string) string {
	var words []string
	for _, r := range rightWords {
		if slices.Contains(rights, r.right) {
			words = append(words, r.words)
		}
	}
	return strings.Join(words, ", ")
}

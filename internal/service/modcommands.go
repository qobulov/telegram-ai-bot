package service

import (
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"telegram-ai-bot/internal/telegram"
	"time"

	"telegram-ai-bot/internal/ranks"
	"telegram-ai-bot/internal/tools"
)

// A group's admin moderates as with other group bots, replying to a
// member's message with a command: "/mute 4h spam", "/ban", "/kick", or the
// same in a word or two, the bot's name with them or not: "мут мари 1
// минутга", "ban". It is done without the model, through the moderate
// tool, which checks who may ask and what the bot may do as it does for a
// request in words: the model once asked back instead of muting. /mute and
// /unmute without such a reply still quiet the bot itself.

// modCommands are the commands and the moderate tool's action each does.
var modCommands = map[string]string{
	"/mute": "mute", "/unmute": "unmute", "/ban": "ban", "/unban": "unban", "/kick": "kick", "/del": "delete", "/delete": "delete",
	"/pin": "pin", "/unpin": "unpin",
	"/warn": "warn", "/unwarn": "unwarn", "/promote": "promote", "/demote": "demote",
	"/tag": "member_tag",
}

// modTimeout bounds one command's action, Telegram's answer included.
const modTimeout = 20 * time.Second

// modRequest is the moderation a group message asks for of the member it
// replies to, with the message as the moderate tool must see it: replying
// to that member's message. A reply to the bot's own answer about a member
// asks it of that member: "Мут бер" to the bot's answer to "mute him".
// ok is false for any other message.
func (s *Service) modRequest(in incoming) (asked incoming, action string, minutes int, reason string, ok bool) {
	if !in.group {
		return in, "", 0, "", false
	}
	if command := modCommands[commandName(in.text)]; onMessage(command) && repliesToAMessage(in) {
		// "/pin" and "/del" are about the message, not its author: the
		// bot's own and the asker's own are pinned or deleted as anyone's.
		// On 2026-12-04 "/del" replying to the bot's own message was asked
		// back "Kimga?" instead.
		return in, command, 0, "", true
	}
	asked, ok = s.withModTarget(in)
	if command, isCommand := modCommands[commandName(in.text)]; isCommand && (ok || s.tagsAMember(in)) {
		// "/demote @user": the moderate tool finds the member tagged.
		minutes, reason = modArgs(withoutTags(commandArgument(in.text)))
		return asked, command, minutes, reason, true
	}
	if !ok {
		return in, "", 0, "", false
	}
	// The message as written: addressing the bot by a name in the middle
	// takes off the words before it.
	written, _ := in.msg.Content()
	action, minutes, ok = s.modWords(written)
	return asked, action, minutes, "", ok
}

// onMessage reports a command's action on the message replied to rather
// than on its author.
func onMessage(action string) bool {
	return action == "pin" || action == "unpin" || action == "delete"
}

// repliesToAMessage reports a message replying to one that can be acted on:
// not a service message such as a forum topic's start.
func repliesToAMessage(in incoming) bool {
	replied := in.msg.ReplyToMessage
	return replied != nil && replied.From != nil && !replied.IsService()
}

// tagsAMember reports a message that itself tags a member other than the
// bot and the asker, by @username or by a mention without one.
func (s *Service) tagsAMember(in incoming) bool {
	text, entities := in.msg.Content()
	for _, e := range entities {
		switch e.Type {
		case telegram.EntityTextMention:
			if e.User != nil && e.User.ID != s.opts.Bot.ID && e.User.ID != in.userID {
				return true
			}
		case telegram.EntityMention:
			tag, ok := telegram.EntityText(text, e)
			if ok && !strings.EqualFold(tag, "@"+s.opts.Bot.Username) {
				return true
			}
		}
	}
	return false
}

// tagsOnlySelf reports a message whose tags all name the asker.
func (s *Service) tagsOnlySelf(in incoming) bool {
	text, entities := in.msg.Content()
	self := false
	for _, e := range entities {
		switch e.Type {
		case telegram.EntityTextMention:
			if e.User == nil || e.User.ID != in.userID {
				return false
			}
			self = true
		case telegram.EntityMention:
			tag, ok := telegram.EntityText(text, e)
			if !ok || in.msg.From == nil || in.msg.From.Username == "" || !strings.EqualFold(tag, "@"+in.msg.From.Username) {
				return false
			}
			self = true
		}
	}
	return self
}

// withoutTags is a command's argument without the @usernames in it.
func withoutTags(arg string) string {
	var kept []string
	for _, w := range strings.Fields(arg) {
		if !strings.HasPrefix(w, "@") {
			kept = append(kept, w)
		}
	}
	return strings.Join(kept, " ")
}

// withModTarget is in replying to the member it is about: the one whose
// message it replies to, or the one the bot's answer it replies to was
// about.
func (s *Service) withModTarget(in incoming) (incoming, bool) {
	if repliesToAMember(in, s.opts.Bot.ID) {
		return in, true
	}
	replied := in.msg.ReplyToMessage
	if replied == nil || !s.isFromBot(replied) {
		return in, false
	}
	member, ok := s.answeredAbout.get([2]int64{in.msg.Chat.ID, replied.MessageID})
	if !ok || member.From == nil || member.From.ID == in.userID {
		return in, false
	}
	msg := *in.msg
	msg.ReplyToMessage = member
	in.msg = &msg
	return in, true
}

// rememberAnsweredAbout notes, for a group message replying to a member's,
// the member's message by the bot's answer to it, so that an order replying
// to the answer reaches them.
func (s *Service) rememberAnsweredAbout(in incoming, sentID int64) {
	if sentID != 0 && in.group && repliesToAMember(in, s.opts.Bot.ID) {
		s.answeredAbout.set([2]int64{in.msg.Chat.ID, sentID}, in.msg.ReplyToMessage)
	}
}

// isModCommand reports a moderation request about a member.
func (s *Service) isModCommand(in incoming) bool {
	_, _, _, _, ok := s.modRequest(in)
	return ok
}

// modCommand does an admin's request to the member they replied to, and
// says what was done, or why it was not.
func (s *Service) modCommand(ctx context.Context, in incoming) outcome {
	command, arg := commandName(in.text), withoutTags(commandArgument(in.text))
	if command == "/tag" && s.tagsOnlySelf(in) {
		// "/tag @me Abu solo": one's own tag, as replying to one's own message.
		msg := *in.msg
		msg.ReplyToMessage = &telegram.Message{MessageID: in.msg.MessageID, From: in.msg.From, Chat: in.msg.Chat}
		in.msg = &msg
	}
	in, action, minutes, reason, _ := s.modRequest(in)
	if _, replied := s.withModTarget(in); !replied {
		// A member's "/ban @user" may be meant for another bot: only those
		// who may moderate are answered.
		if allowed, err := s.mayModerate(ctx, in, cmp.Or(ranks.CodeOf(action), "ban")); err != nil || !allowed {
			return outcome{}
		}
	}
	switch {
	case command == "/tag":
		// An admin's tag is their admin title.
		done, refusal := s.moderate(ctx, in, map[string]any{"action": action, "text": arg})
		if strings.Contains(refusal, "admin_title") {
			return s.runModerate(ctx, in, map[string]any{"action": "admin_title", "text": arg})
		}
		return done
	case action == "promote":
		// "/promote Streamer" makes them admin with that title, Moderator
		// without one; one already an admin the bot made only gets the title.
		done := s.runModerate(ctx, in, map[string]any{"action": action, "text": arg})
		if arg != "" && strings.HasPrefix(done.text, "⛔") {
			if titled := s.runModerate(ctx, in, map[string]any{"action": "admin_title", "text": arg}); !strings.HasPrefix(titled.text, "⛔") {
				return titled
			}
		}
		return done
	}
	return s.runModerate(ctx, in, map[string]any{"action": action, "minutes": minutes, "reason": reason})
}

// runModerate has the moderate tool do args for in, and says what was done,
// or why it was not.
func (s *Service) runModerate(ctx context.Context, in incoming, fields map[string]any) outcome {
	done, _ := s.moderate(ctx, in, fields)
	return done
}

// moderate is runModerate, with the tool's refusal as it gave it.
func (s *Service) moderate(ctx context.Context, in incoming, fields map[string]any) (outcome, string) {
	args, err := json.Marshal(fields)
	if err != nil {
		return say(textError.to(in)), ""
	}
	ctx, cancel := context.WithTimeout(ctx, modTimeout)
	defer cancel()
	ctx = tools.WithTurn(ctx, s.caller(in), &tools.Sink{})
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			Said string `json:"said"`
		} `json:"result"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Said    string `json:"said"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(s.opts.Tools.Execute(ctx, in.userID, "moderate", string(args))), &envelope); err != nil {
		s.opts.Logger.Error("could not read a moderation command's result", "chat_id", in.scope.ChatID, "error", err)
		return say(textError.to(in)), ""
	}
	switch {
	case envelope.OK && envelope.Result.Said != "":
		return say(envelope.Result.Said), ""
	case envelope.OK:
		return outcome{}, ""
	case envelope.Error.Said != "":
		return say("⛔ " + envelope.Error.Said), envelope.Error.Message
	case envelope.Error.Message != "" && envelope.Error.Code != "execution_failed":
		if text := tools.RefusalLine(envelope.Error.Message, tools.LanguageUzbek, ""); text != "" {
			return say("⛔ " + text), envelope.Error.Message
		}
		s.opts.Logger.Warn("a moderation refusal has no Uzbek words", "message", envelope.Error.Message)
		return say("⛔ Bajarib bo'lmadi."), envelope.Error.Message
	}
	s.opts.Logger.Warn("a moderation command failed", "chat_id", in.scope.ChatID, "code", envelope.Error.Code)
	return say(textError.to(in)), envelope.Error.Message
}

// modDuration reads a mute's length: "30m", "4h", "2d", "1w", or a number
// of minutes, in English, Uzbek or Russian letters.
var modDuration = regexp.MustCompile(`^(\d{1,6})(m|min|daq|daqiqa|м|мин|h|soat|ч|час|d|kun|д|день|дн|w|hafta|н|нед)?$`)

// modUnits are the minutes in each unit modDuration reads.
var modUnits = map[string]int{
	"": 1, "m": 1, "min": 1, "daq": 1, "daqiqa": 1, "м": 1, "мин": 1,
	"h": 60, "soat": 60, "ч": 60, "час": 60,
	"d": 24 * 60, "kun": 24 * 60, "д": 24 * 60, "день": 24 * 60, "дн": 24 * 60,
	"w": 7 * 24 * 60, "hafta": 7 * 24 * 60, "н": 7 * 24 * 60, "нед": 7 * 24 * 60,
}

// modArgs reads a command's argument: a length first, if there is one, in
// minutes, and the rest as the reason.
func modArgs(arg string) (minutes int, reason string) {
	words := strings.Fields(arg)
	if len(words) == 0 {
		return 0, ""
	}
	match := modDuration.FindStringSubmatch(strings.ToLower(words[0]))
	if match == nil {
		return 0, strings.Join(words, " ")
	}
	n, _ := strconv.Atoi(match[1])
	return n * modUnits[match[2]], strings.Join(words[1:], " ")
}

// modWordActions are the words an order in words starts with, and the
// action each asks for, in the languages the groups write: Uzbek in both
// alphabets, Russian and English.
var modWordActions = map[string]string{
	// mute
	"mute": "mute", "mut": "mute", "myut": "mute", "silence": "mute", "shush": "mute",
	"мут": "mute", "мют": "mute", "мьют": "mute", "замуть": "mute", "замутить": "mute", "мутни": "mute", "мутануть": "mute",
	"заглуши": "mute", "заткни": "mute", "ovozsiz": "mute", "овозсиз": "mute", "jimla": "mute", "жимла": "mute",
	// unmute
	"unmute": "unmute", "размут": "unmute", "размуть": "unmute", "размутить": "unmute", "анмут": "unmute",
	"разглуши": "unmute",
	// ban
	"ban": "ban", "бан": "ban", "забань": "ban", "забанить": "ban", "банни": "ban", "заблокируй": "ban",
	"blok": "ban", "блок": "ban",
	// unban
	"unban": "unban", "разбан": "unban", "разбань": "unban", "разбанить": "unban", "разблокируй": "unban",
	// kick
	"kick": "kick", "кик": "kick", "кикни": "kick", "кикнуть": "kick", "выгони": "kick", "выкинь": "kick",
	"chiqar": "kick", "чиқар": "kick", "чикар": "kick", "hayda": "kick", "ҳайда": "kick", "хайда": "kick",
	"remove": "kick",
	// warn, at the third a day's mute; unwarn takes one off
	"warn": "warn", "varn": "warn", "варн": "warn", "пред": "warn", "предупреждение": "warn", "предупреди": "warn",
	"ogohlantir": "warn", "огоҳлантир": "warn", "огохлантир": "warn", "ogohlantirish": "warn",
	"unwarn": "unwarn", "разварн": "unwarn",
	// adminship, in one word; "admin qil" and "admin bekor qil" are read by
	// adminOrder
	"promote": "promote", "demote": "demote", "unadmin": "demote",
	// pin the message replied to, or take it off
	"pin": "pin", "пин": "pin", "qada": "pin", "қада": "pin", "када": "pin", "закрепи": "pin", "закреп": "pin",
	"unpin": "unpin", "открепи": "unpin", "анпин": "unpin",
	// delete the message replied to
	"del": "delete", "delete": "delete", "удали": "delete", "удалить": "delete", "o'chir": "delete", "ochir": "delete", "ўчир": "delete",
}

// modFillers are the words an order in words may have besides its action
// and length: "мут бер", "ban qil", "замуть его на 5 минут", "mute him for
// 2 hours".
var modFillers = map[string]bool{
	"бер": true, "ber": true, "qil": true, "қил": true, "кил": true, "qilvor": true, "қилвор": true, "килвор": true,
	"qiling": true, "қилинг": true, "bering": true, "беринг": true, "бен": true, "берин": true, "bervor": true, "бервор": true,
	"дай": true, "сделай": true, "его": true, "её": true, "ее": true, "их": true, "на": true, "пожалуйста": true,
	"him": true, "her": true, "them": true, "for": true, "please": true,
	"iltimos": true, "илтимос": true, "uni": true, "уни": true, "shuni": true, "шуни": true, "буни": true, "buni": true,
}

// modWords reads a short order in words: an action, then perhaps a length
// ("1 минутга", "4soat"), with the bot's name or @username anywhere and
// nothing else, so that talk about muting is never taken for an order.
func (s *Service) modWords(text string) (action string, minutes int, ok bool) {
	var words []string
	for _, w := range strings.Fields(strings.ToLower(text)) {
		w = strings.Trim(w, ".,!?:;«»\"'`")
		if w == "" || isWakeWord(w, s.opts.WakeWords) || strings.EqualFold(w, "@"+s.opts.Bot.Username) {
			continue
		}
		words = append(words, w)
	}
	if len(words) == 0 || len(words) > 6 {
		return "", 0, false
	}
	if action, ok = adminOrder(words); ok {
		return action, 0, true
	}
	if action, ok = modWordActions[words[0]]; !ok {
		return "", 0, false
	}
	var length []string
	for _, w := range words[1:] {
		if !modFillers[w] {
			length = append(length, w)
		}
	}
	if len(length) > 2 {
		return "", 0, false
	}
	if minutes, ok = wordLength(strings.Join(length, "")); !ok {
		return "", 0, false
	}
	return action, minutes, true
}

// adminOrder reads an order about adminship: "admin qil", "админ бер",
// "сделай админом" make the member an admin; "admin bekor qil", "админни
// бекор кил", "adminlikdan ol", "сними админа" take it back. Every word but
// the admin one is a filler or a word for taking back, so that talk about
// admins is never taken for an order.
func adminOrder(words []string) (action string, ok bool) {
	admin, back := false, false
	for _, w := range words {
		switch {
		case isAdminWord(w):
			admin = true
		case adminBack[w]:
			back = true
		case modFillers[w] || adminMake[w]:
		default:
			return "", false
		}
	}
	switch {
	case !admin:
		return "", false
	case back:
		return "demote", true
	}
	return "promote", true
}

// isAdminWord is "admin" or "админ" with any ending: "adminni", "админом",
// "adminlikdan", "админка".
func isAdminWord(w string) bool {
	return strings.HasPrefix(w, "admin") || strings.HasPrefix(w, "админ")
}

// adminBack are the words that take adminship back.
var adminBack = map[string]bool{
	"bekor": true, "бекор": true, "ol": true, "ол": true, "olib": true, "олиб": true, "olvor": true, "олвор": true,
	"tashla": true, "ташла": true, "emas": true, "эмас": true,
	"сними": true, "снять": true, "убери": true, "забери": true, "отмени": true, "лиши": true, "разжалуй": true,
	"remove": true, "revoke": true, "take": true, "away": true,
}

// adminMake are the other words an order to make an admin may have.
var adminMake = map[string]bool{
	"сделай": true, "назначь": true, "дай": true, "make": true, "an": true, "as": true,
}

// wordLength reads a length said in words, its unit's ending whatever it
// is: "1минутга", "4soat", "2kun", "30" (minutes); "" is none.
var wordLength = func() func(string) (int, bool) {
	pattern := regexp.MustCompile(`^(\d{1,6})(\pL*)$`)
	units := []struct {
		prefixes []string
		minutes  int
	}{
		{[]string{"мин", "min", "daq", "дак"}, 1},
		{[]string{"soat", "соат", "час", "ч", "h"}, 60},
		{[]string{"kun", "кун", "дн", "ден", "сут", "d", "д"}, 24 * 60},
		{[]string{"hafta", "ҳафта", "хафта", "нед", "w", "н"}, 7 * 24 * 60},
		{[]string{"m", "м"}, 1},
	}
	return func(said string) (int, bool) {
		if said == "" {
			return 0, true
		}
		match := pattern.FindStringSubmatch(said)
		if match == nil {
			return 0, false
		}
		n, _ := strconv.Atoi(match[1])
		if match[2] == "" {
			return n, true
		}
		for _, unit := range units {
			for _, prefix := range unit.prefixes {
				if strings.HasPrefix(match[2], prefix) {
					return n * unit.minutes, true
				}
			}
		}
		return 0, false
	}
}()

// askWhom answers a moderation command in a group that replies to no
// member: it asks whom, to one who may moderate, and says nothing to anyone
// else, whose command another bot may be meant to answer. /mute and /unmute
// go on to the bot's own mute.
func (s *Service) askWhom(ctx context.Context, in incoming) (outcome, bool) {
	command := commandName(in.text)
	action, ok := modCommands[command]
	if !in.group || !ok || command == "/mute" || command == "/unmute" {
		return outcome{}, false
	}
	if _, targeted := s.withModTarget(in); targeted {
		return outcome{}, false
	}
	code := ranks.CodeOf(action)
	if allowed, err := s.mayModerate(ctx, in, cmp.Or(code, "ban")); err != nil || !allowed {
		return outcome{}, true
	}
	return say("Kimga? A'zoning xabariga reply qilib " + command + " yozing."), true
}

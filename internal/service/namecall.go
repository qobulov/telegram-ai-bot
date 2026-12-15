package service

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"time"
	"unicode"

	"telegram-ai-bot/internal/agent"
	"telegram-ai-bot/internal/tools"
	"telegram-ai-bot/internal/uzscript"
)

// A message that is nothing but the bot's name, "Mari" or its @username, is
// answered here with a short line, as the owners asked on 2026-11-25: the
// model read about 20 000 tokens of persona, tools and chatter to say
// "Eshitaman" back. A call that replies to a message, or comes with a
// picture or a voice message, still goes to the model: "Mari" under
// someone's message asks about it.

// nameCallAnswer answers a bare call of the bot's name, and reports whether
// it did. It is saved through the agent, so that the update is answered
// once and the model sees the exchange in later turns.
func (s *Service) nameCallAnswer(ctx context.Context, in incoming) (outcome, bool) {
	if in.msg.ReplyToMessage != nil || s.hasMedia(in) || !s.onlyName(in) {
		return outcome{}, false
	}
	// the name the member asked to be called by goes into the line, as the
	// owners asked on 2026-11-25: "Labbay, qirolicham?"
	callName := strings.TrimSpace(s.callName(ctx, in.userID))
	lines := nameCallLines
	if s.modeKey(ctx, in.scope.ChatID) == modeStreet {
		lines = nameCallStreetLines
	}
	if s.isOwner(in.msg.From) && callName == "" {
		lines = nameCallOwnerLines
	}
	language := s.nameCallLanguage(ctx, in)
	answer := agent.Answer{Text: withCallName(lines[rand.IntN(len(lines))].inLanguage(language), callNameIn(callName, language))}
	saved, err := s.opts.Replier.Reply(ctx, agent.Request{
		Scope: in.scope, UserID: in.userID, UpdateID: in.updateID, MessageID: in.msg.MessageID,
		Text: in.text, Fixed: &answer,
	})
	switch {
	case errors.Is(err, agent.ErrDuplicate):
		return outcome{duplicate: true}, true
	case err != nil:
		s.opts.Logger.Warn("could not save a name call's answer; sending it anyway", "user_id", in.userID, "error", err)
		saved = answer
	}
	return outcome{text: saved.Text, answerID: saved.ID}, true
}

// nameCallLanguage is the language a bare name call is answered in. A name
// typed in Cyrillic says too little: Russian writers and Uzbek ones who type
// Cyrillic both call "Мари", and their apps did not tell them apart (of six
// such calls in two weeks to 2026-12-04, four got the wrong language). So in
// a group such a call is answered in the language of its sender's last
// lines there, and by nameCallAppLanguage only when they have none.
func (s *Service) nameCallLanguage(ctx context.Context, in incoming) string {
	text, _ := in.msg.Content()
	if in.group && strings.IndexFunc(text, isCyrillic) >= 0 {
		if language := writtenLanguage(s.spokenLines(s.lastLines(ctx, in))); language != "" {
			return language
		}
	}
	return nameCallAppLanguage(in)
}

// nameCallAppLanguage is a name call's language by its script and the app
// alone: a name alone says too little, and the app's language misled (an
// Uzbek group's "mari" was answered in English, 2026-11-25, and a private
// "Maria" from a Russian app in Russian, 2026-12-02, its sender then asking
// for Uzbek). A name in Cyrillic from a Russian app is answered in Russian,
// in a private chat a name in Latin letters from an English app in English,
// any other in Uzbek.
func nameCallAppLanguage(in incoming) string {
	text, _ := in.msg.Content()
	cyrillic := strings.IndexFunc(text, isCyrillic) >= 0
	switch app := appLanguage(in.msg.From); {
	case cyrillic && app == "ru":
		return "ru"
	case !cyrillic && app == "en" && !in.group:
		return "en"
	}
	return "uz"
}

const (
	// nameCallHistory is how far back a name call looks for its sender's
	// lines; the window also keeps the read to a few days of the group's
	// log for a member who has not written lately.
	nameCallHistory = 7 * 24 * time.Hour
	// nameCallLinesRead is how many of the sender's newest lines are read,
	// so that a few of them can be calls or pictures and nameCallLinesUsed
	// lines in words are still left.
	nameCallLinesRead = 5
	nameCallLinesUsed = 2
)

// lastLines are the sender's newest lines in the group's log, newest first;
// none when the log is off or cannot be read, which leaves the call to the
// app's language.
func (s *Service) lastLines(ctx context.Context, in incoming) []string {
	if !s.ambient.enabled() || in.msg.From == nil {
		return nil
	}
	since := s.opts.Now().Add(-nameCallHistory)
	lines, err := s.ambient.log.AuthorTextsSince(ctx, in.scope.ChatID, in.msg.From.ID, since, nameCallLinesRead)
	if err != nil {
		s.opts.Logger.Warn("could not read a member's last lines", "chat_id", in.scope.ChatID, "user_id", in.userID, "error", err)
		return nil
	}
	return lines
}

// spokenLines are the newest nameCallLinesUsed of lines that say something
// in words: not a call of the bot's name, a picture's or a forward's label,
// or a line logged without its words. Whom a reply answers is left out, as
// that name is often in the other script.
func (s *Service) spokenLines(lines []string) []string {
	var spoken []string
	for _, line := range lines {
		line = withoutAddressee(line)
		if line == "" || strings.HasPrefix(line, "<") || strings.HasPrefix(line, hiddenMark) || s.isOnlyName(line) {
			continue
		}
		spoken = append(spoken, line)
		if len(spoken) == nameCallLinesUsed {
			break
		}
	}
	return spoken
}

// withoutAddressee takes off the "(to Ann @ann) " logText puts in front of
// a reply, and "(to Mira @mira «…») " in front of one to another bot.
func withoutAddressee(line string) string {
	rest, ok := strings.CutPrefix(line, "(to ")
	if !ok {
		return line
	}
	if i := strings.LastIndex(rest, "») "); i >= 0 {
		return rest[i+len("») "):]
	}
	if _, text, ok := strings.Cut(rest, ") "); ok {
		return text
	}
	return line
}

// writtenLanguage is the language lines are written in, as languageOf reads
// a message, but with Uzbek typed in Cyrillic told apart, as toolLanguage
// does; "" when they have fewer than two words.
func writtenLanguage(lines []string) string {
	text := strings.Join(lines, "\n")
	if len(strings.Fields(text)) < 2 {
		return ""
	}
	switch language := replyLanguage(text); {
	case language == "":
		return ""
	case language == latinUzbek:
		return "uz"
	case language == "Russian":
		return "ru"
	case language == "English":
		return "en"
	case strings.HasPrefix(language, "Uzbek") || uzbekInCyrillic(text):
		return tools.LanguageUzbekCyrillic
	}
	// Cyrillic with nothing Uzbek in it.
	return "ru"
}

func isCyrillic(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }

// callNameIn is a call name written for a line in language: in Uzbek
// Cyrillic a name saved in Latin letters, as most are, is written in
// Cyrillic, so that the reply keeps to one script as the persona asks. A
// fixed answer does not go through the script passes a model's reply does.
func callNameIn(name, language string) string {
	if language == tools.LanguageUzbekCyrillic {
		return uzscript.Cyrillic(name)
	}
	return name
}

// withCallName puts name after a line's first words: "Labbay?" becomes
// "Labbay, qirolicham?" and "Ha, nima bo'ldi?" "Ha, qirolicham, nima bo'ldi?".
func withCallName(line, name string) string {
	if name == "" {
		return line
	}
	if i := strings.IndexAny(line, ",.?!"); i >= 0 {
		return line[:i] + ", " + name + line[i:]
	}
	return line + ", " + name
}

// onlyName reports a message whose every word is one of the bot's names or
// its username, with nothing else but punctuation, as "Mari", "mari?" or
// "@MariaBot".
func (s *Service) onlyName(in incoming) bool {
	text, _ := in.msg.Content()
	return s.isOnlyName(text)
}

// isOnlyName reports text that is nothing but the bot's names or username.
func (s *Service) isOnlyName(text string) bool {
	words := splitWords(text)
	if len(words) == 0 || len(words) > 2 || strings.ContainsAny(text, "/") {
		return false
	}
	for _, w := range words {
		if !isWakeWord(w.text, s.opts.WakeWords) && !(s.opts.Bot.Username != "" && strings.EqualFold(w.text, s.opts.Bot.Username)) {
			return false
		}
		text = strings.Replace(text, w.text, "", 1)
	}
	// What is left may be spaces, "@" and punctuation; an emoji says
	// something the model should answer.
	for _, r := range text {
		if !unicode.IsSpace(r) && !unicode.IsPunct(r) {
			return false
		}
	}
	return true
}

// nameCallLine is a name call's answer in each language, Uzbek typed in
// Cyrillic too: written by hand, as members who write it read it.
type nameCallLine struct {
	localText
	uzCyrl string
}

// inLanguage is the line in language, as localText's, or in uz-Cyrl.
func (l nameCallLine) inLanguage(language string) string {
	if language == tools.LanguageUzbekCyrillic {
		return l.uzCyrl
	}
	return l.localText.inLanguage(language)
}

var (
	nameCallLines = []nameCallLine{
		{localText{uz: "Eshitaman.", ru: "Слушаю.", en: "I'm listening."}, "Эшитаман."},
		{localText{uz: "Labbay?", ru: "Да?", en: "Yes?"}, "Лаббай?"},
		{localText{uz: "Shu yerdaman, gapiring.", ru: "Я тут, говори.", en: "I'm here, go on."}, "Шу ердаман, гапиринг."},
		{localText{uz: "Eshitaman, nima gap?", ru: "Слушаю, что такое?", en: "Listening, what's up?"}, "Эшитаман, нима гап?"},
		{localText{uz: "Ha, nima bo'ldi?", ru: "Да, что случилось?", en: "Yeah, what happened?"}, "Ҳа, нима бўлди?"},
		{localText{uz: "Labbay, eshityapman.", ru: "Да-да, слушаю.", en: "Yes, I'm all ears."}, "Лаббай, эшитяпман."},
	}
	// nameCallStreetLines answer a call in a Toshkenlu group in its
	// Tashkent talk, as the owners saw "Labbay, eshityapman." there on
	// 2026-12-15.
	nameCallStreetLines = []nameCallLine{
		{localText{uz: "Eshtvoman, nma gap?", ru: "Слушаю, чё такое?", en: "Yeah, what's up?"}, "Эштвоман, нма гап?"},
		{localText{uz: "Ha, nmedi, oka?", ru: "Да, чё такое?", en: "Yeah?"}, "Ҳа, нмеди, ока?"},
		{localText{uz: "Shu yerdaman, gapiring.", ru: "Тут я, говорите.", en: "I'm here, go on."}, "Шу ердаман, гапиринг."},
		{localText{uz: "Labbay, aka?", ru: "Да, брат?", en: "Yo?"}, "Лаббай, ака?"},
		{localText{uz: "Nma gap, bro?", ru: "Чё как, бро?", en: "What's up?"}, "Нма гап, бро?"},
		{localText{uz: "Ha, eshtvoman.", ru: "Ну, слушаю.", en: "Listening."}, "Ҳа, эштвоман."},
	}
	nameCallOwnerLines = []nameCallLine{
		{localText{uz: "Labbay, master.", ru: "Слушаю, мастер.", en: "Yes, master."}, "Лаббай, мастер."},
		{localText{uz: "Eshitaman, master.", ru: "Да, мастер?", en: "Listening, master."}, "Эшитаман, мастер."},
		{localText{uz: "Shu yerdaman, master.", ru: "Я здесь, мастер.", en: "I'm here, master."}, "Шу ердаман, мастер."},
	}
)

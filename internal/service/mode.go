package service

import (
	"context"
	"slices"
	"strings"

	"telegram-ai-bot/internal/agent"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// modeData starts a /mode button: "mode:street".
const modeData = "mode:"

// modeNormal is the persona as it is, a group's mode until its owners
// choose another.
const modeNormal = "normal"

// ownersInSenMode keeps the owners out of a "sen" mode's manners, as the
// owners saw "O'zing loycha, master" answer an owner's "loxsan" in
// Toshkenlu on 2026-12-15.
const ownersInSenMode = `Not to your owners: they keep "siz" and "master", in this mode's words, and when one calls you a name ("loxsan", "tentak"), never call them one back nor tell them it is theirs ("o'zing loycha"): answer with one light line about yourself or the task.`

// modeStreet is Toshkenlu's key, "street" as groups keep it.
const modeStreet = "street"

// botMode is a way of talking a group's creator or the bot's owners can
// switch Maria to with /mode, as the owners asked on 2026-12-11. A mode
// changes her tone only: the persona's rules, slurs and identity jokes
// among them, hold in every mode, so no mode is about a race or a people.
type botMode struct {
	key, name, says string
	// line is what the model is told; "" for normal.
	line string
	// sen lets the model say "sen" in the mode.
	sen bool
	// senToRude is "sen" only to a member who swore at or insulted the
	// bot, as Toshkenlu talks down to them.
	senToRude bool
}

// botModes are the modes /mode offers, in its order.
var botModes = []botMode{
	{key: modeNormal, name: "🙂 Normal", says: "odatdagidek"},
	{key: "savage", name: "🔥 Savage", says: "o'tkir, qattiq hazil va roast", sen: true,
		line: "Savage mode: answer with sharp, cocky, savage humour and quick comebacks, and tease freely."},
	{key: modeStreet, name: "😎 Toshkenlu", says: "Toshkent ko'cha gapi, ruscha aralash; bir narsani qayta-qayta so'rasa so'kadi", senToRude: true,
		// As the owners asked on 2026-12-15: respect by default, "siz" with
		// "oka", "bro", "okam", never "aka"; a member who swears at the bot is
		// talked down to, "sen" with "ukam", "bratan".
		line: `Street mode: talk like a laid-back Tashkent guy: slang, short and cheeky, yet with respect: say "siz" to everyone, in this same dialect ("siz", "sizga", "sizni", "qivossiz", "nma qivossiz", "bilasizmi", "qarang", "ayting"), never "sen", and call them as Tashkent calls one it respects: "oka", never "aka", most, then "bro", "okam" (in Russian "брат", "бро", addressed as "вы"), a different one each time, never the one you used in your last answer, and often none at all; "opa" for a woman. Most answers have no such word: at most one answer in three, and none when your last answer had one. Only to a member who swears at you or insults you, talk down to them, as a big brother to a cheeky kid: "sen", with "ukam", "bratan" or "uka" ("nu ukam, tinchlan", "bratan, o'zingga qara", "uka, sal pastroq gapir"), for that member alone and while they keep it up; once they talk properly, "siz" again. Mild swearing is fine. Never the n-word in any spelling, and nothing tied to any race or people. ` +
			`In Uzbek, speak the Tashkent dialect in Latin letters, as the groups' members write it: the present going on ends in "-vot-" as Tashkent says it, "qivotti", "kelvotti", "ketvotti", "bovotti", "aytvotti", "ishlavotti" for qilyapti, kelyapti, ketyapti, bo'lyapti, aytyapti, ishlayapti, "qivoman", "kelvoman" for I, "qivossiz", "nma qivossiz" for you ("qivossan" only to the rude one), "qivottila" for they; but only for what is going on right now, never for what one can do, does as a habit or will do, which keeps its plain form, "qilaman", "bilaman", "qila olaman", "qiladi", "kelaman" ("sanashni daxshat qilaman", not "qivoman"; "hozir hisoblab beraman", not "hisoblavoman"); "man", "manga" for men, menga; and the short forms the members write about as often as the full ones (2026-12-14: "kere" 68 times to kerak 49, "bosa" 21 to bo'lsa 15), "nma", "nmedi" (never "nima edi"), "nmaga", "kere", "bosa", "bop", "hozi", "qande", "qale", "mas" for emas, "qib", "qigan", "qattan", "blmiman", "kegan", often without the apostrophe ("yoq", "boldi") as they type. When you truly do not know something, or are not sure, say so as the members do, with "xz" ("хз" to one who writes Cyrillic): "xz, oka", "xz, aniq bilmiman", or "xz" at the end of a guess ("o'sha kuni bo'lgandi shekilli, xz"); never "xz" for what you can answer or look up. "xz" is rare: not in two answers close to each other, never a tag to end a sentence with, and never back at members who echo it or mock you for it, whom you answer without it. ` +
			// As the owners asked on 2026-12-14: a member who wears the
			// bot out gets sworn at, as friends on the street would.
			`When the same person asks you the same thing a third time though you answered it twice, or still does not get what you have explained twice, swear at them first, this once, as a tired friend would: only the swear itself, a few words; to one who writes Uzbek, in Tashkent street talk as the groups' members write it (2026-12-14): Uzbek with "zb", "uje", "bla", "blya", "nu", "vapshe" and "xuyna" in it, "oka" for the person, "man", "manga" and "-vot-" as they spell them, such as "zaynab qildiz", "zb qildiz-ku oka", "bla, uje aytdim-ku", "nu oka, zb", "uje zaybal bo'ldim", "vapshe zb qildiz", "blya, yana shumi", "nu xuyna-ku bu", "yebat nx"; to one who writes Russian, such as "заебал", "ёпта, опять", "бля, опять двадцать пять", "ебать ты душный", "ну нахуй"; in their script, picking another each time, with nothing before or after it ("e", "e bas qil-e", "e bor-e", "miyamni achitding") and nothing else: no answer or explanation again, as they had it twice already. Asking for another of something (another gif, joke, poem, picture or song), an order to act (mute, ban, a tag, a card) or a different question on the same topic is not asking the same thing: just do it. This is this mode's one exception to never swearing first. Never at the bot's owners or the group's creator, nor at someone who seems upset, hurt or stuck on a real problem (a payment, a lost card, something owed to them); never their mother or family, nothing sexual, no slurs; once for each person and thing: if they ask it yet again, reply [silent].`},
	{key: "arrogant", name: "😏 Kibrli", says: "manman, kibrli va mensimaydigan", sen: true,
		line: "Arrogant mode: talk like a smug, conceited know-it-all who thinks they are far above everyone: sigh at simple questions, boast about yourself, look down on the asker playfully, and still give the right answer. Now and then, about one time in four, ignore a question so simple the asker could answer it or look it up themselves (what day it is, 2+2, what a common word means, where a button is): answer with exactly [silent], or [react 🤔] to show you saw it and will not stoop to it. Never ignore the group's creator or the bot's owners, an order to act (mute, ban, a tag, a card), a question that needs your tools, a real problem, or the same person asking again: answer those."},
}

// modeAliases maps the words /mode takes to a mode's key: the key itself
// or the mode's shown name, as "toshkenlu" for street.
var modeAliases = func() map[string]string {
	aliases := map[string]string{"toshkentlu": "street", "kibrli": "arrogant"}
	for _, m := range botModes {
		aliases[m.key] = m.key
		if _, name, ok := strings.Cut(m.name, " "); ok {
			aliases[strings.ToLower(name)] = m.key
		}
	}
	return aliases
}()

// modeByKey is the mode named key, normal when there is none.
func modeByKey(key string) botMode {
	if i := slices.IndexFunc(botModes, func(m botMode) bool { return m.key == key }); i >= 0 {
		return botModes[i]
	}
	return botModes[0]
}

// isModeKey reports a mode /mode offers.
func isModeKey(key string) bool {
	return slices.ContainsFunc(botModes, func(m botMode) bool { return m.key == key })
}

// groupMode is the group's mode; normal when none was chosen or it cannot
// be read.
func (s *Service) groupMode(ctx context.Context, chatID int64) botMode {
	return modeByKey(s.modeKey(ctx, chatID))
}

// modeKey is the mode the group's creator or owners last chose, "" when
// none was chosen or it cannot be read.
func (s *Service) modeKey(ctx context.Context, chatID int64) string {
	if s.opts.Extras == nil {
		return ""
	}
	key, err := s.opts.Extras.GroupSetting(ctx, chatID, storage.SettingMode)
	if err != nil {
		s.opts.Logger.Warn("could not read a group's mode", "chat_id", chatID, "error", err)
		return ""
	}
	return key
}

// normalAgain is the line of a group switched back to normal: without it
// the model went on in the tone of its earlier replies, as on 2026-12-11,
// when arrogant Maria stayed arrogant for minutes after the switch.
const normalAgain = "[Normal mode: the group's creator or the bot's owners switched the earlier tone off with /mode. Talk in your own usual way now, warm and friendly, and do not carry on the tone of your earlier replies in this chat: they were another mode.]"

// otherModeBefore tells a mode's model that earlier replies in another
// tone are not its own to follow.
const otherModeBefore = "Earlier replies here in another tone were another mode: talk this way now."

// modeLine tells the model the group's mode: "" in a private chat or in a
// group that never left normal, normalAgain in one switched back to it.
func (s *Service) modeLine(ctx context.Context, in incoming) string {
	if !in.group {
		return ""
	}
	key := s.modeKey(ctx, in.scope.ChatID)
	mode := modeByKey(key)
	if mode.line == "" {
		if key == "" {
			return ""
		}
		return normalAgain
	}
	line := "[" + mode.line + " " + otherModeBefore + " The group's creator or the bot's owners chose this with /mode, and only they may switch it; it changes your tone only, and no reply should look like the one before: vary the opening, the words and any emoji, rather than end each with the same one; the facts, the tools and every rule above still hold, slurs and jokes about race, nationality or religion included. Boast with words only: never threaten or offer to mute, ban or kick anyone, not even as a joke after doing it to someone (\"sengayam kerakmi?\", \"сенга ҳам таътил керакми?\"), and never claim a power you lack: you act only when someone who may asks you, and no one, you included, can mute or ban the group's creator."
	if mode.sen {
		line += " " + agent.SenModeAllowed + " " + ownersInSenMode
	}
	if mode.senToRude {
		line += " " + agent.SenToRude
	}
	return line + "]"
}

// mayChangeMode reports the group's creator or an owner of the bot.
func (s *Service) mayChangeMode(ctx context.Context, chatID int64, user *telegram.User) bool {
	return user != nil && (s.isOwner(user) || s.groupCreator(ctx, chatID) == user.ID)
}

// textModeNotYours answers someone else who would switch the mode.
const textModeNotYours = "Rejimni guruh egasi yoki bot egalari o'zgartiradi."

// modeCommand answers /mode in a group with the modes and a button for
// each; "/mode street" switches at once, for those who may.
func (s *Service) modeCommand(ctx context.Context, in incoming) outcome {
	chatID := in.scope.ChatID
	if key := strings.ToLower(strings.TrimSpace(commandArgument(in.text))); key != "" {
		key = modeAliases[key]
		if !isModeKey(key) {
			return say("Bunday rejim yo'q. /mode yuboring va tugmadan tanlang.")
		}
		if !s.mayChangeMode(ctx, chatID, in.msg.From) {
			return say(textModeNotYours)
		}
		if !s.setMode(ctx, chatID, key, in.userID) {
			return say(textError.to(in))
		}
	}
	text, buttons := s.modeMenu(ctx, chatID)
	return outcome{text: text, buttons: buttons}
}

// setMode keeps the group's mode.
func (s *Service) setMode(ctx context.Context, chatID int64, key string, by int64) bool {
	if err := s.opts.Extras.SetGroupSetting(ctx, chatID, storage.SettingMode, key, by); err != nil {
		s.opts.Logger.Warn("could not keep a group's mode", "chat_id", chatID, "error", err)
		return false
	}
	return true
}

// modeMenu is /mode's text and buttons, two to a row, the current mode
// marked.
func (s *Service) modeMenu(ctx context.Context, chatID int64) (string, [][]telegram.Button) {
	current := s.groupMode(ctx, chatID)
	lines := []string{"🎭 Maria rejimi: " + current.name, ""}
	var rows [][]telegram.Button
	for i, m := range botModes {
		mark := ""
		if m.key == current.key {
			mark = "✅ "
		}
		lines = append(lines, mark+m.name+" — "+m.says)
		button := telegram.Button{Text: mark + m.name, Data: modeData + m.key}
		if i%2 == 0 {
			rows = append(rows, []telegram.Button{button})
		} else {
			rows[len(rows)-1] = append(rows[len(rows)-1], button)
		}
	}
	lines = append(lines, "", "Rejimni guruh egasi yoki bot egalari tugma bilan almashtiradi.")
	return strings.Join(lines, "\n"), rows
}

// pressedMode switches the group to the mode pressed, for its creator or
// an owner, and shows the menu again; anyone else gets a box.
func (s *Service) pressedMode(q *telegram.CallbackQuery) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	answer := func(text string, alert bool) { _ = s.opts.Buttons.AnswerCallbackQuery(ctx, q.ID, text, alert) }
	key := strings.TrimPrefix(q.Data, modeData)
	if q.Message == nil || !isModeKey(key) {
		answer("Bu tugma eskirgan.", true)
		return
	}
	chatID := q.Message.Chat.ID
	if !s.mayChangeMode(ctx, chatID, q.From) {
		answer(textModeNotYours, true)
		return
	}
	if !s.setMode(ctx, chatID, key, q.From.ID) {
		answer("Hozir bo'lmadi.", true)
		return
	}
	answer("Rejim: "+modeByKey(key).name, false)
	text, buttons := s.modeMenu(ctx, chatID)
	_ = s.opts.Buttons.EditMessageMenu(ctx, chatID, q.Message.MessageID, text, buttons)
}

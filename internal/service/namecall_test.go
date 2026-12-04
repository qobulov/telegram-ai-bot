package service

import (
	"context"
	"strings"
	"testing"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/tools"
)

// A message of nothing but the bot's name gets a short line with no model
// asked, saved, not recorded as a model's turn; a name with words, a call
// replying to a message, or a call with words after it, goes to the model.
func TestBareNameIsAnsweredWithoutTheModel(t *testing.T) {
	for _, text := range []string{"Mira", "mira?", "@MyBot", "Mira!!"} {
		f := newFixture()
		msg := groupMessage(text)
		if strings.HasPrefix(text, "@") {
			msg = groupMessage(text, text)
		}
		sent := f.run(inGroup(msg))
		recorded := f.replier.recorded()
		if len(sent) != 1 || strings.HasPrefix(sent[0].text, "echo:") || len(recorded) != 0 {
			t.Errorf("%q: sent %+v, recorded %+v", text, sent, recorded)
		}
	}
	for _, msg := range []*telegram.Message{groupMessage("Mira, qalaysan"), groupMessage("Mira 😂"), func() *telegram.Message {
		m := groupMessage("Mira")
		m.ReplyToMessage = &telegram.Message{MessageID: 7, From: &telegram.User{ID: 4242, FirstName: "Ann"}, Text: "kim bor?", Chat: m.Chat}
		return m
	}()} {
		f := newFixture()
		f.run(inGroup(msg))
		if recorded := f.replier.recorded(); len(recorded) != 1 || recorded[0].req.Fixed != nil {
			t.Errorf("%q: recorded %+v, want the model", msg.Text, recorded)
		}
	}
}

// A member's call name goes into the line after its first words.
func TestWithCallName(t *testing.T) {
	for _, c := range [][3]string{
		{"Labbay?", "qirolicham", "Labbay, qirolicham?"},
		{"Ha, nima bo'ldi?", "qirolicham", "Ha, qirolicham, nima bo'ldi?"},
		{"Eshitaman.", "", "Eshitaman."},
		{"Слушаю.", "Ustoz", "Слушаю, Ustoz."},
	} {
		if got := withCallName(c[0], c[1]); got != c[2] {
			t.Errorf("withCallName(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// A bare name call in a group is answered in Uzbek, in Russian only for a
// Cyrillic name from a Russian app, whatever other app the member uses.
func TestBareNameLanguage(t *testing.T) {
	f := newFixture()
	msg := groupMessage("Mira")
	msg.From.LanguageCode = "en"
	sent := f.run(inGroup(msg))
	english := map[string]bool{}
	for _, l := range nameCallLines {
		english[l.en] = true
	}
	if len(sent) != 1 || english[sent[0].text] {
		t.Errorf("sent %+v, want Uzbek", sent)
	}
}

// A bare name in a private chat in Latin letters from a Russian app is
// answered in Uzbek, as a member who called "Maria" was answered in Russian
// and asked for Uzbek.
func TestBareNameLanguageInPrivate(t *testing.T) {
	uzbek := map[string]bool{}
	for _, l := range nameCallLines {
		uzbek[l.uz] = true
	}
	f := newFixture()
	sent := f.run(privateWith(func(m *telegram.Message) {
		m.Text = "Mira"
		m.From.LanguageCode = "ru"
	}))
	if len(sent) != 1 || !uzbek[sent[0].text] {
		t.Errorf("sent %+v, want Uzbek", sent)
	}
}

// A name typed in Cyrillic in a group is answered in the language of its
// sender's last lines in that group, whatever the app: a Russian writer
// with an Uzbek app gets Russian, an Uzbek writer typing Cyrillic with a
// Russian app gets Uzbek in Cyrillic. Calls, pictures and whom a reply
// answers do not count, nor lines in another group; with no lines the app
// decides as before.
func TestCyrillicNameCallFollowsTheSendersLines(t *testing.T) {
	lines := func(language string) map[string]bool {
		set := map[string]bool{}
		for _, l := range nameCallLines {
			set[l.inLanguage(language)] = true
		}
		return set
	}
	for _, c := range []struct {
		name, app string
		logged    []storage.GroupMessage
		want      string
	}{
		{"Russian writer, Uzbek app", "uz", []storage.GroupMessage{
			{ChatID: groupID, AuthorID: userID, Text: "привет как дела"},
			{ChatID: groupID, AuthorID: userID, Text: "<photo>"},
			{ChatID: groupID, AuthorID: userID, Text: "Мира"},
		}, "ru"},
		{"Russian writer, English app", "en", []storage.GroupMessage{
			{ChatID: groupID, AuthorID: userID, Text: "(to Ann @ann) ты где сегодня"},
		}, "ru"},
		{"Uzbek Cyrillic writer, Russian app", "ru", []storage.GroupMessage{
			{ChatID: groupID, AuthorID: userID, Text: "бугун кўчага чиқдим"},
			{ChatID: groupID, AuthorID: userID, Text: "нима гап"},
		}, tools.LanguageUzbekCyrillic},
		{"no lines, Russian app", "ru", nil, "ru"},
		{"lines only elsewhere, Uzbek app", "uz", []storage.GroupMessage{
			{ChatID: groupID - 1, AuthorID: userID, Text: "привет как дела"},
			{ChatID: groupID, AuthorID: userID + 1, Text: "привет как дела"},
		}, "uz"},
	} {
		f := newFixture()
		f.opts.WakeWords = []string{"mira", "мира"}
		for _, m := range c.logged {
			if err := f.chatLog.AppendGroupMessage(context.Background(), m); err != nil {
				t.Fatal(err)
			}
		}
		msg := groupMessage("Мира")
		msg.From.LanguageCode = c.app
		sent := f.run(inGroup(msg))
		if len(sent) != 1 || !lines(c.want)[sent[0].text] {
			t.Errorf("%s: sent %+v, want a line in %s", c.name, sent, c.want)
		}
	}
}

// A call name saved in Latin letters is written in Cyrillic when the call
// is answered in Uzbek Cyrillic, so that the line keeps to one script; in
// Russian it stays as the member saved it.
func TestCyrillicNameCallWritesTheCallNameInCyrillic(t *testing.T) {
	for _, c := range []struct {
		name, app string
		logged    []storage.GroupMessage
		want      string
	}{
		{"Uzbek Cyrillic writer", "ru", []storage.GroupMessage{
			{ChatID: groupID, AuthorID: userID, Text: "бугун кўчага чиқдим"},
			{ChatID: groupID, AuthorID: userID, Text: "нима гап"},
		}, "қироличам"},
		{"Russian writer", "uz", []storage.GroupMessage{
			{ChatID: groupID, AuthorID: userID, Text: "привет как дела"},
		}, "qirolicham"},
	} {
		f := newFixture()
		f.opts.WakeWords = []string{"mira", "мира"}
		f.opts.Profiles = fakeProfileBook{userID: {CallName: "qirolicham"}}
		for _, m := range c.logged {
			if err := f.chatLog.AppendGroupMessage(context.Background(), m); err != nil {
				t.Fatal(err)
			}
		}
		msg := groupMessage("Мира")
		msg.From.LanguageCode = c.app
		sent := f.run(inGroup(msg))
		if len(sent) != 1 || !strings.Contains(sent[0].text, c.want) {
			t.Errorf("%s: sent %+v, want the call name as %q", c.name, sent, c.want)
		}
	}
}

// What a reply's log line says before the member's words is taken off.
func TestWithoutAddressee(t *testing.T) {
	for line, want := range map[string]string{
		"(to Ann @ann) ты где":           "ты где",
		"(to Mira @mira «a) b») как так": "как так",
		"привет (to me)":                 "привет (to me)",
		"(to You) нима гап":              "нима гап",
	} {
		if got := withoutAddressee(line); got != want {
			t.Errorf("withoutAddressee(%q) = %q, want %q", line, got, want)
		}
	}
}

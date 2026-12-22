package service

import (
	"strings"
	"testing"

	"telegram-ai-bot/internal/agent"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

const (
	modeCreatorID = 7070
	modeOwnerID   = 8080
)

// modeFixture is a group whose creator is modeCreatorID, with modeOwnerID
// an owner of the bot.
func modeFixture() (*fixture, *memoryExtras, *fakeButtons) {
	f := newFixture()
	f.members.creator = modeCreatorID
	f.opts.OwnerIDs = map[int64]bool{modeOwnerID: true}
	extras := newMemoryExtras()
	extras.settings[storage.SettingAI] = "on"
	buttons := &fakeButtons{}
	f.opts.Extras, f.opts.Buttons = extras, buttons
	return f, extras, buttons
}

// /mode shows everyone the modes with a button for each, normal marked.
func TestModeMenu(t *testing.T) {
	f, _, _ := modeFixture()
	sent := f.run(from(5151, "/mode", 0))
	if len(sent) != 1 || !strings.Contains(sent[0].text, "Maria rejimi: 🙂 Normal") {
		t.Fatalf("sent = %+v", sent)
	}
	var names []string
	for _, row := range sent[0].buttons {
		for _, b := range row {
			names = append(names, b.Text)
		}
	}
	if len(names) != len(botModes) || names[0] != "✅ 🙂 Normal" {
		t.Errorf("buttons = %q", names)
	}
}

// Only the group's creator and the bot's owners switch the mode, by button
// or by word; anyone else, an admin too, is told so and changes nothing.
func TestModeIsSwitchedByTheCreatorAndOwners(t *testing.T) {
	f, extras, buttons := modeFixture()
	chat := telegram.Chat{ID: groupID, Type: telegram.ChatTypeSupergroup}
	press := func(user int64, key string) telegram.Update {
		return pressUpdate(int(user), &telegram.User{ID: user, FirstName: "U"}, chat, "", modeData+key)
	}

	f.run(press(groupAdminID, "street"), press(5151, "savage"))
	if extras.settings[storage.SettingMode] != "" || len(buttons.answers) != 2 || !buttons.answers[0].alert || !buttons.answers[1].alert {
		t.Fatalf("others' presses: mode %q, answers %+v", extras.settings[storage.SettingMode], buttons.answers)
	}
	if sent := f.run(from(groupAdminID, "/mode savage", 0)); len(sent) != 1 || sent[0].text != textModeNotYours || extras.settings[storage.SettingMode] != "" {
		t.Fatalf("an admin's /mode savage: sent %+v, mode %q", sent, extras.settings[storage.SettingMode])
	}

	f.run(press(modeCreatorID, "street"))
	if extras.settings[storage.SettingMode] != "street" {
		t.Fatalf("after the creator's press: %q", extras.settings[storage.SettingMode])
	}
	_, menus := buttons.recordedMenus()
	if len(menus) == 0 || !strings.HasPrefix(menus[len(menus)-1][1][0].Text, "✅") {
		t.Errorf("menu after = %+v", menus)
	}
	f.run(press(modeOwnerID, "arrogant"))
	if extras.settings[storage.SettingMode] != "arrogant" {
		t.Errorf("after the owner's press: %q", extras.settings[storage.SettingMode])
	}
	f.run(from(modeCreatorID, "/mode normal", 0))
	if extras.settings[storage.SettingMode] != "normal" {
		t.Errorf("after /mode normal: %q", extras.settings[storage.SettingMode])
	}
}

// The group's mode reaches each turn there, with "sen" and the rules kept;
// normal adds nothing.
func TestModeReachesTheModel(t *testing.T) {
	f, extras, _ := modeFixture()
	f.run(inGroup(groupMessage("Mira, salom")))
	extras.settings[storage.SettingMode] = "street"
	f.run(inGroup(groupMessage("Mira, qalesan")))
	extras.settings[storage.SettingMode] = "arrogant"
	f.run(inGroup(groupMessage("Mira, yordam ber")))

	calls := f.replier.recorded()
	if len(calls) != 3 {
		t.Fatalf("model calls = %d", len(calls))
	}
	if strings.Contains(calls[0].req.Mode, " mode: ") {
		t.Errorf("normal mode adds a line: %q", calls[0].req.Mode)
	}
	street := calls[1].req.Mode
	if strings.Contains(calls[1].req.Context, "Street mode") {
		t.Errorf("the mode line is in the turn's context too, paid in full each turn: %q", calls[1].req.Context)
	}
	if !strings.Contains(street, "[Street mode:") || !strings.Contains(street, agent.SenToRude) || strings.Contains(street, agent.SenModeAllowed) || !strings.Contains(street, "slurs and jokes about race") {
		t.Errorf("street turn = %q", street)
	}
	if !strings.Contains(street, "never threaten or offer to mute, ban or kick") {
		t.Errorf("street turn allows threats: %q", street)
	}
	if !strings.Contains(street, "creator or the bot's owners") {
		t.Errorf("street turn does not say who switches the mode: %q", street)
	}
	if arrogant := calls[2].req.Mode; !strings.Contains(arrogant, "[Arrogant mode:") || !strings.Contains(arrogant, agent.SenModeAllowed) {
		t.Errorf("arrogant turn = %q", arrogant)
	}
}

// A group switched back to normal tells the model to drop the earlier tone;
// one that never left it adds nothing.
func TestNormalAgainDropsTheEarlierTone(t *testing.T) {
	f, extras, _ := modeFixture()
	f.run(inGroup(groupMessage("Mira, salom")))
	extras.settings[storage.SettingMode] = "arrogant"
	f.run(inGroup(groupMessage("Mira, qalesan")))
	extras.settings[storage.SettingMode] = "normal"
	f.run(inGroup(groupMessage("Mira, yordam ber")))

	calls := f.replier.recorded()
	if len(calls) != 3 {
		t.Fatalf("model calls = %d", len(calls))
	}
	if strings.Contains(calls[0].req.Mode, "Normal mode") {
		t.Errorf("a group that never left normal got the line: %q", calls[0].req.Mode)
	}
	if !strings.Contains(calls[1].req.Mode, otherModeBefore) {
		t.Errorf("the arrogant turn lacks the earlier-tone line: %q", calls[1].req.Mode)
	}
	if !strings.Contains(calls[2].req.Mode, normalAgain) {
		t.Errorf("the turn after the switch back lacks it: %q", calls[2].req.Mode)
	}
}

// Arrogant Maria may ignore questions the asker could answer, but never an
// order, a tool question or the creator and owners.
func TestArrogantModeIgnoresSimpleQuestionsOnly(t *testing.T) {
	line := modeByKey("arrogant").line
	for _, want := range []string{"[silent]", "[react 🤔]", "Never ignore the group's creator or the bot's owners", "an order to act"} {
		if !strings.Contains(line, want) {
			t.Errorf("the arrogant line lacks %q: %q", want, line)
		}
	}
}

// Street mode swears at a member who asks the same thing a third time, as
// the owners asked on 2026-12-14, and at no one it must spare.
func TestStreetModeSwearsAtRepeats(t *testing.T) {
	line := modeByKey("street").line
	for _, want := range []string{"a third time", "qivotti", "kelvotti", "say \"siz\" to everyone", "never \"sen\"", "Only to a member who swears at you or insults you", "ukam", "bratan", "nmedi\" (never \"nima edi\")", "kere", "bosa", "xz, aniq bilmiman", "never \"xz\" for what you can answer or look up", "a different one each time, never the one you used in your last answer", "oka", "only for what is going on right now", "sanashni daxshat qilaman", "zaynab qildiz", "zb qildiz-ku oka", "never \"aka\"", "okam", "uje zaybal bo'ldim", "yebat nx", "Tashkent street talk", "picking another each time", "with nothing before or after it", "at most one answer in three", "not in two answers close to each other", "one exception to never swearing first", "Never at the bot's owners or the group's creator", "never their mother or family", "once for each person", "and nothing else: no answer or explanation again", "if they ask it yet again, reply [silent]", "Asking for another of something (another gif"} {
		if !strings.Contains(line, want) {
			t.Errorf("the street line lacks %q: %q", want, line)
		}
	}
	_, examples, _ := strings.Cut(line, "such as ")
	examples, _, _ = strings.Cut(examples, "picking another each time")
	if strings.Contains(examples, "e bor-e") || strings.Contains(examples, "qotdim-ku") || strings.Contains(examples, "miyamni") {
		t.Errorf("the street line still offers words that are not the swear: %q", examples)
	}
	for _, key := range []string{modeNormal, "savage", "arrogant"} {
		if strings.Contains(modeByKey(key).line, "zb qildiz") {
			t.Errorf("mode %s swears at repeats too", key)
		}
	}
}

// Street mode shows as Toshkenlu, and /mode takes that word as well as its
// key; a word no mode has is still refused.
func TestModeTakesTheShownName(t *testing.T) {
	if name := modeByKey("street").name; !strings.Contains(name, "Toshkenlu") {
		t.Errorf("street's name = %q", name)
	}
	f, extras, _ := modeFixture()
	for word, want := range map[string]string{"toshkenlu": "street", "Kibrli": "arrogant", "street": "street", "normal": "normal"} {
		f.run(from(modeCreatorID, "/mode "+word, 0))
		if got := extras.settings[storage.SettingMode]; got != want {
			t.Errorf("/mode %s set %q, want %q", word, got, want)
		}
	}
	extras.settings[storage.SettingMode] = "savage"
	if sent := f.run(from(modeCreatorID, "/mode ko'cha", 0)); len(sent) == 0 || !strings.Contains(sent[len(sent)-1].text, "Bunday rejim yo'q") || extras.settings[storage.SettingMode] != "savage" {
		t.Errorf("an unknown word: sent %+v, mode %q", sent, extras.settings[storage.SettingMode])
	}
}

// A bare call of the name in a Toshkenlu group is answered in its Tashkent
// talk, and in any other group as before.
func TestNameCallInToshkenlu(t *testing.T) {
	lines := func(set []nameCallLine) map[string]bool {
		texts := map[string]bool{}
		for _, l := range set {
			texts[l.uz] = true
		}
		return texts
	}
	f, extras, _ := modeFixture()
	extras.settings[storage.SettingMode] = modeStreet
	if sent := f.run(inGroup(groupMessage("Mira"))); len(sent) == 0 || !lines(nameCallStreetLines)[sent[len(sent)-1].text] {
		t.Errorf("Toshkenlu: sent %+v", sent)
	}
	extras.settings[storage.SettingMode] = "savage"
	if sent := f.run(inGroup(groupMessage("Mira"))); len(sent) == 0 || !lines(nameCallLines)[sent[len(sent)-1].text] {
		t.Errorf("savage: sent %+v", sent)
	}
}

// A "sen" mode keeps the owners on "siz" and never names them back, as
// "O'zing loycha, master" answered an owner's "loxsan" (2026-12-15).
func TestSenModesSpareTheOwners(t *testing.T) {
	f, extras, _ := modeFixture()
	extras.settings[storage.SettingMode] = "savage"
	f.run(inGroup(groupMessage("Mira, qalesan")))
	calls := f.replier.recorded()
	if len(calls) != 1 || !strings.Contains(calls[0].req.Mode, agent.SenModeAllowed+" "+ownersInSenMode) {
		t.Errorf("context = %+v", calls)
	}
	if !strings.Contains(ownersInSenMode, `they keep "siz" and "master"`) || !strings.Contains(ownersInSenMode, "never call them one back") {
		t.Errorf("line = %q", ownersInSenMode)
	}
}

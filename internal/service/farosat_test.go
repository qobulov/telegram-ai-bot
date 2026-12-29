package service

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

type memoryFarosat struct {
	lowest   []storage.FarosatRow
	mu       sync.Mutex
	grams    map[int64]int
	day      map[int64]string
	charges  map[string]bool
	galaxies []int
	elite    map[int64]bool
	awards   map[int64]int
}

func (m *memoryFarosat) ClaimFarosatAward(_ context.Context, _, userID int64, grams int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.awards == nil {
		m.awards = map[int64]int{}
	}
	if m.awards[userID] >= grams {
		return false, nil
	}
	m.awards[userID] = grams
	return true, nil
}

func (m *memoryFarosat) TakeFarosat(_ context.Context, _, userID int64, _ string, day time.Time, gains storage.FarosatGains) (storage.FarosatTake, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	take := storage.FarosatTake{Taken: m.day[userID] != day.Format("2006-01-02"), Elite: m.elite[userID], Place: 1}
	if take.Taken {
		take.Gain = gains.Plain
		if take.Elite {
			take.Gain = gains.Elite
		}
		m.grams[userID] += take.Gain
		m.day[userID] = day.Format("2006-01-02")
	}
	take.Grams = m.grams[userID]
	return take, nil
}

func (m *memoryFarosat) JoinFarosatElite(_ context.Context, _, userID int64, price int) (int, bool, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.elite[userID] || m.grams[userID] < price {
		return m.grams[userID], m.elite[userID], false, nil
	}
	if m.elite == nil {
		m.elite = map[int64]bool{}
	}
	m.elite[userID] = true
	m.grams[userID] -= price
	return m.grams[userID], true, true, nil
}

func (m *memoryFarosat) RecordFarosatPurchase(_ context.Context, p storage.FarosatPurchase) (int, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.charges == nil {
		m.charges = map[string]bool{}
	}
	if m.charges[p.ChargeID] {
		return m.grams[p.UserID], false, nil
	}
	m.charges[p.ChargeID] = true
	m.grams[p.UserID] += p.Grams
	return m.grams[p.UserID], true, nil
}

func (m *memoryFarosat) RefundFarosatPurchase(context.Context, string) (bool, error) {
	return false, nil
}

func (m *memoryFarosat) RecordFarosatGalaxy(_ context.Context, p storage.FarosatGalaxyPurchase) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.charges == nil {
		m.charges = map[string]bool{}
	}
	if m.charges[p.ChargeID] {
		return false, nil
	}
	m.charges[p.ChargeID] = true
	m.galaxies = append(m.galaxies, p.Galaxy)
	return true, nil
}

func (m *memoryFarosat) RefundFarosatGalaxy(context.Context, string) (bool, error) { return false, nil }

func (m *memoryFarosat) FarosatTop(context.Context, int64, int) ([]storage.FarosatRow, error) {
	return []storage.FarosatRow{{UserID: 1, Name: "Ali", Grams: 215}, {UserID: 2, Name: "Vali", Grams: 203}}, nil
}

func (m *memoryFarosat) FarosatLowest(context.Context, int64, int) ([]storage.FarosatRow, error) {
	return m.lowest, nil
}

// /farosatsizlar ranks the group from the least, its buttons keeping to it.
func TestFarosatLeast(t *testing.T) {
	f := newFixture()
	buttons := &fakeButtons{}
	store := &memoryFarosat{grams: map[int64]int{}, day: map[int64]string{}}
	f.opts.Buttons, f.opts.Farosat = buttons, store

	sent := f.run(inGroup(groupMessage("/farosatsizlar")))
	if last := sent[len(sent)-1].text; last != textNoneLeast {
		t.Errorf("nobody = %q", last)
	}
	store.lowest = []storage.FarosatRow{{UserID: 3, Name: "Gani", Grams: -4}, {UserID: 2, Name: "Vali", Grams: 3}}
	sent = f.run(inGroup(groupMessage("/farosatsizlar 30")))
	last := sent[len(sent)-1]
	if !strings.Contains(last.text, "**🙈 Farosatsizlar — TOP 30**\n━━━━━━━━━━━━━━━\n1. Gani — **-4** gram\n2. Vali — **3** gram") {
		t.Errorf("least = %q", last.text)
	}
	if last.buttons[0][1].Text != "✅ TOP 30" || last.buttons[0][2].Data != "frs:least:50" {
		t.Errorf("buttons = %+v", last.buttons)
	}
	f.run(telegram.Update{UpdateID: 993, CallbackQuery: &telegram.CallbackQuery{
		ID: "1", From: &telegram.User{ID: 2, FirstName: "Vali"}, Data: "frs:least:50",
		Message: &telegram.Message{MessageID: 77, Chat: telegram.Chat{ID: groupID, Type: telegram.ChatTypeSupergroup}},
	}})
	if len(buttons.edits) != 1 || !strings.Contains(buttons.edits[0], "Farosatsizlar — TOP 50") || buttons.menus[0][0][2].Text != "✅ TOP 50" {
		t.Errorf("50 press: edits %q, menus %+v", buttons.edits, buttons.menus)
	}
	if n := len(f.replier.recorded()); n != 0 {
		t.Errorf("the model was asked %d times", n)
	}
}

// /farosat is taken once a day, in code; /topfarosat ranks the group.
func TestFarosat(t *testing.T) {
	f := newFixture()
	store := &memoryFarosat{grams: map[int64]int{}, day: map[int64]string{}}
	f.opts.Farosat = store

	sent := f.run(inGroup(groupMessage("/farosat")))
	if len(sent) != 1 || !strings.Contains(sent[0].text, "gram** oshdi 📈") && !strings.Contains(sent[0].text, "gram** kamaydi 📉") || !strings.HasPrefix(sent[0].text, "🧠 **Bek**, farosatingiz **") || !strings.Contains(sent[0].text, "\n⚖️ Hozir: **") || strings.Contains(sent[0].text, "allaqachon") {
		t.Fatalf("first take = %+v", sent)
	}
	sent = f.run(inGroup(groupMessage("/farosat")))
	if !strings.Contains(sent[len(sent)-1].text, "**Bek**, bugungi ulushingizni allaqachon oldingiz.\n⚖️ Farosatingiz: **") {
		t.Errorf("second take = %+v", sent)
	}
	sent = f.run(inGroup(groupMessage("/topfarosat")))
	if last := sent[len(sent)-1].text; !strings.Contains(last, "**🏆 Chat reytingi — TOP 10**\n━━━━━━━━━━━━━━━\n🥇 Ali — **215** gram\n🥈 Vali — **203** gram") {
		t.Errorf("top = %+v", sent)
	}
	sent = f.run(inGroup(groupMessage("/topfarosat 30")))
	if !strings.Contains(sent[len(sent)-1].text, "TOP 30") {
		t.Errorf("top 30 = %q", sent[len(sent)-1].text)
	}
	for i, want := range map[int]string{0: "🥇", 2: "🥉", 3: "4.", 9: "10.", 29: "30."} {
		if got := farosatPlace(i); got != want {
			t.Errorf("place %d = %q, want %q", i+1, got, want)
		}
	}
	if got := farosatName("Стр.Лнт. Турсунов—͟͟͞͞𖣘"); got != "Стр.Лнт. Турсунов..." {
		t.Errorf("a long name = %q", got)
	}
	if n := len(f.replier.recorded()); n != 0 {
		t.Errorf("the model was asked %d times", n)
	}
	for range 500 {
		if g := farosatPlain.gain(); g == 0 || g < -10 || g > 10 {
			t.Fatalf("a plain gain = %d", g)
		}
		if g := farosatElite.gain(); g < -2 || (g > -1 && g < 20) || g > 30 {
			t.Fatalf("an elite gain = %d", g)
		}
	}
}

// /elita wants 300 grams, takes them once, and from then on the day's take
// is the elite's, marked 💎.
func TestFarosatElite(t *testing.T) {
	f := newFixture()
	store := &memoryFarosat{grams: map[int64]int{}, day: map[int64]string{}}
	f.opts.Farosat = store
	user := groupMessage("/elita").From.ID

	store.grams[user] = 120
	if sent := f.run(inGroup(groupMessage("/elita"))); !strings.Contains(sent[len(sent)-1].text, "**300 gram** kerak.\n⚖️ Sizda: **120 gram** — yana **180 gram**") {
		t.Fatalf("short = %+v", sent)
	}
	store.grams[user] = 310
	if sent := f.run(inGroup(groupMessage("/elita"))); !strings.Contains(sent[len(sent)-1].text, "**ELITA** a'zosisiz!\n🧠 300 gram sarflandi. Hozir: **10 gram**") {
		t.Fatalf("joined = %+v", sent)
	}
	if sent := f.run(inGroup(groupMessage("/elita"))); !strings.Contains(sent[len(sent)-1].text, "allaqachon elitadasiz") || store.grams[user] != 10 {
		t.Fatalf("again = %+v", sent)
	}
	sent := f.run(inGroup(groupMessage("/farosat")))
	if last := sent[len(sent)-1].text; !strings.HasPrefix(last, "💎 **Bek**") {
		t.Errorf("an elite take = %q", last)
	}
	if g := store.grams[user] - 10; g != -1 && g != -2 && (g < 20 || g > 30) {
		t.Errorf("an elite gain = %d", g)
	}
	if n := len(f.replier.recorded()); n != 0 {
		t.Errorf("the model was asked %d times", n)
	}
}

// /topfarosat has a button for each size under it; a press shows that
// size in place, ticked.
func TestFarosatRankingButtons(t *testing.T) {
	f := newFixture()
	buttons := &fakeButtons{}
	f.opts.Buttons = buttons
	f.opts.Farosat = &memoryFarosat{grams: map[int64]int{}, day: map[int64]string{}}

	sent := f.run(inGroup(groupMessage("/topfarosat")))
	menu := sent[len(sent)-1].buttons
	if len(menu) != 1 || len(menu[0]) != 3 || menu[0][0].Text != "✅ TOP 10" || menu[0][2].Data != "frs:50" {
		t.Fatalf("buttons = %+v", menu)
	}
	f.run(telegram.Update{UpdateID: 992, CallbackQuery: &telegram.CallbackQuery{
		ID: "1", From: &telegram.User{ID: 2, FirstName: "Vali"}, Data: "frs:50",
		Message: &telegram.Message{MessageID: 77, Chat: telegram.Chat{ID: groupID, Type: telegram.ChatTypeSupergroup}},
	}})
	if len(buttons.edits) != 1 || !strings.Contains(buttons.edits[0], "TOP 50") || buttons.menus[0][0][2].Text != "✅ TOP 50" {
		t.Fatalf("50 press: edits %q, menus %+v", buttons.edits, buttons.menus)
	}
	if got := farosatSize("30"); got != 30 {
		t.Errorf("/topfarosat 30 = %d", got)
	}
	if got := farosatSize("7"); got != 10 {
		t.Errorf("/topfarosat 7 = %d", got)
	}
}

// /farosat and /topfarosat carry the app's button, a link to the private
// chat, where "/start farosat_g<chat>" opens the app for that group; a
// payment for a pack adds its grams once.
func TestFarosatApp(t *testing.T) {
	f := newFixture()
	payments := &fakePayments{}
	store := &memoryFarosat{grams: map[int64]int{}, day: map[int64]string{}}
	f.opts.Farosat, f.opts.Payments, f.opts.FarosatURL = store, payments, "https://app/farosat/"

	sent := f.run(inGroup(groupMessage("/farosat")))
	rows := sent[len(sent)-1].buttons
	if len(rows) == 0 || rows[len(rows)-1][0].URL != "https://t.me/"+botUsername+"?start=farosat_g"+strconv.FormatInt(-groupID, 10) {
		t.Fatalf("buttons = %+v", rows)
	}
	sent = f.run(textFrom(userID, "/start farosat_g"+strconv.FormatInt(-groupID, 10)))
	if b := sent[len(sent)-1].buttons; len(b) != 1 || b[0][0].WebApp == nil || b[0][0].WebApp.URL != "https://app/farosat/?g=g"+strconv.FormatInt(-groupID, 10) {
		t.Fatalf("start = %+v", sent)
	}

	payload := "frs:" + strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(groupID, 10) + ":g100"
	New(f.opts).HandleNow(checkoutUpdate(userID, payload, 100))
	New(f.opts).HandleNow(checkoutUpdate(userID, payload, 80))
	if len(payments.answers) != 2 || !payments.answers[0].ok || payments.answers[1].ok {
		t.Fatalf("checks = %+v", payments.answers)
	}
	// The /farosat above gave a day's grams at random, a loss at times
	// (-8 left the 100 bought short of the award); the buyer starts at none.
	store.grams[userID] = 0
	before, sentBefore := store.grams[userID], len(sent)
	payment := paymentUpdate(userID, "ch_f", payload, 100)
	sent = f.run(payment, payment)
	if store.grams[userID] != before+100 || len(sent) != sentBefore+2 || !strings.Contains(sent[len(sent)-2].text, "+100 gram") {
		t.Errorf("after the payment %d (was %d), sent %+v", store.grams[userID], before, sent)
	}
	if award := sent[len(sent)-1]; !award.photo || award.chatID != groupID || !strings.Contains(award.text, "🏅 [Ann](tg://user?id="+strconv.FormatInt(userID, 10)+"), farosatingiz **100 gram**ga yetdi!") || !strings.Contains(award.text, "**Bronza darajali**") {
		t.Errorf("the award after buying = %+v", award)
	}
	galaxy := "frsg:" + strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(groupID, 10) + ":13"
	New(f.opts).HandleNow(checkoutUpdate(userID, galaxy, 30))
	if last := payments.answers[len(payments.answers)-1]; !last.ok {
		t.Errorf("a galaxy's check = %+v", last)
	}
	sent = f.run(paymentUpdate(userID, "ch_g", galaxy, 30))
	if len(store.galaxies) != 1 || store.galaxies[0] != 13 || !strings.Contains(sent[len(sent)-1].text, "Sigaret galaktikasi") {
		t.Errorf("galaxies %v, sent %q", store.galaxies, sent[len(sent)-1].text)
	}
}

// A plain day's big gains are rarer, as the owners asked on 2026-11-28: of
// the 55 draws, 1 gram takes 10 and 10 grams one.
func TestFarosatBigGainsAreRarer(t *testing.T) {
	counts := make([]int, 10)
	for draw := range 55 {
		counts[smallFirst(draw, 10)]++
	}
	for step, n := range counts {
		if n != 10-step {
			t.Fatalf("step %d holds %d draws, want %d", step, n, 10-step)
		}
	}
}

// A take that brings a member's farosat to 100 grams sends the Bronza
// certificate with it, once; past 1 000 the next take sends Kumush.
func TestFarosatAward(t *testing.T) {
	f := newFixture()
	store := &memoryFarosat{grams: map[int64]int{}, day: map[int64]string{}}
	f.opts.Farosat = store
	store.grams[userID] = 150

	sent := f.run(inGroup(groupMessage("/farosat")))
	last := sent[len(sent)-1]
	if !last.photo || !strings.Contains(last.text, "\n\n🏅 [Bek](tg://user?id="+strconv.FormatInt(userID, 10)+"), farosatingiz **100 gram**ga yetdi!\n🎖 Sizga **Bronza darajali** farosat sertifikati topshirildi.") {
		t.Fatalf("the take reaching 100 = %+v", last)
	}
	store.day = map[int64]string{}
	sent = f.run(inGroup(groupMessage("/farosat")))
	if last := sent[len(sent)-1]; last.photo || strings.Contains(last.text, "🏅") {
		t.Errorf("the award came again: %+v", last)
	}
	store.day, store.grams[userID] = map[int64]string{}, 1500
	sent = f.run(inGroup(groupMessage("/farosat")))
	if last := sent[len(sent)-1]; !last.photo || !strings.Contains(last.text, "**1 000 gram**ga yetdi") || !strings.Contains(last.text, "**Kumush darajali**") {
		t.Errorf("the take past 1 000 = %+v", last)
	}
}

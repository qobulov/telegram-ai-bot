package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// fakeGroupAI keeps groups' paid AI in memory: weeks follow one another and
// a payment counts once.
type fakeGroupAI struct {
	mu      sync.Mutex
	charges map[string]bool
	until   map[int64]time.Time
	now     time.Time
}

func newFakeGroupAI(now time.Time) *fakeGroupAI {
	return &fakeGroupAI{charges: map[string]bool{}, until: map[int64]time.Time{}, now: now}
}

func (f *fakeGroupAI) RecordGroupAIPurchase(_ context.Context, p storage.GroupAIPurchase) (time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.charges[p.ChargeID] {
		return f.until[p.ChatID], false, nil
	}
	f.charges[p.ChargeID] = true
	from := f.until[p.ChatID]
	if from.Before(f.now) {
		from = f.now
	}
	f.until[p.ChatID] = from.AddDate(0, 0, p.Days)
	return f.until[p.ChatID], true, nil
}

func (f *fakeGroupAI) GroupAIUntil(_ context.Context, chatID int64) (time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.until[chatID], nil
}

func (f *fakeGroupAI) MarkGroupAIRefunded(_ context.Context, chargeID string) (bool, error) {
	return false, nil
}

// withGroupAI sells a week of a group's AI for 300 Stars, a discount, in groups whose
// AI the owners did not turn on.
func withGroupAI(f *fixture) (*fakePayments, *fakeGroupAI) {
	payments := withPayments(f)
	book := newFakeGroupAI(paymentsNow)
	f.opts.Extras = newMemoryExtras()
	f.opts.GroupAI, f.opts.GroupAIPrice = book, 300
	f.opts.Workers = 1
	return payments, book
}

// A group without AI is told it can be bought; /buyai sends the invoice for
// a week of it into the group, and in a private chat points to the group.
func TestBuyAIInvoice(t *testing.T) {
	f := newFixture()
	payments, _ := withGroupAI(f)

	sent := f.run(inGroup(groupMessage("Mira, salom")))
	if len(sent) != 1 || !strings.Contains(sent[0].text, "/buyai — 300 ⭐ (skidka, 500 o'rniga)") || len(f.replier.recorded()) != 0 {
		t.Fatalf("sent = %+v, model %d", sent, len(f.replier.recorded()))
	}
	f.run(inGroup(groupMessage("/buyai")))
	if len(payments.invoices) != 1 {
		t.Fatalf("invoices = %+v", payments.invoices)
	}
	inv := payments.invoices[0]
	if inv.ChatID != groupID || inv.Price != 300 || !strings.Contains(inv.Description, "skidka") || inv.Payload != fmt.Sprintf("gai:%d:7:300", groupID) {
		t.Errorf("invoice = %+v", inv)
	}
	sent = f.run(textFrom(userID, "/buyai"))
	if last := sent[len(sent)-1].text; last != textBuyAIInGroup.uz || len(payments.invoices) != 1 {
		t.Errorf("in private: %q, invoices %d", last, len(payments.invoices))
	}
}

// Telegram's check is yes for the week on sale, whoever pays, and no once
// the price changed.
func TestBuyAICheckout(t *testing.T) {
	f := newFixture()
	payments, _ := withGroupAI(f)
	s := New(f.opts)
	payload := fmt.Sprintf("gai:%d:7:300", groupID)
	s.HandleNow(checkoutUpdate(userID, payload, 300))
	s.HandleNow(checkoutUpdate(9, payload, 300))
	s.HandleNow(checkoutUpdate(userID, fmt.Sprintf("gai:%d:7:250", groupID), 250))
	s.stop()
	if len(payments.answers) != 3 || !payments.answers[0].ok || !payments.answers[1].ok || payments.answers[2].refusal != textBuyAIChanged.uz {
		t.Errorf("answers = %+v", payments.answers)
	}
}

// A payment turns the group's AI on at once, for a week, and is thanked in
// the group once; a second payment adds a week.
func TestBuyAIPaymentTurnsTheAIOn(t *testing.T) {
	f := newFixture()
	_, book := withGroupAI(f)
	f.run(inGroup(groupMessage("Mira, salom"))) // AI off, and remembered so

	payload := fmt.Sprintf("gai:%d:7:300", groupID)
	payment := paymentUpdate(userID, "ch_g1", payload, 300)
	payment.Message.Chat = telegram.Chat{ID: groupID, Type: telegram.ChatTypeSupergroup}
	sent := f.run(payment, payment)
	week := paymentsNow.AddDate(0, 0, 7).In(tashkent).Format(groupAIDate)
	if len(sent) != 2 || sent[1].chatID != groupID || sent[1].text != fmt.Sprintf(textBuyAIThanks.uz, "Ann @ann", week) {
		t.Fatalf("sent = %+v", sent)
	}
	f.run(inGroup(groupMessage("Mira, qalaysan")))
	if len(f.replier.recorded()) != 1 {
		t.Errorf("the model was asked %d times after the payment, want once", len(f.replier.recorded()))
	}
	second := paymentUpdate(userID, "ch_g2", payload, 300)
	f.run(second)
	if until := book.until[groupID]; !until.Equal(paymentsNow.AddDate(0, 0, 14)) {
		t.Errorf("until = %v, want two weeks", until)
	}
}

// A group an owner turned AI on for needs no payment.
func TestBuyAINotNeededWhereTheOwnersTurnedItOn(t *testing.T) {
	f := newFixture()
	payments, _ := withGroupAI(f)
	f.opts.Extras.(*memoryExtras).settings[string(storage.SettingAI)] = "on"
	sent := f.run(inGroup(groupMessage("/buyai")))
	if len(sent) != 1 || sent[0].text != textBuyAIFree.uz || len(payments.invoices) != 0 {
		t.Errorf("sent = %+v, invoices %d", sent, len(payments.invoices))
	}
}

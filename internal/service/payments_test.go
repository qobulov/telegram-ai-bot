package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/telegram"
)

// fakePayments records the invoices sent, the checks answered and the
// refunds asked of Telegram.
type fakePayments struct {
	mu        sync.Mutex
	invoices  []telegram.Invoice
	answers   []checkoutAnswer
	refunds   []string
	refundErr error
}

type checkoutAnswer struct {
	id      string
	ok      bool
	refusal string
}

func (f *fakePayments) SendInvoice(_ context.Context, inv telegram.Invoice) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invoices = append(f.invoices, inv)
	return 77, nil
}

func (f *fakePayments) AnswerPreCheckoutQuery(_ context.Context, id string, ok bool, refusal string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers = append(f.answers, checkoutAnswer{id: id, ok: ok, refusal: refusal})
	return nil
}

func (f *fakePayments) RefundStarPayment(_ context.Context, userID int64, chargeID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refunds = append(f.refunds, fmt.Sprintf("%d:%s", userID, chargeID))
	return f.refundErr
}

// paymentsNow is the clock of the payment tests: noon in Tashkent.
var paymentsNow = time.Date(2026, 10, 29, 7, 0, 0, 0, time.UTC)

// withPayments takes Stars through a fake Telegram.
func withPayments(f *fixture) *fakePayments {
	payments := &fakePayments{}
	f.opts.Now = func() time.Time { return paymentsNow }
	f.opts.Payments = payments
	return payments
}

func checkoutUpdate(from int64, payload string, stars int) telegram.Update {
	nextUpdateID++
	return telegram.Update{UpdateID: nextUpdateID, PreCheckoutQuery: &telegram.PreCheckoutQuery{
		ID: "q1", From: &telegram.User{ID: from}, Currency: telegram.Stars, TotalAmount: stars, InvoicePayload: payload,
	}}
}

// An invoice of no kind on sale, such as premium's of before 2026-12-15, is
// refused at Telegram's check.
func TestCheckoutRefusesAnUnknownInvoice(t *testing.T) {
	f := newFixture()
	payments := withPayments(f)
	s := New(f.opts)
	s.HandleNow(checkoutUpdate(userID, fmt.Sprintf("premium:%d:30:100", userID), 100))
	s.stop()
	if len(payments.answers) != 1 || payments.answers[0].ok || payments.answers[0].refusal != textPaymentUnknown.uz {
		t.Errorf("answers = %+v", payments.answers)
	}
}

func paymentUpdate(from int64, chargeID, payload string, stars int) telegram.Update {
	nextUpdateID++
	return telegram.Update{UpdateID: nextUpdateID, Message: &telegram.Message{
		MessageID: 60,
		From:      &telegram.User{ID: from, FirstName: "Ann", Username: "ann"},
		Chat:      telegram.Chat{ID: from, Type: telegram.ChatTypePrivate},
		Service:   "successful_payment",
		SuccessfulPayment: &telegram.SuccessfulPayment{
			Currency: telegram.Stars, TotalAmount: stars, InvoicePayload: payload, TelegramPaymentChargeID: chargeID,
		},
	}}
}

// A payment of no kind on sale, which the check should never let through,
// is left to the owners to refund, and its payer told so.
func TestPaymentOfNoKindIsLeftForARefund(t *testing.T) {
	f := newFixture()
	withPayments(f)
	sent := f.run(paymentUpdate(userID, "ch_1", fmt.Sprintf("premium:%d:30:100", userID), 100))
	expectOneReply(t, sent, textPaymentNotSaved.uz)
}

// Premium is gone: /premium is no command, and no invoice is sent.
func TestNoPremium(t *testing.T) {
	f := newFixture()
	payments := withPayments(f)
	sent := f.run(textFrom(userID, "/premium"))
	if len(payments.invoices) != 0 {
		t.Errorf("invoices = %+v", payments.invoices)
	}
	for _, m := range sent {
		if strings.Contains(m.text, "Stars") {
			t.Errorf("premium was offered: %q", m.text)
		}
	}
}

const premiumOwner = int64(9001)

func ownerWrites(text string) telegram.Update {
	update := textFrom(premiumOwner, text)
	update.Message.From.Username = ownerUsername
	return update
}

// Only owners list the payments; anyone else is told the command is
// unknown.
func TestOnlyOwnersListPayments(t *testing.T) {
	f := newFixture()
	withPayments(f)
	f.opts.OwnerIDs = map[int64]bool{premiumOwner: true}
	f.opts.Crystals = &fakeCrystals{}
	// The two chats are answered in parallel, so the replies are matched by
	// chat, not by order.
	sent := f.run(textFrom(userID, "/payments"), ownerWrites("/payments"))
	byChat := map[int64]string{}
	for _, m := range sent {
		byChat[m.chatID] = m.text
	}
	if len(sent) != 2 || byChat[userID] != textUnknown.uz || byChat[premiumOwner] != textNoPayments {
		t.Errorf("sent = %+v", sent)
	}
}

// /paysupport, which Telegram asks of bots that take Stars, names the
// owners.
func TestPaySupportNamesTheOwners(t *testing.T) {
	f := newFixture()
	f.opts.OwnerUsernames = []string{"pronium", "tursunoffm"}
	sent := f.run(textFrom(userID, "/paysupport"))
	expectOneReply(t, sent, "@pronium, @tursunoffm")
}

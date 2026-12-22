package service

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"telegram-ai-bot/internal/cards"
	"telegram-ai-bot/internal/farosat"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// Payments in Telegram Stars: crystals for the card game, Farosat's boosts
// and a group's AI, each handled by its own file. Premium, which sold more private
// answers, was removed on 2026-12-15 with the private chat's AI; no one had
// bought it.

// Payments sends invoices in Stars, answers Telegram's check before a
// payment, and gives a payment back.
type Payments interface {
	SendInvoice(ctx context.Context, inv telegram.Invoice) (int64, error)
	AnswerPreCheckoutQuery(ctx context.Context, id string, ok bool, refusal string) error
	RefundStarPayment(ctx context.Context, userID int64, chargeID string) error
}

const (
	// checkoutTimeout bounds answering Telegram's check before a payment,
	// which it waits 10 seconds for.
	checkoutTimeout = 8 * time.Second
	// paymentsListed is how many payments /payments shows.
	paymentsListed = 20
	paymentTime    = "02.01 15:04"
)

// paymentUpdate handles what Telegram says about payments: its check
// before one, and the service messages that one was made or given back.
// They belong to no conversation, and are handled even where private chats
// are closed: the money moved either way. The error is that of a payment or
// refund that could not be written down.
func (s *Service) paymentUpdate(update telegram.Update) (bool, error) {
	switch msg := update.Message; {
	case update.PreCheckoutQuery != nil:
		s.checkout(update.PreCheckoutQuery)
		return true, nil
	case msg != nil && msg.SuccessfulPayment != nil:
		return true, s.recordPayment(msg)
	case msg != nil && msg.RefundedPayment != nil:
		return true, s.noteRefund(msg)
	default:
		return false, nil
	}
}

// checkout answers Telegram's check before it takes a payment: each kind of
// invoice is checked by its own file, and any other, such as an old premium
// invoice, is refused.
func (s *Service) checkout(q *telegram.PreCheckoutQuery) {
	if s.opts.Payments == nil {
		return
	}
	if _, _, isCrystal := cards.ParseCrystalPayload(q.InvoicePayload); isCrystal {
		s.checkoutCrystals(q)
		return
	}
	if _, _, _, isFarosat := farosat.ParsePayload(q.InvoicePayload); isFarosat {
		s.checkoutFarosat(q)
		return
	}
	if _, _, _, isGalaxy := farosat.ParseGalaxyPayload(q.InvoicePayload); isGalaxy {
		s.checkoutGalaxy(q)
		return
	}
	if _, isGroupAI := parseGroupAIPlan(q.InvoicePayload); isGroupAI {
		s.checkoutGroupAI(q)
		return
	}
	in := incoming{msg: &telegram.Message{From: q.From}} // for the language
	ctx, cancel := context.WithTimeout(context.Background(), checkoutTimeout)
	defer cancel()
	if err := s.opts.Payments.AnswerPreCheckoutQuery(ctx, q.ID, false, textPaymentUnknown.to(in)); err != nil {
		s.opts.Logger.Error("could not answer a payment's check", "error", err)
		return
	}
	s.opts.Logger.Info("payment refused before it was made", "payload", q.InvoicePayload)
}

// recordPayment hands a payment Telegram took to the file of its kind. One
// of no kind, which checkout should never let through, is logged for the
// owners to refund by hand, and its payer told so.
func (s *Service) recordPayment(msg *telegram.Message) error {
	paid := msg.SuccessfulPayment
	if _, _, isCrystal := cards.ParseCrystalPayload(paid.InvoicePayload); isCrystal {
		return s.recordCrystals(msg)
	}
	if _, _, _, isFarosat := farosat.ParsePayload(paid.InvoicePayload); isFarosat {
		return s.recordFarosat(msg)
	}
	if _, _, _, isGalaxy := farosat.ParseGalaxyPayload(paid.InvoicePayload); isGalaxy {
		return s.recordGalaxy(msg)
	}
	if _, isGroupAI := parseGroupAIPlan(paid.InvoicePayload); isGroupAI && msg.From != nil {
		return s.recordGroupAI(msg)
	}
	s.opts.Logger.Error("a payment of no known kind; refund it by hand",
		"charge_id", paid.TelegramPaymentChargeID, "payload", paid.InvoicePayload, "stars", paid.TotalAmount)
	if msg.From != nil {
		in := incoming{msg: msg, scope: storage.Scope{ChatID: msg.Chat.ID, UserID: msg.From.ID}, userID: msg.From.ID}
		s.reply(in, textPaymentNotSaved.to(in))
	}
	return nil
}

// noteRefund records a payment Telegram gave back, by its kind; the user is
// told by Telegram.
func (s *Service) noteRefund(msg *telegram.Message) error {
	if _, _, isCrystal := cards.ParseCrystalPayload(msg.RefundedPayment.InvoicePayload); isCrystal {
		return s.refundCrystals(msg)
	}
	if _, _, _, isFarosat := farosat.ParsePayload(msg.RefundedPayment.InvoicePayload); isFarosat {
		return s.refundFarosat(msg)
	}
	if _, _, _, isGalaxy := farosat.ParseGalaxyPayload(msg.RefundedPayment.InvoicePayload); isGalaxy {
		return s.refundGalaxy(msg)
	}
	if _, isGroupAI := parseGroupAIPlan(msg.RefundedPayment.InvoicePayload); isGroupAI {
		return s.refundGroupAI(msg)
	}
	s.opts.Logger.Info("a payment of no known kind was refunded", "charge_id", msg.RefundedPayment.TelegramPaymentChargeID)
	return nil
}

// refusePaymentsCommand is the answer to /payments from someone who may not
// use it, or "" for an owner; in a group they get no answer.
func (s *Service) refusePaymentsCommand(in incoming) string {
	if !s.isOwner(in.msg.From) || s.opts.Crystals == nil {
		return textUnknown.to(in)
	}
	return ""
}

// showPayments answers an owner's /payments: the latest crystal purchases,
// newest first, then who paid the
// most Stars in all, as the owners asked on 2026-11-25 when the bot could
// not say how much one player had paid.
func (s *Service) showPayments(ctx context.Context, in incoming) string {
	if refusal := s.refusePaymentsCommand(in); refusal != "" {
		return refusal
	}
	crystals, err := s.crystalPayments(ctx)
	if err != nil {
		s.opts.Logger.Error("could not list crystal payments", "error", err)
		return textError.to(in)
	}
	if len(crystals) == 0 {
		return textNoPayments
	}
	lines := []string{"So'nggi kristall to'lovlari:"}
	for _, p := range crystals {
		line := fmt.Sprintf("• %s — %s (%d): %d ⭐, %d 💎", p.PaidAt.In(s.opts.Location).Format(paymentTime), p.Name, p.UserID, p.Stars, p.Crystals)
		lines = append(lines, line+refundedMark(p.RefundedAt))
	}
	return strings.Join(append(lines, s.payersLines(ctx)...), "\n")
}

// payersLines are who paid the most Stars in all, premium and crystals,
// refunds left out, and what everyone paid; none when crystals are not sold
// or the totals cannot be read.
func (s *Service) payersLines(ctx context.Context) []string {
	if s.opts.Crystals == nil {
		return nil
	}
	payers, total, err := s.opts.Crystals.StarPayers(ctx, paymentsListed)
	if err != nil {
		s.opts.Logger.Error("could not total the payments", "error", err)
		return nil
	}
	if len(payers) == 0 {
		return nil
	}
	lines := []string{"", fmt.Sprintf("Jami to'langan (qaytarilganlarsiz): %d ⭐. Eng ko'p to'laganlar:", total)}
	for _, p := range payers {
		lines = append(lines, fmt.Sprintf("• %s (%d): %d ⭐", cmp.Or(p.Name, "—"), p.UserID, p.Stars))
	}
	return lines
}

// crystalPayments are the latest crystal purchases.
func (s *Service) crystalPayments(ctx context.Context) ([]storage.CrystalPayment, error) {
	return s.opts.Crystals.CrystalPayments(ctx, paymentsListed)
}

func refundedMark(refundedAt time.Time) string {
	if refundedAt.IsZero() {
		return ""
	}
	return ", qaytarilgan"
}

// paySupport answers /paysupport, which Telegram asks every bot taking
// Stars to have: whom to write to about a payment, the owners.
func (s *Service) paySupport(in incoming) string {
	if len(s.opts.OwnerUsernames) == 0 {
		return textPaySupport.to(in)
	}
	owners := make([]string, len(s.opts.OwnerUsernames))
	for i, owner := range s.opts.OwnerUsernames {
		owners[i] = "@" + owner
	}
	return fmt.Sprintf(textPaySupportOwners.to(in), strings.Join(owners, ", "))
}

// The owners' texts about payments, in Uzbek like /settings.
const textNoPayments = "Hali to'lov yo'q."

// The members' texts about payments.
var (
	textPaymentUnknown = localText{
		uz: "Bu to'lov endi amal qilmaydi.",
		ru: "Этот счёт больше не действует.",
		en: "This invoice is no longer valid.",
	}
	textCheckoutNotYours = localText{
		uz: "Bu to'lov boshqa foydalanuvchi uchun. O'zingiz uchun qaytadan oching.",
		ru: "Этот счёт выписан другому пользователю. Откройте свой.",
		en: "This invoice is someone else's. Open your own.",
	}
	textPaySupport = localText{
		uz: "To'lov bo'yicha savol yoki qaytarish so'rovingizni shu yerga yozing, egalarim ko'rib chiqishadi.",
		ru: "Вопрос об оплате или просьбу о возврате напишите сюда, мои владельцы рассмотрят.",
		en: "Write your question about a payment, or a refund request, here and my owners will look into it.",
	}
	// textPaySupportOwners takes the owners' @usernames.
	textPaySupportOwners = localText{
		uz: "To'lov bo'yicha savol yoki qaytarish uchun egalarimga yozing: %s.",
		ru: "По вопросам оплаты и возврата напишите моим владельцам: %s.",
		en: "For a question about a payment, or a refund, write to my owners: %s.",
	}
	textPaymentNotSaved = localText{
		uz: "To'lovingiz keldi, lekin uni hozir yoza olmadim. Egalarim tekshirib, hal qilib berishadi.",
		ru: "Оплата пришла, но я не смогла её записать. Мои владельцы проверят и всё исправят.",
		en: "Your payment arrived, but I couldn't record it just now. My owners will check and sort it out.",
	}
)

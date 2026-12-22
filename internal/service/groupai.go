package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// AI in a group can be bought for Telegram Stars, as the owners asked on
// 2026-12-15: any member sends /buyai there and pays the invoice, and the
// group talks with the model for groupAIDays more days, on top of what is
// paid already. A group an owner turned AI on for with /aigroups needs
// none. GroupAIPrice Stars it costs; 0 sells none.

// GroupAIBook keeps the AI bought for groups.
type GroupAIBook interface {
	RecordGroupAIPurchase(ctx context.Context, p storage.GroupAIPurchase) (until time.Time, recorded bool, err error)
	GroupAIUntil(ctx context.Context, chatID int64) (time.Time, error)
	MarkGroupAIRefunded(ctx context.Context, chargeID string) (bool, error)
}

const (
	// groupAIDays is how long one payment keeps a group's AI on.
	groupAIDays = 7
	// groupAIDate is how the end of a group's AI is shown.
	groupAIDate = "02.01.2006 15:04"
	// groupAIFullPrice is the week's price without a discount: a lower
	// GroupAIPrice is shown as one, as the owners asked on 2026-12-15.
	groupAIFullPrice = 500
)

// groupAIPlan is what a /buyai invoice sells: days of AI for a group, for
// stars. It travels as the invoice's payload, so that the check and the
// payment are judged by what was offered.
type groupAIPlan struct {
	chatID      int64
	days, stars int
}

func (p groupAIPlan) payload() string {
	return fmt.Sprintf("gai:%d:%d:%d", p.chatID, p.days, p.stars)
}

// parseGroupAIPlan reads a payload made by payload.
func parseGroupAIPlan(payload string) (groupAIPlan, bool) {
	parts := strings.Split(payload, ":")
	if len(parts) != 4 || parts[0] != "gai" {
		return groupAIPlan{}, false
	}
	chatID, err1 := strconv.ParseInt(parts[1], 10, 64)
	days, err2 := strconv.Atoi(parts[2])
	stars, err3 := strconv.Atoi(parts[3])
	if errors.Join(err1, err2, err3) != nil || chatID >= 0 || days <= 0 || stars <= 0 {
		return groupAIPlan{}, false
	}
	return groupAIPlan{chatID: chatID, days: days, stars: stars}, true
}

// sellsGroupAI reports whether a group's AI is on sale.
func (s *Service) sellsGroupAI() bool {
	return s.opts.GroupAI != nil && s.opts.Payments != nil && s.opts.GroupAIPrice > 0
}

// groupAIPriceText says what a week costs: "300 ⭐", or with the
// discount, "300 ⭐ (skidka, 500 o'rniga)", when it is below the full price.
func (s *Service) groupAIPriceText(in incoming) string {
	price := fmt.Sprintf("%d ⭐", s.opts.GroupAIPrice)
	if s.opts.GroupAIPrice < groupAIFullPrice {
		price += fmt.Sprintf(textBuyAIDiscount.to(in), groupAIFullPrice)
	}
	return price
}

// groupAIOnSale is the plan on sale now for a group.
func (s *Service) groupAIOnSale(chatID int64) groupAIPlan {
	return groupAIPlan{chatID: chatID, days: groupAIDays, stars: s.opts.GroupAIPrice}
}

// groupAIPaidUntil is when the AI paid for in a group ends, zero for none.
// When it cannot be read the group is taken to have none: it is read again
// within aiMemory.
func (s *Service) groupAIPaidUntil(ctx context.Context, chatID int64) time.Time {
	if s.opts.GroupAI == nil {
		return time.Time{}
	}
	until, err := s.opts.GroupAI.GroupAIUntil(ctx, chatID)
	if err != nil {
		s.opts.Logger.Warn("could not read a group's paid AI", "chat_id", chatID, "error", err)
		return time.Time{}
	}
	return until
}

// buyAICommand answers /buyai in a group with the invoice for a week of AI
// there, saying until when it is paid already, if it is.
func (s *Service) buyAICommand(ctx context.Context, in incoming) outcome {
	switch {
	case !in.group:
		return say(textBuyAIInGroup.to(in))
	case !s.sellsGroupAI():
		return say(textBuyAIOff.to(in))
	case s.ownerTurnedAIOn(ctx, in.scope.ChatID):
		return say(textBuyAIFree.to(in))
	}
	plan := s.groupAIOnSale(in.scope.ChatID)
	description := fmt.Sprintf(textBuyAIDescription.to(in), plan.days, s.groupAIPriceText(in))
	if until := s.groupAIPaidUntil(ctx, plan.chatID); until.After(s.opts.Now()) {
		description = fmt.Sprintf(textBuyAIExtend.to(in), until.In(s.opts.Location).Format(groupAIDate), plan.days, s.groupAIPriceText(in))
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	_, err := s.opts.Payments.SendInvoice(ctx, telegram.Invoice{
		ChatID:      in.msg.Chat.ID,
		Title:       fmt.Sprintf(textBuyAITitle.to(in), plan.days),
		Description: description,
		Payload:     plan.payload(),
		Label:       fmt.Sprintf(textBuyAITitle.to(in), plan.days),
		Price:       plan.stars,
	})
	if err != nil {
		s.opts.Logger.Error("could not send the group AI invoice", "chat_id", plan.chatID, "error", err)
		return say(textError.to(in))
	}
	return outcome{}
}

// ownerTurnedAIOn reports a group an owner turned AI on for, which needs
// no payment.
func (s *Service) ownerTurnedAIOn(ctx context.Context, chatID int64) bool {
	if s.opts.Extras == nil {
		return true
	}
	value, err := s.opts.Extras.GroupSetting(ctx, chatID, storage.SettingAI)
	return err == nil && value == "on"
}

// checkoutGroupAI answers Telegram's check before a group AI payment: yes
// for the plan on sale now, in Stars; whoever pays, the group gets it.
func (s *Service) checkoutGroupAI(q *telegram.PreCheckoutQuery) {
	in := incoming{msg: &telegram.Message{From: q.From}} // for the language
	plan, _ := parseGroupAIPlan(q.InvoicePayload)
	refusal := localText{}
	switch {
	case !s.sellsGroupAI():
		refusal = textBuyAIOff
	case q.Currency != telegram.Stars || q.TotalAmount != plan.stars || plan != s.groupAIOnSale(plan.chatID):
		refusal = textBuyAIChanged
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkoutTimeout)
	defer cancel()
	if err := s.opts.Payments.AnswerPreCheckoutQuery(ctx, q.ID, refusal == (localText{}), refusal.to(in)); err != nil {
		s.opts.Logger.Error("could not answer a group AI payment's check", "error", err)
	}
}

// recordGroupAI keeps a payment for a group's AI, once, turns the AI on and
// thanks the payer in the chat they paid in. One not matching its plan,
// which the check should never let through, is left to the owners.
func (s *Service) recordGroupAI(msg *telegram.Message) error {
	paid := msg.SuccessfulPayment
	plan, _ := parseGroupAIPlan(paid.InvoicePayload)
	in := incoming{msg: msg, scope: storage.Scope{ChatID: msg.Chat.ID, UserID: msg.From.ID}, userID: msg.From.ID}
	if s.opts.GroupAI == nil || paid.Currency != telegram.Stars || paid.TotalAmount != plan.stars {
		s.opts.Logger.Error("a group AI payment cannot be kept; refund it by hand",
			"chat_id", plan.chatID, "user_id", msg.From.ID, "charge_id", paid.TelegramPaymentChargeID, "stars", paid.TotalAmount)
		s.reply(in, textPaymentNotSaved.to(in))
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	until, recorded, err := s.opts.GroupAI.RecordGroupAIPurchase(ctx, storage.GroupAIPurchase{
		ChargeID: paid.TelegramPaymentChargeID, ChatID: plan.chatID, UserID: msg.From.ID,
		Name: msg.From.FirstName, Stars: paid.TotalAmount, Days: plan.days,
	})
	switch {
	case err != nil:
		s.opts.Logger.Error("could not record a group AI payment; turn it on by hand or refund it",
			"chat_id", plan.chatID, "user_id", msg.From.ID, "charge_id", paid.TelegramPaymentChargeID, "error", err)
		return err
	case !recorded:
		return nil
	}
	s.aiChats.forget(plan.chatID)
	s.opts.Logger.Info("group AI bought", "chat_id", plan.chatID, "user_id", msg.From.ID, "stars", paid.TotalAmount, "until", until)
	s.reply(in, fmt.Sprintf(textBuyAIThanks.to(in), plainLabel(msg.From), until.In(s.opts.Location).Format(groupAIDate)))
	return nil
}

// refundGroupAI records a group AI payment Telegram gave back: its days no
// longer count.
func (s *Service) refundGroupAI(msg *telegram.Message) error {
	if s.opts.GroupAI == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	chargeID := msg.RefundedPayment.TelegramPaymentChargeID
	refunded, err := s.opts.GroupAI.MarkGroupAIRefunded(ctx, chargeID)
	if err != nil {
		s.opts.Logger.Error("could not record a group AI refund", "charge_id", chargeID, "error", err)
		return err
	}
	if plan, ok := parseGroupAIPlan(msg.RefundedPayment.InvoicePayload); ok && refunded {
		s.aiChats.forget(plan.chatID)
		s.opts.Logger.Info("group AI payment refunded", "chat_id", plan.chatID, "charge_id", chargeID)
	}
	return nil
}

var (
	textBuyAITitle = localText{uz: "Guruhda AI, %d kun", ru: "ИИ в группе, %d дней", en: "AI in the group, %d days"}
	// textBuyAIDiscount follows the price below the full one, which it takes.
	textBuyAIDiscount = localText{uz: " (skidka, %d o'rniga)", ru: " (скидка, вместо %d)", en: " (discount, instead of %d)"}
	// textBuyAIDescription takes the days and the price.
	textBuyAIDescription = localText{
		uz: "Bu guruhda men bilan AI suhbat %d kunga yoqiladi, %s. Kim to'lasa ham, butun guruh uchun.",
		ru: "ИИ-чат со мной в этой группе включится на %d дней, %s. Кто бы ни оплатил — для всей группы.",
		en: "AI chat with me turns on in this group for %d days, %s. Whoever pays, it is for the whole group.",
	}
	// textBuyAIExtend takes when the paid AI ends, the days added and the
	// price.
	textBuyAIExtend = localText{
		uz: "Bu guruhda AI %s gacha to'langan. To'lasangiz, yana %d kun qo'shiladi, %s.",
		ru: "ИИ в этой группе оплачен до %s. Оплатите — добавится ещё %d дней, %s.",
		en: "AI in this group is paid until %s. Pay and %d more days are added, %s.",
	}
	// textBuyAIThanks takes the payer and when the AI ends.
	textBuyAIThanks = localText{
		uz: "✅ Rahmat, %s! Bu guruhda AI %s gacha yoqildi.",
		ru: "✅ Спасибо, %s! ИИ в этой группе включён до %s.",
		en: "✅ Thank you, %s! AI is on in this group until %s.",
	}
	textBuyAIInGroup = localText{
		uz: "AI guruh uchun olinadi: guruhda /buyai deb yozing.",
		ru: "ИИ покупается для группы: напишите /buyai в группе.",
		en: "AI is bought for a group: send /buyai in the group.",
	}
	textBuyAIOff = localText{
		uz: "Guruhda AI hozircha sotilmayapti.",
		ru: "ИИ для групп сейчас не продаётся.",
		en: "AI for groups isn't on sale right now.",
	}
	textBuyAIFree = localText{
		uz: "Bu guruhda AI allaqachon yoqilgan, to'lov kerak emas.",
		ru: "ИИ в этой группе уже включён, платить не нужно.",
		en: "AI is already on in this group; there is nothing to pay.",
	}
	textBuyAIChanged = localText{
		uz: "Narx yoki muddat o'zgardi. Guruhda /buyai ni qayta yuboring.",
		ru: "Цена или срок изменились. Отправьте /buyai в группе ещё раз.",
		en: "The price or the period changed. Send /buyai in the group again.",
	}
	// textAIOffBuy is the notice of a group without AI while it is on
	// sale: it takes the days and the price, with its discount.
	textAIOffBuy = localText{
		uz: "🤖 Bu guruhda AI suhbat yoqilmagan. %d kunga yoqish: /buyai — %s. Buyruqlar ishlaydi: /help",
		ru: "🤖 В этой группе ИИ-чат не включён. Включить на %d дней: /buyai — %s. Команды работают: /help",
		en: "🤖 AI chat is not on in this group. Turn it on for %d days: /buyai — %s. Commands work: /help",
	}
)

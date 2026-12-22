package service

import (
	"context"
	"fmt"
	"strings"

	"telegram-ai-bot/internal/farosat"
	"telegram-ai-bot/internal/miniapp"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// The Farosat Mini App, as the owners asked on 2026-11-27: the shop where
// grams are bought with Stars, a group at a time. Its galaxies were taken
// off the page on 2026-12-04, as the owners asked; a galaxy bought before
// still has its payment handled here. In a group its button sends "/start farosat_g<chat>" to the private
// chat, where the app opens for that group.

// farosatStart starts the /start payload a group's button sends.
const farosatStart = "farosat_"

const (
	textFarosatAppButton = "🧠 Farosat do'koni"
	textFarosatApp       = "🧠 Farosat do'koni: guruhdagi farosatingizga Telegram Stars bilan gramm qo'shing."
	textFarosatBought    = "🧠 **+%d gram** farosat qo'shildi!\n⚖️ Hozir: **%d gram**"
	textFarosatNotSaved  = "To'lov qabul qilindi, lekin grammni yozib bo'lmadi: egalariga yozing, qo'shib berishadi yoki pulni qaytarishadi."
	textFarosatOff       = "Farosat do'koni hozir yopiq."
	textFarosatChanged   = "Narx o'zgargan: ilovani qayta ochib, yangidan sotib oling."
	textGalaxyBought     = "🌌 %s galaktikasi sizga ochildi! Farosat ilovasida ko'rishingiz mumkin."
	textGalaxyNotSaved   = "To'lov qabul qilindi, lekin galaktikani ochib bo'lmadi: egalariga yozing, ochib berishadi yoki pulni qaytarishadi."
)

// farosatAppButton opens the app for the group chatID: a link to the
// private chat.
func (s *Service) farosatAppButton(chatID int64) []telegram.Button {
	if s.opts.FarosatURL == "" || s.opts.Bot.Username == "" || chatID >= 0 {
		return nil
	}
	start := farosatStart + miniapp.GroupParam(chatID)
	return []telegram.Button{{Text: textFarosatAppButton, URL: "https://t.me/" + s.opts.Bot.Username + "?start=" + start}}
}

// withFarosatApp is an outcome with the app's button under it.
func (s *Service) withFarosatApp(in incoming, out outcome) outcome {
	if !in.group {
		return out
	}
	if row := s.farosatAppButton(in.scope.ChatID); row != nil {
		out.buttons = append(out.buttons, row)
	}
	return out
}

// startFarosat answers "/start farosat_g<chat>" with the app's button for
// that group; ok is false for any other /start.
func (s *Service) startFarosat(in incoming) (outcome, bool) {
	payload := strings.TrimSpace(strings.TrimPrefix(in.text, commandName(in.text)))
	param, found := strings.CutPrefix(payload, farosatStart)
	if !found || in.group || s.opts.FarosatURL == "" {
		return outcome{}, false
	}
	if _, ok := miniapp.ParseGroupParam(param); !ok {
		return outcome{}, false
	}
	page := s.opts.FarosatURL + "?g=" + param
	return outcome{text: textFarosatApp, buttons: [][]telegram.Button{{{Text: textFarosatAppButton, WebApp: &telegram.WebAppInfo{URL: page}}}}}, true
}

// checkoutFarosat answers Telegram's check before a farosat payment: yes
// for a pack on sale, paid by whom it was made out to, in Stars.
func (s *Service) checkoutFarosat(q *telegram.PreCheckoutQuery) {
	userID, _, pack, _ := farosat.ParsePayload(q.InvoicePayload)
	refusal := ""
	switch {
	case s.opts.Farosat == nil:
		refusal = textFarosatOff
	case q.From == nil || q.From.ID != userID:
		refusal = textCheckoutNotYours.inLanguage("uz")
	case q.Currency != telegram.Stars || q.TotalAmount != pack.Stars:
		refusal = textFarosatChanged
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkoutTimeout)
	defer cancel()
	if err := s.opts.Payments.AnswerPreCheckoutQuery(ctx, q.ID, refusal == "", refusal); err != nil {
		s.opts.Logger.Error("could not answer a farosat payment's check", "error", err)
	}
}

// recordFarosat adds the grams a payment bought to the buyer's farosat in
// its group, once, and says so; a payment not matching its pack is kept
// without grams, for a refund.
func (s *Service) recordFarosat(msg *telegram.Message) error {
	paid := msg.SuccessfulPayment
	in := incoming{msg: msg, scope: storage.Scope{ChatID: msg.Chat.ID, UserID: msg.From.ID}, userID: msg.From.ID}
	if s.opts.Farosat == nil {
		s.opts.Logger.Error("a farosat payment arrived with nowhere to record it; refund it by hand", "charge_id", paid.TelegramPaymentChargeID)
		return nil
	}
	userID, chatID, pack, _ := farosat.ParsePayload(paid.InvoicePayload)
	grams := pack.Grams()
	if userID != msg.From.ID || paid.Currency != telegram.Stars || paid.TotalAmount != pack.Stars {
		s.opts.Logger.Error("a farosat payment does not match its pack; kept without grams, for a refund",
			"user_id", msg.From.ID, "charge_id", paid.TelegramPaymentChargeID, "payload", paid.InvoicePayload, "stars", paid.TotalAmount)
		grams = 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	total, recorded, err := s.opts.Farosat.RecordFarosatPurchase(ctx, storage.FarosatPurchase{
		ChargeID: paid.TelegramPaymentChargeID, ChatID: chatID, UserID: msg.From.ID,
		Name: cardMarks.Replace(displayName(msg.From)), Stars: paid.TotalAmount, Grams: grams,
	})
	switch {
	case err != nil:
		s.opts.Logger.Error("could not record a farosat payment; add the grams by hand or refund it", "user_id", msg.From.ID, "charge_id", paid.TelegramPaymentChargeID, "error", err)
		return err
	case !recorded:
		return nil
	case grams == 0:
		s.reply(in, textFarosatNotSaved)
		return nil
	}
	s.opts.Logger.Info("farosat bought", "user_id", msg.From.ID, "chat_id", chatID, "stars", paid.TotalAmount, "grams", grams)
	s.reply(in, fmt.Sprintf(textFarosatBought, grams, total))
	s.awardFarosat(ctx, chatID, msg.From, total)
	return nil
}

// awardFarosat sends the award a buyer's farosat, grams after buying,
// newly earned to their group, as the day's take does.
func (s *Service) awardFarosat(ctx context.Context, chatID int64, from *telegram.User, grams int) {
	name := cardMarks.Replace(displayName(from))
	award, picture, ok := s.farosatAward(ctx, chatID, from.ID, name, grams)
	if !ok {
		return
	}
	caption := fmt.Sprintf(textFarosatAward, mentionMember(from.ID, name), farosat.GramsText(award.Grams), award.Name)
	if _, err := s.opts.Sender.SendPhoto(ctx, telegram.Photo{ChatID: chatID, Data: picture.Data, Caption: caption}); err != nil {
		s.opts.Logger.Error("could not send a farosat award to its group", "chat_id", chatID, "user_id", from.ID, "error", err)
	}
}

// refundFarosat takes a refunded payment's grams back.
func (s *Service) refundFarosat(msg *telegram.Message) error {
	if s.opts.Farosat == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	chargeID := msg.RefundedPayment.TelegramPaymentChargeID
	found, err := s.opts.Farosat.RefundFarosatPurchase(ctx, chargeID)
	if err != nil {
		s.opts.Logger.Error("could not take back a refunded farosat payment's grams", "charge_id", chargeID, "error", err)
		return err
	}
	if found {
		s.opts.Logger.Info("farosat payment refunded; grams taken back", "charge_id", chargeID)
	}
	return nil
}

// checkoutGalaxy answers Telegram's check before a galaxy's payment: yes
// for a galaxy on sale at its price, paid by whom it was made out to.
func (s *Service) checkoutGalaxy(q *telegram.PreCheckoutQuery) {
	userID, _, galaxy, _ := farosat.ParseGalaxyPayload(q.InvoicePayload)
	refusal := ""
	switch {
	case s.opts.Farosat == nil:
		refusal = textFarosatOff
	case q.From == nil || q.From.ID != userID:
		refusal = textCheckoutNotYours.inLanguage("uz")
	case q.Currency != telegram.Stars || q.TotalAmount != galaxy.Stars():
		refusal = textFarosatChanged
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkoutTimeout)
	defer cancel()
	if err := s.opts.Payments.AnswerPreCheckoutQuery(ctx, q.ID, refusal == "", refusal); err != nil {
		s.opts.Logger.Error("could not answer a galaxy payment's check", "error", err)
	}
}

// recordGalaxy opens a bought galaxy for the buyer in its group, once, and
// says so; a payment not matching the galaxy's price is not kept, for a
// refund.
func (s *Service) recordGalaxy(msg *telegram.Message) error {
	paid := msg.SuccessfulPayment
	in := incoming{msg: msg, scope: storage.Scope{ChatID: msg.Chat.ID, UserID: msg.From.ID}, userID: msg.From.ID}
	userID, chatID, galaxy, _ := farosat.ParseGalaxyPayload(paid.InvoicePayload)
	if s.opts.Farosat == nil || userID != msg.From.ID || paid.Currency != telegram.Stars || paid.TotalAmount != galaxy.Stars() {
		s.opts.Logger.Error("a galaxy payment could not be kept; refund it", "user_id", msg.From.ID, "charge_id", paid.TelegramPaymentChargeID, "payload", paid.InvoicePayload, "stars", paid.TotalAmount)
		s.reply(in, textGalaxyNotSaved)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	recorded, err := s.opts.Farosat.RecordFarosatGalaxy(ctx, storage.FarosatGalaxyPurchase{
		ChargeID: paid.TelegramPaymentChargeID, ChatID: chatID, UserID: msg.From.ID, Galaxy: galaxy.ID, Stars: paid.TotalAmount,
	})
	switch {
	case err != nil:
		s.opts.Logger.Error("could not record a galaxy payment; open it by hand or refund it", "user_id", msg.From.ID, "charge_id", paid.TelegramPaymentChargeID, "error", err)
		return err
	case !recorded:
		return nil
	}
	s.opts.Logger.Info("galaxy bought", "user_id", msg.From.ID, "chat_id", chatID, "galaxy", galaxy.ID, "stars", paid.TotalAmount)
	s.reply(in, fmt.Sprintf(textGalaxyBought, galaxy.Name))
	return nil
}

// refundGalaxy closes a refunded galaxy again.
func (s *Service) refundGalaxy(msg *telegram.Message) error {
	if s.opts.Farosat == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), logTimeout)
	defer cancel()
	chargeID := msg.RefundedPayment.TelegramPaymentChargeID
	if found, err := s.opts.Farosat.RefundFarosatGalaxy(ctx, chargeID); err != nil {
		s.opts.Logger.Error("could not close a refunded galaxy", "charge_id", chargeID, "error", err)
		return err
	} else if found {
		s.opts.Logger.Info("galaxy payment refunded; galaxy closed", "charge_id", chargeID)
	}
	return nil
}

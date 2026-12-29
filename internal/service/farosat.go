package service

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"telegram-ai-bot/internal/farosat"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/tools"
)

// Farosat is a daily game in groups, as the owners asked on 2026-11-26, in
// place of another bot's: once a day /farosat grows a member's farosat
// ("sense") by some grams, or now and then shrinks it a little, the day
// turning at midnight in the bot's time zone; /topfarosat ranks the group,
// its top 10, or its top 30 with "30", and /farosatsizlar the same from the
// least, as the owners asked on 2026-12-29; /elita gives up 300 grams to join
// the elite, whose farosat grows faster. It is answered in code, the model
// never asked.

// FarosatStore keeps the groups' farosat.
type FarosatStore interface {
	TakeFarosat(ctx context.Context, chatID, userID int64, name string, day time.Time, gains storage.FarosatGains) (storage.FarosatTake, error)
	JoinFarosatElite(ctx context.Context, chatID, userID int64, price int) (grams int, elite, became bool, err error)
	FarosatTop(ctx context.Context, chatID int64, limit int) ([]storage.FarosatRow, error)
	FarosatLowest(ctx context.Context, chatID int64, limit int) ([]storage.FarosatRow, error)
	RecordFarosatPurchase(ctx context.Context, p storage.FarosatPurchase) (grams int, recorded bool, err error)
	RefundFarosatPurchase(ctx context.Context, chargeID string) (found bool, err error)
	RecordFarosatGalaxy(ctx context.Context, p storage.FarosatGalaxyPurchase) (recorded bool, err error)
	RefundFarosatGalaxy(ctx context.Context, chargeID string) (found bool, err error)
	ClaimFarosatAward(ctx context.Context, chatID, userID int64, grams int) (claimed bool, err error)
}

// farosatRange is how much a day's take may gain or lose.
type farosatRange struct {
	leastGain, mostGain, leastLoss, mostLoss int
	// smallFirst makes each gram more of a gain rarer than the one before:
	// out of 1 to 10, 1 comes ten times as often as 10.
	smallFirst bool
}

var (
	// farosatPlain is a member's day: 1 to 10 grams more, the big gains
	// rarer as the owners asked on 2026-11-28, or now and then 1 to 10 less.
	farosatPlain = farosatRange{leastGain: 1, mostGain: 10, leastLoss: 1, mostLoss: 10, smallFirst: true}
	// farosatElite is the elite's, as the owners asked on 2026-11-27: 20 to
	// 30 grams more, or only 1 or 2 less.
	farosatElite = farosatRange{leastGain: 20, mostGain: 30, leastLoss: 1, mostLoss: 2}
)

const (
	// farosatLoss of the takes lose grams, the others gain.
	farosatLoss = 0.05
	// farosatElitePrice is what joining the elite costs.
	farosatElitePrice = 300
)

// The answers are the other bot's, in Uzbek alone, as the owners asked: its
// players know them. The name and the grams are bold, as the owners asked on
// 2026-11-30 for a day's take that reads at a glance.
const (
	textFarosatUp    = "🧠 **%s**, farosatingiz **+%d gram** oshdi 📈\n⚖️ Hozir: **%d gram**"
	textFarosatDown  = "🧠 **%s**, farosatingiz **−%d gram** kamaydi 📉\n⚖️ Hozir: **%d gram**"
	textFarosatTaken = "**%s**, bugungi ulushingizni allaqachon oldingiz.\n⚖️ Farosatingiz: **%d gram**\n🕛 Keyingisi yarim tundan keyin"
	textFarosatTop   = "🏆 Chat reytingi — TOP %d"
	textFarosatLeast = "🙈 Farosatsizlar — TOP %d"
	textNoneLeast    = "🧠 Bu guruhda farosatsizlar yo'q!"
	textFarosatNone  = "🧠 Hali hech kim farosat olmagan. /farosat yozing!"
	textEliteJoined  = "💎 **%s**, siz endi **ELITA** a'zosisiz!\n🧠 300 gram sarflandi. Hozir: **%d gram**\n📈 Endi har kuni +20–30 gram, kamaysa ham atigi 1–2 gram."
	textEliteAlready = "💎 **%s**, siz allaqachon elitadasiz: har kuni +20–30 gram.\n⚖️ Farosatingiz: **%d gram**"
	textEliteShort   = "🔒 **%s**, elitaga kirish uchun **300 gram** kerak.\n⚖️ Sizda: **%d gram** — yana **%d gram** yig'ing."
	textFarosatAward = "🏅 %s, farosatingiz **%s gram**ga yetdi!\n🎖 Sizga **%s darajali** farosat sertifikati topshirildi."
	// farosatNameShown is how much of a name the ranking shows, the rest
	// cut to "...".
	farosatNameShown = 17
)

// gain is a day's gain in the range, at random.
func (r farosatRange) gain() int {
	if rand.Float64() < farosatLoss {
		return -r.leastLoss - rand.IntN(r.mostLoss-r.leastLoss+1)
	}
	span := r.mostGain - r.leastGain + 1
	if !r.smallFirst {
		return r.leastGain + rand.IntN(span)
	}
	return r.leastGain + smallFirst(rand.IntN(span*(span+1)/2), span)
}

// smallFirst is the step that draw, out of span*(span+1)/2, falls on when
// step 0 holds span draws, step 1 one fewer, and the last step one.
func smallFirst(draw, span int) int {
	for step := 0; ; step++ {
		if draw < span-step {
			return step
		}
		draw -= span - step
	}
}

// farosat answers /farosat: the day's take, or the total when it is taken.
func (s *Service) farosat(ctx context.Context, in incoming) outcome {
	location := s.opts.Location
	if location == nil {
		location = time.UTC
	}
	name := cardMarks.Replace(displayName(in.msg.From))
	gains := storage.FarosatGains{Plain: farosatPlain.gain(), Elite: farosatElite.gain()}
	take, err := s.opts.Farosat.TakeFarosat(ctx, in.scope.ChatID, in.userID, name, startOfDay(s.opts.Now(), location), gains)
	if err != nil {
		s.opts.Logger.Warn("could not take farosat", "chat_id", in.scope.ChatID, "error", err)
		return say(textError.to(in))
	}
	var text string
	switch {
	case !take.Taken:
		text = fmt.Sprintf(textFarosatTaken, name, take.Grams)
	case take.Gain < 0:
		text = fmt.Sprintf(textFarosatDown, name, -take.Gain, take.Grams)
	default:
		text = fmt.Sprintf(textFarosatUp, name, take.Gain, take.Grams)
	}
	if take.Elite {
		text = "💎 " + strings.TrimPrefix(text, "🧠 ")
	}
	out := say(text)
	if take.Taken {
		if award, picture, ok := s.farosatAward(ctx, in.scope.ChatID, in.userID, name, take.Grams); ok {
			out.text += "\n\n" + fmt.Sprintf(textFarosatAward, mentionMember(in.userID, name), farosat.GramsText(award.Grams), award.Name)
			out.drawings = []tools.Drawing{picture}
		}
	}
	return s.withFarosatApp(in, out)
}

// farosatAward is the award a member's grams of farosat newly earned in a
// group, and its certificate made out to name; ok is false when they earned
// none, or theirs was given before. Claimed here, it is given once.
func (s *Service) farosatAward(ctx context.Context, chatID, userID int64, name string, grams int) (farosat.Award, tools.Drawing, bool) {
	award, ok := farosat.AwardFor(grams)
	if !ok {
		return farosat.Award{}, tools.Drawing{}, false
	}
	claimed, err := s.opts.Farosat.ClaimFarosatAward(ctx, chatID, userID, award.Grams)
	if err != nil {
		s.opts.Logger.Warn("could not claim a farosat award", "chat_id", chatID, "user_id", userID, "error", err)
		return farosat.Award{}, tools.Drawing{}, false
	}
	if !claimed {
		return farosat.Award{}, tools.Drawing{}, false
	}
	location := s.opts.Location
	if location == nil {
		location = time.UTC
	}
	picture, err := farosat.Certificate(award, name, s.opts.Now().In(location))
	if err != nil {
		s.opts.Logger.Error("could not draw a farosat certificate; the award is marked given", "chat_id", chatID, "user_id", userID, "grams", award.Grams, "error", err)
		return farosat.Award{}, tools.Drawing{}, false
	}
	s.opts.Logger.Info("farosat award given", "chat_id", chatID, "user_id", userID, "grams", award.Grams)
	return award, tools.Drawing{Data: picture, MimeType: "image/jpeg"}, true
}

// joinFarosatElite answers /elita: 300 grams given up to join the elite, or why
// not.
func (s *Service) joinFarosatElite(ctx context.Context, in incoming) outcome {
	name := cardMarks.Replace(displayName(in.msg.From))
	grams, elite, became, err := s.opts.Farosat.JoinFarosatElite(ctx, in.scope.ChatID, in.userID, farosatElitePrice)
	if err != nil {
		s.opts.Logger.Warn("could not join the farosat elite", "chat_id", in.scope.ChatID, "error", err)
		return say(textError.to(in))
	}
	switch {
	case became:
		return say(fmt.Sprintf(textEliteJoined, name, grams))
	case elite:
		return say(fmt.Sprintf(textEliteAlready, name, grams))
	default:
		return say(fmt.Sprintf(textEliteShort, name, grams, farosatElitePrice-grams))
	}
}

var farosatMedals = []string{"🥇", "🥈", "🥉"}

// farosatRule sets the ranking's title and its medals off from the rest.
const farosatRule = "━━━━━━━━━━━━━━━"

// farosatPlace is a place's mark: a medal for the first three, its
// number after.
func farosatPlace(i int) string {
	if i < len(farosatMedals) {
		return farosatMedals[i]
	}
	return fmt.Sprintf("%d.", i+1)
}

// farosatName is a name as the ranking shows it, a long one cut short.
func farosatName(name string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) <= farosatNameShown {
		return string(runes)
	}
	return strings.TrimSpace(string(runes[:farosatNameShown])) + "..."
}

// farosatData starts a ranking button's data, followed by farosatLeast in
// the ranking from the least, and by its size.
const (
	farosatData  = "frs:"
	farosatLeast = "least:"
)

// farosatRanking is a ranking to show: its size, and whether it goes from
// the least farosat, not the most.
type farosatRanking struct {
	size  int
	least bool
}

// farosatSizes are the rankings' sizes, a button each under the ranking.
var farosatSizes = []int{10, 30, 50}

// rankFarosat answers /topfarosat and /farosatsizlar with the group's
// ranking and the buttons to show it at another size.
func (s *Service) rankFarosat(ctx context.Context, in incoming, ranking farosatRanking) outcome {
	text, err := s.farosatRankingText(ctx, in.scope.ChatID, ranking)
	if err != nil {
		s.opts.Logger.Warn("could not read the farosat ranking", "chat_id", in.scope.ChatID, "error", err)
		return say(textError.to(in))
	}
	return s.withFarosatApp(in, outcome{text: text, buttons: farosatButtons(ranking)})
}

// farosatRankingText is the group's ranking as a message.
func (s *Service) farosatRankingText(ctx context.Context, chatID int64, ranking farosatRanking) (string, error) {
	if ranking.least {
		return s.farosatLeastText(ctx, chatID, ranking.size)
	}
	top, err := s.opts.Farosat.FarosatTop(ctx, chatID, ranking.size)
	if err != nil {
		return "", err
	}
	if len(top) == 0 {
		return textFarosatNone, nil
	}
	lines := []string{"**" + fmt.Sprintf(textFarosatTop, ranking.size) + "**", farosatRule}
	for i, r := range top {
		if i == len(farosatMedals) {
			lines = append(lines, farosatRule)
		}
		mark := ""
		if r.Elite {
			mark = " 💎"
		}
		lines = append(lines, fmt.Sprintf("%s %s%s — **%d** gram", farosatPlace(i), farosatName(r.Name), mark, r.Grams))
	}
	return strings.Join(lines, "\n"), nil
}

// farosatLeastText is the ranking from the least, without medals.
func (s *Service) farosatLeastText(ctx context.Context, chatID int64, size int) (string, error) {
	least, err := s.opts.Farosat.FarosatLowest(ctx, chatID, size)
	if err != nil {
		return "", err
	}
	if len(least) == 0 {
		return textNoneLeast, nil
	}
	lines := []string{"**" + fmt.Sprintf(textFarosatLeast, size) + "**", farosatRule}
	for i, r := range least {
		lines = append(lines, fmt.Sprintf("%d. %s — **%d** gram", i+1, farosatName(r.Name), r.Grams))
	}
	return strings.Join(lines, "\n"), nil
}

// farosatButtons are the ranking's sizes, the one shown ticked.
func farosatButtons(shown farosatRanking) [][]telegram.Button {
	data := farosatData
	if shown.least {
		data += farosatLeast
	}
	row := make([]telegram.Button, 0, len(farosatSizes))
	for _, size := range farosatSizes {
		name := fmt.Sprintf("TOP %d", size)
		if size == shown.size {
			name = "✅ " + name
		}
		row = append(row, telegram.Button{Text: name, Data: fmt.Sprintf("%s%d", data, size)})
	}
	return [][]telegram.Button{row}
}

// farosatSize is a ranking size asked for, by a button or after
// either command; 10 for any other.
func farosatSize(asked string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(asked)); err == nil && slices.Contains(farosatSizes, n) {
		return n
	}
	return farosatSizes[0]
}

// pressedFarosat shows the ranking at the size pressed, in place.
func (s *Service) pressedFarosat(q *telegram.CallbackQuery) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	size, least := strings.CutPrefix(strings.TrimPrefix(q.Data, farosatData), farosatLeast)
	ranking := farosatRanking{size: farosatSize(size), least: least}
	text, err := s.farosatRankingText(ctx, q.Message.Chat.ID, ranking)
	if err != nil {
		s.opts.Logger.Warn("could not read the farosat ranking", "chat_id", q.Message.Chat.ID, "error", err)
		_ = s.opts.Buttons.AnswerCallbackQuery(ctx, q.ID, textError.inLanguage("uz"), true)
		return
	}
	_ = s.opts.Buttons.AnswerCallbackQuery(ctx, q.ID, "", false)
	buttons := farosatButtons(ranking)
	if row := s.farosatAppButton(q.Message.Chat.ID); row != nil {
		buttons = append(buttons, row)
	}
	if err := s.opts.Buttons.EditMessageMenu(ctx, q.Message.Chat.ID, q.Message.MessageID, text, buttons); err != nil {
		s.opts.Logger.Debug("could not switch the farosat ranking", "chat_id", q.Message.Chat.ID, "error", err)
	}
}

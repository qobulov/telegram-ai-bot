package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/tgage"
)

// ShowcaseBook keeps what the groups' members show on their Telegram
// profiles, for /oqsoqollar, /burjlar and /sovgalar.
type ShowcaseBook interface {
	ShowcaseMembers(ctx context.Context, chatID int64, limit int) ([]storage.ShowcaseMember, error)
	KeepShowcase(ctx context.Context, userID int64, sc storage.Showcase) error
}

// ProfileReader reads a person's Telegram profile: their birthday and the
// gifts on their profile page.
type ProfileReader interface {
	GetChat(ctx context.Context, chatID int64) (telegram.Chat, error)
	UserGifts(ctx context.Context, userID int64, offset string) (telegram.OwnedGifts, error)
}

const (
	// showcaseMembers is the most members a table looks at, the most
	// recently seen first.
	showcaseMembers = 500
	// showcaseTableSize is the most members a table lists.
	showcaseTableSize = 10
	// showcaseFresh is how long what a profile showed is used before
	// Telegram is asked again.
	showcaseFresh = 24 * time.Hour
	// showcaseAsked bounds how many profiles one command asks Telegram
	// about, and showcaseWorkers how many at once; the rest are asked by
	// the next command.
	showcaseAsked   = 30
	showcaseWorkers = 4
	showcaseTimeout = 12 * time.Second
	// showcaseGiftPages bounds the pages of 100 gifts read of one person.
	showcaseGiftPages = 3
)

// showcaseCommands are the three tables, by command.
var showcaseCommands = map[string]bool{"/oqsoqollar": true, "/burjlar": true, "/sovgalar": true}

// showcaseCommand answers /oqsoqollar, /burjlar and /sovgalar in a group,
// from what its members show on their Telegram profiles alone: nothing the
// bot keeps of where they open its apps, or on what, is used.
func (s *Service) showcaseCommand(ctx context.Context, in incoming) outcome {
	command := commandName(in.text)
	if !in.group {
		return say(fmt.Sprintf(textShowcaseGroupOnly.to(in), command))
	}
	members, err := s.opts.Showcase.ShowcaseMembers(ctx, in.scope.ChatID, showcaseMembers)
	if err != nil {
		s.opts.Logger.Error("could not read a group's members for a table", "chat_id", in.scope.ChatID, "error", err)
		return say(textWordsUnavailable.to(in))
	}
	language := languageOf(in)
	switch command {
	case "/oqsoqollar":
		return say(eldersText(members, in.userID, s.opts.Now(), language))
	case "/burjlar":
		left := s.refreshShowcase(ctx, members)
		return say(signsText(members, s.opts.Now().In(s.opts.Location), language) + pendingNote(left, language))
	default:
		left := s.refreshShowcase(ctx, members)
		return say(giftsText(members, language) + pendingNote(left, language))
	}
}

// refreshShowcase asks Telegram about the members whose profiles were not
// read within showcaseFresh, those never read first, up to showcaseAsked,
// and keeps and fills in what it says. It returns how many are left to ask.
func (s *Service) refreshShowcase(ctx context.Context, members []storage.ShowcaseMember) int {
	if s.opts.ProfileReader == nil {
		return 0
	}
	now := s.opts.Now()
	var stale []int
	for i, m := range members {
		if now.Sub(m.CheckedAt) >= showcaseFresh {
			stale = append(stale, i)
		}
	}
	sort.SliceStable(stale, func(a, b int) bool {
		return members[stale[a]].CheckedAt.Before(members[stale[b]].CheckedAt)
	})
	asked := stale[:min(len(stale), showcaseAsked)]
	ctx, cancel := context.WithTimeout(ctx, showcaseTimeout)
	defer cancel()
	work := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range min(showcaseWorkers, len(asked)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				sc, ok := s.readShowcase(ctx, members[i].UserID)
				if !ok {
					continue
				}
				if err := s.opts.Showcase.KeepShowcase(ctx, members[i].UserID, sc); err != nil {
					s.opts.Logger.Warn("could not keep a profile's showcase", "user_id", members[i].UserID, "error", err)
				}
				mu.Lock()
				members[i].Birthdate, members[i].Gifts, members[i].CheckedAt = sc.Birthdate, sc.Gifts, now
				done++
				mu.Unlock()
			}
		}()
	}
	for _, i := range asked {
		if ctx.Err() != nil {
			break
		}
		work <- i
	}
	close(work)
	wg.Wait()
	return len(stale) - done
}

// readShowcase is what userID's profile shows. ok is false when the time
// ran out; someone Telegram does not tell of shows nothing.
func (s *Service) readShowcase(ctx context.Context, userID int64) (storage.Showcase, bool) {
	var sc storage.Showcase
	chat, err := s.opts.ProfileReader.GetChat(ctx, userID)
	if ctx.Err() != nil {
		return sc, false
	}
	if err != nil {
		return sc, true
	}
	if b := chat.Birthdate; b != nil {
		sc.Birthdate = storage.Birthdate{Day: b.Day, Month: b.Month, Year: b.Year}
	}
	offset := ""
	for range showcaseGiftPages {
		page, err := s.opts.ProfileReader.UserGifts(ctx, userID, offset)
		if ctx.Err() != nil {
			return sc, false
		}
		if err != nil {
			break
		}
		sc.Gifts.Count = page.TotalCount
		addGifts(&sc.Gifts, page.Gifts)
		if offset = page.NextOffset; offset == "" {
			break
		}
	}
	return sc, true
}

// addGifts counts a page of gifts into g: the Stars of the regular ones,
// and the unique ones with the rarest of them.
func addGifts(g *storage.Gifts, gifts []telegram.OwnedGift) {
	for _, owned := range gifts {
		regular, unique := owned.Kind()
		if regular != nil {
			g.Stars += regular.StarCount
			continue
		}
		g.Unique++
		if r := unique.Model.RarityPerMille; r > 0 && (g.RarestPerMille == 0 || r < g.RarestPerMille) {
			g.RarestPerMille = r
			g.Rarest = fmt.Sprintf("%s #%d", unique.BaseName, unique.Number)
		}
	}
}

func pendingNote(left int, language string) string {
	if left <= 0 {
		return ""
	}
	return "\n\n" + fmt.Sprintf(textShowcasePending.inLanguage(language), left)
}

// elder is a member with when their account was made, as guessed from
// their ID.
type elder struct {
	member storage.ShowcaseMember
	since  time.Time
}

// eldersText is /oqsoqollar: the members whose accounts are the oldest, by
// the date guessed from their IDs, the asker's own place under them when
// they are not among them, and the newest account.
func eldersText(members []storage.ShowcaseMember, asker int64, now time.Time, language string) string {
	var elders []elder
	for _, m := range members {
		if since, ok := tgage.Estimate(m.UserID); ok {
			elders = append(elders, elder{m, since})
		}
	}
	if len(elders) == 0 {
		return textEldersNone.inLanguage(language)
	}
	sort.SliceStable(elders, func(a, b int) bool { return elders[a].since.Before(elders[b].since) })
	lines := []string{textEldersTitle.inLanguage(language), ""}
	line := func(place int, e elder) string {
		years := int(now.Sub(e.since).Hours() / (24 * 365.25))
		return fmt.Sprintf(textEldersLine.inLanguage(language), place, cardMarks.Replace(e.member.Name),
			monthYear(e.since, language), years)
	}
	for i, e := range elders[:min(len(elders), showcaseTableSize)] {
		lines = append(lines, line(i+1, e))
	}
	for i, e := range elders {
		if e.member.UserID == asker && i >= showcaseTableSize {
			lines = append(lines, "---------------------", line(i+1, e))
		}
	}
	if newest := elders[len(elders)-1]; len(elders) > showcaseTableSize {
		lines = append(lines, "", fmt.Sprintf(textEldersNewest.inLanguage(language),
			cardMarks.Replace(newest.member.Name), monthYear(newest.since, language)))
	}
	lines = append(lines, "", textEldersNote.inLanguage(language))
	return strings.Join(lines, "\n")
}

// monthYear is "2014-yil mart" in Uzbek, "март 2014" otherwise.
func monthYear(t time.Time, language string) string {
	month := monthNames[t.Month()-1].inLanguage(language)
	if language == "ru" || language == "en" {
		return fmt.Sprintf("%s %d", month, t.Year())
	}
	return fmt.Sprintf("%d-yil %s", t.Year(), month)
}

var monthNames = [12]localText{
	{uz: "yanvar", ru: "январь", en: "January"}, {uz: "fevral", ru: "февраль", en: "February"},
	{uz: "mart", ru: "март", en: "March"}, {uz: "aprel", ru: "апрель", en: "April"},
	{uz: "may", ru: "май", en: "May"}, {uz: "iyun", ru: "июнь", en: "June"},
	{uz: "iyul", ru: "июль", en: "July"}, {uz: "avgust", ru: "август", en: "August"},
	{uz: "sentabr", ru: "сентябрь", en: "September"}, {uz: "oktabr", ru: "октябрь", en: "October"},
	{uz: "noyabr", ru: "ноябрь", en: "November"}, {uz: "dekabr", ru: "декабрь", en: "December"},
}

// sign is a zodiac sign: from its first day, month and day, to the next
// sign's first day.
type sign struct {
	emoji        string
	name         localText
	month, start int
}

// signs are the twelve signs in the order of the year, Capricorn starting
// it on 22 December.
var signs = []sign{
	{"♑", localText{uz: "Echki", ru: "Козерог", en: "Capricorn"}, 12, 22},
	{"♒", localText{uz: "Qovg'a", ru: "Водолей", en: "Aquarius"}, 1, 20},
	{"♓", localText{uz: "Baliq", ru: "Рыбы", en: "Pisces"}, 2, 19},
	{"♈", localText{uz: "Qo'y", ru: "Овен", en: "Aries"}, 3, 21},
	{"♉", localText{uz: "Buzoq", ru: "Телец", en: "Taurus"}, 4, 20},
	{"♊", localText{uz: "Egizaklar", ru: "Близнецы", en: "Gemini"}, 5, 21},
	{"♋", localText{uz: "Qisqichbaqa", ru: "Рак", en: "Cancer"}, 6, 21},
	{"♌", localText{uz: "Arslon", ru: "Лев", en: "Leo"}, 7, 23},
	{"♍", localText{uz: "Parizod", ru: "Дева", en: "Virgo"}, 8, 23},
	{"♎", localText{uz: "Tarozi", ru: "Весы", en: "Libra"}, 9, 23},
	{"♏", localText{uz: "Chayon", ru: "Скорпион", en: "Scorpio"}, 10, 23},
	{"♐", localText{uz: "O'qotar", ru: "Стрелец", en: "Sagittarius"}, 11, 22},
}

// signOf is the index in signs of the sign of a birthday.
func signOf(b storage.Birthdate) int {
	at := b.Month*100 + b.Day
	found := 0 // before 20 January, and from 22 December: Capricorn
	for i, sg := range signs[1:] {
		if at >= sg.month*100+sg.start {
			found = i + 1
		}
	}
	if at >= 1222 {
		found = 0
	}
	return found
}

// seasons are the seasons by month, winter first.
var seasons = []struct {
	emoji string
	name  localText
}{
	{"❄️", localText{uz: "Qish", ru: "Зима", en: "Winter"}},
	{"🌸", localText{uz: "Bahor", ru: "Весна", en: "Spring"}},
	{"☀️", localText{uz: "Yoz", ru: "Лето", en: "Summer"}},
	{"🍂", localText{uz: "Kuz", ru: "Осень", en: "Autumn"}},
}

func seasonOf(month int) int { return month % 12 / 3 }

// signsText is /burjlar: how many of the members with a public birthday
// were born under each sign, the most first with their names, by season,
// and whose birthday comes next. No year, nor anyone's age, is shown.
func signsText(members []storage.ShowcaseMember, today time.Time, language string) string {
	var born []storage.ShowcaseMember
	for _, m := range members {
		if m.Birthdate.Known() {
			born = append(born, m)
		}
	}
	if len(born) == 0 {
		return textSignsNone.inLanguage(language)
	}
	bySign := make([][]string, len(signs))
	var bySeason [4]int
	for _, m := range born {
		i := signOf(m.Birthdate)
		bySign[i] = append(bySign[i], cardMarks.Replace(m.Name))
		bySeason[seasonOf(m.Birthdate.Month)]++
	}
	order := make([]int, len(signs))
	for i := range order {
		order[i] = (i + 3) % len(signs) // Aries first among equals
	}
	sort.SliceStable(order, func(a, b int) bool { return len(bySign[order[a]]) > len(bySign[order[b]]) })
	lines := []string{fmt.Sprintf(textSignsTitle.inLanguage(language), len(born)), ""}
	for _, i := range order {
		names := bySign[i]
		if len(names) == 0 {
			continue
		}
		shown := strings.Join(names[:min(len(names), 4)], ", ")
		if len(names) > 4 {
			shown += fmt.Sprintf(textSignsMore.inLanguage(language), len(names)-4)
		}
		lines = append(lines, fmt.Sprintf("%s %s — %d: %s", signs[i].emoji, signs[i].name.inLanguage(language), len(names), shown))
	}
	var parts []string
	for i, season := range seasons {
		parts = append(parts, fmt.Sprintf("%s %s %d", season.emoji, season.name.inLanguage(language), bySeason[i]))
	}
	lines = append(lines, "", strings.Join(parts, " · "))
	next, days := nextBirthday(born, today)
	when := fmt.Sprintf(textSignsInDays.inLanguage(language), days)
	if days == 0 {
		when = textSignsToday.inLanguage(language)
	}
	lines = append(lines, fmt.Sprintf(textSignsNext.inLanguage(language), cardMarks.Replace(next.Name),
		dayMonth(next.Birthdate, language), when))
	return strings.Join(lines, "\n")
}

// nextBirthday is the member whose birthday comes first from today, today
// counted, and in how many days. 29 February falls on 1 March in a year
// without it.
func nextBirthday(born []storage.ShowcaseMember, today time.Time) (storage.ShowcaseMember, int) {
	start := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	best, bestDays := born[0], 400
	for _, m := range born {
		for _, year := range []int{start.Year(), start.Year() + 1} {
			on := time.Date(year, time.Month(m.Birthdate.Month), m.Birthdate.Day, 0, 0, 0, 0, time.UTC)
			if days := int(on.Sub(start).Hours() / 24); days >= 0 {
				if days < bestDays {
					best, bestDays = m, days
				}
				break
			}
		}
	}
	return best, bestDays
}

// dayMonth is "14-mart" in Uzbek, "14 марта" style otherwise.
func dayMonth(b storage.Birthdate, language string) string {
	month := monthNames[b.Month-1].inLanguage(language)
	if language == "ru" || language == "en" {
		return fmt.Sprintf("%d %s", b.Day, month)
	}
	return fmt.Sprintf("%d-%s", b.Day, month)
}

// giftsText is /sovgalar: the members with the most gifts on their
// profiles, unique ones first, then by count and Stars, and the rarest
// unique gift among them.
func giftsText(members []storage.ShowcaseMember, language string) string {
	var owners []storage.ShowcaseMember
	for _, m := range members {
		if m.Gifts.Count > 0 {
			owners = append(owners, m)
		}
	}
	if len(owners) == 0 {
		return textGiftsNone.inLanguage(language)
	}
	sort.SliceStable(owners, func(a, b int) bool {
		x, y := owners[a].Gifts, owners[b].Gifts
		if x.Unique != y.Unique {
			return x.Unique > y.Unique
		}
		if x.Count != y.Count {
			return x.Count > y.Count
		}
		return x.Stars > y.Stars
	})
	lines := []string{textGiftsTitle.inLanguage(language), ""}
	for i, m := range owners[:min(len(owners), showcaseTableSize)] {
		g := m.Gifts
		parts := []string{fmt.Sprintf(textGiftsCount.inLanguage(language), g.Count)}
		if g.Unique > 0 {
			parts = append(parts, fmt.Sprintf(textGiftsUnique.inLanguage(language), g.Unique))
		}
		if g.Stars > 0 {
			parts = append(parts, fmt.Sprintf("~%s ⭐", spacedInt(g.Stars)))
		}
		lines = append(lines, fmt.Sprintf("%d. %s — %s", i+1, cardMarks.Replace(m.Name), strings.Join(parts, ", ")))
	}
	var rarest *storage.ShowcaseMember
	for i, m := range owners {
		if m.Gifts.RarestPerMille > 0 && (rarest == nil || m.Gifts.RarestPerMille < rarest.Gifts.RarestPerMille) {
			rarest = &owners[i]
		}
	}
	if rarest != nil {
		lines = append(lines, "", fmt.Sprintf(textGiftsRarest.inLanguage(language), cardMarks.Replace(rarest.Name),
			cardMarks.Replace(rarest.Gifts.Rarest), float64(rarest.Gifts.RarestPerMille)/10))
	}
	return strings.Join(lines, "\n")
}

var (
	textShowcaseGroupOnly = localText{uz: "%s guruhda ishlaydi.", ru: "%s работает в группе.", en: "%s works in a group."}
	textShowcasePending   = localText{
		uz: "ℹ️ Yana %d kishining profili hali tekshirilmagan — keyinroq yana yozing, ro'yxat to'liqroq bo'ladi.",
		ru: "ℹ️ Профили ещё %d человек пока не проверены — напишите позже, список будет полнее.",
		en: "ℹ️ %d more profiles are not checked yet: ask again later for a fuller list.",
	}
	textEldersTitle  = localText{uz: "🏛 *Guruh oqsoqollari* — eng eski Telegram akkauntlar", ru: "🏛 *Старейшины группы* — самые старые аккаунты Telegram", en: "🏛 *Group elders* — the oldest Telegram accounts"}
	textEldersLine   = localText{uz: "%d. %s — ~%s (%d yil)", ru: "%d. %s — ~%s (%d лет)", en: "%d. %s — ~%s (%d years)"}
	textEldersNewest = localText{uz: "🐣 Eng yangi akkaunt: %s — ~%s", ru: "🐣 Самый новый аккаунт: %s — ~%s", en: "🐣 Newest account: %s — ~%s"}
	textEldersNote   = localText{uz: "_Sana akkaunt ID'sidan taxminan hisoblanadi._", ru: "_Дата примерно вычислена по ID аккаунта._", en: "_Dates are estimated from account IDs._"}
	textEldersNone   = localText{uz: "🏛 Bot hali guruh a'zolarini tanimaydi: yozishganda ro'yxat to'ladi.", ru: "🏛 Бот ещё не знает участников группы: список наполнится, когда они напишут.", en: "🏛 The bot does not know the group's members yet: the list fills as they write."}
	textSignsTitle   = localText{uz: "♈ *Guruh burjlari* — tug'ilgan kunini ochiq qo'ygan %d kishi", ru: "♈ *Знаки зодиака группы* — %d человек с открытым днём рождения", en: "♈ *The group's signs* — %d people with a public birthday"}
	textSignsMore    = localText{uz: " va yana %d", ru: " и ещё %d", en: " and %d more"}
	textSignsNext    = localText{uz: "🎂 Eng yaqin tug'ilgan kun: %s — %s (%s)", ru: "🎂 Ближайший день рождения: %s — %s (%s)", en: "🎂 Next birthday: %s — %s (%s)"}
	textSignsInDays  = localText{uz: "%d kundan keyin", ru: "через %d дн.", en: "in %d days"}
	textSignsToday   = localText{uz: "bugun! 🎉", ru: "сегодня! 🎉", en: "today! 🎉"}
	textSignsNone    = localText{
		uz: "♈ Hali hech kimning tug'ilgan kuni ochiq emas. Telegram profilida (Sozlamalar → Profil) tug'ilgan kunni hammaga ko'rinadigan qilsangiz, shu yerda chiqasiz.",
		ru: "♈ Пока ни у кого день рождения не открыт. Откройте его в профиле Telegram (Настройки → Профиль) для всех — и появитесь здесь.",
		en: "♈ No one's birthday is public yet. Make yours visible to everyone in your Telegram profile and you will show up here.",
	}
	textGiftsTitle  = localText{uz: "🎁 *Sovg'a kolleksionerlari* — profilida ko'rsatilgan sovg'alar", ru: "🎁 *Коллекционеры подарков* — подарки на странице профиля", en: "🎁 *Gift collectors* — gifts shown on profile pages"}
	textGiftsCount  = localText{uz: "%d sovg'a", ru: "подарков: %d", en: "%d gifts"}
	textGiftsUnique = localText{uz: "%d noyob", ru: "уникальных: %d", en: "%d unique"}
	textGiftsRarest = localText{uz: "💎 Eng noyob: %s — %s (%.1f%%)", ru: "💎 Самый редкий: %s — %s (%.1f%%)", en: "💎 Rarest: %s — %s (%.1f%%)"}
	textGiftsNone   = localText{
		uz: "🎁 Hali hech kim profilida sovg'a ko'rsatmagan.",
		ru: "🎁 Пока никто не показывает подарки в профиле.",
		en: "🎁 No one shows gifts on their profile yet.",
	}
)

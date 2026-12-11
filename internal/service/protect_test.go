package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/ai"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// fakeGuards answers as the outside services would, and counts the
// questions.
type fakeGuards struct {
	mu       sync.Mutex
	spammers map[int64]string
	badHosts map[string]string
	unsafe   string
	imageErr error
	links    bool
	images   bool
	asked    []int64
	hosts    []string
	pictures int
}

func (f *fakeGuards) Spammer(_ context.Context, userID int64) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, userID)
	source, bad := f.spammers[userID]
	return source, bad, nil
}

// MaliciousLink judges a link by its host.
func (f *fakeGuards) MaliciousLink(_ context.Context, link string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hosts = append(f.hosts, link)
	u, err := url.Parse(link)
	if err != nil {
		return "", false, err
	}
	reason, bad := f.badHosts[u.Hostname()]
	return reason, bad, nil
}

func (f *fakeGuards) UnsafeImage(context.Context, []byte) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pictures++
	if f.imageErr != nil {
		return "", false, f.imageErr
	}
	return f.unsafe, f.unsafe != "", nil
}

// fakePictureJudge is the model looking at pictures, answering one word.
type fakePictureJudge struct {
	mu     sync.Mutex
	answer string
	err    error
	// seen are the MIME types of the pictures it was shown.
	seen []string
}

func (f *fakePictureJudge) Complete(_ context.Context, req ai.Request) (ai.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, part := range req.Messages[0].Parts {
		mime, _, _ := strings.Cut(strings.TrimPrefix(part.ImageURL.URL, "data:"), ";")
		f.seen = append(f.seen, mime)
	}
	return ai.Message{Role: ai.RoleAssistant, Content: f.answer}, f.err
}

// fakePictureVerdicts is the store of pictures' verdicts.
type fakePictureVerdicts struct {
	mu   sync.Mutex
	kept map[string]storage.PictureVerdict
}

func (f *fakePictureVerdicts) PictureVerdict(_ context.Context, id string) (storage.PictureVerdict, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.kept[id]
	return v, ok, nil
}

func (f *fakePictureVerdicts) SavePictureVerdict(_ context.Context, v storage.PictureVerdict) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.kept == nil {
		f.kept = map[string]storage.PictureVerdict{}
	}
	if old, ok := f.kept[v.FileUniqueID]; !ok || (old.Judge == storage.JudgeModel && v.Judge == storage.JudgeSightengine) {
		f.kept[v.FileUniqueID] = v
	}
	return nil
}

func (f *fakeGuards) CanCheckLinks() bool  { return f.links }
func (f *fakeGuards) CanCheckImages() bool { return f.images }

func (f *fakeGuards) spamQuestions() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

type fakeModerator struct {
	mu      sync.Mutex
	deleted []int64
	banned  []int64
}

func (f *fakeModerator) DeleteMessage(_ context.Context, _, messageID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, messageID)
	return nil
}

func (f *fakeModerator) BanChatMember(_ context.Context, _, userID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.banned = append(f.banned, userID)
	return nil
}

const spammerID = int64(6606)

// protectFixture is a group with the given guards on, all of whose services
// have keys; spammerID is on CAS.
func protectFixture(kinds ...string) (*fixture, *fakeGuards, *fakeModerator) {
	f, _ := guardFixture("")
	var rules []storage.GroupRule
	for i, kind := range kinds {
		rules = append(rules, storage.GroupRule{ID: int64(i + 1), ChatID: groupID, Kind: kind})
	}
	f.opts.Rules = &fakeRuleBook{rules: rules}
	guards := &fakeGuards{spammers: map[int64]string{spammerID: "CAS"}, badHosts: map[string]string{}, links: true, images: true}
	moderator := &fakeModerator{}
	f.opts.Guards, f.opts.GroupModerator = guards, moderator
	f.opts.Media = newFakeMedia()
	f.opts.Extras = newMemoryExtras()
	return f, guards, moderator
}

// established logs messages enough from a member, an hour ago, for the
// newcomer guard to take them for one of the group.
func established(f *fixture, userID int64) {
	f.chatLog.mu.Lock()
	defer f.chatLog.mu.Unlock()
	for i := range newcomerMessages {
		f.chatLog.messages = append(f.chatLog.messages, storage.GroupMessage{
			ChatID: groupID, MessageID: int64(10 + i), AuthorID: userID, AuthorName: "Sam", Text: "salom", SentAt: time.Now().Add(-time.Hour),
		})
	}
}

func messageFrom(userID int64, username, text string) *telegram.Message {
	msg := groupMessage(text)
	msg.From = &telegram.User{ID: userID, FirstName: "Sam", Username: username}
	return msg
}

func TestSpamGuardBansAListedMemberAndDeletesTheirMessage(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleSpamGuard)

	sent := f.run(inGroup(messageFrom(spammerID, "promo", "Maria, arzon kripto!")))

	if want := "🚫 @promo spamerlar ro'yxatida (CAS), guruhdan chiqarildi."; len(sent) != 1 || sent[0].text != want {
		t.Fatalf("sent = %+v, want %q", sent, want)
	}
	if !slices.Equal(moderator.deleted, []int64{30}) || !slices.Equal(moderator.banned, []int64{spammerID}) {
		t.Errorf("deleted %v, banned %v", moderator.deleted, moderator.banned)
	}
	if len(f.replier.recorded()) != 0 {
		t.Error("the model was asked")
	}
	if got := guards.spamQuestions(); !slices.Equal(got, []int64{spammerID}) {
		t.Errorf("asked about %v", got)
	}
}

func TestSpamGuardAsksAboutAMemberOnceAWhile(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleSpamGuard)

	f.run(inGroup(messageFrom(5151, "ok", "salom")), inGroup(messageFrom(5151, "ok", "qalaysizlar")))

	if got := guards.spamQuestions(); !slices.Equal(got, []int64{5151}) {
		t.Errorf("asked about %v, want one question", got)
	}
	if len(moderator.deleted)+len(moderator.banned) != 0 {
		t.Errorf("a clean member was punished: deleted %v, banned %v", moderator.deleted, moderator.banned)
	}
}

func TestSpamGuardBansListedJoinersAndWelcomesTheOthers(t *testing.T) {
	f, _, moderator := protectFixture(storage.RuleSpamGuard)
	book := f.opts.Rules.(*fakeRuleBook)
	book.rules = append(book.rules, storage.GroupRule{ID: 9, ChatID: groupID, Kind: storage.RuleWelcome, Text: "Xush kelibsiz, {name}!"})
	join := groupMessage("")
	join.NewChatMembers = []telegram.User{{ID: spammerID, FirstName: "Promo"}, {ID: 5252, FirstName: "Ann"}}

	sent := f.run(inGroup(join))

	texts := make([]string, len(sent))
	for i, m := range sent {
		texts[i] = m.text
	}
	if len(sent) != 2 || !strings.Contains(texts[0], "[Promo](tg://user?id=6606) spamerlar ro'yxatida (CAS)") || texts[1] != "Xush kelibsiz, Ann!" {
		t.Errorf("sent = %q, want the ban notice and a welcome for Ann alone", texts)
	}
	if !slices.Equal(moderator.banned, []int64{spammerID}) || len(moderator.deleted) != 0 {
		t.Errorf("banned %v, deleted %v, want the spammer banned and the join left", moderator.banned, moderator.deleted)
	}
}

func TestGuardsLeaveAdminsAndOwnersAlone(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleSpamGuard)
	guards.spammers[guardAdminID] = "CAS"
	guards.spammers[9001] = "CAS"

	f.run(inGroup(messageFrom(guardAdminID, "adm", "salom")), inGroup(messageFrom(9001, ownerUsername, "salom")))

	if len(moderator.banned)+len(moderator.deleted) != 0 {
		t.Errorf("an admin or owner was punished: deleted %v, banned %v", moderator.deleted, moderator.banned)
	}
	if got := guards.spamQuestions(); slices.Contains(got, 9001) {
		t.Errorf("an owner was looked up: %v", got)
	}
}

// With the anti-spam guards turned off by /antispam, and no rule for the
// link guard, nothing looks at a member's message.
func TestGuardsAreOffWithoutTheirRule(t *testing.T) {
	f, guards, moderator := protectFixture()
	_ = f.opts.Extras.SetGroupSetting(context.Background(), groupID, storage.SettingAntispamOff, "flood,spam,newcomers", 1)
	msg := messageFrom(spammerID, "promo", "evil.example")
	msg.Entities = []telegram.MessageEntity{entityAt("url", msg.Text, "evil.example")}

	f.run(inGroup(msg))

	if len(guards.spamQuestions())+len(guards.hosts) != 0 || len(moderator.banned)+len(moderator.deleted) != 0 {
		t.Errorf("a guard acted though none is on: asked %v %v, deleted %v", guards.asked, guards.hosts, moderator.deleted)
	}
}

func TestLinkGuardDeletesLinksToMaliciousHosts(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleLinkGuard)
	established(f, 5353)
	guards.badHosts["evil.example"] = "malware_download"
	text := "ko'ring: https://Evil.example/app.apk va bu"
	bad := messageFrom(5353, "lin", text)
	bad.Entities = []telegram.MessageEntity{entityAt("url", text, "https://Evil.example/app.apk"), entityAt("text_link", text, "bu")}
	bad.Entities[1].URL = "https://good.example/"
	good := messageFrom(5353, "lin", "bu yerda")
	good.MessageID = 31
	good.Entities = []telegram.MessageEntity{entityAt("text_link", good.Text, "yerda")}
	good.Entities[0].URL = "https://good.example/page"

	sent := f.run(inGroup(bad), inGroup(good))

	if len(sent) != 1 || !strings.Contains(sent[0].text, "xavfli havola o'chirildi (evil.example, malware_download)") {
		t.Fatalf("sent = %+v", sent)
	}
	if !slices.Equal(moderator.deleted, []int64{30}) {
		t.Errorf("deleted %v, want only the bad link's message", moderator.deleted)
	}
	// The rest of a message with a bad link need not be asked about.
	if want := []string{"https://evil.example/app.apk", "https://good.example/page"}; !slices.Equal(guards.hosts, want) {
		t.Errorf("links asked = %v, want %v", guards.hosts, want)
	}
}

func TestLinkGuardNeedsItsKey(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleLinkGuard)
	established(f, 5353)
	guards.links = false
	guards.badHosts["evil.example"] = "malware_download"
	msg := messageFrom(5353, "lin", "evil.example")
	msg.Entities = []telegram.MessageEntity{entityAt("url", msg.Text, "evil.example")}

	f.run(inGroup(msg))

	if len(guards.hosts) != 0 || len(moderator.deleted) != 0 {
		t.Errorf("the link guard ran without its key: %v %v", guards.hosts, moderator.deleted)
	}
}

func TestImageGuardDeletesUnsafePicturesAtTheSizeItLooksAt(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleImageGuard)
	guards.unsafe = "nudity"
	media := f.opts.Media.(*fakeMedia)
	msg := messageFrom(5454, "pic", "")
	msg.Photo = []telegram.PhotoSize{{FileID: "photo-small", FileSize: 40 << 10}, {FileID: "photo-big", FileSize: 3 << 20}}

	sent := f.run(inGroup(msg))

	if len(sent) != 1 || !strings.Contains(sent[0].text, "nomaqbul rasm o'chirildi (nudity)") {
		t.Fatalf("sent = %+v", sent)
	}
	if !slices.Equal(moderator.deleted, []int64{30}) || guards.pictures != 1 {
		t.Errorf("deleted %v after %d checks", moderator.deleted, guards.pictures)
	}
	if !slices.Equal(media.downloads, []string{"photo-small"}) {
		t.Errorf("downloads = %v, want the size under the limit", media.downloads)
	}
}

func TestGuardRulesAreToldToTheModel(t *testing.T) {
	f, _ := guardFixture("")
	s := New(f.opts)
	defer s.Close()
	lines := s.ruleLines([]storage.GroupRule{{ChatID: groupID, Kind: storage.RuleSpamGuard}, {ChatID: groupID, Kind: storage.RuleImageGuard}})
	if len(lines) != 2 || !strings.Contains(lines[0], "spammers") || !strings.Contains(lines[1], "pictures") {
		t.Errorf("lines = %q", lines)
	}
}

const flooderID = int64(7707)

// A member who sends floodMessages within ten seconds is muted for ten
// minutes, once, and all of them deleted; their messages still on the way
// are only deleted.
func TestFloodGuardMutesAMemberWhoFloods(t *testing.T) {
	f, _, moderator := protectFixture(storage.RuleFloodGuard)
	restrictor := f.opts.Restrictor.(*fakeRestrictor)
	var updates []telegram.Update
	for i := range floodMessages + 1 {
		msg := messageFrom(flooderID, "tez", fmt.Sprintf("xabar %d", i))
		msg.MessageID = int64(100 + i)
		updates = append(updates, inGroup(msg))
	}

	sent := f.run(updates...)

	if want := "⚠️ @tez juda tez-tez yozgani uchun (flood) 10 daqiqa yozolmaydi."; len(sent) != 1 || sent[0].text != want {
		t.Fatalf("sent = %+v, want one %q", sent, want)
	}
	// The last but one message is the flood: it, those before and the last
	// are deleted.
	var all []int64
	for i := range floodMessages + 1 {
		all = append(all, int64(100+i))
	}
	if !slices.Equal(moderator.deleted, all) {
		t.Errorf("deleted %v, want all %d", moderator.deleted, len(all))
	}
	if len(restrictor.done) != 1 || restrictor.done[0].UserID != flooderID || restrictor.done[0].Permissions != telegram.NoPermissions() {
		t.Errorf("restrictions = %+v, want one mute", restrictor.done)
	}
}

// Writing at a person's pace is no flood, and admins may write as they will.
func TestFloodGuardLeavesOrdinaryWritingAndAdminsAlone(t *testing.T) {
	f, _, moderator := protectFixture(storage.RuleFloodGuard)
	var updates []telegram.Update
	for i := range floodMessages - 1 {
		msg := messageFrom(flooderID, "tez", fmt.Sprintf("xabar %d", i))
		msg.MessageID = int64(100 + i)
		updates = append(updates, inGroup(msg))
	}
	for i := range floodMessages + 2 {
		msg := messageFrom(guardAdminID, "adm", "e'lon")
		msg.MessageID = int64(200 + i)
		updates = append(updates, inGroup(msg))
	}

	if sent := f.run(updates...); len(sent) != 0 || len(moderator.deleted) != 0 {
		t.Errorf("sent %+v, deleted %v; want nothing done", sent, moderator.deleted)
	}
}

func TestJoinsGuardIsToldToTheModel(t *testing.T) {
	f, _ := guardFixture("")
	s := New(f.opts)
	defer s.Close()
	lines := s.ruleLines([]storage.GroupRule{{ChatID: groupID, Kind: storage.RuleJoinCaptcha}})
	if len(lines) != 1 || !strings.Contains(lines[0], "asking to join") || !strings.Contains(lines[0], "not by you") {
		t.Errorf("lines = %q", lines)
	}
}

func TestImageGuardSparesNobody(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleImageGuard)
	guards.unsafe = "nudity"
	fromAdmin := messageFrom(guardAdminID, "adm", "")
	fromAdmin.Photo = []telegram.PhotoSize{{FileID: "photo-small", FileUniqueID: "p1", FileSize: 40 << 10}}
	fromOwner := messageFrom(9001, ownerUsername, "")
	fromOwner.MessageID = 31
	fromOwner.Photo = []telegram.PhotoSize{{FileID: "photo-big", FileUniqueID: "p2", FileSize: 40 << 10}}

	sent := f.run(inGroup(fromAdmin), inGroup(fromOwner))

	if !slices.Equal(moderator.deleted, []int64{30, 31}) || len(sent) != 2 {
		t.Errorf("deleted %v, sent %+v; want the admin's and the owner's pictures gone", moderator.deleted, sent)
	}
}

func TestImageGuardLooksAtStickersFilesAndGIFsOncePerFile(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleImageGuard)
	guards.unsafe = "nudity"
	media := f.opts.Media.(*fakeMedia)
	media.files["doc-image"] = jpegData
	sticker := messageFrom(5454, "pic", "")
	sticker.Sticker = &telegram.Sticker{FileID: "sticker", FileUniqueID: "s1"}
	again := messageFrom(5454, "pic", "")
	again.MessageID = 31
	again.Sticker = &telegram.Sticker{FileID: "sticker", FileUniqueID: "s1"}
	file := messageFrom(5454, "pic", "")
	file.MessageID = 32
	file.Document = &telegram.Document{FileID: "doc-image", FileUniqueID: "d1", MimeType: "image/png", FileSize: 10 << 10}
	gif := messageFrom(5454, "pic", "")
	gif.MessageID = 33
	gif.Animation = &telegram.Animation{FileID: "gif", Thumbnail: &telegram.PhotoSize{FileID: "gif-thumb", FileUniqueID: "g1"}}
	gif.Document = &telegram.Document{FileID: "gif", MimeType: "video/mp4"}
	pdf := messageFrom(5454, "pic", "")
	pdf.MessageID = 34
	pdf.Document = &telegram.Document{FileID: "report", MimeType: "application/pdf"}

	f.run(inGroup(sticker), inGroup(again), inGroup(file), inGroup(gif), inGroup(pdf))

	if !slices.Equal(moderator.deleted, []int64{30, 31, 32, 33}) {
		t.Errorf("deleted %v, want the sticker twice, the file and the GIF", moderator.deleted)
	}
	if want := []string{"sticker", "doc-image", "gif-thumb"}; !slices.Equal(media.downloads, want) || guards.pictures != 3 {
		t.Errorf("downloads = %v after %d checks, want %v: the sticker once", media.downloads, guards.pictures, want)
	}
}

func TestImageGuardKeepsSafePictures(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleImageGuard)
	msg := messageFrom(guardAdminID, "adm", "")
	msg.Photo = []telegram.PhotoSize{{FileID: "photo-small", FileUniqueID: "p1", FileSize: 40 << 10}}

	f.run(inGroup(msg))

	if len(moderator.deleted) != 0 || guards.pictures != 1 {
		t.Errorf("deleted %v after %d checks, want a safe picture kept", moderator.deleted, guards.pictures)
	}
}

// photoFrom is a member's photo with the given unique file ID.
func photoFrom(messageID int64, fileUniqueID string) telegram.Update {
	msg := messageFrom(5454, "pic", "")
	msg.MessageID = messageID
	msg.Photo = []telegram.PhotoSize{{FileID: "photo-small", FileUniqueID: fileUniqueID, FileSize: 40 << 10}}
	return inGroup(msg)
}

// Sightengine out of its month's quota hands the picture to the model,
// which is shown the picture and judges it; Sightengine is then let rest,
// and the logs say who judged.
func TestImageGuardAsksTheModelWhenSightengineFails(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleImageGuard)
	guards.imageErr = errors.New("guards: api.sightengine.com answered 400: 30-day usage limit reached (usage_limit)")
	judge := &fakePictureJudge{answer: "NUDE"}
	f.opts.PictureJudge = judge
	var logs bytes.Buffer
	f.opts.Logger = slog.New(slog.NewTextHandler(&logs, nil))

	sent := f.run(photoFrom(30, "p1"), photoFrom(31, "p2"))

	if len(sent) != 2 || !strings.Contains(sent[0].text, "nomaqbul rasm o'chirildi (nudity)") {
		t.Fatalf("sent = %+v", sent)
	}
	if !slices.Equal(moderator.deleted, []int64{30, 31}) {
		t.Errorf("deleted %v, want both pictures", moderator.deleted)
	}
	if guards.pictures != 1 || !slices.Equal(judge.seen, []string{"image/jpeg", "image/jpeg"}) {
		t.Errorf("Sightengine asked %d times, the model shown %v; want Sightengine once, then the model alone", guards.pictures, judge.seen)
	}
	if !strings.Contains(logs.String(), "Sightengine could not check a picture") || strings.Count(logs.String(), "judge=model") != 2 {
		t.Errorf("logs do not say who judged:\n%s", logs.String())
	}
}

// Without Sightengine's keys the model alone judges, and the picture guard
// runs.
func TestImageGuardRunsOnTheModelAlone(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleImageGuard)
	guards.images = false
	f.opts.PictureJudge = &fakePictureJudge{answer: "SAFE"}

	f.run(photoFrom(30, "p1"))
	if len(moderator.deleted) != 0 || guards.pictures != 0 {
		t.Errorf("a safe picture: deleted %v, Sightengine asked %d times", moderator.deleted, guards.pictures)
	}

	f, guards, moderator = protectFixture(storage.RuleImageGuard)
	guards.images = false
	f.opts.PictureJudge = &fakePictureJudge{answer: "nude."}
	f.run(photoFrom(30, "p1"))
	if !slices.Equal(moderator.deleted, []int64{30}) {
		t.Errorf("a nude picture: deleted %v", moderator.deleted)
	}
}

// A picture judged once, by anyone, on any instance, is never sent again:
// its verdict is kept for good, and read before anything is downloaded.
func TestImageGuardKeepsVerdictsForGood(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleImageGuard)
	media := f.opts.Media.(*fakeMedia)
	book := &fakePictureVerdicts{kept: map[string]storage.PictureVerdict{
		"known-bad": {FileUniqueID: "known-bad", Unsafe: true, Reason: "nudity", Judge: storage.JudgeSightengine},
	}}
	f.opts.PictureVerdicts = book

	sent := f.run(photoFrom(30, "known-bad"), photoFrom(31, "new"))

	if len(sent) != 1 || !slices.Equal(moderator.deleted, []int64{30}) {
		t.Errorf("sent %+v, deleted %v; want the known nude picture deleted", sent, moderator.deleted)
	}
	if guards.pictures != 1 || len(media.downloads) != 1 {
		t.Errorf("Sightengine asked %d times after %v; want only the new picture", guards.pictures, media.downloads)
	}
	if got := book.kept["new"]; got != (storage.PictureVerdict{FileUniqueID: "new", Judge: storage.JudgeSightengine}) {
		t.Errorf("kept = %+v, want the new picture's safe verdict by Sightengine", got)
	}

	// A new instance, with nothing in memory, reads it from the store.
	f.run(photoFrom(32, "new"))
	if guards.pictures != 1 {
		t.Errorf("a kept picture was asked about again: %d questions", guards.pictures)
	}
}

// When neither can say, the picture stays and nothing is kept, so that it
// is judged when it is sent again.
func TestImageGuardLeavesAPictureNobodyCouldJudge(t *testing.T) {
	for name, judge := range map[string]*fakePictureJudge{
		"model down":     {err: errors.New("503")},
		"no clear word":  {answer: "I cannot help with that."},
		"blocked answer": {answer: ""},
	} {
		f, guards, moderator := protectFixture(storage.RuleImageGuard)
		guards.imageErr = errors.New("quota")
		book := &fakePictureVerdicts{}
		f.opts.PictureJudge, f.opts.PictureVerdicts = judge, book

		f.run(photoFrom(30, "p1"))

		if len(moderator.deleted) != 0 || len(book.kept) != 0 {
			t.Errorf("%s: deleted %v, kept %v", name, moderator.deleted, book.kept)
		}
	}
}

// A picture the model took for a nude one is looked at again by Sightengine,
// once, and stays when Sightengine finds it harmless; without Sightengine
// the model's verdict still holds.
func TestSightengineRejudgesTheModelsNudePictures(t *testing.T) {
	f, guards, moderator := protectFixture(storage.RuleImageGuard)
	book := &fakePictureVerdicts{kept: map[string]storage.PictureVerdict{
		"monkey": {FileUniqueID: "monkey", Unsafe: true, Reason: "nudity", Judge: storage.JudgeModel},
	}}
	f.opts.PictureVerdicts = book

	f.run(photoFrom(30, "monkey"))
	if len(moderator.deleted) != 0 || guards.pictures != 1 {
		t.Fatalf("deleted %v, Sightengine asked %d times; want it asked and the picture kept", moderator.deleted, guards.pictures)
	}
	if got := book.kept["monkey"]; got != (storage.PictureVerdict{FileUniqueID: "monkey", Judge: storage.JudgeSightengine}) {
		t.Errorf("kept = %+v, want Sightengine's verdict", got)
	}
	f.run(photoFrom(31, "monkey"))
	if guards.pictures != 1 {
		t.Errorf("Sightengine asked again: %d", guards.pictures)
	}

	f, guards, moderator = protectFixture(storage.RuleImageGuard)
	guards.images = false
	f.opts.PictureJudge = &fakePictureJudge{answer: "safe"}
	f.opts.PictureVerdicts = &fakePictureVerdicts{kept: map[string]storage.PictureVerdict{
		"monkey": {FileUniqueID: "monkey", Unsafe: true, Reason: "nudity", Judge: storage.JudgeModel},
	}}
	f.run(photoFrom(30, "monkey"))
	if !slices.Equal(moderator.deleted, []int64{30}) {
		t.Errorf("without Sightengine: deleted %v, want the model's verdict to hold", moderator.deleted)
	}
}

package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
)

// fakeRoster records the members the service notes.
type fakeRoster struct {
	mu   sync.Mutex
	seen []storage.GroupMember
}

func (f *fakeRoster) SeeMember(_ context.Context, m storage.GroupMember) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, m)
	return nil
}

func (f *fakeRoster) KnowMember(ctx context.Context, m storage.GroupMember) error {
	m.Status = "known"
	return f.SeeMember(ctx, m)
}

func (f *fakeRoster) all() []storage.GroupMember {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.seen)
}

// The Bot API cannot list a group's members, so the service notes everyone
// a group shows it: senders, who joined or left, and Telegram's
// chat_member reports. The bot itself and private chats are not noted.
func TestMembersAreNotedFromWhatTheGroupShows(t *testing.T) {
	f := newFixture()
	roster := &fakeRoster{}
	f.opts.Roster = roster

	chatter := groupMessage("just chatting")
	chatter.From.Username = "bek"
	joined := groupMessage("")
	joined.NewChatMembers = []telegram.User{{ID: 7007, FirstName: "Said", Username: "said_05"}}
	left := groupMessage("")
	left.LeftChatMember = &telegram.User{ID: 8008, FirstName: "Gone"}
	banned := telegram.Update{UpdateID: 90, ChatMember: &telegram.ChatMemberUpdated{
		Chat:          telegram.Chat{ID: groupID, Type: telegram.ChatTypeSupergroup},
		NewChatMember: telegram.ChatMember{Status: "kicked", User: &telegram.User{ID: 9009, FirstName: "Spam"}},
	}}
	fromBot := groupMessage("my own line")
	fromBot.From = &telegram.User{ID: botID, IsBot: true, FirstName: "Mira"}

	f.run(inGroup(chatter), inGroup(joined), inGroup(left), banned, inGroup(fromBot), textFrom(userID, "private hi"))

	// Bek is noted again only when his name changed: the third and fourth
	// messages show him as the second did, so he is not written again.
	want := []storage.GroupMember{
		{ChatID: groupID, UserID: userID, FirstName: "Bek", Username: "bek"},
		{ChatID: groupID, UserID: userID, FirstName: "Bek"},
		{ChatID: groupID, UserID: 7007, FirstName: "Said", Username: "said_05", Status: "member"},
		{ChatID: groupID, UserID: 8008, FirstName: "Gone", Status: "left"},
		{ChatID: groupID, UserID: 9009, FirstName: "Spam", Status: "kicked"},
	}
	if got := roster.all(); !slices.Equal(got, want) {
		t.Errorf("noted %+v\nwant  %+v", got, want)
	}
}

// The sender of a message someone replies to is a member too, last seen
// when they wrote it, not now; a post sent as a channel names nobody.
func TestMembersAreKnownFromReplies(t *testing.T) {
	f := newFixture()
	roster := &fakeRoster{}
	f.opts.Roster = roster

	reply := groupMessage("rostmi?")
	reply.ReplyToMessage = &telegram.Message{MessageID: 5, Date: 1_700_000_000, From: &telegram.User{ID: 7007, FirstName: "Quiet"}, Chat: reply.Chat}
	fromChannel := groupMessage("ha")
	fromChannel.ReplyToMessage = &telegram.Message{MessageID: 6, Date: 1_700_000_000, From: &telegram.User{ID: 136817688, FirstName: "Channel"},
		SenderChat: &telegram.Chat{ID: -1009, Type: "channel"}, Chat: fromChannel.Chat}

	f.run(inGroup(reply), inGroup(fromChannel))

	got := roster.all()
	i := slices.IndexFunc(got, func(m storage.GroupMember) bool { return m.UserID == 7007 })
	if i < 0 || got[i].Status != "known" || !got[i].LastSeen.Equal(time.Unix(1_700_000_000, 0)) || got[i].ChatID != groupID {
		t.Errorf("noted %+v, want Quiet known as of when they wrote", got)
	}
	if slices.ContainsFunc(got, func(m storage.GroupMember) bool { return m.UserID == 136817688 }) {
		t.Errorf("the channel's post named a member: %+v", got)
	}
}

// PRIVATE_CHATS=off keeps the bot to groups: a private message gets nothing,
// not even a model call; "owners" answers only them. Groups are unchanged.
func TestPrivateChatsCanBeTurnedOff(t *testing.T) {
	owner := textFrom(9001, "salom")
	owner.Message.From.Username = ownerUsername
	cases := map[string]struct {
		mode          string
		wantSent      int
		wantCalls     int
		wantReactions int
	}{
		"off":    {"off", 1, 1, 2},    // only the group message is answered
		"owners": {"owners", 2, 2, 1}, // the owner and the group
		"on":     {"on", 3, 3, 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.OwnerUsernames = []string{ownerUsername}
			f.opts.PrivateChats = c.mode
			sent := f.run(textFrom(userID, "salom"), owner, inGroup(groupMessage("Mira, salom")))
			if len(sent) != c.wantSent || len(f.replier.recorded()) != c.wantCalls {
				t.Errorf("sent %d, model calls %d; want %d and %d", len(sent), len(f.replier.recorded()), c.wantSent, c.wantCalls)
			}
			// Who is not answered gets a reaction, chosen in code.
			reactions := f.reactor.recorded()
			if len(reactions) != c.wantReactions {
				t.Errorf("reactions = %+v, want %d", reactions, c.wantReactions)
			}
			for _, r := range reactions {
				if !slices.Contains(privateReactions, r.emoji) {
					t.Errorf("reaction %q is not one of privateReactions", r.emoji)
				}
			}
		})
	}
}

func TestPrivateReactionsAreAllowedByTelegram(t *testing.T) {
	for _, e := range privateReactions {
		if !telegram.IsReactionEmoji(e) {
			t.Errorf("%q is not a reaction Telegram accepts", e)
		}
	}
}

// A flood of private messages from someone not answered gets no reaction
// past the flood guard, and never the guard's text notice.
func TestUnansweredPrivateFloodGetsNothing(t *testing.T) {
	f := newFixture()
	f.opts.PrivateChats = "owners"
	var updates []telegram.Update
	for i := range 30 {
		u := textFrom(userID, "salom")
		u.UpdateID += int64(i)
		u.Message.MessageID += int64(i)
		updates = append(updates, u)
	}
	sent := f.run(updates...)
	if len(sent) != 0 || len(f.replier.recorded()) != 0 {
		t.Errorf("sent %d (%+v), model calls %d; want none", len(sent), sent, len(f.replier.recorded()))
	}
	if n := len(f.reactor.recorded()); n == 0 || n == 30 {
		t.Errorf("reactions = %d, want some, cut by the flood guard", n)
	}
}

type fakeProfileBook map[int64]storage.UserProfile

func (f fakeProfileBook) Profile(_ context.Context, userID int64) (storage.UserProfile, error) {
	p := f[userID]
	p.UserID = userID
	return p, nil
}

// What a person asked to be called reaches every turn of theirs,
// in any group; no one else's turn carries it.
func TestProfileReachesThePersonsTurns(t *testing.T) {
	f := newFixture()
	f.opts.Profiles = fakeProfileBook{userID: {CallName: "Aziz aka"}}
	other := groupMessage("Mira, salom")
	other.From = &telegram.User{ID: 4242, FirstName: "Ann"}

	f.run(inGroup(groupMessage("Mira, salom")), inGroup(other))

	calls := f.replier.recorded()
	if len(calls) != 2 {
		t.Fatalf("model calls = %d", len(calls))
	}
	want := `[If you use the name of the person writing, in any chat, it is "Aziz aka", never their Telegram name; most replies use no name, and never open or end one with it.]`
	if !strings.Contains(calls[0].req.Context, want) {
		t.Errorf("context = %q, want %q", calls[0].req.Context, want)
	}
	if strings.Contains(calls[1].req.Context, "Aziz aka") || strings.Contains(calls[1].req.Context, "If you use the name of the person writing") {
		t.Errorf("another member's turn carries the profile: %q", calls[1].req.Context)
	}
}

// The call name of the member a message replies to or tags reaches the
// turn, so that a poem asked for them calls them by it; the writer's own
// line stays theirs, and a member with none is not named.
func TestCallNamesOfThePeopleSpokenOf(t *testing.T) {
	f := newFixture()
	f.opts.Profiles = fakeProfileBook{
		userID: {CallName: "Aziz aka"},
		4242:   {CallName: "otam"},
		5151:   {CallName: "Qirolicham"},
	}
	msg := groupMessage("Mira, unga she'r ayt")
	msg.ReplyToMessage = &telegram.Message{MessageID: 1, From: &telegram.User{ID: 4242, FirstName: "Yashnar", Username: "yashnar_6"}, Chat: msg.Chat, Text: "Nmaga chaqrdiz"}
	msg.Entities = []telegram.MessageEntity{
		{Type: "text_mention", Offset: 0, Length: 4, User: &telegram.User{ID: 5151, FirstName: "Hilola"}},
		{Type: "text_mention", Offset: 0, Length: 4, User: &telegram.User{ID: 6161, FirstName: "Ann"}},
		{Type: "text_mention", Offset: 0, Length: 4, User: &telegram.User{ID: 4242, FirstName: "Yashnar"}},
	}

	f.run(inGroup(msg))

	calls := f.replier.recorded()
	if len(calls) != 1 {
		t.Fatalf("model calls = %d", len(calls))
	}
	ctx := calls[0].req.Context
	for _, want := range []string{
		`[If you use the name of the person writing, in any chat, it is "Aziz aka"`,
		`[Yashnar @yashnar_6 is called "otam": if you name them, use that, never their Telegram name.]`,
		`[Hilola is called "Qirolicham": if you name them, use that, never their Telegram name.]`,
	} {
		if !strings.Contains(ctx, want) {
			t.Errorf("context lacks %q:\n%s", want, ctx)
		}
	}
	if strings.Count(ctx, `"otam"`) != 1 || strings.Contains(ctx, "Ann is called") {
		t.Errorf("context names someone twice or with no call name:\n%s", ctx)
	}
}

// Asked "why otam?" in a reply to its own answer, the model is told whom that
// answer was to and their call name, so that it does not make one up.
func TestCallNameOfWhomTheBotsAnswerWasTo(t *testing.T) {
	f := newFixture()
	f.opts.Profiles = fakeProfileBook{4242: {CallName: "otam"}}
	f.opts.Answers = &fakeAnswers{authors: map[int64]storage.Author{29: {ID: 4242, Name: "Yashnar @yashnar_6", MessageID: 28}}}
	msg := replyingTo(groupMessage("Нме отам?"), botID, "Ha, otam, nima bo'ldi?")

	f.run(inGroup(msg))

	calls := f.replier.recorded()
	if len(calls) != 1 {
		t.Fatalf("model calls = %d", len(calls))
	}
	want := `[Yashnar @yashnar_6 is called "otam": if you name them, use that, never their Telegram name.]`
	if !strings.Contains(calls[0].req.Context, want) {
		t.Errorf("context lacks %q:\n%s", want, calls[0].req.Context)
	}
}

type fakeExchanges struct{ list []storage.Exchange }

func (f fakeExchanges) ExchangesElsewhere(context.Context, int64, int64, time.Time, int) ([]storage.Exchange, error) {
	return f.list, nil
}

type fakeCounter struct {
	count int
	asked int
}

func (f *fakeCounter) GetChatMemberCount(context.Context, int64) (int, error) {
	f.asked++
	return f.count, nil
}

// Where only the person and the bot can read the chat, their talks with her
// elsewhere come along; in a group with others they never do.
func TestTalksElsewhereComeOnlyWhereNobodyElseReads(t *testing.T) {
	talk := []storage.Exchange{{ChatID: -100777, ChatTitle: "Do'stlar", Asked: "Bek: qiz bilan qanday yarashsa bo'ladi", Answer: "Aybingni tan ol", At: headerNow}}
	cases := map[string]struct {
		members  int
		list     []storage.Exchange
		want     bool
		wantAsks int
	}{
		"two members: the person and the bot": {2, talk, true, 1},
		"a group with others":                 {3, talk, false, 1},
		"nothing elsewhere":                   {2, nil, false, 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			counter := &fakeCounter{count: c.members}
			f.opts.Exchanges = fakeExchanges{c.list}
			f.opts.MemberCount = counter
			f.run(inGroup(groupMessage("Mira, esingdami narigi gruppadagi gaplar")))
			ctx := onlyRequest(t, f).req.Context
			got := strings.Contains(ctx, "qiz bilan qanday yarashsa") && strings.Contains(ctx, "«Do'stlar»") && strings.Contains(ctx, "Aybingni tan ol")
			if got != c.want || counter.asked != c.wantAsks {
				t.Errorf("recalled = %v (asked count %d times), want %v (%d)\ncontext: %q", got, counter.asked, c.want, c.wantAsks, ctx)
			}
		})
	}
}

type countingExchanges struct{ asked int }

func (f *countingExchanges) ExchangesElsewhere(context.Context, int64, int64, time.Time, int) ([]storage.Exchange, error) {
	f.asked++
	return nil, nil
}

// Where small groups are answered only as private chats are, a member with no
// private chat reaches the model only in a group bigger than two, so the
// talks elsewhere are not read for them at all; an owner's, or anyone's when
// private chats are open, still are.
func TestTalksElsewhereAreNotReadWhereTheSettingsRuleThemOut(t *testing.T) {
	for name, c := range map[string]struct {
		mode      string
		owner     bool
		wantReads int
	}{
		"member, owners only": {"owners", false, 0},
		"member, private off": {"off", false, 0},
		"owner, owners only":  {"owners", true, 1},
		"member, private on":  {"on", false, 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			book := &countingExchanges{}
			f.opts.Exchanges = book
			f.opts.PrivateChats = c.mode
			f.opts.MinGroupMembers = 6
			f.opts.OwnerUsernames = []string{ownerUsername}
			f.opts.MemberCount = &fakeCounter{count: 6}
			msg := groupMessage("Mira, esingdami narigi gruppadagi gaplar")
			if c.owner {
				fromOwner(msg)
			}
			if sent := f.run(inGroup(msg)); len(sent) != 1 {
				t.Fatalf("answers = %d, want 1", len(sent))
			}
			if book.asked != c.wantReads {
				t.Errorf("talks elsewhere read %d times, want %d", book.asked, c.wantReads)
			}
		})
	}
}

// In a group of just the person and the bot nobody else is flooded, so the
// group's reply limit does not cut a conversation short there; it once left
// someone in distress unanswered. Other groups keep it.
func TestReplyLimitSparesAGroupOfTwo(t *testing.T) {
	for name, c := range map[string]struct {
		members, want int
	}{"two members": {2, 3}, "a bigger group": {5, 1}} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.GroupReplies = &fakeGroupQuota{}
			f.opts.GroupRatePerMinute = 1
			f.opts.MemberRepliesPer10Min = 1
			f.opts.MemberCount = &fakeCounter{count: c.members}
			sent := f.run(inGroup(groupMessage("Mira, bir")), inGroup(groupMessage("Mira, ikki")), inGroup(groupMessage("Mira, uch")))
			if len(sent) != c.want {
				t.Errorf("answers = %d, want %d", len(sent), c.want)
			}
		})
	}
}

// A group of fewer than six members (more than five are needed) is answered
// only as private chats are: with PRIVATE_CHATS=owners a member there gets a
// 👀 reaction and no answer, an owner an answer, and a group of six or more
// everyone.
func TestTooSmallAGroupIsAnsweredAsAPrivateChat(t *testing.T) {
	for name, c := range map[string]struct {
		mode    string
		members int
		owner   bool
		want    int
	}{
		"member, two in the group, owners only":  {"owners", 2, false, 0},
		"owner, two in the group, owners only":   {"owners", 2, true, 1},
		"member, five in the group, owners only": {"owners", 5, false, 0},
		"member, six in the group, owners only":  {"owners", 6, false, 1},
		"member, two in the group, private on":   {"on", 2, false, 1},
		"member, two in the group, private off":  {"off", 2, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.PrivateChats = c.mode
			f.opts.MinGroupMembers = 6
			f.opts.OwnerUsernames = []string{ownerUsername}
			f.opts.MemberCount = &fakeCounter{count: c.members}
			msg := groupMessage("Mira, salom")
			if c.owner {
				fromOwner(msg)
			}
			if sent := f.run(inGroup(msg)); len(sent) != c.want {
				t.Errorf("answers = %d, want %d", len(sent), c.want)
			}
			reactions := f.reactor.recorded()
			if unanswered := c.want == 0; unanswered != (len(reactions) == 1 && reactions[0].emoji == overQuotaReaction) {
				t.Errorf("reactions = %+v with %d answers; want 👀 exactly when unanswered", reactions, c.want)
			}
			if c.want == 0 && len(f.replier.recorded()) != 0 {
				t.Error("the model was asked")
			}
		})
	}
}

type fakeBotTally struct{ bots int }

func (f fakeBotTally) OtherBots(context.Context, int64, int64) (int, error) { return f.bots, nil }

// In production a member added a music bot to a group of five to reach six;
// the bots seen in a group do not count as members.
func TestBotsDoNotMakeAGroupBigEnough(t *testing.T) {
	for name, c := range map[string]struct {
		members, bots, want int
	}{"six with a bot": {6, 1, 0}, "seven with a bot": {7, 1, 1}, "six, no bots": {6, 0, 1}} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.PrivateChats = "owners"
			f.opts.MinGroupMembers = 6
			f.opts.MemberCount = &fakeCounter{count: c.members}
			f.opts.Bots = fakeBotTally{bots: c.bots}
			if sent := f.run(inGroup(groupMessage("Mira, salom"))); len(sent) != c.want {
				t.Errorf("answers = %d, want %d", len(sent), c.want)
			}
		})
	}
}

// GROUP_MIN_MEMBERS sets the size from Vercel: 3 lets a group of three in,
// and 0 answers groups of any size.
func TestTheGroupSizeLimitIsASetting(t *testing.T) {
	for name, c := range map[string]struct{ min, members, want int }{
		"three of three": {3, 3, 1}, "two of three": {3, 2, 0}, "no minimum": {0, 2, 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.PrivateChats = "owners"
			f.opts.MinGroupMembers = c.min
			f.opts.MemberCount = &fakeCounter{count: c.members}
			if sent := f.run(inGroup(groupMessage("Mira, salom"))); len(sent) != c.want {
				t.Errorf("answers = %d, want %d", len(sent), c.want)
			}
		})
	}
}

// Nobody is to be spoken to with "sen", not even someone the swear guard
// caught swearing at the bot: the owners chose "siz" for everyone.
func TestNobodyIsToldToGetSen(t *testing.T) {
	cases := map[string]struct {
		owner   bool
		strikes []storage.ModerationAction
		want    bool
	}{
		"a member": {},
		"an owner": {owner: true},
		"swore at the bot here": {
			strikes: []storage.ModerationAction{{ChatID: groupID, TargetUserID: userID, Action: storage.ActionSwearAtBot}},
		},
		"swore at the bot elsewhere": {
			strikes: []storage.ModerationAction{{ChatID: -100999, TargetUserID: userID, Action: storage.ActionSwearAtBot}},
		},
		"swore at a person": {
			strikes: []storage.ModerationAction{{ChatID: groupID, TargetUserID: userID, Action: storage.ActionSwear}},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.Strikes = &fakeStrikes{actions: c.strikes}
			if c.owner {
				f.opts.OwnerIDs = map[int64]bool{userID: true}
			}

			f.run(inGroup(groupMessage("Mira, salom")))

			calls := f.replier.recorded()
			if len(calls) != 1 {
				t.Fatalf("model calls = %d", len(calls))
			}
			if strings.Contains(calls[0].req.Context, `"sen"`) {
				t.Errorf("the context asks for sen: %q", calls[0].req.Context)
			}
		})
	}
}

// An owner told to reply to a member's message with an order often replies
// with only the bot's name: their own messages of the last minutes count as
// their words, so the order can be saved. A member's never do.
func TestOwnersEarlierMessagesCountAsTheirWords(t *testing.T) {
	f := newFixture()
	f.opts.OwnerUsernames = []string{ownerUsername}
	order := "Bekni master deb chaqir"

	first, second := fromOwner(groupMessage(order)), fromOwner(replyingTo(groupMessage("Mira"), userID, "salom"))
	first.MessageID, second.MessageID = 41, 42

	f.run(inGroup(first), inGroup(second), inGroup(groupMessage("Mira, salom")))

	calls := f.replier.recorded()
	if len(calls) < 2 {
		t.Fatalf("model calls = %d", len(calls))
	}
	owner, member := calls[len(calls)-2].caller, calls[len(calls)-1].caller
	if !strings.Contains(owner.Words, order) || !strings.Contains(owner.Words, "Mira") {
		t.Errorf("owner's words = %q, want the earlier order with this message", owner.Words)
	}
	if strings.Contains(member.Words, order) {
		t.Errorf("a member's words carry the owner's order: %q", member.Words)
	}
}

// An answer the model meant for the member the asker replied to goes as a
// reply to that member's message; never to the bot's own or the asker's.
func TestToThemAnswerRepliesToTheMember(t *testing.T) {
	cases := map[string]struct {
		repliedTo int64
		want      int64
	}{
		"a member's message": {repliedTo: 4242, want: 29},
		"the bot's message":  {repliedTo: botID, want: 30},
		"the asker's own":    {repliedTo: userID, want: 30},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.replier.answer, f.replier.toReplied = "Miyang joyida.", true
			ask := replyingTo(groupMessage("Mira, bunga bir nima de"), c.repliedTo, "miyasi kichkina")

			sent := f.run(inGroup(ask))

			if len(sent) != 1 || sent[0].replyTo != c.want {
				t.Errorf("sent = %+v, want one reply to %d", sent, c.want)
			}
		})
	}
}

// Asked, in reply to the bot's answer, to say something to the member it
// answered, the bot replies to that member's message.
func TestToThemAnswerInReplyToTheBotGoesToWhomItAnswered(t *testing.T) {
	f := newFixture()
	f.opts.OwnerUsernames = []string{ownerUsername}
	answersTo29(f)
	f.replier.answer, f.replier.toReplied = "Nechanchi yilsiz?", true

	sent := f.run(inGroup(fromOwner(replyingTo(groupMessage("Mira, undan yilini so'ra"), botID, "salom Bek"))))

	if len(sent) != 1 || sent[0].replyTo != 28 {
		t.Errorf("sent = %+v, want one reply to Bek's message 28", sent)
	}
}

// A group message that replies to another member names that member for the
// model, with when to use [to them]; one replying to the bot or to oneself
// does not.
func TestToThemHintNamesTheRepliedMember(t *testing.T) {
	f := newFixture()
	toMember := replyingTo(groupMessage("Mira, nimadir de"), 4242, "Дэ")
	toMember.ReplyToMessage.From.FirstName = "Patrick"
	toBot := replyingTo(groupMessage("Mira, nimadir de"), botID, "salom")
	toBot.MessageID = 31

	f.run(inGroup(toMember), inGroup(toBot))

	calls := f.replier.recorded()
	if len(calls) != 2 {
		t.Fatalf("model calls = %d", len(calls))
	}
	if ctx := calls[0].req.Context; !strings.Contains(ctx, "is replying to a message from Patrick") || !strings.Contains(ctx, "then speak to Patrick, by name") {
		t.Errorf("context = %q, want Patrick named", ctx)
	}
	if strings.Contains(calls[1].req.Context, "[to them]") {
		t.Errorf("a reply to the bot carries the hint: %q", calls[1].req.Context)
	}
}

type fakeActives struct {
	count int
	err   error
	asked int
}

func (f *fakeActives) ActiveMembers(context.Context, int64, time.Time) (int, error) {
	f.asked++
	return f.count, f.err
}

// A group where fewer than the minimum wrote lately gets nothing, not even
// a reaction, and no model call; owners are still answered there, and a
// count that cannot be read lets the message through.
func TestQuietGroupIsNotAnswered(t *testing.T) {
	cases := map[string]struct {
		count    int
		err      error
		owner    bool
		answered bool
	}{
		"four active":           {count: 4},
		"five active":           {count: 5, answered: true},
		"an owner, four active": {count: 4, owner: true, answered: true},
		"count fails":           {err: errors.New("db down"), answered: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.MinActiveMembers, f.opts.ActiveWindow = 5, 72*time.Hour
			f.opts.ActiveCounter = &fakeActives{count: c.count, err: c.err}
			msg := groupMessage("Mira, salom")
			if c.owner {
				f.opts.OwnerUsernames = []string{ownerUsername}
				msg = fromOwner(msg)
			}

			sent := f.run(inGroup(msg))

			if calls := len(f.replier.recorded()); (calls == 1) != c.answered {
				t.Errorf("model calls = %d, want answered %v", calls, c.answered)
			}
			if !c.answered && (len(sent) != 0 || len(f.reactor.recorded()) != 0) {
				t.Errorf("sent %+v, reactions %+v; want nothing", sent, f.reactor.recorded())
			}
		})
	}
}

// A quiet group's commands still work: they ask no model.
func TestQuietGroupStillAnswersCommands(t *testing.T) {
	f := newFixture()
	f.opts.MinActiveMembers, f.opts.ActiveWindow = 5, 72*time.Hour
	f.opts.ActiveCounter = &fakeActives{count: 2}
	sent := f.run(inGroup(groupMessage("/id")))
	if len(sent) != 1 || !strings.Contains(sent[0].text, "ID") || len(f.replier.recorded()) != 0 {
		t.Errorf("/id in a quiet group = %+v, model calls %d; want the IDs and no model", sent, len(f.replier.recorded()))
	}
}

// A group's count is read once for a while, not for every message.
func TestActiveCountIsReadOnceForAWhile(t *testing.T) {
	f := newFixture()
	actives := &fakeActives{count: 9}
	f.opts.MinActiveMembers, f.opts.ActiveWindow, f.opts.ActiveCounter = 5, 72*time.Hour, actives
	first, second := groupMessage("Mira, salom"), groupMessage("Mira, qalaysan")
	second.MessageID = 31

	f.run(inGroup(first), inGroup(second))

	if actives.asked != 1 || len(f.replier.recorded()) != 2 {
		t.Errorf("asked %d, model calls %d; want one count for two answers", actives.asked, len(f.replier.recorded()))
	}
}

// "Mari Jamesga gif tashla" names James without replying to him: the answer
// goes as a reply to James's latest message in the log, not to the asker,
// and nowhere when the name fits nobody or more than one.
func TestAnswerToANamedMemberRepliesToTheirLatestMessage(t *testing.T) {
	cases := map[string]struct {
		name string
		want int64
	}{
		"James":           {name: "James", want: 52},
		"by username":     {name: "@james_k", want: 52},
		"nobody":          {name: "Ali", want: 30},
		"two of the name": {name: "Ann", want: 30},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			for i, m := range []storage.GroupMessage{
				{ChatID: groupID, MessageID: 51, AuthorID: 7001, AuthorName: "JAMES @james_k", Text: "salom"},
				{ChatID: groupID, MessageID: 52, AuthorID: 7001, AuthorName: "JAMES @james_k", Text: "Axxaxaxa"},
				{ChatID: groupID, MessageID: 53, AuthorID: 7002, AuthorName: "Ann", Text: "hi"},
				{ChatID: groupID, MessageID: 54, AuthorID: 7003, AuthorName: "Ann @ann_b", Text: "yo"},
			} {
				m.SentAt = time.Now().Add(time.Duration(i-10) * time.Minute)
				if err := f.chatLog.AppendGroupMessage(context.Background(), m); err != nil {
					t.Fatal(err)
				}
			}
			f.replier.answer, f.replier.toReplied, f.replier.to = "Mana!", true, c.name

			sent := f.run(inGroup(groupMessage("Mira, Jamesga gif tashla")))

			if len(sent) != 1 || sent[0].replyTo != c.want {
				t.Errorf("sent = %+v, want one reply to %d", sent, c.want)
			}
		})
	}
}

type fakePresence map[string]int64

func (f fakePresence) AuthorByUsername(_ context.Context, _ int64, username string) (int64, error) {
	if id, ok := f[username]; ok {
		return id, nil
	}
	return 0, storage.ErrUnknownAuthor
}

// The model is told which owners are in the group, to tag only them; the
// others it names without @.
func TestOwnersHereLineNamesOnlyOwnersInTheGroup(t *testing.T) {
	for name, c := range map[string]struct {
		here fakePresence
		want string
	}{
		"one here": {fakePresence{"tursunoffm": 9002}, "[Your owners in this group, whom you may tag for one another or an admin alone: @tursunoffm. Name any other owner without @.]"},
		"none":     {fakePresence{}, "[None of your owners is in this group: name them without @.]"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.opts.OwnerUsernames, f.opts.OwnerPresence = []string{"pronium", "tursunoffm"}, c.here

			f.run(inGroup(groupMessage("Mira, seni kim yaratgan")))

			if ctx := onlyRequest(t, f).req.Context; !strings.Contains(ctx, c.want) {
				t.Errorf("context = %q, want %q", ctx, c.want)
			}
		})
	}
}

// People joining a group with a welcome get it, with their names; bots
// joining, and groups without one, get nothing.
func TestNewMembersAreWelcomed(t *testing.T) {
	join := func(users ...telegram.User) telegram.Update {
		u := inGroup(groupMessage(""))
		u.Message.Text, u.Message.NewChatMembers = "", users
		return u
	}
	f := newFixture()
	f.opts.Rules = &fakeRuleBook{rules: []storage.GroupRule{{ChatID: groupID, Kind: storage.RuleWelcome, Text: "Xush kelibsiz, {name}! Qoidalar: so'kinmang."}}}

	sent := f.run(join(telegram.User{ID: 51, FirstName: "Ali"}, telegram.User{ID: 52, FirstName: "Vali"}), join(telegram.User{ID: 53, FirstName: "Bot", IsBot: true}))

	if len(sent) != 1 || sent[0].text != "Xush kelibsiz, Ali, Vali! Qoidalar: so'kinmang." {
		t.Errorf("sent = %+v", sent)
	}
	g := newFixture()
	g.opts.Rules = &fakeRuleBook{}
	if sent := g.run(join(telegram.User{ID: 51, FirstName: "Ali"})); len(sent) != 0 {
		t.Errorf("a group without a welcome sent %+v", sent)
	}
}

type fakePlaces map[int64]storage.UserPlace

func (f fakePlaces) UserPlace(_ context.Context, userID int64) (storage.UserPlace, bool, error) {
	p, ok := f[userID]
	return p, ok, nil
}

// Where a person is reaches their own turns, for the weather, as a town and
// country only; no one else's turn carries it.
func TestPlaceReachesThePersonsTurns(t *testing.T) {
	f := newFixture()
	f.opts.Places = fakePlaces{userID: {City: "Samarkand", Region: "Samarkand", Country: "Uzbekistan"}}
	other := groupMessage("Mira, havo qanday")
	other.From = &telegram.User{ID: 4242, FirstName: "Ann"}

	f.run(inGroup(groupMessage("Mira, havo qanday")), inGroup(other))

	calls := f.replier.recorded()
	if len(calls) != 2 {
		t.Fatalf("model calls = %d", len(calls))
	}
	if !strings.Contains(calls[0].req.Context, `roughly in "Samarkand, Uzbekistan"`) || !strings.Contains(calls[0].req.Context, "get_weather") {
		t.Errorf("context = %q", calls[0].req.Context)
	}
	if strings.Contains(calls[1].req.Context, "Samarkand") {
		t.Errorf("another member's turn carries the place: %q", calls[1].req.Context)
	}
}

type fakeDevices map[int64]storage.UserDevice

func (f fakeDevices) UserDevice(_ context.Context, userID int64) (storage.UserDevice, bool, error) {
	d, ok := f[userID]
	return d, ok, nil
}

// A person's device reaches their own turns as its model and system only.
func TestDeviceReachesThePersonsTurns(t *testing.T) {
	f := newFixture()
	f.opts.Devices = fakeDevices{userID: {Platform: "android", Model: "Samsung SM-A546E", OS: "Android 14"}}
	other := groupMessage("Mira, telefonim qanaqa")
	other.From = &telegram.User{ID: 4242, FirstName: "Ann"}

	f.run(inGroup(groupMessage("Mira, telefonim qanaqa")), inGroup(other))

	calls := f.replier.recorded()
	if len(calls) != 2 {
		t.Fatalf("model calls = %d", len(calls))
	}
	if !strings.Contains(calls[0].req.Context, `on "Samsung SM-A546E, Android 14"`) {
		t.Errorf("context = %q", calls[0].req.Context)
	}
	if strings.Contains(calls[1].req.Context, "Samsung") {
		t.Errorf("another member's turn carries the device: %q", calls[1].req.Context)
	}
}

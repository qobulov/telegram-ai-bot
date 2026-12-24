// Package agent runs one conversation turn: it loads the user's history, asks
// the model, executes the tools the model requests, and saves the result.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"telegram-ai-bot/internal/ai"
	"telegram-ai-bot/internal/storage"
	"telegram-ai-bot/internal/telegram"
	"telegram-ai-bot/internal/tools"
	"telegram-ai-bot/internal/uzscript"
)

var (
	// ErrDuplicate means the Telegram update was already answered.
	ErrDuplicate = errors.New("agent: update already processed")
	// ErrSilent means the model decided the message needs no reply. Nothing
	// is saved and nothing should be sent.
	ErrSilent = errors.New("agent: the model chose not to reply")
	// ErrLeakedThinking means the answer was the model's own reasoning. It
	// is a kind of ErrSilent: nothing is saved or sent.
	ErrLeakedThinking = fmt.Errorf("agent: the answer was the model's reasoning: %w", ErrSilent)
	// ErrToolAsText means the model wrote a tool call as text instead of
	// calling it, again after being told. It is a kind of ErrSilent: the
	// text would be posted into the chat, so nothing is saved or sent.
	ErrToolAsText = fmt.Errorf("agent: the model wrote a tool call as text: %w", ErrSilent)
	// ErrToolLoop means the model kept requesting tools instead of answering.
	ErrToolLoop = errors.New("agent: model did not produce an answer")
	// ErrNeedsTools means an inline question needs a tool to answer, which
	// inline answers do not have.
	ErrNeedsTools = errors.New("agent: the question needs a tool, and inline answers have none")
)

// SilentMarker is the answer the model gives to stay silent.
const SilentMarker = "[silent]"

// silentMarkers are the spellings of SilentMarker that silence an answer
// wherever they appear in it, compared in lower case.
var silentMarkers = []string{SilentMarker, "(silent)"}

// variationSelector is the invisible U+FE0F that models often write after
// an emoji such as ❤ or ⚡. Telegram's list of reactions does not have it.
const variationSelector = "\uFE0F"

const toolLimitResult = `{"ok":false,"error":{"code":"tool_limit","message":"The tool call limit for this message was reached. Answer with the information you already have."}}`

// Store is the conversation persistence the agent needs.
type Store interface {
	// History returns the recent messages and, at the same index, when each
	// was saved.
	History(ctx context.Context, scope storage.Scope, limit int) ([]ai.Message, []time.Time, error)
	SaveTurn(ctx context.Context, turn storage.Turn) (answerID int64, err error)
	UpdateProcessed(ctx context.Context, updateID int64) (bool, error)
}

// Model produces the assistant's next message.
type Model interface {
	Complete(ctx context.Context, req ai.Request) (ai.Message, error)
}

// Tools lists and executes the tools a caller may use.
type Tools interface {
	Definitions(ctx context.Context, callerID int64) []ai.ToolDefinition
	Execute(ctx context.Context, callerID int64, name, args string) string
}

// Options configures an Agent. All fields are required but Router,
// ChatModel and Name, which route banter to a lighter model (see route.go):
// without Router and ChatModel every turn takes the full path.
type Options struct {
	Store Store
	Model Model
	Tools Tools
	// Router answers CHAT or TOOLS for a message, and ChatModel answers the
	// CHAT ones, without tools. Name is the bot's, for the router.
	Router    Model
	ChatModel Model
	Name      string
	// Persona is the character's instructions, sent with every request.
	Persona string
	// GroupNote is added to Persona for messages from a group.
	GroupNote string
	// OwnerNote is added when an owner writes the message or one of the
	// recent lines or last questions; "" for none.
	OwnerNote    string
	MaxHistory   int
	MaxToolCalls int
}

// Agent answers user messages. It is safe for concurrent use as long as
// messages from the same user are not processed at the same time.
type Agent struct {
	opts Options
}

// New returns an Agent.
func New(opts Options) *Agent {
	return &Agent{opts: opts}
}

// Request is one user message to answer.
type Request struct {
	// Scope selects the conversation. It must come from the Telegram update.
	Scope storage.Scope
	// UserID is who sent the message. It decides which tools may run, and
	// must come from the Telegram update too: in a group the scope names no
	// user, so this is the only identity there is.
	UserID     int64
	AuthorName string
	UpdateID   int64
	// MessageID and ReplyToMessageID are stored with the turn.
	MessageID        int64
	ReplyToMessageID int64
	// Text is the user's message as it is stored and replayed in later turns.
	Text string
	// Context is extra material for this turn only, such as recent group
	// messages. It is sent in front of Text and never stored.
	Context string
	// Mode is the group's mode line, the same for every turn there until
	// the mode changes. It ends the system prompt rather than joining
	// Context, so that the provider's cache holds it with the persona: in
	// Context, where the time and the recent messages change every turn,
	// its 2,000 tokens were paid in full each time (2026-12-15).
	Mode string
	// Attachments are images or audio the message carries, sent with Text in
	// this request only. They are never stored: later turns see only the
	// text, which should say what was attached ("[photo]").
	Attachments []ai.ContentPart
	// Group is true for messages from a group or supergroup.
	Group bool
	// Fixed, when set, is the answer, decided without the model: the turn
	// is only saved, which keeps the history and answers an update once.
	Fixed *Answer
	// LatinScript marks a question written in Uzbek in the Latin alphabet:
	// an answer the model writes in Uzbek Cyrillic, as it now and then does
	// in a group that writes Cyrillic, is turned into Latin before it is
	// saved, so that it neither reaches the asker nor pulls later answers
	// to Cyrillic.
	LatinScript bool
	// Inline marks a question typed in inline mode, "@bot words" in any
	// chat. Its asker posts the answer as their own message, in a chat the
	// bot cannot read, so it is answered on its own: without history or
	// tools, and saved nowhere.
	Inline bool
}

// Answer is the assistant's reply. ID identifies the stored answer.
type Answer struct {
	Text string
	// Reaction is the emoji the model chose to react with instead of
	// writing. Text is then empty.
	Reaction string
	// Sticker is the category of sticker the model asked to send after its
	// text, or alone; "" for none. Whether it fits is not checked here.
	Sticker string
	// GIF is the same for a GIF, which the model asks for instead of a
	// sticker now and then.
	GIF string
	// ToReplied means the answer speaks to the member whose message the
	// asker replied to, so it is sent as a reply to that message; To, when
	// set, is the member the model named instead, "[to James]", to reply to
	// their latest message.
	ToReplied bool
	To        string
	ID        int64
	// Route is the path the turn took: RouteFull, RouteChat or
	// RouteEscalated.
	Route string
	// ToolsUsed is how many tools the turn called.
	ToolsUsed int
	// Whole is an answer long by design, a patch's notes, to send whole
	// even in a group, where answers are cut to one message.
	Whole bool
}

// Reply answers the user's message and saves the whole turn. Nothing is
// saved when the turn fails.
func (a *Agent) Reply(ctx context.Context, req Request) (Answer, error) {
	if req.Inline {
		return a.answerInline(ctx, req)
	}
	processed, err := a.opts.Store.UpdateProcessed(ctx, req.UpdateID)
	if err != nil {
		return Answer{}, err
	}
	if processed {
		return Answer{}, ErrDuplicate
	}
	if req.Fixed != nil {
		return a.saveFixed(ctx, req)
	}
	history, saved, err := a.opts.Store.History(ctx, req.Scope, a.opts.MaxHistory)
	if err != nil {
		return Answer{}, err
	}
	if !req.Group {
		req.Context = withLastExchange(req.Context, saved, time.Now())
	}

	t := &turn{
		req:      req,
		history:  sanitize(markGaps(history, saved)),
		messages: []ai.Message{{Role: ai.RoleUser, Content: req.Text}},
	}
	answer, err := a.run(ctx, t)
	if err != nil {
		return Answer{}, err
	}
	if answer.ID, err = a.save(ctx, t); err != nil {
		return Answer{}, err
	}
	return answer, nil
}

// saveFixed saves a turn whose answer was decided without the model, the
// reaction as "<reacted X>" as finish does.
func (a *Agent) saveFixed(ctx context.Context, req Request) (Answer, error) {
	answer := *req.Fixed
	content := answer.Text
	switch {
	case content != "":
	case answer.GIF != "":
		content = "<gif " + answer.GIF + ">"
	default:
		content = "<reacted " + answer.Reaction + ">"
	}
	t := &turn{req: req, messages: []ai.Message{{Role: ai.RoleUser, Content: req.Text}, {Role: ai.RoleAssistant, Content: content}}}
	var err error
	if answer.ID, err = a.save(ctx, t); err != nil {
		return Answer{}, err
	}
	return answer, nil
}

// turn is the state of one Reply call.
type turn struct {
	req       Request
	history   []ai.Message
	messages  []ai.Message // this turn: user message, tool exchanges, answer
	toolsUsed int
	// toolAsText is set once the model wrote a tool call as text, so that
	// the next request tells it to call the tool instead.
	toolAsText bool
	// saidSen is set once the model called someone "sen" with no owner's
	// form allowing it, so that the next request asks for "siz".
	saidSen bool
	// echoedTool is set once the model sent a tool's error message as its
	// answer, so that it is asked once more in its own words.
	echoedTool bool
	// askedAgain is set once the model answered nothing and was asked
	// again; emptyReason is why it stopped, as the provider said; and
	// noPictures once the provider's filter refused the turn with its
	// pictures, which are then left out.
	askedAgain  bool
	emptyReason string
	noPictures  bool
	// route is the path the turn takes when it is not the chat one.
	route string
}

// run alternates between the model and its tool calls until the model
// answers in text. The loop cannot run away: once MaxToolCalls is reached the
// model is told to stop using tools, and after MaxToolCalls+2 requests the
// turn fails with ErrToolLoop.
func (a *Agent) run(ctx context.Context, t *turn) (Answer, error) {
	if patchNotesWords.MatchString(ownLine(t.req.Text)) {
		if answer, done := a.sendPatchNotes(ctx, t); done {
			return answer, nil
		}
	}
	if answer, done, err := a.tryChat(ctx, t); done {
		return answer, err
	}
	if t.route == "" {
		t.route = RouteFull
	}
	answer, err := a.runFull(ctx, t)
	answer.Route = t.route
	answer.ToolsUsed = t.toolsUsed
	return answer, err
}

// runFull answers t with the main model and every tool the caller may use.
func (a *Agent) runFull(ctx context.Context, t *turn) (Answer, error) {
	definitions := a.opts.Tools.Definitions(ctx, t.req.UserID)
	for range a.opts.MaxToolCalls + 2 {
		reply, err := a.opts.Model.Complete(ctx, ai.Request{
			Messages:    a.prompt(t),
			Tools:       definitions,
			ForbidTools: t.toolsUsed >= a.opts.MaxToolCalls,
		})
		if err != nil {
			return Answer{}, err
		}
		if len(reply.ToolCalls) == 0 {
			if strings.TrimSpace(reply.Content) == "" {
				t.emptyReason = reply.FinishReason
				blocked := ai.Blocked(reply.FinishReason)
				if blocked && len(t.req.Attachments) > 0 && !t.noPictures {
					// A picture is likelier than words to be what the
					// filter refused: ask again without it.
					t.noPictures = true
					continue
				}
				if !blocked && !t.askedAgain {
					// Gemini now and then answers nothing at all, in a
					// second; asked once more, it mostly answers.
					t.askedAgain = true
					continue
				}
			}
			if !writesToolCall(reply.Content, definitions) {
				if echoesToolError(t.messages, reply.Content) {
					if t.echoedTool {
						// Asked once more, it copied the message again:
						// the chat gets a plain line, not the tool's words.
						return finish(t, ai.Message{Role: ai.RoleAssistant, Content: notDoneLine})
					}
					t.echoedTool = true
					continue
				}
				if !t.saidSen && usesSen(reply.Content) && !senAllowed(t) {
					t.saidSen = true
					continue
				}
				return finish(t, reply)
			}
			if t.toolAsText {
				return Answer{}, ErrToolAsText
			}
			t.toolAsText = true
			continue
		}
		a.runTools(ctx, t, reply)
		if text, done := finishedByTool(ctx); done {
			answer, err := finish(t, ai.Message{Role: ai.RoleAssistant, Content: text})
			answer.Whole = finishedWhole(ctx)
			return answer, err
		}
	}
	return Answer{}, ErrToolLoop
}

// patchNotesWords ask for a patch's notes themselves: "patch notes tasha",
// "patchni tashla".
var patchNotesWords = regexp.MustCompile(`(?i)(patch|патч)\p{L}*\s*(notes?|ноутс|нотс)|(patch|патч)\p{L}*\s+(tasha|tashla|tashlab|ber|скинь|кинь)\b`)

// patchNotesCall is mlbb_news asked to send the notes. Its signature is
// Gemini's documented stand-in for a call the model did not make, so that
// the saved call is accepted when it comes back with later turns.
var patchNotesCall = ai.ToolCall{Type: "function",
	Function:     ai.FunctionCall{Name: "mlbb_news", Arguments: `{"action":"patch","send_notes":true}`},
	ExtraContent: json.RawMessage(`{"google":{"thought_signature":"skip_thought_signature_validator"}}`)}

// sendPatchNotes answers a request for a patch's notes with the notes the
// tool sends, the model not asked: left to it, it called no tool and wrote
// its earlier list of names again, as the owners saw on 2026-11-26. done is
// false when the tool did not send them; the turn then goes on as ever.
func (a *Agent) sendPatchNotes(ctx context.Context, t *turn) (Answer, bool) {
	call := patchNotesCall
	call.ID = fmt.Sprintf("call_%d_notes", t.req.UpdateID)
	before := len(t.messages)
	a.runTools(ctx, t, ai.Message{Role: ai.RoleAssistant, ToolCalls: []ai.ToolCall{call}})
	text, done := finishedByTool(ctx)
	if !done {
		t.messages, t.toolsUsed = t.messages[:before], 0
		return Answer{}, false
	}
	answer, err := finish(t, ai.Message{Role: ai.RoleAssistant, Content: text})
	answer.Route, answer.ToolsUsed, answer.Whole = RouteFull, t.toolsUsed, finishedWhole(ctx)
	return answer, err == nil
}

// finishedByTool is the answer a tool ended the turn with, such as the
// caption of a file it sent: asking the model again would only cost a call.
func finishedByTool(ctx context.Context) (string, bool) {
	sink, ok := tools.SinkFrom(ctx)
	if !ok {
		return "", false
	}
	return sink.Finished()
}

// finishedWhole reports a tool's answer to send whole even in a group.
func finishedWhole(ctx context.Context) bool {
	sink, ok := tools.SinkFrom(ctx)
	return ok && sink.Whole()
}

func (a *Agent) prompt(t *turn) []ai.Message {
	messages := make([]ai.Message, 0, 1+len(t.history)+len(t.messages))
	system := a.systemPrompt(t)
	if t.toolAsText {
		system += "\n\n" + toolAsTextNote
	}
	if t.saidSen {
		system += "\n\n" + sizNote
	}
	if t.echoedTool {
		system += "\n\n" + echoedToolNote
	}
	messages = append(messages, ai.Message{Role: ai.RoleSystem, Content: system})
	messages = append(messages, t.history...)
	messages = append(messages, t.messages...)
	// The first message of the turn is the user's. Context and attachments
	// are added to it in this request only; t.messages, which is what gets
	// saved, keeps the plain text.
	question := &messages[1+len(t.history)]
	if t.req.Context != "" {
		question.Content = t.req.Context + "\n\n" + question.Content
	}
	question.Parts = t.req.Attachments
	if t.noPictures {
		question.Parts = nil
		question.Content += "\n\n" + noPicturesNote
	}
	if gameWords.MatchString(ownLine(t.req.Text)) {
		question.Content += "\n\n" + heroCheckNote
	}
	if complaintWords.MatchString(ownLine(t.req.Text)) {
		question.Content += "\n\n" + complaintNote
	}
	return messages
}

// noPicturesNote goes with a question asked again without its pictures,
// which the provider's filter refused.
const noPicturesNote = "(The picture or video with this message could not be shown to you. Answer from the words and the conversation, and do not say you cannot see it unless it matters.)"

// heroCheckNote goes with a question about a game's heroes, in that request
// only: told in the persona alone, the model still named heroes from memory,
// one of them made up, for a question asked as a joke.
const heroCheckNote = "[Before you name, deny or compare any game hero in your answer, check it: Mobile Legends heroes with the mlbb tool (hero, or heroes for a list by role), another game's with web_search. Never from memory, even for a joke.]"

func (a *Agent) systemPrompt(t *turn) string {
	system := a.opts.Persona
	if t.req.Group {
		system += "\n\n" + a.opts.GroupNote
	}
	if t.req.Mode != "" {
		system += "\n\n" + t.req.Mode
	}
	if a.opts.OwnerNote != "" && ownerNearby(t) {
		system += "\n\n" + a.opts.OwnerNote
	}
	return system
}

// ownerMarks are what the service puts on an owner's words: after their
// name in a group, and before their message in a private chat. Typing one
// only adds the owner rules to the prompt; it proves nothing.
var ownerMarks = []string{"[owner]", "[This message is from your owner.]"}

// recentAsked is how many of the last questions in the history are looked
// at for an owner.
const recentAsked = 3

// ownerNearby reports whether an owner writes this message, or wrote one of
// the recent group lines or the last questions.
func ownerNearby(t *turn) bool {
	texts := append([]string{t.req.Text, t.req.Context}, lastAsked(t.history, recentAsked)...)
	for _, text := range texts {
		for _, mark := range ownerMarks {
			if strings.Contains(text, mark) {
				return true
			}
		}
	}
	return false
}

// lastAsked is the content of the last n user messages of history.
func lastAsked(history []ai.Message, n int) []string {
	var asked []string
	for i := len(history) - 1; i >= 0 && len(asked) < n; i-- {
		if history[i].Role == ai.RoleUser {
			asked = append(asked, history[i].Content)
		}
	}
	return asked
}

// toolAsTextNote is added to the system prompt after the model wrote a tool
// call as text.
const toolAsTextNote = `Your last answer wrote a tool call as text, such as "[music_search query:...]", which would be posted into the chat as it is. To use a tool, call it; otherwise answer in words.`

// toolAsText finds an answer that opens with a tool call written as text,
// "[music_search query:Chammak chalo]" or "(mlbb hero:Saber)", as Gemini
// sometimes writes one instead of calling the tool.
var toolAsText = regexp.MustCompile(`^\s*[\[(<]\s*([a-z][a-z0-9_]*)\s+[a-z_]+\s*[:=]`)

// writesToolCall reports an answer that is a tool call written as text: one
// opening with a call to a tool offered, or to any snake_case name, since a
// tool turned off here, such as generate_image, is still written that way.
func writesToolCall(answer string, definitions []ai.ToolDefinition) bool {
	m := toolAsText.FindStringSubmatch(answer)
	if m == nil {
		return false
	}
	if strings.Contains(m[1], "_") {
		return true
	}
	for _, d := range definitions {
		if d.Function.Name == m[1] {
			return true
		}
	}
	return false
}

// finish turns the model's final message into the answer and adds it to the
// turn. A reaction is saved as "<reacted X>", so that later turns see that
// the bot answered and how.
func finish(t *turn, reply ai.Message) (Answer, error) {
	answer, to, toReplied := cutToThem(strings.TrimSpace(reply.Content))
	result, err := finishText(t, answer)
	if toReplied && err == nil && (result.Text != "" || result.Sticker != "" || result.GIF != "") {
		result.ToReplied, result.To = true, to
	}
	return result, err
}

// toThemMarker opens an answer meant for the member the asker replied to:
// "[to them]", in any case or bracket, or, as models also write it, with
// the member named in square brackets: "[to Chaizooo @naniwo_desu]". A
// round "(to ...)" is a marker only as "(to them)": "(to be honest)" is
// prose.
var toThemMarker = regexp.MustCompile(`(?i)^(?:[\[(<]\s*to\s+them\s*[\])>]|\[\s*to\s+([^\]\n]{1,60})\])\s*`)

// cutToThem is answer without its "[to them]" marker, the member the
// marker names instead of "them", and whether it had one.
func cutToThem(answer string) (rest, to string, found bool) {
	m := toThemMarker.FindStringSubmatch(answer)
	if m == nil {
		return answer, "", false
	}
	return strings.TrimSpace(answer[len(m[0]):]), strings.TrimSpace(m[1]), true
}

// emptyAnswer is ErrEmptyResponse, with why the model stopped when the
// provider said.
func emptyAnswer(t *turn) error {
	if t.emptyReason == "" {
		return ai.ErrEmptyResponse
	}
	if ai.Blocked(t.emptyReason) {
		return fmt.Errorf("%w: %w (finish reason %s)", ai.ErrEmptyResponse, ai.ErrBlocked, t.emptyReason)
	}
	return fmt.Errorf("%w (finish reason %s)", ai.ErrEmptyResponse, t.emptyReason)
}

// photoMarker finds the "<photo>" that opens a picture's caption in the
// history and which models copy: 10 captions of 2026-12-23 were sent with
// it, once as "<пҳото>", its letters turned Cyrillic with the answer's.
var photoMarker = regexp.MustCompile(`(?i)^(?:\s*<\s*(?:photo|фото|п[ҳх]ото)\s*>)+\s*`)

func finishText(t *turn, answer string) (Answer, error) {
	answer = photoMarker.ReplaceAllString(answer, "")
	if answer == "" {
		return Answer{}, emptyAnswer(t)
	}
	if isSilent(answer) {
		return Answer{}, ErrSilent
	}
	if isThinking(answer) {
		return Answer{}, ErrLeakedThinking
	}
	if rest, leaked := afterLeakedPlan(answer); leaked {
		if !hasWords(rest) {
			return Answer{}, ErrLeakedThinking
		}
		answer = rest
	}
	if isMusing(answer) {
		return Answer{}, ErrLeakedThinking
	}
	if marker := mediaMarkers.FindStringSubmatch(answer); marker != nil {
		kind, media := strings.ToLower(marker[1]), strings.Join(strings.Fields(strings.ToLower(marker[2])), " ")
		answer = tidy(mediaMarkers.ReplaceAllString(answer, " "))
		if !hasWords(answer) && !reactMarkers.MatchString(answer) {
			// A sticker or a GIF alone is the whole answer.
			t.messages = append(t.messages, ai.Message{Role: ai.RoleAssistant, Content: "<" + kind + " " + media + ">"})
			return withMedia(Answer{}, kind, media), nil
		}
		// A sticker or a GIF is an answer of its own, as the owners asked:
		// with words, the words are sent and the sticker is dropped, since
		// they may answer a question.
	}
	if markers := reactMarkers.FindAllString(answer, -1); len(markers) > 0 {
		words := withoutMarkers(answer)
		if !hasWords(words) {
			return react(t, markers[0])
		}
		// A marker among words would be posted as text, so it is dropped:
		// the words are what the model wanted to say.
		answer = words
	}
	if said, refused := moderationRefusal(t.messages); refused && claimsDone(answer) {
		// The model said it was done when nothing was: the tool's own line
		// is the truth.
		answer = said
	}
	if weatherFailed(t.messages) && givesWeather(answer) {
		// The model told a forecast the tool never gave.
		answer = weatherLine(answer)
	}
	answer = currentCommands(answer)
	answer = withoutTicks(answer)
	answer = uzscript.OneScript(answer)
	answer = withoutTrailingLaugh(answer)
	answer = withoutRepeatedAddress(t.history, answer)
	if t.req.LatinScript && uzscript.IsUzbekCyrillic(answer) {
		answer = uzscript.Latin(answer)
	}
	t.messages = append(t.messages, ai.Message{Role: ai.RoleAssistant, Content: answer})
	return Answer{Text: answer}, nil
}

// planSentence is a sentence of the plan Gemini sometimes writes, in
// English, in front of its answer after a tool call: "Let's give a witty,
// concise answer... Keep it short, one or two sentences.Hozirda...".
var planSentence = regexp.MustCompile(`(?:Let's|Let me|I should|I need to|I'll|I will|The user|The owner|Keep it)\b[^.!?\n]*[.!?]`)

// planWords are what such a plan talks about, and an answer seldom does.
var planWords = regexp.MustCompile(`(?i)\b(?:concise|witty|answer|respond|reply|the user|the owner|keep it short|sentences)\b`)

// afterLeakedPlan is the answer written after a leaked plan, and whether
// answer starts with one: two plan sentences at least, one of them about
// the answer itself, so that "Let me guess: 4." stays an answer.
func afterLeakedPlan(answer string) (string, bool) {
	sentences := planSentence.FindAllStringIndex(answer, -1)
	if len(sentences) < 2 || sentences[0][0] != 0 || !planWords.MatchString(answer[:sentences[len(sentences)-1][1]]) {
		return answer, false
	}
	return strings.TrimSpace(answer[sentences[len(sentences)-1][1]:]), true
}

// musingStart is how the model begins when it thinks aloud, in English,
// instead of answering, as it did on 2026-11-22 in a group: "Wait, who is
// Abo? In the recent messages or members, let's see: maybe @…", and on
// 2026-10-26: "Let's check if there's any specific…".
var musingStart = regexp.MustCompile(`^(?:Wait|Hmm+|Okay so|OK so|Alright so)\b[,.!?:]?\s|^Let(?:'s| me) (?:check|see|look|figure out|think)\b`)

// musingWords are what such thinking talks about, and an answer to a member
// seldom does.
var musingWords = regexp.MustCompile(`(?i)\b(?:let's (?:see|check|look)|let me (?:see|check|think)|recent messages|in the (?:history|members)|maybe @|who (?:is|was) [A-Z]|the user|if there's any|wait,)`)

// isMusing reports an answer that is the model thinking aloud: it starts as
// thinking does and talks of what thinking talks of, or starts with "Wait"
// at all, which no reply to a member needs.
func isMusing(answer string) bool {
	rest := strings.TrimSpace(answer)
	if !musingStart.MatchString(rest) {
		return false
	}
	return strings.HasPrefix(rest, "Wait") || len(musingWords.FindAllString(rest, -1)) >= 1
}

// mediaMarkers finds "[sticker funny]", "[gif facepalm]" and a GIF of a
// topic, "[gif pubg winner]", and "<sticker funny>", which is how one looks
// in the history and which models copy.
var mediaMarkers = regexp.MustCompile(`(?i)[\[<]\s*(sticker|gif)\s+([a-z0-9][a-z0-9 '-]{0,39}?)\s*[\]>]`)

// withMedia is answer asking for a sticker or a GIF of category.
func withMedia(answer Answer, kind, category string) Answer {
	if kind == "gif" {
		answer.GIF = category
	} else {
		answer.Sticker = category
	}
	return answer
}

// react answers with the emoji of marker, the whole of the answer. The
// model wanted no words. Telegram refuses any emoji not on its list, so a
// near miss becomes the nearest one on it, and for any other, silence is the
// closest the model can have.
func react(t *turn, marker string) (Answer, error) {
	emoji := plainEmoji(markerArgument(marker))
	if nearest, ok := nearestReaction[emoji]; ok {
		emoji = nearest
	}
	if !telegram.IsReactionEmoji(emoji) {
		return Answer{}, ErrSilent
	}
	t.messages = append(t.messages, ai.Message{Role: ai.RoleAssistant, Content: "<reacted " + emoji + ">"})
	return Answer{Reaction: emoji}, nil
}

// nearestReaction maps emoji models react with, but Telegram does not take,
// to the nearest one it does. 😂 above all: it ends most of Maria's old
// answers, which stay in the history.
var nearestReaction = map[string]string{
	"😂": "🤣", "😆": "🤣", "😹": "🤣",
	"😀": "😁", "😃": "😁", "😄": "😁", "😅": "😁",
	"🙂": "👍", "☺": "👍", "😊": "👍",
	"♥": "❤", "💖": "❤", "💕": "❤", "💗": "❤",
}

// plainEmoji drops what Telegram's list of reactions does not have: the
// invisible variation selector models often write after an emoji such as ❤
// or ⚡, and skin tones.
func plainEmoji(emoji string) string {
	return strings.Map(func(char rune) rune {
		if string(char) == variationSelector || (char >= 0x1F3FB && char <= 0x1F3FF) {
			return -1
		}
		return char
	}, emoji)
}

// isSilent reports an answer with the silent marker anywhere in it. The
// marker is meant to be the whole answer, but models wrap it in a sentence
// ("Yana bitta gap bo'lsa, [silent].") or change its brackets, and sending
// such an answer would post the marker into the chat.
func isSilent(answer string) bool {
	lower := strings.ToLower(answer)
	for _, marker := range silentMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// isThinking reports an answer that is the model's reasoning, as Gemini
// once sent it: "thought" at the start, after a stray character or two or
// followed by a line break. An answer that only begins with the word, such
// as "Thought so", is not.
func isThinking(answer string) bool {
	rest := strings.TrimLeftFunc(answer, unicode.IsSpace)
	stray := 0
	for stray < 2 && rest != "" && !strings.HasPrefix(rest, "thought") {
		r, size := utf8.DecodeRuneInString(rest)
		if unicode.In(r, unicode.Latin) {
			return false
		}
		rest, stray = rest[size:], stray+1
	}
	after, ok := strings.CutPrefix(rest, "thought")
	if !ok || after == "" {
		return false
	}
	next, _ := utf8.DecodeRuneInString(after)
	return next == '\n' || (stray > 0 && unicode.IsSpace(next))
}

// reactMarkers finds "[react X]", and "<reacted X>", which is how past
// reactions look in the history and which models copy, in any case, with
// "reaction" for the verb, and in round brackets too, as "(silent)" is. Round
// brackets are common in prose ("I use (React)"), so a round marker is one
// only when what follows the verb has no letters or digits, such as an
// emoji.
var reactMarkers = regexp.MustCompile(`(?i)\[\s*react(?:ed|ion)?\b[^\]]*\]` +
	`|<\s*react(?:ed|ion)?\b[^>]*>` +
	`|\(\s*react(?:ed|ion)?\b[^)\pL\pN]*[^)\s\pL\pN][^)\pL\pN]*\)`)

// leftSpaces are the spaces a dropped marker leaves: doubled, or at the
// edge of a line.
var leftSpaces = regexp.MustCompile(`[ \t]*\n[ \t]*|[ \t]{2,}`)

// withoutMarkers is answer with its reaction markers taken out.
func withoutMarkers(answer string) string {
	return tidy(reactMarkers.ReplaceAllString(answer, " "))
}

// tidy folds the spaces a dropped marker leaves.
func tidy(text string) string {
	text = leftSpaces.ReplaceAllStringFunc(text, func(spaces string) string {
		if strings.Contains(spaces, "\n") {
			return "\n"
		}
		return " "
	})
	return strings.TrimSpace(text)
}

// hasWords reports text with a letter or a digit in it: more than the
// decoration models put around a marker, as in "*[react 🔥]*".
func hasWords(text string) bool {
	return strings.IndexFunc(text, func(char rune) bool { return unicode.IsLetter(char) || unicode.IsDigit(char) }) >= 0
}

// markerArgument is what a reaction marker carries after its verb: "🔥" for
// "[react 🔥]". It may be empty or not an emoji at all; react decides.
func markerArgument(marker string) string {
	words := strings.Fields(strings.Trim(marker, "[]<>()"))
	if len(words) == 0 {
		return ""
	}
	return strings.Join(words[1:], " ")
}

// runTools records the assistant's request and one result per call. Every
// call gets a result, even a refused one, because the API rejects a tool call
// that is left unanswered.
func (a *Agent) runTools(ctx context.Context, t *turn, reply ai.Message) {
	calls := identified(t, reply.ToolCalls)
	t.messages = append(t.messages, ai.Message{Role: ai.RoleAssistant, Content: reply.Content, ToolCalls: calls})
	for _, call := range calls {
		t.messages = append(t.messages, ai.Message{
			Role:       ai.RoleTool,
			ToolCallID: call.ID,
			Content:    a.execute(ctx, t, call),
		})
	}
}

func (a *Agent) execute(ctx context.Context, t *turn, call ai.ToolCall) string {
	t.toolsUsed++
	if t.toolsUsed > a.opts.MaxToolCalls {
		return toolLimitResult
	}
	return a.opts.Tools.Execute(ctx, t.req.UserID, call.Function.Name, call.Function.Arguments)
}

// identified returns the calls with an ID on each. Some models omit the ID,
// and without one a result cannot be matched to its call.
func identified(t *turn, calls []ai.ToolCall) []ai.ToolCall {
	out := make([]ai.ToolCall, len(calls))
	for i, call := range calls {
		if call.ID == "" {
			call.ID = fmt.Sprintf("call_%d_%d", t.req.UpdateID, len(t.messages)+i)
		}
		if call.Type == "" {
			call.Type = "function"
		}
		out[i] = call
	}
	return out
}

func (a *Agent) save(ctx context.Context, t *turn) (int64, error) {
	answerID, err := a.opts.Store.SaveTurn(ctx, storage.Turn{
		Scope:            t.req.Scope,
		UpdateID:         t.req.UpdateID,
		MessageID:        t.req.MessageID,
		ReplyToMessageID: t.req.ReplyToMessageID,
		AuthorID:         t.req.UserID,
		AuthorName:       t.req.AuthorName,
		Messages:         t.messages,
	})
	if errors.Is(err, storage.ErrDuplicateUpdate) {
		return 0, ErrDuplicate
	}
	return answerID, err
}

// complaintWords find a member's complaint of unfairness or a fault, which
// the bot once answered with a joke that made up a culprit ("the inspector
// himself asked for a Mythic card", 2026-11-22).
var complaintWords = regexp.MustCompile(`(?i)(korrup|коррупц|adolatsiz|adolatdan|nohaq|noxaq|нохақ|адолатсиз|aldov|aldash|aldayap|firib|фириб|обман|нечестн|несправедлив|shikoyat|шикоят|жалоб|nazorat qil|назорат|ishlamayap|ишламаяп|не работает|yo'qoldi|yoqoldi|йўқолди|пропал|kelmadi|келмади|не пришл)`)

// complaintNote goes with a complaint, in that request only.
const complaintNote = "[This message is a complaint about fairness or a fault. Answer it seriously, with no joke: say only what you know, never invent a cause or blame anyone; for your own features ask for a screenshot and pass it on with notify_owner, as your honesty rules say. A result of your games of chance, such as a /farosat day, is not a fault: say plainly it is chance, the same for everyone, and how the game works; ask for no screenshot.]"

// sizNote follows an answer that called someone "sen".
const sizNote = `Your last answer called someone "sen". Nobody here asked for that form: write your answer again speaking to everyone with "siz" ("вы"), the same meaning in the same words otherwise.`

// senWords are the "sen" forms of Uzbek, in either script: the pronoun and
// "o'zing", the plainest sign of it.
var senWords = regexp.MustCompile(`(?i)(^|[^\p{L}'ʻʼ‘’])(sen|seni|senga|sening|sendan|senda|o['ʻʼ‘’]?zing|o['ʻʼ‘’]?zingni|o['ʻʼ‘’]?zingga|сен|сени|сенга|сенинг|сендан|ўзинг|ўзингни|ўзингга)([^\p{L}'ʻʼ‘’]|$)`)

// quoted finds text in quotation marks, a poem's line or someone's words,
// where "sen" is not the bot speaking.
var quoted = regexp.MustCompile(`«[^»]*»|"[^"]*"|“[^”]*”`)

// usesSen reports an answer that calls someone "sen" outside quotes.
func usesSen(answer string) bool {
	return senWords.MatchString(quoted.ReplaceAllString(answer, " "))
}

// senAllowed reports a turn whose header gives the owner writing a form of
// address of their own, which may be "sen", or a group's mode that says
// "sen" to everyone.
func senAllowed(t *turn) bool {
	return strings.Contains(t.req.Context, "[Address the owner who is writing as:") || strings.Contains(t.req.Text, "[Address the owner who is writing as:") ||
		strings.Contains(t.req.Mode, SenModeAllowed) || strings.Contains(t.req.Mode, SenToRude)
}

// SenToRude ends the line of a group's mode that says "siz" to everyone
// but a member who swore at or insulted the bot (/mode toshkenlu).
const SenToRude = `In this mode you say "sen" only to a member who swore at you or insulted you.`

// SenModeAllowed ends the line of a group's mode in which "sen" is said to
// everyone, as a friend would (/mode street, savage and arrogant).
const SenModeAllowed = `In this mode you say "sen" to everyone.`

// ticks finds a word or command in backticks, which Telegram shows as they
// are: "`/card`".
var ticks = regexp.MustCompile("`([^`\n]{1,40})`")

// withoutTicks is answer without backticks around words, unless it holds a
// block of code, which someone asked for.
func withoutTicks(answer string) string {
	if strings.Contains(answer, "```") {
		return answer
	}
	return ticks.ReplaceAllString(answer, "$1")
}

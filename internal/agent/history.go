package agent

import (
	"fmt"
	"time"
	"unicode/utf8"

	"telegram-ai-bot/internal/ai"
)

// maxHistoryResultRunes bounds a tool's result as the history keeps it. The
// turn that called the tool saw it whole, and a later turn mostly needs what
// the answer made of it; a few results, such as a member list or the bot's
// data, run to 15,000 characters and would fill every prompt after them.
const maxHistoryResultRunes = 1500

// cutResultNote ends a result cut for the history.
const cutResultNote = "… [cut in the history; call the tool again for the rest]"

// sanitize makes stored history safe to send to the model.
//
// History is loaded as "the last N messages", and that cut can land in the
// middle of a tool exchange. Chat APIs reject a conversation that starts with
// an assistant or tool message, or that contains a tool call without all of
// its results. So sanitize:
//   - drops everything before the first user message,
//   - drops an assistant tool-call message, and its results, unless every
//     call is answered by the tool messages directly after it,
//   - drops tool messages that answer nothing.
//
// It also takes the laughs off the end of the bot's answers, which the model
// copies, and cuts a long tool result to maxHistoryResultRunes, the same way
// every time, so that the history still begins the same way and stays
// cached.
func sanitize(history []ai.Message) []ai.Message {
	var clean []ai.Message
	for i := 0; i < len(history); {
		msg := history[i]
		results := followingToolMessages(history[i+1:])
		switch {
		case msg.Role == ai.RoleUser:
			clean = append(clean, msg)
		case msg.Role != ai.RoleAssistant || len(clean) == 0:
			// An orphan tool result, or a reply whose question was trimmed away.
		case len(msg.ToolCalls) == 0:
			// The model copies its own habits: a laugh ending an old answer
			// ends the next one too.
			msg.Content = withoutTrailingLaugh(msg.Content)
			clean = append(clean, msg)
		case answersAll(msg.ToolCalls, results):
			clean = append(clean, msg)
			for _, result := range results {
				clean = append(clean, cutResult(result))
			}
		}
		i++
		if msg.Role == ai.RoleAssistant {
			i += len(results)
		}
	}
	return clean
}

// followingToolMessages returns the run of tool messages at the start of rest.
func followingToolMessages(rest []ai.Message) []ai.Message {
	end := 0
	for end < len(rest) && rest[end].Role == ai.RoleTool {
		end++
	}
	return rest[:end]
}

// answersAll reports whether results holds exactly one result per call.
func answersAll(calls []ai.ToolCall, results []ai.Message) bool {
	if len(calls) != len(results) {
		return false
	}
	answered := make(map[string]bool, len(results))
	for _, result := range results {
		answered[result.ToolCallID] = true
	}
	for _, call := range calls {
		if !answered[call.ID] {
			return false
		}
	}
	return true
}

// cutResult is a tool result as the history keeps it: at most
// maxHistoryResultRunes, and a note when it was cut.
func cutResult(msg ai.Message) ai.Message {
	if utf8.RuneCountInString(msg.Content) <= maxHistoryResultRunes {
		return msg
	}
	msg.Content = string([]rune(msg.Content)[:maxHistoryResultRunes]) + cutResultNote
	return msg
}

// quietGap is the silence after which the model is told how much time
// passed: replayed as it is, a history days old reads as a moment ago, and
// the model took a bare "Hmm" or "250" for an answer to a question asked
// the day before.
const quietGap = 6 * time.Hour

// markGaps puts "[2 days later]" in front of the first user message after a
// silence of quietGap or more between two stored messages. The gap is taken
// from the saved times alone, never from the clock, so that a turn's history
// reads the same in every later turn and the beginning of the prompt stays
// cached. saved gives when each message was saved, at the same index; when
// it does not match history, history is returned as it is. Only the copy
// sent to the model is marked: what is stored keeps the plain text.
func markGaps(history []ai.Message, saved []time.Time) []ai.Message {
	if len(saved) != len(history) {
		return history
	}
	marked := append([]ai.Message(nil), history...)
	var quietSince time.Time
	for i := 1; i < len(marked); i++ {
		if quietSince.IsZero() && saved[i].Sub(saved[i-1]) >= quietGap {
			quietSince = saved[i-1]
		}
		if quietSince.IsZero() || marked[i].Role != ai.RoleUser {
			continue
		}
		marked[i].Content = "[" + timeSpan(saved[i].Sub(quietSince)) + " later]\n" + marked[i].Content
		quietSince = time.Time{}
	}
	return marked
}

// withLastExchange adds to a private chat's context how long ago the last
// stored message was, when it was quietGap or more before now. The context
// is sent with this turn only and is never cached, so the clock may be read
// here. The note goes in front: the context ends with the language to
// answer in, which has to come right before the message, as the model
// drifted into the chat's language otherwise, and an English note after it
// pulled short reopeners towards English.
func withLastExchange(turnContext string, saved []time.Time, now time.Time) string {
	if len(saved) == 0 || saved[len(saved)-1].IsZero() {
		return turnContext
	}
	quiet := now.Sub(saved[len(saved)-1])
	if quiet < quietGap {
		return turnContext
	}
	note := "[Your last exchange here was " + timeSpan(quiet) + " ago; treat this message as new unless it clearly continues it.]"
	if turnContext == "" {
		return note
	}
	return note + "\n\n" + turnContext
}

// timeSpan says a span of quietGap or more in whole hours under two days,
// in whole days from there.
func timeSpan(d time.Duration) string {
	if d < 48*time.Hour {
		return fmt.Sprintf("%d hours", int(d/time.Hour))
	}
	return fmt.Sprintf("%d days", int(d/(24*time.Hour)))
}

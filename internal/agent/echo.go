package agent

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"telegram-ai-bot/internal/ai"
)

// echoedToolNote is added to the system prompt after the model sent a
// tool's error message as its answer. The messages are written for the
// model, in English and about "the bot", and on 2026-12-04 two of them went
// into a group as they were: "admins, the bot's owners and the bot itself
// cannot be ignored", then leave_chat's refusal.
const echoedToolNote = `Your last answer copied a tool's error message, which is written for you, not for the chat. Tell the person in your own words, in their language and in one short line, what was not done and why; never quote the tool.`

// minEchoRunes is the shortest error message whose copy counts: a short one,
// such as "not found", may be said in an answer of its own.
const minEchoRunes = 24

// echoesToolError reports whether answer copies the message of a tool error
// from this turn's messages. A refusal's said line is meant to be sent and
// does not count.
func echoesToolError(messages []ai.Message, answer string) bool {
	said := foldSpaces(answer)
	for _, msg := range messages {
		if msg.Role != ai.RoleTool {
			continue
		}
		var result struct {
			OK    bool `json:"ok"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(msg.Content), &result) != nil || result.OK {
			continue
		}
		message := foldSpaces(result.Error.Message)
		// The model may copy only the message's first clause.
		first, _, _ := strings.Cut(message, ";")
		first, _, _ = strings.Cut(first, ". ")
		if copies(said, message) || copies(said, first) {
			return true
		}
	}
	return false
}

// copies reports whether said holds message, when message is long enough
// to be told from words of the model's own.
func copies(said, message string) bool {
	return utf8.RuneCountInString(message) >= minEchoRunes && strings.Contains(said, message)
}

// foldSpaces lowers text and squeezes its spaces, so a copy is found
// whatever its case and line breaks.
func foldSpaces(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(text)), " ")
}

package agent

import (
	"regexp"
	"strings"
	"unicode"

	"telegram-ai-bot/internal/ai"
)

// addressWords are the friendly forms of address a group's mode or an owner
// has the bot use, which fit now and then and grate in every answer.
const addressWords = `oka|okam|bro|master|ока|оқа|окам|оқам|бро|брат|мастер`

// vocative is a form of address set off by a comma, with what follows it:
// "Bo'ldi, oka." or "Bo'ldi, oka, kutamiz". One without a comma is left, as
// it may be a member's name ("Shavkat oka").
var vocative = regexp.MustCompile(`(?i),\s*(?:` + addressWords + `)([,.:!?…]|\s*$)`)

var addressWord = regexp.MustCompile(`(?i)^(?:` + addressWords + `)$`)

// withoutRepeatedAddress is answer without its form of address when the
// bot's last answer had one: told in its prompt never to use one twice
// running, the model did in 7 answers of 12 on 2026-12-23.
func withoutRepeatedAddress(history []ai.Message, answer string) string {
	if !hasAddress(lastAnswer(history)) {
		return answer
	}
	return vocative.ReplaceAllString(answer, "$1")
}

// lastAnswer is the text of the bot's latest answer in history.
func lastAnswer(history []ai.Message) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == ai.RoleAssistant && strings.TrimSpace(history[i].Content) != "" {
			return history[i].Content
		}
	}
	return ""
}

func hasAddress(text string) bool {
	words := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) })
	for _, word := range words {
		if addressWord.MatchString(word) {
			return true
		}
	}
	return false
}

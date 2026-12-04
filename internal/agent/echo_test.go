package agent

import (
	"context"
	"strings"
	"testing"

	"telegram-ai-bot/internal/ai"
)

const deniedLeave = `{"ok":false,"error":{"code":"forbidden","message":"the owner's own words do not ask the bot to leave; it stays. Leave only when they say so, as \"bu guruhdan chiqib ket\" does"}}`

// An answer that copies a tool's error message is asked for once more in
// the model's own words; copied again, it becomes the plain not-done line.
// An answer in its own words is sent at once.
func TestCopiedToolErrorIsNotSent(t *testing.T) {
	leaked := "the owner's own words do not ask the bot to leave; it stays. Leave only when they say so, as \"bu guruhdan chiqib ket\" does"
	cases := []struct {
		name     string
		replies  []ai.Message
		want     string
		requests int
	}{
		{"own words at once", []ai.Message{moderateCall("a"), text("Chiqib ketolmayman, buni aniq aytmadingiz.")}, "Chiqib ketolmayman, buni aniq aytmadingiz.", 2},
		{"copied, then own words", []ai.Message{moderateCall("a"), text(leaked), text("Guruhdan chiqmayman: aniq buyruq bo'lmadi.")}, "Guruhdan chiqmayman: aniq buyruq bo'lmadi.", 3},
		{"copied twice", []ai.Message{moderateCall("a"), text("The Owner's own words do NOT ask the bot\nto leave; it stays."), text(leaked)}, notDoneLine, 3},
	}
	for _, c := range cases {
		model := &scriptedModel{replies: c.replies}
		a := New(Options{Store: newMemoryStore(), Model: model, Tools: &moderateTools{results: []string{deniedLeave}}, MaxHistory: 20, MaxToolCalls: 3})
		answer, err := a.Reply(context.Background(), request(1, "Kick yourself"))
		if err != nil {
			t.Fatalf("%s: Reply: %v", c.name, err)
		}
		if answer.Text != c.want || len(model.requests) != c.requests {
			t.Errorf("%s: answer = %q after %d requests, want %q after %d", c.name, answer.Text, len(model.requests), c.want, c.requests)
		}
		if c.requests == 3 && !strings.Contains(model.requests[2].Messages[0].Content, echoedToolNote) {
			t.Errorf("%s: the request after the copy did not say why", c.name)
		}
	}
}

func TestEchoesToolError(t *testing.T) {
	results := []ai.Message{
		{Role: ai.RoleTool, Content: `{"ok":false,"error":{"code":"invalid_arguments","message":"admins, the bot's owners and the bot itself cannot be ignored"}}`},
		{Role: ai.RoleTool, Content: `{"ok":false,"error":{"code":"not_found","message":"no such member"}}`},
		{Role: ai.RoleTool, Content: `{"ok":true,"result":{"said":"Bajarildi: Bek endi e'tiborsiz."}}`},
	}
	for answer, want := range map[string]bool{
		"Admins, the bot's owners and the bot itself cannot be ignored": true,
		"Adminlarni e'tiborsiz qoldirib bo'lmaydi.":                     false,
		"No such member.":                 false,
		"Bajarildi: Bek endi e'tiborsiz.": false,
	} {
		if got := echoesToolError(results, answer); got != want {
			t.Errorf("echoesToolError(%q) = %t, want %t", answer, got, want)
		}
	}
}

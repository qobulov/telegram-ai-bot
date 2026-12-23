package agent

import (
	"testing"

	"telegram-ai-bot/internal/ai"
)

func TestFormOfAddressIsNotRepeated(t *testing.T) {
	after := func(last string) []ai.Message {
		return []ai.Message{{Role: ai.RoleAssistant, Content: last}, {Role: ai.RoleTool, Content: "oka"}, {Role: ai.RoleUser, Content: "Alice"}}
	}
	for _, test := range []struct{ last, answer, want string }{
		{"Granger’ning skini, oka.", "Alice’ning skini, oka.", "Alice’ning skini."},
		{"Ёзинг, оқа!", "Ҳеч нарса бўлмайди, оқа, шунчаки рекорд!", "Ҳеч нарса бўлмайди, шунчаки рекорд!"},
		{"Нма гап, бро?", "/farosat деб ёзинг, оқа! Кунига бир марта.", "/farosat деб ёзинг! Кунига бир марта."},
		{"Aniq emas, master.", "Ling skini, master", "Ling skini"},
		{"Tayyor.", "Alice’ning skini, oka.", "Alice’ning skini, oka."},
		{"Broker keldi.", "Bo'ldi, oka.", "Bo'ldi, oka."},
		{"Bo'ldi, oka.", "Buni Shavkat oka aytdi.", "Buni Shavkat oka aytdi."},
		{"Bo'ldi, oka.", "Keldi, brokerlar ham.", "Keldi, brokerlar ham."},
	} {
		turn := &turn{history: after(test.last)}
		got, err := finishText(turn, test.answer)
		if err != nil || got.Text != test.want {
			t.Errorf("after %q, %q became %q, %v; want %q", test.last, test.answer, got.Text, err, test.want)
		}
	}
}

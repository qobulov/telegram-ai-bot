package telegram

import "testing"

// The owners saw a sum sent as "$1 + 0.30 = 1.30$" (2026-12-10): Telegram
// shows LaTeX as it is, so formulas are written as plain text, and prices
// in dollars are left alone.
func TestPlainMath(t *testing.T) {
	cases := map[string]string{
		`• Olov bonusi: $1 + 0.30 = 1.30$`:                    `• Olov bonusi: 1 + 0.30 = 1.30`,
		`$1 + (0.6675 \times 1.3548) = 1.9043$`:               `1 + (0.6675 × 1.3548) = 1.9043`,
		`$$\frac{1.9043}{1.801} \approx 1.057$$`:              `1.9043/1.801 ≈ 1.057`,
		`$\frac{a + b}{2}$`:                                   `(a + b)/2`,
		`$x^2 + y^{10} = \sqrt{z}$`:                           `x² + y¹⁰ = √(z)`,
		`$\text{DMG} = 1000 \cdot 1.3$`:                       `DMG = 1000 · 1.3`,
		`It costs $5 or $10.`:                                 `It costs $5 or $10.`,
		`From $5-$10 a month`:                                 `From $5-$10 a month`,
		`no math here`:                                        `no math here`,
		`$\left(1 + 0.3\right) \times 2 = 2.6$ and $3^{k}=x$`: `(1 + 0.3) × 2 = 2.6 and 3^k=x`,
	}
	for in, want := range cases {
		if got := plainMath(in); got != want {
			t.Errorf("plainMath(%q) = %q, want %q", in, got, want)
		}
	}
}

// Sent text goes through plainMath, bold kept around it.
func TestFormattedWritesMathPlainly(t *testing.T) {
	text, entities := formatted(`**Umumiy:** $1.30 \times 1.9 = 2.47$`)
	if want := "Umumiy: 1.30 × 1.9 = 2.47"; text != want {
		t.Errorf("text = %q, want %q", text, want)
	}
	if len(entities) != 1 || entities[0].Type != "bold" {
		t.Errorf("entities = %+v, want one bold", entities)
	}
}

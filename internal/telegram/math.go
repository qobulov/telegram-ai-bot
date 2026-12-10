package telegram

import (
	"regexp"
	"strings"
)

var (
	// mathSpans are $...$ and $$...$$ formulas a model writes as LaTeX,
	// which Telegram shows as they are, dollars and backslashes too. A span
	// counts only with a sign of a formula in it (\, ^, _, { or =), neither
	// starting nor ending with a space, so prices such as "$5 or $10" and
	// "$5-$10" stay as they are.
	mathSpans = regexp.MustCompile(`\$\$([^$]+?)\$\$|\$([^\s$](?:[^$\n]*[^\s$])?)\$`)
	// mathFrac is \frac{a}{b} with no braces inside, mathSqrt \sqrt{x},
	// mathWord \text{...} and its kin, mathPower ^{...} and mathCommand
	// any other \command left.
	mathFrac    = regexp.MustCompile(`\\[dt]?frac\{([^{}]*)\}\{([^{}]*)\}`)
	mathSqrt    = regexp.MustCompile(`\\sqrt\{([^{}]*)\}`)
	mathWord    = regexp.MustCompile(`\\(?:text|mathrm|mathbf|mathit|operatorname)\{([^{}]*)\}`)
	mathPower   = regexp.MustCompile(`\^\{([^{}]*)\}`)
	mathCommand = regexp.MustCompile(`\\[A-Za-z]+`)
	mathSpaces  = regexp.MustCompile(`[ \t]{2,}`)
)

// mathSigns are the LaTeX commands a model writes in sums, by name, as the
// signs they stand for; a command not here is dropped. Whole names are
// looked up, so \left is never read as \le.
var mathSigns = map[string]string{
	"times": "×", "cdot": "·", "div": "÷", "pm": "±", "mp": "∓",
	"le": "≤", "leq": "≤", "ge": "≥", "geq": "≥", "ne": "≠", "neq": "≠",
	"approx": "≈", "infty": "∞", "to": "→", "rightarrow": "→", "Rightarrow": "⇒",
	"quad": " ", "qquad": " ",
}

// mathEscapes are the escaped signs and spaces of a formula.
var mathEscapes = strings.NewReplacer(
	`\%`, "%", `\$`, "$", `\,`, " ", `\;`, " ", `\:`, " ", `\!`, "", `\{`, "{", `\}`, "}",
)

// superscripts are the digits and signs that have a superscript form.
var superscripts = map[rune]rune{
	'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴', '5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹',
	'+': '⁺', '-': '⁻', 'n': 'ⁿ',
}

// plainMath turns the LaTeX formulas in text into plain text Telegram shows
// as meant: "$1 + 0.6675 \times 1.3548 = 1.90$" becomes
// "1 + 0.6675 × 1.3548 = 1.90". Text without one is left as it is.
func plainMath(text string) string {
	if !strings.Contains(text, "$") {
		return text
	}
	return mathSpans.ReplaceAllStringFunc(text, func(span string) string {
		m := mathSpans.FindStringSubmatch(span)
		formula := m[1] + m[2]
		if !strings.ContainsAny(formula, `\^_{=`) {
			return span
		}
		return mathToText(formula)
	})
}

// mathToText writes one formula's LaTeX as plain text.
func mathToText(formula string) string {
	for mathFrac.MatchString(formula) {
		formula = mathFrac.ReplaceAllStringFunc(formula, func(frac string) string {
			m := mathFrac.FindStringSubmatch(frac)
			return grouped(m[1]) + "/" + grouped(m[2])
		})
	}
	formula = mathSqrt.ReplaceAllString(formula, "√($1)")
	formula = mathWord.ReplaceAllString(formula, "$1")
	formula = mathEscapes.Replace(formula)
	formula = mathPower.ReplaceAllStringFunc(formula, func(power string) string {
		return superscript(mathPower.FindStringSubmatch(power)[1])
	})
	formula = superscriptCarets(formula)
	formula = mathCommand.ReplaceAllStringFunc(formula, func(command string) string {
		return mathSigns[command[1:]]
	})
	formula = strings.NewReplacer("{", "", "}", "").Replace(formula)
	return strings.TrimSpace(mathSpaces.ReplaceAllString(formula, " "))
}

// grouped is a fraction's part, in brackets when it is more than one term.
func grouped(part string) string {
	part = strings.TrimSpace(part)
	if strings.ContainsAny(part, "+-×· ") {
		return "(" + part + ")"
	}
	return part
}

// superscript writes power in superscript when every rune of it has one,
// and as ^power otherwise.
func superscript(power string) string {
	var b strings.Builder
	for _, r := range power {
		up, ok := superscripts[r]
		if !ok {
			return "^" + power
		}
		b.WriteRune(up)
	}
	return b.String()
}

// superscriptCarets writes a ^ followed by one digit, as in x^2, in
// superscript.
func superscriptCarets(text string) string {
	runes := []rune(text)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		if runes[i] == '^' && i+1 < len(runes) {
			if up, ok := superscripts[runes[i+1]]; ok {
				b.WriteRune(up)
				i++
				continue
			}
		}
		b.WriteRune(runes[i])
	}
	return b.String()
}

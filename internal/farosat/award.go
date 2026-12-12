package farosat

import (
	"image/color"
	"strconv"
	"strings"
)

// An Award is a certificate a member's farosat earns in a group, as the
// owners asked on 2026-12-12: one at 100 grams, the next at 1 000, then at
// each ten times more, every one in its own metal. Each is given once.
type Award struct {
	// Grams is how much farosat earns it.
	Grams int
	// Name is its rank, as the certificate and the message name it.
	Name string
	// Note is the certificate's line on what the rank says of its holder.
	Note string
	// light, metal and dark are its colours, palest first.
	light, metal, dark color.RGBA
}

// awards are the ranks from the first; past the last, each ten times more
// is the last again with a numeral.
var awards = []Award{
	{Name: "Bronza", Note: "Farosat uyg'ondi. Endi o'ylab gapirishni boshlasa bo'ladi.",
		light: rgb(240, 196, 150), metal: rgb(178, 112, 58), dark: rgb(104, 56, 22)},
	{Name: "Kumush", Note: "Farosat ko'zga tashlana boshladi. Atrofdagilar sezib qoldi.",
		light: rgb(240, 243, 247), metal: rgb(152, 161, 172), dark: rgb(72, 80, 92)},
	{Name: "Oltin", Note: "Farosatingiz butun guruhga yetadi. Boshqalarga ham ulashing.",
		light: rgb(255, 236, 150), metal: rgb(212, 164, 42), dark: rgb(122, 84, 8)},
	{Name: "Olmos", Note: "Bunday farosat kamdan-kam uchraydi. Olimlar sizni o'rganmoqda.",
		light: rgb(206, 244, 252), metal: rgb(66, 170, 198), dark: rgb(16, 88, 114)},
	{Name: "Afsonaviy", Note: "Farosat cho'qqisi. Bundan nariga faqat afsonalar bor.",
		light: rgb(246, 178, 226), metal: rgb(156, 52, 124), dark: rgb(82, 18, 66)},
}

// firstAward is how much farosat earns the first award.
const firstAward = 100

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

// AwardFor is the highest award grams of farosat earn; ok is false below
// the first.
func AwardFor(grams int) (award Award, ok bool) {
	if grams < firstAward {
		return Award{}, false
	}
	level, threshold := 0, firstAward
	for threshold <= grams/10 {
		threshold *= 10
		level++
	}
	if level < len(awards) {
		award = awards[level]
	} else {
		award = awards[len(awards)-1]
		award.Name += " " + roman(level-len(awards)+2)
	}
	award.Grams = threshold
	return award, true
}

// roman is n, from 1 to 3999, in Roman numerals.
func roman(n int) string {
	numerals := []struct {
		value int
		mark  string
	}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}
	var b strings.Builder
	for _, numeral := range numerals {
		for ; n >= numeral.value; n -= numeral.value {
			b.WriteString(numeral.mark)
		}
	}
	return b.String()
}

// GramsText is grams with its thousands set apart by spaces, as 10 000.
func GramsText(grams int) string {
	digits := strconv.Itoa(grams)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(d)
	}
	return b.String()
}

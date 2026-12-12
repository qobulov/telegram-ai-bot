package farosat

import (
	"bytes"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAwardFor(t *testing.T) {
	cases := []struct {
		grams int
		ok    bool
		at    int
		name  string
	}{
		{99, false, 0, ""},
		{100, true, 100, "Bronza"},
		{999, true, 100, "Bronza"},
		{1000, true, 1000, "Kumush"},
		{10000, true, 10000, "Oltin"},
		{100000, true, 100000, "Olmos"},
		{999999, true, 100000, "Olmos"},
		{1000000, true, 1000000, "Afsonaviy"},
		{10000000, true, 10000000, "Afsonaviy II"},
		{120000000, true, 100000000, "Afsonaviy III"},
	}
	for _, c := range cases {
		award, ok := AwardFor(c.grams)
		if ok != c.ok || award.Grams != c.at || award.Name != c.name {
			t.Errorf("AwardFor(%d) = %d %q %v, want %d %q %v", c.grams, award.Grams, award.Name, ok, c.at, c.name, c.ok)
		}
	}
}

func TestGramsText(t *testing.T) {
	for grams, want := range map[int]string{100: "100", 1000: "1 000", 100000: "100 000", 10000000: "10 000 000"} {
		if got := GramsText(grams); got != want {
			t.Errorf("GramsText(%d) = %q, want %q", grams, got, want)
		}
	}
}

func TestCertificate(t *testing.T) {
	out := os.Getenv("FAROSAT_CERT_DIR") // set to look at the certificates
	for _, grams := range []int{100, 1000, 10000, 100000, 1000000} {
		award, _ := AwardFor(grams)
		data, err := Certificate(award, "Azizbek 🧠 Qobulov", time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != certW || b.Dy() != certH {
			t.Fatalf("certificate is %v", b)
		}
		if out != "" {
			if err := os.WriteFile(filepath.Join(out, award.Name+".jpg"), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestPrintableDropsWhatTheFontLacks(t *testing.T) {
	fonts, err := certFonts()
	if err != nil {
		t.Fatal(err)
	}
	c := &canvas{fonts: fonts}
	face := c.face("bold", 40)
	if got := Printable(face, "  Ali 🧠  Valiyev "); got != "Ali Valiyev" {
		t.Errorf("Printable = %q", got)
	}
	if got := Printable(face, "🧠🔥"); got != "Farosat egasi" {
		t.Errorf("Printable of emoji only = %q", got)
	}
	if got := Printable(face, "𝑄𝑢𝑟𝑏𝑜𝑛𝑜𝑣 𝑆ℎ𝑒𝑟𝑥𝑜𝑛"); got != "Qurbonov Sherxon" {
		t.Errorf("Printable of styled letters = %q", got)
	}
	if got := Printable(face, "𝐀𝐥𝐢 𝕍𝕒𝕝𝕚 Ｂｅｋ"); got != "Ali Vali Bek" {
		t.Errorf("Printable of bold, double-struck and wide letters = %q", got)
	}
	if got := Printable(face, "ᴀᴢɪᴢʙᴇᴋ"); got != "AZIZBEK" {
		t.Errorf("Printable of small capitals = %q", got)
	}
	if got := Printable(face, "Алишер"); got != "Алишер" {
		t.Errorf("Printable of Cyrillic = %q", got)
	}
}

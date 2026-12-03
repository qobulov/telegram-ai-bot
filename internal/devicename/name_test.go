package devicename

import "testing"

// A stored "Brand code" resolves to the phone's marketing name; a code with
// no better name, or an unknown one, yields "" so the caller shows the code.
func TestName(t *testing.T) {
	cases := map[string]string{
		"Samsung SM-A546E":  "Galaxy A54 5G",
		"Samsung SM-A525F":  "Galaxy A52",
		"Xiaomi 24117RN76G": "Redmi Note 14",
		"Tecno TECNO KI7":   "TECNO SPARK 10 Pro",
		"Realme RMX3363":    "realme GT Master Edition",
		"iPhone":            "",
		"Vivo V2036":        "",
		"Xiaomi Redmi 8":    "",
		"":                  "",
	}
	for model, want := range cases {
		if got := Name(model); got != want {
			t.Errorf("Name(%q) = %q, want %q", model, got, want)
		}
	}
}

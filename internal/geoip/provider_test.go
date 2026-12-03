package geoip

import "testing"

func TestProvider(t *testing.T) {
	for asn, want := range map[int64]string{41202: "Beeline", 64466: "Mobiuz", 49273: "Ucell", 8193: "Uztelecom", 15169: "", 0: ""} {
		if got := Provider(asn); got != want {
			t.Errorf("Provider(%d) = %q, want %q", asn, got, want)
		}
	}
}

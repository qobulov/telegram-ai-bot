package places

import "testing"

func TestOf(t *testing.T) {
	for _, c := range []struct {
		lat, lon     float64
		city, region string
		code         string
	}{
		{41.3111, 69.2797, "Tashkent", "Toshkent shahri", "UZ"},
		{39.6542, 66.9597, "Samarkand", "Samarqand viloyati", "UZ"},
		{40.3864, 71.7864, "Fergana", "Farg'ona viloyati", "UZ"},
		{55.7558, 37.6173, "Moscow", "Moscow", "RU"},
	} {
		got, ok := Of(c.lat, c.lon)
		if !ok || got.City != c.city || got.Region != c.region || got.CountryCode != c.code {
			t.Errorf("Of(%v, %v) = %+v, %v; want %s, %s, %s", c.lat, c.lon, got, ok, c.city, c.region, c.code)
		}
	}
	if _, ok := Of(0, -30); ok {
		t.Error("the middle of the Atlantic is placed")
	}
}

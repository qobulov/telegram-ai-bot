package tgage

import "testing"

// An id inside the anchored range gives a year that grows with the id and
// stays within the dataset's span; an id below the first or above the last
// anchor gives no estimate.
func TestEstimate(t *testing.T) {
	early, ok := Estimate(100000000) // ~2015
	if !ok || early.Year() < 2014 || early.Year() > 2016 {
		t.Errorf("early id = %v, %v", early, ok)
	}
	mid, ok := Estimate(5045293264) // an exact anchor, 2022-01-13
	if !ok || mid.Year() != 2022 {
		t.Errorf("mid id = %v, %v", mid, ok)
	}
	// The year must not run backwards as the id grows.
	if later, ok := Estimate(7708562823); !ok || later.Year() < mid.Year() {
		t.Errorf("later id year %v should be >= %v", later.Year(), mid.Year())
	}
	if _, ok := Estimate(-5); ok {
		t.Error("a negative id should have no estimate")
	}
	if _, ok := Estimate(99999999999); ok {
		t.Error("an id past the last anchor should have no estimate")
	}
}

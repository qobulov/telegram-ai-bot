package cards

import (
	"encoding/json"
	"testing"
)

// An action's answer carries the page it changed, so that the app asks
// once; a page that fails leaves the answer alone.
func TestWithPageAddsThePage(t *testing.T) {
	answer := map[string]any{"won": true, "user": int64(9007199254740993)}
	got, fail := withPage(answer, failure{}, "page", func() (any, failure) { return map[string]int{"floor": 3}, failure{} })
	if fail != (failure{}) {
		t.Fatalf("fail = %+v", fail)
	}
	raw, _ := json.Marshal(got)
	if string(raw) != `{"page":{"floor":3},"user":9007199254740993,"won":true}` {
		t.Errorf("answer = %s", raw)
	}
	got, _ = withPage(answer, failure{}, "page", func() (any, failure) { return nil, errUnavailable })
	if raw, _ := json.Marshal(got); string(raw) != `{"user":9007199254740993,"won":true}` {
		t.Errorf("answer with a failed page = %s", raw)
	}
	if _, fail := withPage(nil, errBadRequest, "page", func() (any, failure) { t.Fatal("page read after a failure"); return nil, failure{} }); fail != errBadRequest {
		t.Errorf("fail = %+v", fail)
	}
}

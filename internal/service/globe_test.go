package service

import (
	"strings"
	"testing"
)

// /globus opens the globe in a private chat; in a group its button leads to
// the private chat, whose "/start globus" opens it there.
func TestGlobeOpensInAPrivateChat(t *testing.T) {
	f := newFixture()
	f.opts.GlobeURL = "https://maria.example/globe/"

	sent := f.run(textFrom(userID, "/globus"))
	if len(sent) != 1 || sent[0].text != textGlobe.uz || len(sent[0].buttons) != 1 || sent[0].buttons[0][0].WebApp == nil ||
		sent[0].buttons[0][0].WebApp.URL != f.opts.GlobeURL {
		t.Fatalf("in private: %+v", sent)
	}
	sent = f.run(inGroup(groupMessage("/globus@" + botUsername)))
	link := sent[len(sent)-1].buttons
	if len(link) != 1 || link[0][0].WebApp != nil || !strings.HasSuffix(link[0][0].URL, "?start="+globeStart) {
		t.Fatalf("in a group: %+v", sent[len(sent)-1])
	}
	sent = f.run(textFrom(userID, "/start "+globeStart))
	if last := sent[len(sent)-1]; last.text != textGlobe.uz || last.buttons[0][0].WebApp == nil {
		t.Errorf("/start globus: %+v", last)
	}
}

// Without the page /globus is not a command.
func TestGlobeWithoutAPage(t *testing.T) {
	f := newFixture()
	sent := f.run(textFrom(userID, "/globus"))
	if len(sent) != 1 || len(sent[0].buttons) != 0 {
		t.Errorf("sent = %+v", sent)
	}
}

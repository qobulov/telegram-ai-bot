package cards

import (
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteJSONCompressesLargeAnswers(t *testing.T) {
	for _, c := range []struct {
		name, accept, text string
		zipped             bool
	}{
		{"large", "gzip, br", strings.Repeat("a", gzipFrom), true},
		{"small", "gzip", "a", false},
		{"not taken", "", strings.Repeat("a", gzipFrom), false},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/cards", nil)
		r.Header.Set("Accept-Encoding", c.accept)
		w := httptest.NewRecorder()
		writeJSON(w, r, map[string]string{"text": c.text})
		if got := w.Header().Get("Content-Encoding") == "gzip"; got != c.zipped {
			t.Errorf("%s: compressed %v, want %v", c.name, got, c.zipped)
			continue
		}
		body := json.NewDecoder(w.Body)
		if c.zipped {
			z, err := gzip.NewReader(w.Body)
			if err != nil {
				t.Fatal(err)
			}
			body = json.NewDecoder(z)
		}
		var got map[string]string
		if err := body.Decode(&got); err != nil || got["text"] != c.text {
			t.Errorf("%s: decoded %d bytes, %v", c.name, len(got["text"]), err)
		}
	}
}

package serverless

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

// A request reaches its route by /api/... or by the function's own path,
// with its body, query, headers and caller, and the answer comes back whole.
func TestLambdaRoutesTheRequest(t *testing.T) {
	Routes["/api/echo"] = func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Seen", r.URL.Query().Get("q")+"|"+r.Header.Get("X-Telegram-Bot-Api-Secret-Token")+"|"+r.RemoteAddr)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(body)
	}
	t.Cleanup(func() { delete(Routes, "/api/echo") })
	for _, path := range []string{"/api/echo", "/.netlify/functions/api/echo"} {
		resp, err := Lambda(context.Background(), events.APIGatewayProxyRequest{
			HTTPMethod:            "POST",
			Path:                  path,
			QueryStringParameters: map[string]string{"q": "1"},
			Headers:               map[string]string{"x-telegram-bot-api-secret-token": "s", "x-nf-client-connection-ip": "1.2.3.4"},
			Body:                  base64.StdEncoding.EncodeToString([]byte(`{"update_id":1}`)),
			IsBase64Encoded:       true,
		})
		if err != nil || resp.StatusCode != http.StatusAccepted || resp.Body != `{"update_id":1}` || resp.MultiValueHeaders["X-Seen"][0] != "1|s|1.2.3.4" {
			t.Errorf("%s: %+v, %v", path, resp, err)
		}
	}
}

func TestLambdaUnknownPath(t *testing.T) {
	resp, _ := Lambda(context.Background(), events.APIGatewayProxyRequest{HTTPMethod: "GET", Path: "/api/nothing"})
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status %d", resp.StatusCode)
	}
}

// A body that is not text goes back base64.
func TestLambdaBinaryBody(t *testing.T) {
	resp := lambdaResponse(200, http.Header{}, []byte{0xff, 0xfe})
	if !resp.IsBase64Encoded || resp.Body != base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe}) {
		t.Errorf("%+v", resp)
	}
}

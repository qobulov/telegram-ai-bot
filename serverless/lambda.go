package serverless

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/aws/aws-lambda-go/events"
)

// netlifyPrefix is where Netlify serves the function named api; netlify.toml
// rewrites /api/* there, and either path reaches the same handler.
const netlifyPrefix = "/.netlify/functions/api"

// Lambda answers a Netlify function's request, in AWS Lambda's shape as
// Netlify gives Go functions, with the handler of its path in Routes.
func Lambda(ctx context.Context, event events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	r, err := lambdaRequest(ctx, event)
	if err != nil {
		return events.APIGatewayProxyResponse{StatusCode: http.StatusBadRequest, Body: "bad request"}, nil
	}
	handler, ok := Routes[r.URL.Path]
	if !ok {
		return events.APIGatewayProxyResponse{StatusCode: http.StatusNotFound, Body: "not found"}, nil
	}
	w := httptest.NewRecorder()
	handler(w, r)
	return lambdaResponse(w.Code, w.Header(), w.Body.Bytes()), nil
}

// lambdaPath is the route path of a request to path: /api/... as it came,
// or the function's own path given back as /api/....
func lambdaPath(path string) string {
	if rest, ok := strings.CutPrefix(path, netlifyPrefix); ok {
		return "/api" + rest
	}
	return path
}

func lambdaRequest(ctx context.Context, event events.APIGatewayProxyRequest) (*http.Request, error) {
	body := []byte(event.Body)
	if event.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(event.Body)
		if err != nil {
			return nil, err
		}
		body = decoded
	}
	query := url.Values{}
	for k, vs := range event.MultiValueQueryStringParameters {
		query[k] = vs
	}
	for k, v := range event.QueryStringParameters {
		if _, ok := query[k]; !ok {
			query.Set(k, v)
		}
	}
	target := (&url.URL{Path: lambdaPath(event.Path), RawQuery: query.Encode()}).String()
	r, err := http.NewRequestWithContext(ctx, event.HTTPMethod, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, vs := range event.MultiValueHeaders {
		for _, v := range vs {
			r.Header.Add(k, v)
		}
	}
	for k, v := range event.Headers {
		if r.Header.Get(k) == "" {
			r.Header.Set(k, v)
		}
	}
	r.Host = r.Header.Get("Host")
	r.RemoteAddr = clientIP(r.Header)
	return r, nil
}

// clientIP is the caller's address as Netlify's edge saw it.
func clientIP(h http.Header) string {
	if ip := h.Get("X-Nf-Client-Connection-Ip"); ip != "" {
		return ip
	}
	first, _, _ := strings.Cut(h.Get("X-Forwarded-For"), ",")
	return strings.TrimSpace(first)
}

// lambdaResponse gives a handler's answer back, its body base64 when it is
// not text.
func lambdaResponse(status int, header http.Header, body []byte) events.APIGatewayProxyResponse {
	resp := events.APIGatewayProxyResponse{StatusCode: status, MultiValueHeaders: map[string][]string(header.Clone())}
	if utf8.Valid(body) {
		resp.Body = string(body)
	} else {
		resp.Body = base64.StdEncoding.EncodeToString(body)
		resp.IsBase64Encoded = true
	}
	return resp
}

// Adapted from IMDbPie Go protocol tests; SPDX-License-Identifier: Apache-2.0
package liveapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	imdbpie "github.com/mhosseinab/cinego/imdbpie"
)

func testRunner(t *testing.T, handler http.HandlerFunc) (*Runner, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	cfg := imdbpie.DefaultConfig()
	cfg.BaseURL, cfg.SearchBaseURL = server.URL, server.URL
	cfg.CredentialsFile = ""
	return &Runner{config: cfg, clients: make(map[clientKey]*imdbpie.Client)}, server
}

func searchHandler(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "" || r.Header.Get("X-Amz-Security-Token") != "" {
		http.Error(w, "credentials sent to suggestion service", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/javascript")
	_, _ = io.WriteString(w, `imdb$interstellar({"d":[{"id":"tt0816692","l":"Interstellar","y":2014,"q":"feature"},{"id":"nm0000229","l":"Steven Spielberg"}]});`)
}

func TestDecodeInputRejectsMalformedRequests(t *testing.T) {
	for _, data := range []string{"", "null", "[]", `{"operation":"search_for_title","unknown":true}`, `{} {}`, `{"operation":17}`, strings.Repeat(" ", maxInputBytes+1)} {
		_, err := DecodeInput(strings.NewReader(data))
		if err == nil {
			t.Errorf("unexpectedly accepted request of length %d: %.60q", len(data), data)
		}
	}
	in, err := DecodeInput(strings.NewReader(`{"operation":"get_title","id":"tt0816692","format":"normalized","timeout_seconds":90}`))
	if err != nil || in.ID != "tt0816692" || in.Format != "normalized" || in.TimeoutSeconds != 90 {
		t.Fatalf("valid request failed: %+v %v", in, err)
	}
}

func TestHTTPAuthenticationAndExecution(t *testing.T) {
	r, _ := testRunner(t, searchHandler)
	server := httptest.NewServer(NewHandler(r, "test-secret-value", "test-version"))
	defer server.Close()
	request := func(path, token, body, contentType string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", contentType)
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	body := `{"operation":"search_for_title","query":"Interstellar"}`
	for _, token := range []string{"", "wrong-token"} {
		res := request("/v1/execute", token, body, "application/json")
		_ = res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("invalid token status %d", res.StatusCode)
		}
	}
	res := request("/v1/execute", "test-secret-value", body, "text/plain")
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("invalid content type status %d", res.StatusCode)
	}
	res = request("/v1/execute", "test-secret-value", body, "application/json; charset=utf-8")
	defer func() { _ = res.Body.Close() }()
	var result Envelope
	if err := json.NewDecoder(res.Body).Decode(&result); err != nil || res.StatusCode != 200 || !result.OK {
		t.Fatalf("HTTP execution failed: status=%d result=%+v err=%v", res.StatusCode, result, err)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("result must not be stored by intermediary caches")
	}
	health, err := server.Client().Get(server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = health.Body.Close() }()
	if health.StatusCode != 200 {
		t.Fatalf("health endpoint requires authentication: %d", health.StatusCode)
	}
}

func TestValidationDoesNotCallUpstream(t *testing.T) {
	var calls atomic.Int32
	r, _ := testRunner(t, func(w http.ResponseWriter, req *http.Request) { calls.Add(1); http.Error(w, "unexpected", 500) })
	for _, in := range []Input{
		{Request: imdbpie.Request{Operation: "shell"}},
		{Request: imdbpie.Request{Operation: "search_for_title"}, Format: "bad"},
		{Request: imdbpie.Request{Operation: "get_title"}, Locale: "../../tmp"},
		{Request: imdbpie.Request{Operation: "get_title_images"}, Format: "normalized"},
		{Request: imdbpie.Request{Operation: "search_for_title"}, TimeoutSeconds: -1},
	} {
		result := r.Execute(context.Background(), in)
		if result.OK || result.Error == nil || !IsInputError(result.Error.Code) {
			t.Errorf("expected Input rejection: %+v", result)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("invalid Input made %d upstream calls", calls.Load())
	}
}

func TestRequestTimeoutIsEnforced(t *testing.T) {
	r, _ := testRunner(t, func(w http.ResponseWriter, req *http.Request) { <-req.Context().Done() })
	start := time.Now()
	result := r.Execute(context.Background(), Input{Request: imdbpie.Request{Operation: "search_for_title", Query: "Interstellar"}, TimeoutSeconds: 1})
	if result.OK || result.Error == nil || result.Error.Code != "timeout" {
		t.Fatalf("expected timeout: %+v", result)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("request ignored deadline")
	}
}

func TestPublicListenerRequiresToken(t *testing.T) {
	for _, address := range []string{"0.0.0.0:8080", ":8080", "[::]:8080", "192.168.1.1:8080"} {
		if err := requireListenerToken(address, ""); err == nil {
			t.Errorf("public address allowed without token: %s", address)
		}
		if err := requireListenerToken(address, "secret"); err != nil {
			t.Errorf("public address rejected with token: %s: %v", address, err)
		}
	}
	for _, address := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080"} {
		if err := requireListenerToken(address, ""); err != nil {
			t.Errorf("loopback rejected: %s: %v", address, err)
		}
	}
}

func TestClientPoolIsBoundedAndConcurrent(t *testing.T) {
	r, _ := testRunner(t, searchHandler)
	var wg sync.WaitGroup
	for _, locale := range []string{"en_US", "en_GB", "de_AT", "de_DE", "fr_FR", "es_ES", "it_IT", "nl_NL", "pt_BR", "pt_PT", "ar_SA", "fa_IR", "sv_SE", "da_DK", "pl_PL", "fi_FI", "no_NO", "ja_JP", "ko_KR"} {
		wg.Add(1)
		go func(locale string) {
			defer wg.Done()
			if _, err := r.client(locale, false); err != nil {
				t.Error(err)
			}
		}(locale)
	}
	wg.Wait()
	if len(r.clients) != 16 || len(r.order) != 16 {
		t.Fatalf("client pool not bounded: %d clients, %d ordered keys", len(r.clients), len(r.order))
	}
}

func TestErrorStatusMapping(t *testing.T) {
	cases := []struct {
		err    error
		status int
	}{
		{invalid("bad Input"), 400},
		{context.DeadlineExceeded, 504},
		{&imdbpie.APIError{Code: "not_found", StatusCode: 404, Message: "missing"}, 404},
		{&imdbpie.APIError{Code: "upstream_error", StatusCode: 403, Message: "blocked"}, 502},
		{&imdbpie.APIError{Code: "invalid_response", Message: "malformed upstream JSON"}, 502},
		{&imdbpie.APIError{Code: "authentication_error", StatusCode: 404, Message: "credential endpoint unavailable"}, 502},
		{&imdbpie.APIError{Code: "upstream_error", StatusCode: 429, Message: "limited", Retryable: true}, 503},
	}
	for _, tc := range cases {
		if got := httpStatus(Failure("get_title", tc.err)); got != tc.status {
			t.Errorf("%v: status %d, want %d", tc.err, got, tc.status)
		}
	}
}

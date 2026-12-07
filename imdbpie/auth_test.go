package imdbpie

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSigV4BotocoreReference(t *testing.T) {
	// These fixed outputs were independently generated using botocore 1.44.19
	// SigV4Auth and dummy public example credentials, not this implementation.
	// The IAM example also matches AWS's published signing example.
	cases := []struct{ name, url, service, token, contentType, signature string }{
		{"iam", "https://iam.amazonaws.com/?Action=ListUsers&Version=2010-05-08", "iam", "", "application/x-www-form-urlencoded; charset=utf-8", "5d672d79c15b13162d9279b0855cfba6789a8edb4c82c400e06b5924a6f2b5d7"},
		{"mobile", "https://api.imdbws.com/template/imdb-ios-writable/tv-episodes-v2.jstl/render?end=500&region=US&season=1&start=0&tconst=tt0944947", "imdbapi", "example-session-token", "", "d75930619c84200124e6fa51e2ad35cfa594f6b4bea54f4fd3a3fd6e9f65fb24"},
		{"encoded path and repeated query", "https://api.imdbws.com/path/%E2%9C%93/a%20b?x=space%20here&x=a%2Bb&empty=", "imdbapi", "example-session-token", "", "10c4d9284c479931d981c379f5c84c00a1714c5f35c3d4667843fc6a377bf821"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", tc.url, nil)
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			req.Header.Set("User-Agent", "not-signed")
			req.Header.Set("Accept-Language", "en_US")
			creds := temporaryCredentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", SessionToken: tc.token}
			signV4(req, creds, time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC), tc.service, "us-east-1")
			if !strings.HasSuffix(req.Header.Get("Authorization"), "Signature="+tc.signature) {
				t.Fatalf("signature differs from botocore: %s", req.Header.Get("Authorization"))
			}
		})
	}
}

func coreCredentials(expiration time.Time) map[string]any {
	return map[string]any{"resource": map[string]any{"accessKeyId": "TESTACCESS", "secretAccessKey": "test-secret", "sessionToken": "test-token", "expirationTimeStamp": expiration.UTC().Format(time.RFC3339Nano)}}
}

func coreClient(t *testing.T, handler http.HandlerFunc, configure func(*Config)) (*Client, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/authentication/credentials/temporary/ios82" {
			_ = json.NewEncoder(w).Encode(coreCredentials(time.Now().Add(time.Hour)))
			return
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	cfg := DefaultConfig()
	cfg.BaseURL = server.URL
	cfg.SearchBaseURL = server.URL
	if configure != nil {
		configure(&cfg)
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return client, server
}

func TestCredentialsPersistenceRefreshAndScope(t *testing.T) {
	var requests atomic.Int64
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/authentication/credentials/temporary/ios82" {
			requests.Add(1)
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("incorrect registration request")
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["appKey"] != DefaultAppKey {
				t.Error("app key differs")
			}
			_ = json.NewEncoder(w).Encode(coreCredentials(time.Unix(clock.Load(), 0).Add(2 * time.Minute)))
			return
		}
		if !strings.Contains(r.Header.Get("Authorization"), "/imdbapi/aws4_request") || r.Header.Get("X-Amz-Security-Token") != "test-token" {
			t.Error("request missing mobile signing")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"resource": map[string]any{"chart": "ok"}})
	}))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.BaseURL = server.URL
	cfg.CredentialsFile = filepath.Join(t.TempDir(), "nested", "credentials.json")
	makeClient := func() *Client {
		c, err := NewClient(cfg)
		if err != nil {
			t.Fatal(err)
		}
		c.now = func() time.Time { return time.Unix(clock.Load(), 0) }
		return c
	}
	c := makeClient()
	if _, err := c.Call(context.Background(), Request{Operation: "get_popular_movies"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cfg.CredentialsFile)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("credential mode = %o", info.Mode().Perm())
	}
	other := makeClient()
	if _, err := other.Call(context.Background(), Request{Operation: "get_popular_movies"}); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatalf("registration calls after cache reuse: %d", requests.Load())
	}
	clock.Add(61)
	if _, err := other.Call(context.Background(), Request{Operation: "get_popular_movies"}); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Fatalf("near-expiry credential did not refresh: %d", requests.Load())
	}
	if err := other.ClearCachedCredentials(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfg.CredentialsFile); !os.IsNotExist(err) {
		t.Fatalf("cache not removed: %v", err)
	}
	if _, err := other.Call(context.Background(), Request{Operation: "get_popular_movies"}); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 3 {
		t.Fatal("clearing credentials did not force registration")
	}
	cfg.AppKey = "different-app-key"
	wrongScope := makeClient()
	if _, ok := wrongScope.readCredentials(); ok {
		t.Fatal("credentials reused for different app key")
	}
}

func TestTamperedCredentialCacheIsOnlyData(t *testing.T) {
	dir := t.TempDir()
	cached := filepath.Join(dir, "credentials.json")
	c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"resource":{}}`)) }, func(cfg *Config) { cfg.CredentialsFile = cached })
	for _, data := range []string{"not JSON", `{"version":1,"scope":"wrong","credentials":{"expirationTimeStamp":"2099-01-01T00:00:00Z"}}`, "cos\nsystem\n(S'touch should-not-exist'\ntR."} {
		if err := os.WriteFile(cached, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, ok := c.readCredentials(); ok {
			t.Fatalf("accepted tampered cache: %q", data)
		}
	}
	if err := os.Remove(cached); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, cached); err != nil {
		t.Skip("symlinks unsupported")
	}
	if _, ok := c.readCredentials(); ok {
		t.Fatal("accepted symlink credential cache")
	}
	if err := c.writeCredentials(temporaryCredentials{AccessKeyID: "A", SecretAccessKey: "B", SessionToken: "C", ExpirationTimeStamp: time.Now().Add(time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(target)
	if string(content) != "{}" {
		t.Fatal("credential write followed a symlink")
	}
	info, _ := os.Lstat(cached)
	if !info.Mode().IsRegular() {
		t.Fatal("credential write did not atomically replace symlink")
	}
}

func TestConcurrentCallsShareCredentialRegistration(t *testing.T) {
	var registrations atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			registrations.Add(1)
			_ = json.NewEncoder(w).Encode(coreCredentials(time.Now().Add(time.Hour)))
			return
		}
		_, _ = w.Write([]byte(`{"resource":{"items":[]}}`))
	}))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.BaseURL = server.URL
	c, _ := NewClient(cfg)
	var wg sync.WaitGroup
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Call(context.Background(), Request{Operation: "get_popular_movies"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if registrations.Load() != 1 {
		t.Fatalf("registrations=%d", registrations.Load())
	}
}

func TestCredentialRefreshWaitHonorsContext(t *testing.T) {
	c, _ := NewClient(DefaultConfig())
	<-c.authGate
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := c.getCredentials(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("credential wait: %v", err)
	}
	if _, err := c.Call(ctx, Request{Operation: "clear_cached_credentials"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("clear wait: %v", err)
	}
	c.authGate <- struct{}{}
}

func TestAuthenticationFailuresAreTyped(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{{"forbidden", "secret upstream body", 403}, {"malformed", "not json", 200}, {"missing", "{}", 200}, {"expired", `{"resource":{"accessKeyId":"A","secretAccessKey":"B","sessionToken":"C","expirationTimeStamp":"2000-01-01T00:00:00Z"}}`, 200}} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer s.Close()
			cfg := DefaultConfig()
			cfg.BaseURL = s.URL
			c, _ := NewClient(cfg)
			_, err := c.Call(context.Background(), Request{Operation: "get_popular_movies"})
			var api *APIError
			if !errors.As(err, &api) || api.Code != "authentication_error" {
				t.Fatalf("unexpected error: %v", err)
			}
			if strings.Contains(err.Error(), "secret upstream body") {
				t.Fatal("leaked upstream authentication body")
			}
		})
	}
}

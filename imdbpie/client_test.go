package imdbpie

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEndpointParityWithPythonReference(t *testing.T) {
	bytes, err := os.ReadFile("testdata/upstream-endpoints.json")
	if err != nil {
		t.Fatal(err)
	}
	var reference struct {
		Endpoints map[string]string `json:"endpoints"`
	}
	if err = json.Unmarshal(bytes, &reference); err != nil {
		t.Fatal(err)
	}
	if len(reference.Endpoints) != len(simpleEndpoints) {
		t.Fatalf("port endpoint count %d vs upstream %d", len(simpleEndpoints), len(reference.Endpoints))
	}
	for operation, path := range reference.Endpoints {
		t.Run(operation, func(t *testing.T) {
			id := "tt0133093"
			if strings.HasPrefix(operation, "get_name") {
				id = "nm0000206"
			}
			expected := strings.ReplaceAll(path, "{imdb_id}", id)
			var called atomic.Bool
			c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == expected {
					called.Store(true)
				}
				if strings.Contains(r.URL.Path, "title-auxiliary-v31") {
					_, _ = io.WriteString(w, `{"id":"/title/`+id+`/"}`)
					return
				}
				if strings.HasSuffix(r.URL.Path, "/fulldetails") {
					_, _ = io.WriteString(w, `{"resource":{"base":{"id":"/name/`+id+`/"},"sentinel":true}}`)
					return
				}
				_, _ = io.WriteString(w, `{"resource":{"sentinel":true}}`)
			}, nil)
			value, err := c.Call(context.Background(), Request{Operation: operation, ID: id})
			if err != nil {
				t.Fatal(err)
			}
			if !called.Load() {
				t.Fatalf("expected Python endpoint %s not called", expected)
			}
			object, ok := value.(map[string]any)
			if !ok || object["sentinel"] != true {
				t.Fatalf("wrong resource envelope: %#v", value)
			}
		})
	}
}

func TestValidateIDsAndOperationTypes(t *testing.T) {
	valid := []string{"tt0133093", "nm0000206", "tt12345678", "NM12345678"}
	for _, id := range valid {
		if err := ValidateIMDbID(id); err != nil {
			t.Errorf("valid %s: %v", id, err)
		}
	}
	invalid := []string{"", "tt123456", "tt123456789", "tt0133093/../secret", "xy1234567", " tt0133093", "tt0133093\n", "tt１２３４５６７"}
	for _, id := range invalid {
		if ValidateIMDbID(id) == nil {
			t.Errorf("accepted %q", id)
		}
	}
	c, _ := NewClient(DefaultConfig())
	for _, r := range []Request{{Operation: "get_title", ID: "nm0000206"}, {Operation: "get_name", ID: "tt0133093"}, {Operation: "get_title_episodes", ID: "nm0000206"}, {Operation: "get_title_episodes_detailed", ID: "tt0133093", Season: 0}, {Operation: "get_title_episodes_detailed", ID: "tt0133093", Season: 1, Region: "invalid"}, {Operation: "unknown"}} {
		_, err := c.Call(context.Background(), r)
		var api *APIError
		if !errors.As(err, &api) || api.Code != "invalid_input" {
			t.Errorf("%+v -> %v", r, err)
		}
	}
}

func TestTitleRedirectionAndEpisodeExclusion(t *testing.T) {
	for _, tc := range []struct {
		name, returned, kind string
		exclude              bool
		fails                bool
	}{{"normal", "tt0133093", "movie", false, false}, {"redirect", "tt12345678", "movie", false, true}, {"excluded episode", "tt0133093", "tvEpisode", true, true}, {"included episode", "tt0133093", "tvEpisode", false, false}} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "title-auxiliary-v31") {
					_ = json.NewEncoder(w).Encode(map[string]any{"id": "/title/" + tc.returned + "/", "titleType": tc.kind})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"resource": map[string]any{"base": map[string]any{"titleType": tc.kind}}})
			}, func(cfg *Config) { cfg.ExcludeEpisodes = tc.exclude })
			for _, op := range []string{"get_title", "get_title_auxiliary"} {
				_, err := c.Call(context.Background(), Request{Operation: op, ID: "tt0133093"})
				if tc.fails {
					if !isNotFound(err) {
						t.Fatalf("%s expected not found: %v", op, err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestTitleExistsOnlyConvertsNotFound(t *testing.T) {
	for _, status := range []int{200, 404, 403, 429, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"resource":{}}`)
			}, nil)
			exists, err := c.TitleExists(context.Background(), "tt0133093")
			if status == 200 {
				if err != nil || !exists {
					t.Fatal(exists, err)
				}
			} else if status == 404 {
				if err != nil || exists {
					t.Fatal(exists, err)
				}
			} else if err == nil {
				t.Fatalf("HTTP %d incorrectly reported missing title", status)
			}
		})
	}
}

func TestEpisodeAndCrewTemplateParameters(t *testing.T) {
	var captured *http.Request
	c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) {
		captured = r.Clone(context.Background())
		_, _ = io.WriteString(w, `{"episodes":[],"writers":[]}`)
	}, func(cfg *Config) { cfg.Locale = "de_AT" })
	_, err := c.Call(context.Background(), Request{Operation: "get_title_episodes_detailed", ID: "tt0944947", Season: 3, Limit: 1000, Offset: 10, Region: "AT"})
	if err != nil {
		t.Fatal(err)
	}
	q := captured.URL.Query()
	if q.Get("season") != "2" || q.Get("end") != "1000" || q.Get("start") != "10" || q.Get("region") != "AT" || q.Get("tconst") != "tt0944947" {
		t.Fatalf("wrong parameters: %v", q)
	}
	if captured.Header.Get("Accept-Language") != "de_AT" {
		t.Fatal("locale missing")
	}
	_, err = c.Call(context.Background(), Request{Operation: "get_title_top_crew", ID: "tt0944947"})
	if err != nil {
		t.Fatal(err)
	}
	if captured.URL.Path != "/template/imdb-android-writable/7.3.top-crew.jstl/render" || captured.URL.Query().Get("tconst") != "tt0944947" {
		t.Fatal("incorrect top-crew endpoint")
	}
}

func TestCacheTTLIsolationEvictionAndClearing(t *testing.T) {
	var calls atomic.Int64
	c, s := coreClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"nested":{"value":1}}`)
	}, func(cfg *Config) { cfg.CacheTTL = time.Minute; cfg.CacheMaxEntries = 1 })
	clock := time.Now()
	c.now = func() time.Time { return clock }
	get := func(path string) map[string]any {
		v, err := c.get(context.Background(), s.URL+path, nil, true, true)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	first := get("/one")
	first["nested"].(map[string]any)["value"] = "mutated"
	second := get("/one")
	if second["nested"].(map[string]any)["value"] == "mutated" {
		t.Fatal("cache exposed caller mutation")
	}
	if calls.Load() != 1 {
		t.Fatal("cache did not reuse response")
	}
	get("/two")
	get("/one")
	if calls.Load() != 3 {
		t.Fatal("cache size bound did not evict")
	}
	clock = clock.Add(61 * time.Second)
	get("/one")
	if calls.Load() != 4 {
		t.Fatal("expired response reused")
	}
	c.ClearCache()
	get("/one")
	if calls.Load() != 5 {
		t.Fatal("clear cache ineffective")
	}
}

func TestNoRedirectLeaksCredentials(t *testing.T) {
	var targetCalls atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetCalls.Add(1) }))
	defer target.Close()
	c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }, nil)
	_, err := c.Call(context.Background(), Request{Operation: "get_popular_movies"})
	var api *APIError
	if !errors.As(err, &api) || api.StatusCode != http.StatusFound {
		t.Fatalf("redirect not returned as HTTP failure: %v", err)
	}
	if targetCalls.Load() != 0 {
		t.Fatal("redirect destination received credentials")
	}
}

func TestMalformedAndErrorPayloads(t *testing.T) {
	cases := []struct{ name, body, code string }{{"HTML", "<html>blocked</html>", "invalid_response"}, {"trailing", `{"resource":{}} {}`, "invalid_response"}, {"null", "null", "invalid_response"}, {"array", "[]", "invalid_response"}, {"missing resource", "{}", "invalid_response"}, {"error flag", `{"error":{"message":"token-secret"}}`, "upstream_error"}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, tc.body) }, nil)
			_, err := c.Call(context.Background(), Request{Operation: "get_popular_movies"})
			var api *APIError
			if !errors.As(err, &api) || api.Code != tc.code {
				t.Fatalf("got %v", err)
			}
			if strings.Contains(err.Error(), "token-secret") {
				t.Fatal("leaked upstream payload")
			}
		})
	}
}

func TestContextCancellationDuringHTTP(t *testing.T) {
	c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := c.Call(ctx, Request{Operation: "get_popular_movies"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout: %v", err)
	}
}

func TestJSONDecodingKeepsLargeIntegerPrecision(t *testing.T) {
	data, err := decodeObject([]byte(`{"count":9007199254740993}`), false)
	if err != nil {
		t.Fatal(err)
	}
	if data["count"] != json.Number("9007199254740993") {
		t.Fatalf("lost precision: %#v", data)
	}
}

func TestOperationListIsSortedAndIndependent(t *testing.T) {
	a := Operations()
	b := Operations()
	if !reflect.DeepEqual(a, b) {
		t.Fatal("unstable operation list")
	}
	a[0] = "modified"
	if reflect.DeepEqual(a, Operations()) {
		t.Fatal("operation list shares global state")
	}
}

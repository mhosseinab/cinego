package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mhosseinab/cinego/internal/store"
)

const fixtures = "../../testdata/fixtures"

func newServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "imdb.db")
	if _, err := store.Import(context.Background(), store.ImportOptions{Dir: fixtures, DBPath: p}); err != nil {
		t.Fatal(err)
	}
	live, err := store.OpenLive(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(live, slog.New(slog.DiscardHandler)))
	t.Cleanup(func() { srv.Close(); _ = live.Close() })
	return srv, p
}

func get(t *testing.T, url string) (int, map[string]any, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: non-JSON body %q", url, b)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("%s: content-type %q", url, ct)
	}
	return resp.StatusCode, m, string(b)
}

func TestRoutes(t *testing.T) {
	srv, _ := newServer(t)
	cases := []struct {
		path string
		code int
		has  string
	}{
		{"/titles/tt0133093", 200, `"rating":8.7`},
		{"/titles/tt0133093", 200, `"votes":2100000`},
		{"/titles/tt0133093", 200, `"alternateTitles":[`},
		{"/titles/tt0133093", 200, `"principals":[{"id":"nm0000206","name":"Keanu Reeves","category":"actor"`},
		{"/titles/tt1832382", 200, `"originalTitle":"جدایی نادر از سیمین"`},
		{"/titles/tt9999999", 404, `"error"`},
		{"/titles/tt12345678901", 400, `"error"`},
		{"/titles/tt123", 400, `"error"`},
		{"/titles/nm0000206", 400, `"error"`},
		{"/titles/tt0133093x", 400, `"error"`},
		{"/names/nm0000206", 200, `"name":"Keanu Reeves"`},
		{"/names/nm0000001", 404, `"error"`},
		{"/names/tt0133093", 400, `"error"`},
		{"/search/titles?q=the+matrix&limit=1", 200, `"results":[{"id":"tt0133093"`},
		{"/search/titles?q=matrix&year=1993", 200, `"id":"tt0106062"`},
		{"/search/titles?q=mis%C3%A9rables&kind=tvSeries", 200, `"id":"tt5555555"`},
		{"/search/titles?q=matrix&kind=tvSeries", 200, `"results":[]`},
		{"/search/titles?q=%D8%AC%D8%AF%D8%A7%DB%8C%DB%8C", 200, `"id":"tt1832382"`},
		{"/search/titles", 400, `q is required`},
		{"/search/titles?q=x&year=abc", 400, `year`},
		{"/search/titles?q=x&limit=0", 400, `limit`},
		{"/search/titles?q=x&limit=101", 400, `limit`},
		{"/search/names?q=keanu", 200, `"id":"nm0000206"`},
		{"/search/names", 400, `q is required`},
		{"/healthz", 200, `"title.basics":11`},
		{"/healthz", 200, `"license":"IMDb data is for personal and non-commercial use only`},
		{"/nope", 404, `"error"`},
	}
	for _, c := range cases {
		code, _, body := get(t, srv.URL+c.path)
		if code != c.code || !strings.Contains(body, c.has) {
			t.Errorf("GET %s = %d %s; want %d containing %s", c.path, code, body, c.code, c.has)
		}
	}
	resp, err := http.Post(srv.URL+"/titles/tt0133093", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotFound {
		t.Errorf("POST: %d", resp.StatusCode)
	}
}

func TestTitleOmitsAbsent(t *testing.T) {
	srv, _ := newServer(t)
	_, m, body := get(t, srv.URL+"/titles/tt0000002")
	for _, k := range []string{"endYear", "runtimeMinutes", "genres", "rating", "votes", "isAdult", "principals"} {
		if _, ok := m[k]; ok {
			t.Errorf("%s must be omitted: %s", k, body)
		}
	}
	if strings.Contains(body, `""`) || strings.Contains(body, `:0`) {
		t.Errorf("empty values leaked: %s", body)
	}
	_, h, _ := get(t, srv.URL+"/healthz")
	if h["importedAt"] == "" {
		t.Error("importedAt")
	}
}

// Readers hammering the server during refreshes always get complete answers.
func TestServerDuringSwap(t *testing.T) {
	srv, p := newServer(t)
	var stop atomic.Bool
	var bad, n atomic.Int64
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stop.Load() {
				resp, err := http.Get(srv.URL + "/titles/tt0133093")
				n.Add(1)
				if err != nil {
					bad.Add(1)
					continue
				}
				var tt store.Title
				err = json.NewDecoder(resp.Body).Decode(&tt)
				_ = resp.Body.Close()
				if err != nil || resp.StatusCode != 200 || tt.Rating == nil || len(tt.Principals) != 4 || len(tt.AlternateTitles) != 5 {
					bad.Add(1)
				}
			}
		}()
	}
	for range 3 {
		if _, err := store.Import(context.Background(), store.ImportOptions{Dir: fixtures, DBPath: p}); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(50 * time.Millisecond)
	stop.Store(true)
	wg.Wait()
	if bad.Load() != 0 || n.Load() == 0 {
		t.Fatalf("%d of %d requests failed during swap", bad.Load(), n.Load())
	}
}

func TestServerNeverWrites(t *testing.T) {
	srv, p := newServer(t)
	before, _ := os.Stat(p)
	for _, u := range []string{"/titles/tt0133093", "/search/titles?q=matrix", "/healthz"} {
		get(t, srv.URL+u)
	}
	after, _ := os.Stat(p)
	if !after.ModTime().Equal(before.ModTime()) || after.Size() != before.Size() {
		t.Fatal("database file changed while serving")
	}
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("server created files: %v", ents)
	}
}

func TestRunGracefulShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, addr, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{}") }), slog.New(slog.DiscardHandler))
	}()
	for i := 0; ; i++ {
		if resp, err := http.Get("http://" + addr); err == nil {
			_ = resp.Body.Close()
			break
		}
		if i > 100 {
			t.Fatal("server did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no shutdown")
	}
}

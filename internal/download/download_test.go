package download

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeIMDb struct {
	mu      sync.Mutex
	content []byte
	etag    string
	mod     time.Time
	ranges  []string
	codes   []int
	noCond  bool // ignore conditional headers, like a misbehaving cache
}

func (f *fakeIMDb) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	content, etag, mod := f.content, f.etag, f.mod
	f.ranges = append(f.ranges, r.Header.Get("Range"))
	f.mu.Unlock()
	if f.noCond {
		r.Header.Del("If-None-Match")
		r.Header.Del("If-Modified-Since")
	}
	w.Header().Set("ETag", etag)
	rec := &codeRecorder{ResponseWriter: w, code: 200}
	http.ServeContent(rec, r, "x.tsv.gz", mod, bytes.NewReader(content))
	f.mu.Lock()
	f.codes = append(f.codes, rec.code)
	f.mu.Unlock()
}

type codeRecorder struct {
	http.ResponseWriter
	code int
}

func (c *codeRecorder) WriteHeader(code int) { c.code = code; c.ResponseWriter.WriteHeader(code) }

func setup(t *testing.T) (*fakeIMDb, *Client) {
	f := &fakeIMDb{content: bytes.Repeat([]byte("0123456789"), 1000), etag: `"v1"`, mod: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, &Client{BaseURL: srv.URL, Dir: t.TempDir(), HTTP: srv.Client()}
}

func TestFetchSkipsUnchanged(t *testing.T) {
	f, c := setup(t)
	ctx := context.Background()
	r, err := c.Fetch(ctx, "title.ratings.tsv.gz")
	if err != nil || !r.Changed || r.Bytes != 10000 {
		t.Fatalf("first: %+v %v", r, err)
	}
	got, _ := os.ReadFile(filepath.Join(c.Dir, "title.ratings.tsv.gz"))
	if !bytes.Equal(got, f.content) {
		t.Fatal("content mismatch")
	}
	r, err = c.Fetch(ctx, "title.ratings.tsv.gz")
	if err != nil || r.Changed || r.Bytes != 0 {
		t.Fatalf("second: %+v %v", r, err)
	}
	if f.codes[1] != http.StatusNotModified {
		t.Fatalf("want 304, got %v", f.codes)
	}
	// A server that ignores conditionals but reports the same ETag: still skipped.
	f.noCond = true
	if r, err = c.Fetch(ctx, "title.ratings.tsv.gz"); err != nil || r.Changed {
		t.Fatalf("noCond: %+v %v", r, err)
	}
	f.noCond = false
	// New version upstream: downloaded again.
	f.mu.Lock()
	f.content, f.etag, f.mod = []byte("new"), `"v2"`, f.mod.Add(time.Hour)
	f.mu.Unlock()
	if r, err = c.Fetch(ctx, "title.ratings.tsv.gz"); err != nil || !r.Changed {
		t.Fatalf("changed: %+v %v", r, err)
	}
	got, _ = os.ReadFile(filepath.Join(c.Dir, "title.ratings.tsv.gz"))
	if string(got) != "new" {
		t.Fatalf("got %q", got)
	}
	assertNoPartials(t, c.Dir)
}

func TestFetchResumes(t *testing.T) {
	f, c := setup(t)
	part := filepath.Join(c.Dir, "title.akas.tsv.gz.part")
	if err := os.WriteFile(part, f.content[:4000], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(part+".meta.json", Validators{ETag: `"v1"`, Size: 10000}); err != nil {
		t.Fatal(err)
	}
	// Nothing is visible under the final name while partial.
	if _, err := os.Stat(filepath.Join(c.Dir, "title.akas.tsv.gz")); !os.IsNotExist(err) {
		t.Fatal("final file must not exist yet")
	}
	r, err := c.Fetch(context.Background(), "title.akas.tsv.gz")
	if err != nil || !r.Changed || !r.Resumed || r.Bytes != 6000 {
		t.Fatalf("resume: %+v %v", r, err)
	}
	if f.ranges[0] != "bytes=4000-" {
		t.Fatalf("range header %q", f.ranges[0])
	}
	got, _ := os.ReadFile(filepath.Join(c.Dir, "title.akas.tsv.gz"))
	if !bytes.Equal(got, f.content) {
		t.Fatal("resumed content mismatch")
	}
	assertNoPartials(t, c.Dir)
}

func TestFetchRestartsWhenPartialIsStale(t *testing.T) {
	f, c := setup(t)
	part := filepath.Join(c.Dir, "title.akas.tsv.gz.part")
	_ = os.WriteFile(part, []byte("garbage-from-old-version"), 0o644)
	_ = writeJSON(part+".meta.json", Validators{ETag: `"v0"`})
	r, err := c.Fetch(context.Background(), "title.akas.tsv.gz")
	if err != nil || !r.Changed || r.Resumed {
		t.Fatalf("%+v %v", r, err)
	}
	got, _ := os.ReadFile(filepath.Join(c.Dir, "title.akas.tsv.gz"))
	if !bytes.Equal(got, f.content) {
		t.Fatal("content mismatch")
	}
}

func TestFetchErrorKeepsOldFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "title.crew.tsv.gz"), []byte("old"), 0o644)
	c := &Client{BaseURL: srv.URL, Dir: dir, HTTP: srv.Client()}
	if _, err := c.Fetch(context.Background(), "title.crew.tsv.gz"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("want error, got %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "title.crew.tsv.gz"))
	if string(got) != "old" {
		t.Fatal("old file must survive")
	}
}

func assertNoPartials(t *testing.T, dir string) {
	t.Helper()
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.Contains(e.Name(), ".part") || strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("leftover %s", e.Name())
		}
	}
}

func TestParseContentRange(t *testing.T) {
	s, tot, err := parseContentRange("bytes 100-199/200")
	if err != nil || s != 100 || tot != 200 {
		t.Fatal(s, tot, err)
	}
	if _, _, err := parseContentRange("items 1-2/3"); err == nil {
		t.Fatal("want error")
	}
}

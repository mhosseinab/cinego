package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mhosseinab/cinego/internal/store"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newRoot()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return out.String(), err
}

// fixtureServer serves testdata/fixtures like datasets.imdbws.com and counts
// full-body responses.
func fixtureServer(t *testing.T) (*httptest.Server, *atomic.Int64) {
	var bodies atomic.Int64
	fs := http.FileServer(http.Dir("../../testdata/fixtures"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fi, err := os.Stat(filepath.Join("../../testdata/fixtures", filepath.Base(r.URL.Path)))
		if err == nil {
			w.Header().Set("ETag", fmt.Sprintf(`"%d-%d"`, fi.ModTime().UnixNano(), fi.Size()))
		}
		rec := &code{ResponseWriter: w, c: 200}
		fs.ServeHTTP(rec, r)
		if rec.c == 200 {
			bodies.Add(1)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies
}

type code struct {
	http.ResponseWriter
	c int
}

func (c *code) WriteHeader(n int) { c.c = n; c.ResponseWriter.WriteHeader(n) }

func TestRefreshGetSearch(t *testing.T) {
	srv, bodies := fixtureServer(t)
	tmp := t.TempDir()
	dir, db := filepath.Join(tmp, "data"), "sqlite://"+filepath.Join(tmp, "imdb.db")

	out, err := run(t, "refresh", "--dir", dir, "--db", db, "--base-url", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "title.basics                 11 rows") || bodies.Load() != 7 {
		t.Fatalf("refresh output:\n%s (bodies=%d)", out, bodies.Load())
	}
	out, err = run(t, "refresh", "--dir", dir, "--db", db, "--base-url", srv.URL)
	if err != nil || !strings.Contains(out, "import skipped") || bodies.Load() != 7 {
		t.Fatalf("second refresh must skip unchanged files:\n%s %v bodies=%d", out, err, bodies.Load())
	}

	out, err = run(t, "get", "title", "tt0133093", "--db", db, "--format", "json")
	if err != nil {
		t.Fatal(err)
	}
	var tt store.Title
	if err := json.Unmarshal([]byte(out), &tt); err != nil || *tt.Rating != 8.7 || tt.Votes != 2100000 {
		t.Fatalf("get title json: %v\n%s", err, out)
	}
	out, err = run(t, "get", "title", "tt0133093", "--db", db)
	if err != nil || !strings.Contains(out, "Rating:     8.7/10 (2100000 votes)") {
		t.Fatalf("text: %v\n%s", err, out)
	}
	out, err = run(t, "get", "name", "nm0000206", "--db", db, "--format", "json")
	if err != nil || !strings.Contains(out, `"name": "Keanu Reeves"`) {
		t.Fatalf("get name: %v\n%s", err, out)
	}
	out, err = run(t, "search", "title", "the matrix", "--db", db, "--year", "1999", "--kind", "movie", "--limit", "5")
	if err != nil || !strings.HasPrefix(out, "tt0133093") || strings.Count(out, "\n") != 1 {
		t.Fatalf("search title: %v\n%s", err, out)
	}
	out, err = run(t, "search", "name", "keanu reeves", "--db", db, "--limit", "5", "--format", "json")
	if err != nil || !strings.Contains(out, `"id": "nm0000206"`) {
		t.Fatalf("search name: %v\n%s", err, out)
	}
	if _, err := run(t, "import", "--dir", dir, "--db", db, "--sqlite-cache", "0"); err == nil {
		t.Fatal("--sqlite-cache 0 must fail")
	}
	out, err = run(t, "import", "--dir", dir, "--db", db, "--only", "ratings", "--sqlite-cache", "8")
	if err != nil || !strings.Contains(out, "kept from previous database") {
		t.Fatalf("import --only: %v\n%s", err, out)
	}
	if _, err := run(t, "get", "title", "tt7654321", "--db", db); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown id: %v", err)
	}
	if _, err := run(t, "get", "title", "tt0133093", "--db", "postgres://x/y"); err == nil {
		t.Fatal("postgres must be rejected")
	}
}

func TestHelpShowsLicence(t *testing.T) {
	out, err := run(t, "--help")
	if err != nil || !strings.Contains(out, "personal and non-commercial use only") {
		t.Fatalf("%v\n%s", err, out)
	}
	out, _ = run(t, "serve", "--help")
	if !strings.Contains(out, "non-commercial") {
		t.Fatal("subcommand help must show the licence too")
	}
}

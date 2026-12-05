package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

const fixtures = "../../testdata/fixtures"

func importFixtures(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "imdb.db")
	if _, err := Import(context.Background(), ImportOptions{Dir: fixtures, DBPath: p, BatchRows: 3}); err != nil {
		t.Fatal(err)
	}
	return p
}

func open(t *testing.T, p string) *DB {
	t.Helper()
	db, err := OpenReadOnly(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func golden(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	p := filepath.Join("../../testdata/golden", name+".json")
	if *update {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/store -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s mismatch\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func TestImportCounts(t *testing.T) {
	p := filepath.Join(t.TempDir(), "imdb.db")
	reps, err := Import(context.Background(), ImportOptions{Dir: fixtures, DBPath: p, BatchRows: 2})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{
		"title.basics": 11, "title.akas": 9, "title.ratings": 8, "title.episode": 3,
		"title.crew": 4, "title.principals": 7, "name.basics": 9,
	}
	if len(reps) != len(want) {
		t.Fatalf("reports: %+v", reps)
	}
	for _, r := range reps {
		if r.Rows != want[r.File] || r.Skipped != 0 {
			t.Errorf("%s: rows=%d skipped=%d, want %d", r.File, r.Rows, r.Skipped, want[r.File])
		}
	}
	h, err := open(t, p).Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for f, n := range want {
		if h.Files[f] != n {
			t.Errorf("health %s = %d, want %d", f, h.Files[f], n)
		}
	}
	if h.ImportedAt == "" || h.License == "" {
		t.Errorf("health: %+v", h)
	}
	// No leftover temp files next to the database.
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Errorf("leftover files: %v", ents)
	}
}

func TestImportValues(t *testing.T) {
	db := open(t, importFixtures(t))
	ctx := context.Background()
	m, err := db.GetTitle(ctx, "tt0133093")
	if err != nil {
		t.Fatal(err)
	}
	if m.Rating == nil || *m.Rating != 8.7 || m.Votes != 2100000 || m.RuntimeMinutes != 136 || m.StartYear != 1999 {
		t.Errorf("matrix: %+v", m)
	}
	if len(m.Genres) != 2 || m.Genres[1] != "Sci-Fi" || len(m.Directors) != 2 || len(m.Writers) != 2 {
		t.Errorf("lists: %+v", m)
	}
	if m.Principals[3].Job != "written by" || m.Principals[0].Characters[0] != "Neo" || m.Principals[0].Name != "Keanu Reeves" {
		t.Errorf("principals: %+v", m.Principals)
	}
	if m.EndYear != 0 || m.EpisodeOf != nil {
		t.Errorf(`\N endYear must be absent: %+v`, m)
	}
	c, err := db.GetTitle(ctx, "tt0000002")
	if err != nil {
		t.Fatal(err)
	}
	if c.RuntimeMinutes != 0 || c.Genres != nil || c.Rating != nil || c.Directors != nil {
		t.Errorf(`\N values must be absent: %+v`, c)
	}
	q, err := db.GetTitle(ctx, "tt5555558")
	if err != nil {
		t.Fatal(err)
	}
	if q.PrimaryTitle != `Spécial "Noël"` || q.EpisodeOf == nil || q.EpisodeOf.Season != nil {
		t.Errorf("episode: %+v %+v", q, q.EpisodeOf)
	}
	s, _ := db.GetTitle(ctx, "tt5555555")
	if s.EpisodeCount != 3 || s.EndYear != 2019 {
		t.Errorf("series: %+v", s)
	}
	if _, err := db.GetTitle(ctx, "tt9999999"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
}

func TestGolden(t *testing.T) {
	db := open(t, importFixtures(t))
	ctx := context.Background()
	for _, id := range []string{"tt0133093", "tt1832382", "tt5555555", "tt5555556", "tt0000002"} {
		v, err := db.GetTitle(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		golden(t, "title_"+id, v)
	}
	for _, id := range []string{"nm0000206", "nm1185596", "nm9999999"} {
		v, err := db.GetName(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		golden(t, "name_"+id, v)
	}
	searches := map[string]TitleQuery{
		"matrix":          {Q: "matrix"},
		"the_matrix":      {Q: "the matrix", Limit: 5},
		"matrix_1999":     {Q: "MATRIX", Year: 1999},
		"miserables":      {Q: "les miserables", Kind: "tvSeries"},
		"persian":         {Q: "جدایی"},
		"persian_variant": {Q: "جدايي نادر"},
		"arabic_harakat":  {Q: "الرِّسالة"},
		"french_aka":      {Q: "une séparation"},
		"prefix":          {Q: "reload"},
		"none":            {Q: "zzzz"},
		"punctuation":     {Q: `"*()`},
	}
	for name, q := range searches {
		v, err := db.SearchTitles(ctx, q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		golden(t, "search_title_"+name, v)
	}
	v, err := db.SearchNames(ctx, "keanu reeves", 5)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "search_name_keanu", v)
	if len(v) != 2 || v[0].ID != "nm0000206" || !v[0].ExactMatch {
		t.Errorf("name ranking: %+v", v)
	}
	v, err = db.SearchNames(ctx, "ليلا", 5)
	if err != nil || len(v) != 1 {
		t.Errorf("persian name with arabic yeh: %+v %v", v, err)
	}
}

func TestSearchRanking(t *testing.T) {
	db := open(t, importFixtures(t))
	hits, err := db.SearchTitles(context.Background(), TitleQuery{Q: "matrix"})
	if err != nil {
		t.Fatal(err)
	}
	// Exact matches ("Matrix" 1993 primary, "Matrix" French aka of 1999) first,
	// by votes; then the rest by votes.
	want := []string{"tt0133093", "tt0106062", "tt0234215"}
	if len(hits) != len(want) {
		t.Fatalf("hits: %+v", hits)
	}
	for i, w := range want {
		if hits[i].ID != w {
			t.Errorf("hit %d = %s, want %s", i, hits[i].ID, w)
		}
	}
}

func TestImportOnlyKeepsOtherTables(t *testing.T) {
	ctx := context.Background()
	p := importFixtures(t)
	// Re-import only ratings, from a dir holding a changed ratings file.
	dir := t.TempDir()
	writeGz(t, filepath.Join(dir, "title.ratings.tsv.gz"), "tconst\taverageRating\tnumVotes\ntt0133093\t9.1\t3000000\n")
	reps, err := Import(ctx, ImportOptions{Dir: dir, DBPath: p, Only: []string{"ratings"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(reps) != 7 {
		t.Fatalf("reports: %+v", reps)
	}
	db := open(t, p)
	m, err := db.GetTitle(ctx, "tt0133093")
	if err != nil {
		t.Fatal(err)
	}
	if *m.Rating != 9.1 || m.Votes != 3000000 || len(m.Principals) != 4 {
		t.Errorf("after --only ratings: %+v", m)
	}
	h, _ := db.Health(ctx)
	if h.Files["title.ratings"] != 1 || h.Files["title.basics"] != 11 {
		t.Errorf("counts: %+v", h.Files)
	}
	if hits, _ := db.SearchTitles(ctx, TitleQuery{Q: "separation"}); len(hits) != 1 {
		t.Errorf("search index rebuilt: %+v", hits)
	}
	if hits, _ := db.SearchTitles(ctx, TitleQuery{Q: "ماتریکس"}); len(hits) != 1 {
		t.Errorf("aka search text carried over: %+v", hits)
	}
	if hits, _ := db.SearchNames(ctx, "keanu reeves", 5); len(hits) != 2 || !hits[0].ExactMatch {
		t.Errorf("name search carried over: %+v", hits)
	}
}

func TestImportErrors(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "x.db")
	if _, err := Import(ctx, ImportOptions{Dir: t.TempDir(), DBPath: p}); err == nil {
		t.Error("missing files must fail")
	}
	if _, err := Import(ctx, ImportOptions{Dir: fixtures, DBPath: p, Only: []string{"bogus"}}); err == nil {
		t.Error("unknown dataset must fail")
	}
	dir := t.TempDir()
	writeGz(t, filepath.Join(dir, "title.ratings.tsv.gz"), "a\tb\n")
	if _, err := Import(ctx, ImportOptions{Dir: dir, DBPath: p, Only: []string{"ratings"}}); err == nil {
		t.Error("bad header must fail")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Error("failed import must not publish a database")
	}
}

// A reader that keeps querying while imports swap the file underneath it must
// always get complete answers.
func TestLiveSwap(t *testing.T) {
	ctx := context.Background()
	p := importFixtures(t)
	live, err := OpenLive(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = live.Close() }()

	dir := t.TempDir()
	for _, d := range Datasets {
		b, _ := os.ReadFile(filepath.Join(fixtures, d.FileName()))
		_ = os.WriteFile(filepath.Join(dir, d.FileName()), b, 0o644)
	}
	writeGz(t, filepath.Join(dir, "title.ratings.tsv.gz"), "tconst\taverageRating\tnumVotes\ntt0133093\t9.5\t42\n")

	var stop atomic.Bool
	var bad atomic.Int64
	var reads atomic.Int64
	var sawNew atomic.Bool
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stop.Load() {
				db, release := live.Acquire()
				m, err := db.GetTitle(ctx, "tt0133093")
				release()
				reads.Add(1)
				if err != nil || m.Rating == nil || len(m.Principals) != 4 || len(m.AlternateTitles) != 5 {
					bad.Add(1)
					continue
				}
				if *m.Rating == 9.5 {
					sawNew.Store(true)
				}
			}
		}()
	}
	for i := range 4 {
		src := fixtures
		if i%2 == 1 {
			src = dir
		}
		if _, err := Import(ctx, ImportOptions{Dir: src, DBPath: p}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Import(ctx, ImportOptions{Dir: dir, DBPath: p}); err != nil {
		t.Fatal(err)
	}
	db, release := live.Acquire()
	m, _ := db.GetTitle(ctx, "tt0133093")
	release()
	stop.Store(true)
	wg.Wait()
	if bad.Load() != 0 {
		t.Fatalf("%d of %d reads were incomplete", bad.Load(), reads.Load())
	}
	if *m.Rating != 9.5 || !sawNew.Load() && reads.Load() == 0 {
		t.Fatalf("reader did not follow the swap: %+v", m.Rating)
	}
}

func TestPathFromURI(t *testing.T) {
	for in, want := range map[string]string{
		"sqlite:///var/imdb.db": "/var/imdb.db", "sqlite://imdb.db": "imdb.db",
		"sqlite:x.db": "x.db", "./a.db": "./a.db",
	} {
		if got, err := PathFromURI(in); err != nil || got != want {
			t.Errorf("%s -> %q %v", in, got, err)
		}
	}
	if _, err := PathFromURI("postgres://u@h/db"); !errors.Is(err, ErrPostgresUnsupported) {
		t.Error(err)
	}
	if _, err := PathFromURI("mysql://x"); err == nil {
		t.Error("mysql")
	}
}

func TestImportedFileIsWorldReadable(t *testing.T) {
	fi, err := os.Stat(importFixtures(t))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o044 != 0o044 {
		t.Fatalf("mode %v: a server running as another user could not read it", fi.Mode())
	}
}

package imdbpie

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSuggestionsJSONPAndNoCredentialLeak(t *testing.T) {
	c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/suggests/i/Interstellar%2B2014.json" {
			t.Errorf("wrong search path: %s", r.URL.EscapedPath())
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-Amz-Security-Token") != "" {
			t.Error("mobile credentials leaked to suggestion host")
		}
		_, _ = io.WriteString(w, `imdb$Interstellar%2B2014({"d":[{"id":"tt0816692","l":"Interstellar","y":2014,"q":"feature"},{"id":"nm0000206","l":"Keanu Reeves"},{"id":"tt12345678","l":"No year"}]});`)
	}, nil)
	results, err := c.SearchForTitle(context.Background(), "  Interstellar 2014!! ")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0]["year"] != "2014" || results[1]["year"] != nil {
		t.Fatalf("unexpected titles: %#v", results)
	}
	people, err := c.SearchForName(context.Background(), "Interstellar 2014")
	if err != nil {
		t.Fatal(err)
	}
	if len(people) != 1 || people[0]["imdb_id"] != "nm0000206" {
		t.Fatalf("unexpected names: %#v", people)
	}
}

func TestUnicodeSearchPreservesQuery(t *testing.T) {
	for _, query := range []string{"Amélie", "جدایی نادر", "千と千尋", "Cafe\u0301"} {
		t.Run(query, func(t *testing.T) {
			c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) {
				if !strings.Contains(r.URL.Path, strings.ReplaceAll(query, " ", "+")) {
					t.Errorf("query altered: %s", r.URL.Path)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"d": []any{}})
			}, nil)
			results, err := c.SearchForTitle(context.Background(), query)
			if err != nil {
				t.Fatal(err)
			}
			if results == nil {
				t.Fatal("empty results must serialize as []")
			}
		})
	}
}

func TestSearchRejectsInvalidInputsAndJSONP(t *testing.T) {
	for _, q := range []string{"", "!!!", "__", strings.Repeat("a", 513), string([]byte{0xff})} {
		if _, _, err := cleanQuery(q); err == nil {
			t.Errorf("accepted query %q", q)
		}
	}
	for _, input := range []string{`evil({"d":[]})`, `imdb$x({"d":[]}); alert(1)`, `imdb$x({"d":[]}) unexpected`, `imdb$x({"d":[]});;`, `imdb$x(({})`} {
		if _, err := decodeObject([]byte(input), true); err == nil {
			t.Errorf("accepted JSONP %s", input)
		}
	}
	for _, body := range []string{`{"d":{}}`, `{"d":[1]}`, `{"d":[{"id":"tt0133093"}]}`} {
		t.Run(body, func(t *testing.T) {
			c, _ := coreClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, body) }, nil)
			if _, err := c.SearchForTitle(context.Background(), "test"); err == nil {
				t.Fatalf("accepted malformed suggestions %s", body)
			}
		})
	}
}

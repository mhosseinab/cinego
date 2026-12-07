package imdbpie

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Fixtures are derived from IMDbPie's Apache-2.0 offline test cases and cover the
// real mobile response shapes, including nested money, IDs and sparse people.
const facadeTitleFixture = `{
  "base":{"id":"/title/tt0111161/","title":"The Shawshank Redemption","titleType":"movie","year":1994},
  "ratings":{"rating":9.3,"ratingCount":3263412},
  "plot":{"outline":{"text":"Two imprisoned men bond."}}
}`

const facadeAuxFixture = `{
  "id":"/title/tt0111161/","title":"The Shawshank Redemption","titleType":"movie","year":1994,
  "certificate":{"certificate":"R","ratingReason":"Rated R for language and prison violence"},
  "genres":["Drama"],"runningTimes":[{"timeMinutes":142}],
  "principals":[{"id":"/name/nm0000209/","name":"Tim Robbins","category":"actor","characters":["Andy Dufresne"]}],
  "image":{"url":"https://images.example/poster.jpg","height":1800,"width":1200},
  "spokenLanguages":["en"],"origins":["US"],"alternateTitlesSample":["Alternative title"],"alternateTitlesCount":1,
  "topRank":{"rank":1,"rankType":"topMovies"},"metacriticInfo":{"metaScore":82},
  "awards":{"awardsSummary":{"otherWinsCount":21}},"productionStatus":{"status":"released"},
  "videos":{"mainTrailer":{"contentType":"Trailer","description":"Two imprisoned men bond.","durationSeconds":131,
    "encodings":[{}, {"play":"https://video.example/movie.m3u8"}]}}
}`

const facadeCrewFixture = `{
  "directors":[{"id":"/name/nm0001104/","name":"Frank Darabont","category":"director"}],
  "writers":[{"id":"/name/nm0000175/","name":"Stephen King","category":"writer","job":"creator"}]
}`

const facadeCreditsFixture = `{"credits":{"actor":[{"id":"/name/nm0000209/","name":"Tim Robbins","category":"actor"}]}}`

func facadeFixtureJSON(t *testing.T, data string) any {
	t.Helper()
	var value any
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

type facadeFixtureCaller struct {
	data  map[string]any
	errs  map[string]error
	calls []Request
}

func (c *facadeFixtureCaller) Call(ctx context.Context, req Request) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.calls = append(c.calls, req)
	if err := c.errs[req.Operation]; err != nil {
		return nil, err
	}
	if data, ok := c.data[req.Operation]; ok {
		return data, nil
	}
	return nil, &APIError{Code: "not_found", StatusCode: 404, Message: "fixture not found"}
}

func facadeTitleCaller(t *testing.T) *facadeFixtureCaller {
	t.Helper()
	return &facadeFixtureCaller{data: map[string]any{
		"get_title":           facadeFixtureJSON(t, facadeTitleFixture),
		"get_title_auxiliary": facadeFixtureJSON(t, facadeAuxFixture),
		"get_title_top_crew":  facadeFixtureJSON(t, facadeCrewFixture),
		"get_title_credits":   facadeFixtureJSON(t, facadeCreditsFixture),
		"get_title_releases": facadeFixtureJSON(t,
			`{"releases":[{"date":"1994-10-14T05:30:00Z","region":"US"},{"date":"1995-02","region":"AT"}]}`),
	}, errs: map[string]error{}}
}

func TestFacadeNormalizedTitle(t *testing.T) {
	caller := facadeTitleCaller(t)
	f := &Facade{client: caller}
	title, err := f.GetTitle(context.Background(), "tt0111161")
	if err != nil {
		t.Fatal(err)
	}
	if title.IMDbID != "tt0111161" || title.Title != "The Shawshank Redemption" || title.Type != "movie" {
		t.Fatalf("wrong title identity: %+v", title)
	}
	if title.Year == nil || *title.Year != 1994 || title.Rating == nil || *title.Rating != 9.3 || title.RatingCount != 3263412 {
		t.Fatalf("wrong numeric metadata: %+v", title)
	}
	if title.Runtime == nil || *title.Runtime != 142 || title.Metacritic == nil || *title.Metacritic != 82 {
		t.Fatalf("wrong runtime/metacritic: %+v", title)
	}
	if !reflect.DeepEqual(title.Genres, []string{"drama"}) || len(title.Creators) != 1 || *title.Creators[0].IMDbID != "nm0000175" {
		t.Fatalf("wrong normalized genres/crew: %+v", title)
	}
	if len(title.Stars) != 1 || !reflect.DeepEqual(title.Stars[0].Characters, []string{"Andy Dufresne"}) {
		t.Fatalf("wrong cast: %+v", title.Stars)
	}
	if title.Trailer == nil || title.Trailer.URL == nil || *title.Trailer.URL != "https://video.example/movie.m3u8" {
		t.Fatalf("wrong trailer: %+v", title.Trailer)
	}
	if *title.ReleaseDate != "1994-10-14" || *title.Releases[1].Date != "1995-02" {
		t.Fatalf("date precision was not preserved: %+v", title.Releases)
	}
	if title.Image == nil || *title.Image.Width != 1200 || *title.Image.Height != 1800 {
		t.Fatalf("wrong image: %+v", title.Image)
	}
	if title.Episodes == nil || len(title.Episodes) != 0 {
		t.Fatalf("movies should have an empty episode array: %#v", title.Episodes)
	}
	serialized, err := json.Marshal(title)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(serialized, &obj); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"imdb_id", "title", "type", "certification", "year", "genres", "writers", "creators", "credits", "directors", "stars", "image", "episodes", "rating_count", "releases", "season", "episode", "rating", "plot_outline", "release_date", "runtime", "metacritic", "awards_summary", "spoken_languages", "countries", "alternate_titles", "alternate_titles_count", "top_rank", "trailer", "production_status", "certificate_reason"} {
		if _, ok := obj[key]; !ok {
			t.Errorf("missing Python Title field %s", key)
		}
	}
	if obj["season"] != nil || obj["episode"] != nil {
		t.Fatal("missing season and episode must be JSON null")
	}
}

func TestFacadeEpisodeIDsAndExcludeEpisodes(t *testing.T) {
	caller := facadeTitleCaller(t)
	caller.data["get_title_episodes"] = facadeFixtureJSON(t,
		`{"seasons":[{"episodes":[{"id":"/title/tt1234567/"},{"id":"/title/tt12345678/"}]}]}`)
	f := &Facade{client: caller}
	title, err := f.GetTitle(context.Background(), "tt0111161")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(title.Episodes, []string{"tt1234567", "tt12345678"}) {
		t.Fatalf("episode IDs: %#v", title.Episodes)
	}
	caller.calls = nil
	f.excludeEpisodes = true
	title, err = f.GetTitle(context.Background(), "tt0111161")
	if err != nil || len(title.Episodes) != 0 {
		t.Fatalf("excluded episodes: title=%+v err=%v", title, err)
	}
	for _, call := range caller.calls {
		if call.Operation == "get_title_episodes" {
			t.Fatal("excluded episodes must not trigger an episode request")
		}
	}
}

func TestFacadePropagatesFailuresAndToleratesOnlyMissingOptionalEndpoints(t *testing.T) {
	for _, operation := range []string{"get_title_releases", "get_title_episodes"} {
		for _, status := range []int{403, 429, 500} {
			t.Run(operation+http.StatusText(status), func(t *testing.T) {
				caller := facadeTitleCaller(t)
				failure := &APIError{Code: "upstream_error", StatusCode: status, Message: "test failure"}
				caller.errs[operation] = failure
				_, err := (&Facade{client: caller}).GetTitle(context.Background(), "tt0111161")
				if !errors.Is(err, failure) {
					t.Fatalf("upstream failure lost: %v", err)
				}
			})
		}
	}
	caller := facadeTitleCaller(t)
	caller.errs["get_title_releases"] = &APIError{Code: "not_found", StatusCode: 404}
	title, err := (&Facade{client: caller}).GetTitle(context.Background(), "tt0111161")
	if err != nil || title.ReleaseDate != nil || len(title.Releases) != 0 {
		t.Fatalf("missing releases: title=%+v err=%v", title, err)
	}
	caller = facadeTitleCaller(t)
	caller.data["get_title_releases"] = facadeFixtureJSON(t, `{"releases":[]}`)
	if _, err := (&Facade{client: caller}).GetTitle(context.Background(), "tt0111161"); err != nil {
		t.Fatalf("empty release array must not panic/fail: %v", err)
	}
}

func TestFacadeNameMissingOptionalAndPartialDates(t *testing.T) {
	caller := &facadeFixtureCaller{data: map[string]any{
		"get_name":             facadeFixtureJSON(t, `{"base":{"id":"/name/nm12345678/","name":"A Person"}}`),
		"get_name_filmography": facadeFixtureJSON(t, `{"filmography":[{"id":"/title/tt0327056/"}]}`),
	}}
	f := &Facade{client: caller}
	name, err := f.GetName(context.Background(), "nm12345678")
	if err != nil {
		t.Fatal(err)
	}
	if name.IMDbID != "nm12345678" || name.Name != "A Person" || name.DateOfBirth != nil || name.Gender != nil || name.BirthPlace != nil || name.Image != nil {
		t.Fatalf("sparse name normalized incorrectly: %+v", name)
	}
	if !reflect.DeepEqual(name.Filmography, []string{"tt0327056"}) || name.Bios == nil || name.Jobs == nil || name.KnownFor == nil {
		t.Fatalf("wrong name arrays: %+v", name)
	}
	caller.data["get_name"] = facadeFixtureJSON(t, `{
	  "base":{"id":"/name/nm12345678/","name":"A Person","gender":"FEMALE","birthDate":"1958",
	    "heightCentimeters":195.58,"realName":"A Real Name","miniBios":[{"text":"A short bio"}]},
	  "knownFor":[{}, {"id":"/title/tt0327056/"}],"jobs":["actor"]}`)
	name, err = f.GetName(context.Background(), "nm12345678")
	if err != nil {
		t.Fatal(err)
	}
	if *name.DateOfBirth != "1958" || *name.Gender != "female" || *name.HeightCentimeters != 195.58 || len(name.KnownFor) != 1 {
		t.Fatalf("name precision/detail: %+v", name)
	}
}

func TestFacadeSingleEndpointOperations(t *testing.T) {
	tests := []struct {
		operation string
		fixture   string
		want      string
	}{
		{"get_title_watch_options", `{"optionGroups":[{"displayName":"STREAMING","watchOptions":[{"primaryText":"Example+","secondaryText":"subscription","link":{"uri":"https://stream.example/title"},"provider":{"providerId":"example"}}]}]}`,
			`[{"provider":"Example+","category":"streaming","url":"https://stream.example/title","provider_id":"example","notes":"subscription"}]`},
		{"get_title_business", `{"budget":{"amount":25000000,"currency":"USD"},"gross":{"aggregations":[{"area":"Domestic","total":{"amount":1}},{"area":"World-wide","total":{"amount":58500000,"currency":"USD"}}],"regional":[{"region":"US"}]},"openingWeekendGross":{"regional":[{"region":"CA"}]}}`,
			`{"budget":{"amount":25000000,"currency":"USD"},"worldwide_gross":{"amount":58500000,"currency":"USD"},"gross":[{"region":"US"}],"opening_weekend_gross":[{"region":"CA"}]}`},
		{"get_title_keywords", `{"keywords":["prison","friendship"]}`, `["prison","friendship"]`},
		{"get_title_certificates", `{"certificates":{"US":[{"certificate":"R"}],"CA":[{"certificate":"14A","attributes":["Alberta"]}]}}`,
			`[{"country":"CA","certificate":"14A","attributes":["Alberta"]},{"country":"US","certificate":"R","attributes":[]}]`},
		{"get_title_filming_locations", `{"locations":[{"location":"Ohio, USA","attributes":["prison"],"extras":["exteriors"]}]}`,
			`[{"location":"Ohio, USA","attributes":["prison"],"notes":["exteriors"]}]`},
		{"get_title_crazy_credits", `{"crazycredits":[{}, {"text":""},{"text":"A dedication."}]}`, `["A dedication."]`},
		{"get_title_principals", `{"principals":[{"name":"An Actor","id":"/name/nm12345678/","category":"actor","characters":["Lead"]},{"name":"Uncredited"}]}`,
			`[{"name":"An Actor","category":"actor","imdb_id":"nm12345678","job":null,"characters":["Lead"]},{"name":"Uncredited","category":null,"imdb_id":null,"job":null,"characters":[]}]`},
		{"get_name_known_for", `{"knownFor":[{}, {"id":"/title/tt0327056/"}]}`, `["tt0327056"]`},
		{"get_name_awards", `{"awards":[{"awardName":"Oscar","category":"Best Actor","year":2004,"isWinner":true,"eventName":"Academy Awards","nominations":{"titles":[{}, {"id":"/title/tt0327056/"}]}}]}`,
			`[{"name":"Oscar","category":"Best Actor","year":2004,"won":true,"event_name":"Academy Awards","title_ids":["tt0327056"]}]`},
	}
	for _, tt := range tests {
		t.Run(tt.operation, func(t *testing.T) {
			f := &Facade{client: &facadeFixtureCaller{data: map[string]any{tt.operation: facadeFixtureJSON(t, tt.fixture)}}}
			data, err := f.Call(context.Background(), Request{Operation: tt.operation, ID: "tt0111161"})
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(data)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := facadeFixtureJSON(t, string(encoded)), facadeFixtureJSON(t, tt.want); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %s\nwant %s", encoded, tt.want)
			}
		})
	}
}

func TestFacadeSearchNormalizesYearAndKeepsMissingYear(t *testing.T) {
	f := &Facade{client: &facadeFixtureCaller{data: map[string]any{
		"search_for_title": []map[string]any{
			{"imdb_id": "tt0133093", "title": "The Matrix", "year": "1999", "type": "feature"},
			{"imdb_id": "tt12345678", "title": "Unknown Year", "year": nil, "type": nil},
		},
		"search_for_name": []map[string]any{{"imdb_id": "nm0000206", "name": "Keanu Reeves"}},
	}}}
	titles, err := f.SearchForTitle(context.Background(), "Matrix")
	if err != nil || len(titles) != 2 || *titles[0].Year != 1999 || titles[1].Year != nil {
		t.Fatalf("title search=%+v err=%v", titles, err)
	}
	names, err := f.SearchForName(context.Background(), "Keanu Reeves")
	if err != nil || len(names) != 1 || names[0].IMDbID != "nm0000206" {
		t.Fatalf("name search=%+v err=%v", names, err)
	}
}

func TestFacadeRejectsMalformedRequiredFields(t *testing.T) {
	for _, fixture := range []string{`{}`, `{"base":{"title":123,"titleType":"movie"}}`, `{"base":{"title":"A","titleType":"movie"},"ratings":{"rating":"NaN"}}`} {
		caller := facadeTitleCaller(t)
		caller.data["get_title"] = facadeFixtureJSON(t, fixture)
		_, err := (&Facade{client: caller}).GetTitle(context.Background(), "tt0111161")
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Code != "malformed_response" {
			t.Fatalf("fixture %s: expected malformed_response, got %v", fixture, err)
		}
	}
	for _, id := range []string{"", "/name/nm123456789/", "/name/nm1234567junk/"} {
		caller := &facadeFixtureCaller{data: map[string]any{
			"get_name": map[string]any{"base": map[string]any{"id": id, "name": "Person"}},
		}}
		if _, err := (&Facade{client: caller}).GetName(context.Background(), "nm1234567"); err == nil {
			t.Fatalf("invalid returned ID accepted: %q", id)
		}
	}
	f := &Facade{client: &facadeFixtureCaller{}}
	if _, err := f.Call(context.Background(), Request{Operation: "get_title_ratings"}); err == nil {
		t.Fatal("raw-only operation accepted as normalized")
	}
}

func TestFacadeNormalizedTitleThroughHTTPClient(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls[r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		var payload any
		switch r.URL.Path {
		case "/authentication/credentials/temporary/ios82":
			payload = map[string]any{"resource": map[string]any{
				"accessKeyId": "ASIAEXAMPLE", "secretAccessKey": "secret", "sessionToken": "session", "expirationTimeStamp": "2099-01-01T00:00:00Z",
			}}
		case "/template/imdb-ios-writable/title-auxiliary-v31.jstl/render":
			payload = facadeFixtureJSON(t, facadeAuxFixture)
		case "/template/imdb-android-writable/7.3.top-crew.jstl/render":
			payload = facadeFixtureJSON(t, facadeCrewFixture)
		case "/title/tt0111161/auxiliary":
			payload = map[string]any{"resource": facadeFixtureJSON(t, facadeTitleFixture)}
		case "/title/tt0111161/fullcredits":
			payload = map[string]any{"resource": facadeFixtureJSON(t, facadeCreditsFixture)}
		case "/title/tt0111161/releases":
			payload = map[string]any{"resource": map[string]any{"releases": []any{}}}
		case "/title/tt0111161/episodes":
			w.WriteHeader(http.StatusNotFound)
			payload = map[string]string{"message": "no episodes"}
		default:
			w.WriteHeader(http.StatusNotFound)
			payload = map[string]string{"message": "unknown route"}
		}
		if err := json.NewEncoder(w).Encode(payload); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	config := DefaultConfig()
	config.BaseURL = server.URL
	config.SearchBaseURL = server.URL
	config.CredentialsFile = ""
	client, err := NewClient(config)
	if err != nil {
		t.Fatal(err)
	}
	title, err := NewFacade(client).GetTitle(context.Background(), "tt0111161")
	if err != nil {
		t.Fatal(err)
	}
	if title.Rating == nil || *title.Rating != 9.3 || title.Metacritic == nil || *title.Metacritic != 82 {
		t.Fatalf("HTTP-normalized title: %+v", title)
	}
	mu.Lock()
	defer mu.Unlock()
	if calls["/template/imdb-ios-writable/title-auxiliary-v31.jstl/render"] != 1 {
		t.Fatalf("auxiliary payload should be shared through client cache: %#v", calls)
	}
}

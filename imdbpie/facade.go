// Copyright 2026 IMDbPie Go contributors.
// Derived from IMDbPie by Richard O'Dwyer, licensed under Apache-2.0.

package imdbpie

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type facadeCaller interface {
	Call(context.Context, Request) (any, error)
}

// Facade combines raw endpoints into the JSON-safe objects exposed by IMDbPie.
// It shares the Client's authentication, cache, cancellation and timeout behavior.
type Facade struct {
	client          facadeCaller
	excludeEpisodes bool
}

func NewFacade(client *Client) *Facade {
	f := &Facade{}
	if client != nil {
		f.client = client
		f.excludeEpisodes = client.ExcludesEpisodes()
	}
	return f
}

// FacadeOperations lists all thirteen supported Python facade operations.
func FacadeOperations() []string {
	return []string{
		"get_name", "get_name_awards", "get_name_known_for", "get_title",
		"get_title_business", "get_title_certificates", "get_title_crazy_credits",
		"get_title_filming_locations", "get_title_keywords", "get_title_principals",
		"get_title_watch_options", "search_for_name", "search_for_title",
	}
}

// Call dispatches a normalized operation. Raw-only operations must use Client.Call.
func (f *Facade) Call(ctx context.Context, req Request) (any, error) {
	if f == nil || f.client == nil {
		return nil, &APIError{Code: "invalid_config", Message: "facade requires a client"}
	}
	switch req.Operation {
	case "get_title":
		return f.GetTitle(ctx, req.ID)
	case "get_name":
		return f.GetName(ctx, req.ID)
	case "search_for_title":
		return f.SearchForTitle(ctx, req.Query)
	case "search_for_name":
		return f.SearchForName(ctx, req.Query)
	case "get_title_watch_options":
		return f.GetTitleWatchOptions(ctx, req.ID)
	case "get_title_business":
		return f.GetTitleBusiness(ctx, req.ID)
	case "get_title_keywords":
		return f.GetTitleKeywords(ctx, req.ID)
	case "get_title_certificates":
		return f.GetTitleCertificates(ctx, req.ID)
	case "get_title_filming_locations":
		return f.GetTitleFilmingLocations(ctx, req.ID)
	case "get_title_crazy_credits":
		return f.GetTitleCrazyCredits(ctx, req.ID)
	case "get_title_principals":
		return f.GetTitlePrincipals(ctx, req.ID)
	case "get_name_known_for":
		return f.GetNameKnownFor(ctx, req.ID)
	case "get_name_awards":
		return f.GetNameAwards(ctx, req.ID)
	default:
		return nil, &APIError{Code: "invalid_input", Message: fmt.Sprintf("operation %q does not support normalized format", req.Operation)}
	}
}

func (f *Facade) object(ctx context.Context, operation, id string) (map[string]any, error) {
	if f == nil || f.client == nil {
		return nil, &APIError{Code: "invalid_config", Message: "facade requires a client"}
	}
	value, err := f.client.Call(ctx, Request{Operation: operation, ID: id})
	if err != nil {
		return nil, err
	}
	obj, ok := value.(map[string]any)
	if !ok || obj == nil {
		return nil, facadeMalformed(operation + " must return an object")
	}
	return obj, nil
}

func facadeNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && (apiErr.StatusCode == 404 || apiErr.Code == "not_found")
}

// GetTitle combines title, auxiliary, crew, credits, release and episode data.
// Only 404 is tolerated for releases and episodes; upstream failures propagate.
func (f *Facade) GetTitle(ctx context.Context, id string) (*Title, error) {
	id = strings.ToLower(id)
	data, err := f.object(ctx, "get_title", id)
	if err != nil {
		return nil, err
	}
	crew, err := f.object(ctx, "get_title_top_crew", id)
	if err != nil {
		return nil, err
	}
	aux, err := f.object(ctx, "get_title_auxiliary", id)
	if err != nil {
		return nil, err
	}
	credits, err := f.object(ctx, "get_title_credits", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	base := d.object(data["base"], "base")
	ratings := d.object(data["ratings"], "ratings")
	certificate := d.object(aux["certificate"], "certificate")
	plot := d.object(data["plot"], "plot")
	outline := d.object(plot["outline"], "plot.outline")
	meta := d.object(aux["metacriticInfo"], "metacriticInfo")
	title := &Title{
		IMDbID: id, Title: d.requiredString(base["title"], "base.title"),
		Type: strings.ToLower(d.requiredString(base["titleType"], "base.titleType")),
		Year: d.integer(base["year"], "base.year"), Rating: d.number(ratings["rating"], "ratings.rating"),
		Certification:     d.str(certificate["certificate"], "certificate.certificate"),
		CertificateReason: d.str(certificate["ratingReason"], "certificate.ratingReason"),
		PlotOutline:       d.str(outline["text"], "plot.outline.text"),
		Writers:           d.people(crew["writers"], "writers", false),
		Directors:         d.people(crew["directors"], "directors", false),
		Stars:             d.people(aux["principals"], "principals", false),
		Creators:          []TitleName{}, Credits: []TitleName{}, Episodes: []string{}, Releases: []TitleRelease{},
		Genres:        d.strings(aux["genres"], "genres"),
		Image:         d.image(aux["image"], "image"),
		Metacritic:    d.integer(meta["metaScore"], "metacriticInfo.metaScore"),
		AwardsSummary: aux["awards"], SpokenLanguages: d.list(aux["spokenLanguages"], "spokenLanguages"),
		Countries: d.list(aux["origins"], "origins"), AlternateTitles: d.list(aux["alternateTitlesSample"], "alternateTitlesSample"),
		TopRank: aux["topRank"], ProductionStatus: aux["productionStatus"],
		Trailer: d.trailer(aux["videos"]),
	}
	if count := d.integer(ratings["ratingCount"], "ratings.ratingCount"); count != nil {
		title.RatingCount = *count
	}
	if count := d.integer(aux["alternateTitlesCount"], "alternateTitlesCount"); count != nil {
		title.AlternateTitlesCount = *count
	}
	for i := range title.Genres {
		title.Genres[i] = strings.ToLower(title.Genres[i])
	}
	for _, writer := range title.Writers {
		if writer.Job != nil && *writer.Job == "creator" {
			title.Creators = append(title.Creators, writer)
		}
	}
	creditGroups := d.object(credits["credits"], "credits")
	for _, category := range facadeSortedKeys(creditGroups) {
		title.Credits = append(title.Credits, d.people(creditGroups[category], "credits."+category, false)...)
	}
	if times := d.list(aux["runningTimes"], "runningTimes"); len(times) > 0 {
		runtime := d.object(times[0], "runningTimes[0]")
		title.Runtime = d.integer(runtime["timeMinutes"], "runningTimes[0].timeMinutes")
	}
	// The Python facade reports these as a pair; keep that behavior.
	if aux["season"] != nil && aux["episode"] != nil {
		title.Season = d.integer(aux["season"], "season")
		title.Episode = d.integer(aux["episode"], "episode")
	}
	if d.err != nil {
		return nil, d.err
	}
	releases, err := f.object(ctx, "get_title_releases", id)
	if err != nil && !facadeNotFound(err) {
		return nil, err
	}
	if err == nil {
		for i, raw := range d.list(releases["releases"], "releases") {
			item := d.object(raw, fmt.Sprintf("releases[%d]", i))
			title.Releases = append(title.Releases, TitleRelease{
				Date: d.date(item["date"], "releases.date"), Region: d.str(item["region"], "releases.region"),
			})
		}
		if len(title.Releases) > 0 {
			title.ReleaseDate = title.Releases[0].Date
		}
	}
	// Excluding episodes must not prevent a movie or series being normalized.
	if !f.excludeEpisodes {
		episodes, err := f.object(ctx, "get_title_episodes", id)
		if err != nil && !facadeNotFound(err) {
			return nil, err
		}
		if err == nil {
			for _, season := range d.list(episodes["seasons"], "seasons") {
				item := d.object(season, "seasons[]")
				title.Episodes = append(title.Episodes, d.ids(item["episodes"], "seasons.episodes", false)...)
			}
		}
	}
	return title, d.err
}

func (f *Facade) GetName(ctx context.Context, id string) (*Name, error) {
	data, err := f.object(ctx, "get_name", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	base := d.object(data["base"], "base")
	parsedID := d.id(base["id"], "base.id", false)
	if d.err != nil {
		return nil, d.err
	}
	filmography, err := f.object(ctx, "get_name_filmography", *parsedID)
	if err != nil {
		return nil, err
	}
	name := &Name{
		Name: d.requiredString(base["name"], "base.name"), IMDbID: *parsedID,
		Image:      d.image(base["image"], "base.image"),
		BirthPlace: d.str(base["birthPlace"], "base.birthPlace"),
		Gender:     d.str(base["gender"], "base.gender"), Bios: []string{},
		DateOfBirth: d.date(base["birthDate"], "base.birthDate"),
		Filmography: d.ids(filmography["filmography"], "filmography", false),
		Jobs:        d.list(data["jobs"], "jobs"), KnownFor: d.ids(data["knownFor"], "knownFor", true),
		RealName:          d.str(base["realName"], "base.realName"),
		HeightCentimeters: d.number(base["heightCentimeters"], "base.heightCentimeters"),
	}
	if name.Gender != nil {
		gender := strings.ToLower(*name.Gender)
		name.Gender = &gender
		if gender == "" {
			name.Gender = nil
		}
	}
	for _, bio := range d.list(base["miniBios"], "base.miniBios") {
		item := d.object(bio, "base.miniBios[]")
		if value := d.str(item["text"], "base.miniBios.text"); value != nil {
			name.Bios = append(name.Bios, *value)
		}
	}
	return name, d.err
}

func (f *Facade) SearchForTitle(ctx context.Context, query string) ([]TitleSearchResult, error) {
	if f == nil || f.client == nil {
		return nil, &APIError{Code: "invalid_config", Message: "facade requires a client"}
	}
	raw, err := f.client.Call(ctx, Request{Operation: "search_for_title", Query: query})
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	results := []TitleSearchResult{}
	for _, value := range d.list(raw, "search results") {
		item := d.object(value, "search result")
		year := item["year"]
		if year == "" {
			year = nil
		}
		results = append(results, TitleSearchResult{
			IMDbID: d.requiredString(item["imdb_id"], "imdb_id"),
			Title:  d.requiredString(item["title"], "title"), Type: d.str(item["type"], "type"),
			Year: d.integer(year, "year"),
		})
	}
	return results, d.err
}

func (f *Facade) SearchForName(ctx context.Context, query string) ([]NameSearchResult, error) {
	if f == nil || f.client == nil {
		return nil, &APIError{Code: "invalid_config", Message: "facade requires a client"}
	}
	raw, err := f.client.Call(ctx, Request{Operation: "search_for_name", Query: query})
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	results := []NameSearchResult{}
	for _, value := range d.list(raw, "search results") {
		item := d.object(value, "search result")
		results = append(results, NameSearchResult{
			IMDbID: d.requiredString(item["imdb_id"], "imdb_id"),
			Name:   d.requiredString(item["name"], "name"),
		})
	}
	return results, d.err
}

func (f *Facade) GetTitleWatchOptions(ctx context.Context, id string) ([]WatchOption, error) {
	data, err := f.object(ctx, "get_title_watch_options", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	options := []WatchOption{}
	for _, rawGroup := range d.list(data["optionGroups"], "optionGroups") {
		group := d.object(rawGroup, "optionGroups[]")
		category := ""
		if display := d.str(group["displayName"], "displayName"); display != nil {
			category = strings.ToLower(*display)
		}
		for _, rawOption := range d.list(group["watchOptions"], "watchOptions") {
			option := d.object(rawOption, "watchOptions[]")
			link := d.object(option["link"], "link")
			provider := d.object(option["provider"], "provider")
			options = append(options, WatchOption{
				Provider: d.str(option["primaryText"], "primaryText"), Category: category,
				URL: d.str(link["uri"], "link.uri"), ProviderID: d.str(provider["providerId"], "providerId"),
				Notes: d.str(option["secondaryText"], "secondaryText"),
			})
		}
	}
	return options, d.err
}

func (f *Facade) GetTitleBusiness(ctx context.Context, id string) (*TitleBusiness, error) {
	data, err := f.object(ctx, "get_title_business", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	gross := d.object(data["gross"], "gross")
	opening := d.object(data["openingWeekendGross"], "openingWeekendGross")
	business := &TitleBusiness{
		Budget: data["budget"], Gross: d.list(gross["regional"], "gross.regional"),
		OpeningWeekendGross: d.list(opening["regional"], "openingWeekendGross.regional"),
	}
	for _, raw := range d.list(gross["aggregations"], "gross.aggregations") {
		item := d.object(raw, "gross.aggregations[]")
		if area := d.str(item["area"], "area"); area != nil && *area == "World-wide" {
			business.WorldwideGross = item["total"]
			break
		}
	}
	return business, d.err
}

func (f *Facade) GetTitleKeywords(ctx context.Context, id string) ([]any, error) {
	data, err := f.object(ctx, "get_title_keywords", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	items := d.list(data["keywords"], "keywords")
	return items, d.err
}

func (f *Facade) GetTitleCertificates(ctx context.Context, id string) ([]TitleCertificate, error) {
	data, err := f.object(ctx, "get_title_certificates", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	countries := d.object(data["certificates"], "certificates")
	certificates := []TitleCertificate{}
	for _, country := range facadeSortedKeys(countries) {
		for _, value := range d.list(countries[country], "certificates."+country) {
			item := d.object(value, "certificates[]")
			certificates = append(certificates, TitleCertificate{
				Country: country, Certificate: d.str(item["certificate"], "certificate"),
				Attributes: d.strings(item["attributes"], "attributes"),
			})
		}
	}
	return certificates, d.err
}

func (f *Facade) GetTitleFilmingLocations(ctx context.Context, id string) ([]FilmingLocation, error) {
	data, err := f.object(ctx, "get_title_filming_locations", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	locations := []FilmingLocation{}
	for _, value := range d.list(data["locations"], "locations") {
		item := d.object(value, "locations[]")
		locations = append(locations, FilmingLocation{
			Location: d.str(item["location"], "location"), Attributes: d.strings(item["attributes"], "attributes"),
			Notes: d.strings(item["extras"], "extras"),
		})
	}
	return locations, d.err
}

func (f *Facade) GetTitleCrazyCredits(ctx context.Context, id string) ([]string, error) {
	data, err := f.object(ctx, "get_title_crazy_credits", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	credits := []string{}
	for _, value := range d.list(data["crazycredits"], "crazycredits") {
		item := d.object(value, "crazycredits[]")
		if text := d.str(item["text"], "text"); text != nil && *text != "" {
			credits = append(credits, *text)
		}
	}
	return credits, d.err
}

func (f *Facade) GetTitlePrincipals(ctx context.Context, id string) ([]TitleName, error) {
	data, err := f.object(ctx, "get_title_principals", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	people := d.people(data["principals"], "principals", true)
	return people, d.err
}

func (f *Facade) GetNameKnownFor(ctx context.Context, id string) ([]string, error) {
	data, err := f.object(ctx, "get_name_known_for", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	ids := d.ids(data["knownFor"], "knownFor", true)
	return ids, d.err
}

func (f *Facade) GetNameAwards(ctx context.Context, id string) ([]Award, error) {
	data, err := f.object(ctx, "get_name_awards", id)
	if err != nil {
		return nil, err
	}
	d := new(facadeDecoder)
	awards := []Award{}
	for _, value := range d.list(data["awards"], "awards") {
		item := d.object(value, "awards[]")
		nominations := d.object(item["nominations"], "nominations")
		won, _ := item["isWinner"].(bool)
		if item["isWinner"] != nil {
			if _, ok := item["isWinner"].(bool); !ok {
				d.fail("isWinner must be a boolean")
			}
		}
		awards = append(awards, Award{
			Name: d.str(item["awardName"], "awardName"), Category: d.str(item["category"], "category"),
			Year: d.integer(item["year"], "year"), Won: won, EventName: d.str(item["eventName"], "eventName"),
			TitleIDs: d.ids(nominations["titles"], "nominations.titles", true),
		})
	}
	return awards, d.err
}

// Decoder helpers reject malformed field types while preserving absent optional
// values. A changed upstream response must never produce a fabricated result.
type facadeDecoder struct{ err error }

func facadeMalformed(message string) *APIError {
	return &APIError{Code: "malformed_response", Message: "cannot normalize IMDb response: " + message}
}

func (d *facadeDecoder) fail(message string) {
	if d.err == nil {
		d.err = facadeMalformed(message)
	}
}

func (d *facadeDecoder) object(value any, path string) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	if obj, ok := value.(map[string]any); ok {
		return obj
	}
	d.fail(path + " must be an object")
	return map[string]any{}
}

func (d *facadeDecoder) list(value any, path string) []any {
	if value == nil {
		return []any{}
	}
	switch items := value.(type) {
	case []any:
		return items
	case []map[string]any:
		out := make([]any, len(items))
		for i, item := range items {
			out[i] = item
		}
		return out
	case []string:
		out := make([]any, len(items))
		for i, item := range items {
			out[i] = item
		}
		return out
	default:
		d.fail(path + " must be an array")
		return []any{}
	}
}

func (d *facadeDecoder) str(value any, path string) *string {
	if value == nil {
		return nil
	}
	if s, ok := value.(string); ok {
		return &s
	}
	d.fail(path + " must be a string")
	return nil
}

func (d *facadeDecoder) requiredString(value any, path string) string {
	s := d.str(value, path)
	if s == nil || *s == "" {
		d.fail(path + " is required")
		return ""
	}
	return *s
}

func (d *facadeDecoder) strings(value any, path string) []string {
	out := []string{}
	for _, item := range d.list(value, path) {
		if s := d.str(item, path+"[]"); s != nil {
			out = append(out, *s)
		} else if item == nil {
			d.fail(path + "[] must be a string")
		}
	}
	return out
}

func (d *facadeDecoder) number(value any, path string) *float64 {
	if value == nil {
		return nil
	}
	var n float64
	var err error
	switch v := value.(type) {
	case json.Number:
		n, err = v.Float64()
	case float64:
		n = v
	case float32:
		n = float64(v)
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case string:
		n, err = strconv.ParseFloat(v, 64)
	default:
		err = fmt.Errorf("not numeric")
	}
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		d.fail(path + " must be a finite number")
		return nil
	}
	return &n
}

func (d *facadeDecoder) integer(value any, path string) *int {
	n := d.number(value, path)
	if n == nil {
		return nil
	}
	// Float conversion is exact for all legitimate IMDb counters and years.
	// Limit to JSON-safe integers, preventing overflow or silent precision loss.
	if math.Trunc(*n) != *n || math.Abs(*n) > 9007199254740991 || *n >= float64(int(^uint(0)>>1)) || *n < -float64(int(^uint(0)>>1)) {
		d.fail(path + " must be an in-range integer")
		return nil
	}
	i := int(*n)
	return &i
}

var facadeIDPattern = regexp.MustCompile(`(?i)(?:^|/)((?:tt|nm)[0-9]{7,8})(?:/|$)`)

func (d *facadeDecoder) id(value any, path string, optional bool) *string {
	if optional && (value == nil || value == "") {
		return nil
	}
	s := d.requiredString(value, path)
	match := facadeIDPattern.FindStringSubmatch(s)
	if len(match) != 2 {
		d.fail(path + " does not contain a valid IMDb ID")
		return nil
	}
	id := strings.ToLower(match[1])
	return &id
}

func (d *facadeDecoder) ids(value any, path string, optional bool) []string {
	out := []string{}
	for _, item := range d.list(value, path) {
		obj := d.object(item, path+"[]")
		if id := d.id(obj["id"], path+"[].id", optional); id != nil {
			out = append(out, *id)
		}
	}
	return out
}

func (d *facadeDecoder) people(value any, path string, optionalID bool) []TitleName {
	out := []TitleName{}
	for _, item := range d.list(value, path) {
		obj := d.object(item, path+"[]")
		out = append(out, TitleName{
			Name: d.str(obj["name"], path+".name"), Category: d.str(obj["category"], path+".category"),
			IMDbID: d.id(obj["id"], path+".id", optionalID), Job: d.str(obj["job"], path+".job"),
			Characters: d.strings(obj["characters"], path+".characters"),
		})
	}
	return out
}

func (d *facadeDecoder) date(value any, path string) *string {
	s := d.str(value, path)
	if s == nil || *s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, *s); err == nil {
			formatted := t.Format("2006-01-02")
			return &formatted
		}
	}
	// Partial dates are facts with lower precision, not dates with invented days.
	return s
}

func (d *facadeDecoder) image(value any, path string) *Image {
	if value == nil {
		return nil
	}
	obj := d.object(value, path)
	if len(obj) == 0 {
		return nil
	}
	return &Image{
		URL: d.str(obj["url"], path+".url"), Width: d.integer(obj["width"], path+".width"),
		Height: d.integer(obj["height"], path+".height"),
	}
}

func (d *facadeDecoder) trailer(value any) *TitleVideo {
	videos := d.object(value, "videos")
	if videos["mainTrailer"] == nil {
		return nil
	}
	trailer := d.object(videos["mainTrailer"], "videos.mainTrailer")
	if len(trailer) == 0 {
		return nil
	}
	result := &TitleVideo{
		ContentType:     d.str(trailer["contentType"], "trailer.contentType"),
		Description:     d.str(trailer["description"], "trailer.description"),
		DurationSeconds: d.integer(trailer["durationSeconds"], "trailer.durationSeconds"),
	}
	for _, raw := range d.list(trailer["encodings"], "trailer.encodings") {
		encoding := d.object(raw, "trailer.encodings[]")
		if play := d.str(encoding["play"], "trailer.encodings.play"); play != nil && *play != "" {
			result.URL = play
			break
		}
	}
	return result
}

func facadeSortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

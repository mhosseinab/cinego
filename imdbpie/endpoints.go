// Copyright 2026 IMDbPie Go contributors.
// Derived from IMDbPie, Copyright 2017 Richard O'Dwyer.
// SPDX-License-Identifier: Apache-2.0

package imdbpie

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	idPattern         = regexp.MustCompile(`(?i)^(tt|nm)[0-9]{7,8}$`)
	returnedIDPattern = regexp.MustCompile(`(?:^|/)((?:tt|nm)[0-9]{7,8})(?:/|$)`)
	localePattern     = regexp.MustCompile(`^[A-Za-z]{2,3}[_-][A-Za-z]{2}$`)
	regionPattern     = regexp.MustCompile(`^[A-Z]{2}$`)
	callbackPattern   = regexp.MustCompile(`(?i)^imdb\$[A-Za-z0-9_%+.=-]+$`)
)

// ValidateIMDbID accepts precisely a tt/nm prefix and seven or eight digits.
// Unlike the Python implementation, trailing path fragments are rejected.
func ValidateIMDbID(id string) error {
	if !idPattern.MatchString(id) {
		return invalidInput("IMDb ID must be tt or nm followed by seven or eight digits")
	}
	return nil
}

var simpleEndpoints = map[string]string{
	"get_name_images": "/name/{id}/images", "get_name_videos": "/name/{id}/videos",
	"get_title_metacritic_reviews": "/title/{id}/metacritic", "get_title_user_reviews": "/title/{id}/userreviews",
	"get_title_videos": "/title/{id}/videos", "get_title_images": "/title/{id}/images",
	"get_title_companies": "/title/{id}/companies", "get_title_technical": "/title/{id}/technical",
	"get_title_trivia": "/title/{id}/trivia", "get_title_goofs": "/title/{id}/goofs",
	"get_title_soundtracks": "/title/{id}/soundtracks", "get_title_news": "/title/{id}/news",
	"get_title_plot": "/title/{id}/plot", "get_title_plot_synopsis": "/title/{id}/plotsynopsis",
	"get_title_plot_taglines": "/title/{id}/taglines", "get_title_versions": "/title/{id}/versions",
	"get_title_releases": "/title/{id}/releases", "get_title_quotes": "/title/{id}/quotes",
	"get_title_connections": "/title/{id}/connections", "get_title_genres": "/title/{id}/genres",
	"get_title_similarities": "/title/{id}/similarities", "get_title_awards": "/title/{id}/awards",
	"get_title_ratings": "/title/{id}/ratings", "get_title_credits": "/title/{id}/fullcredits",
	"get_title_keywords": "/title/{id}/keywords", "get_title_certificates": "/title/{id}/certificates",
	"get_title_business": "/title/{id}/business", "get_title_watch_options": "/title/{id}/watchoptions",
	"get_title_principals": "/title/{id}/principals", "get_title_filming_locations": "/title/{id}/filminglocations",
	"get_title_crazy_credits": "/title/{id}/crazycredits", "get_name": "/name/{id}/fulldetails",
	"get_name_filmography": "/name/{id}/filmography", "get_name_known_for": "/name/{id}/knownfor",
	"get_name_awards": "/name/{id}/awards", "get_name_bio": "/name/{id}/bio",
	"get_name_trivia": "/name/{id}/trivia", "get_name_quotes": "/name/{id}/quotes", "get_name_news": "/name/{id}/news",
}

// Operations returns a new sorted slice of the raw client operation names.
func Operations() []string {
	result := []string{"get_title", "get_title_auxiliary", "get_title_episodes", "get_title_episodes_detailed", "get_title_top_crew", "get_popular_titles", "get_popular_shows", "get_popular_movies", "is_redirection_title", "search_for_name", "search_for_title", "title_exists", "validate_imdb_id", "clear_cache", "clear_cached_credentials"}
	for operation := range simpleEndpoints {
		result = append(result, operation)
	}
	sort.Strings(result)
	return result
}

func validateIDFor(id, prefix string) error {
	if err := ValidateIMDbID(id); err != nil {
		return err
	}
	if !strings.HasPrefix(strings.ToLower(id), prefix) {
		return invalidInput("this operation requires an IMDb " + prefix + " ID")
	}
	return nil
}

// Call dispatches the full IMDbPie raw client interface.
func (c *Client) Call(ctx context.Context, request Request) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id := strings.ToLower(request.ID)
	if endpoint, ok := simpleEndpoints[request.Operation]; ok {
		prefix := "tt"
		if strings.HasPrefix(request.Operation, "get_name") {
			prefix = "nm"
		}
		if err := validateIDFor(id, prefix); err != nil {
			return nil, err
		}
		if err := c.rejectRedirection(ctx, id); err != nil {
			return nil, err
		}
		return c.resource(ctx, strings.ReplaceAll(endpoint, "{id}", id), request.Operation == "get_name")
	}
	switch request.Operation {
	case "get_title":
		return c.GetTitle(ctx, id)
	case "get_title_auxiliary":
		return c.GetTitleAuxiliary(ctx, id)
	case "search_for_title":
		return c.SearchForTitle(ctx, request.Query)
	case "search_for_name":
		return c.SearchForName(ctx, request.Query)
	case "get_popular_titles":
		return c.resource(ctx, "/chart/titlemeter", false)
	case "get_popular_shows":
		return c.resource(ctx, "/chart/tvmeter", false)
	case "get_popular_movies":
		return c.resource(ctx, "/chart/moviemeter", false)
	case "title_exists":
		return c.TitleExists(ctx, id)
	case "is_redirection_title":
		return c.IsRedirectionTitle(ctx, id)
	case "validate_imdb_id":
		if err := ValidateIMDbID(id); err != nil {
			return nil, err
		}
		return true, nil
	case "clear_cache":
		c.ClearCache()
		return map[string]any{"cleared": true}, nil
	case "clear_cached_credentials":
		if err := c.clearCachedCredentials(ctx); err != nil {
			return nil, err
		}
		return map[string]any{"cleared": true}, nil
	case "get_title_episodes":
		if err := validateIDFor(id, "tt"); err != nil {
			return nil, err
		}
		if c.config.ExcludeEpisodes {
			return nil, invalidInput("episodes are excluded by client configuration")
		}
		return c.resource(ctx, "/title/"+id+"/episodes", false)
	case "get_title_episodes_detailed":
		if err := validateIDFor(id, "tt"); err != nil {
			return nil, err
		}
		if c.config.ExcludeEpisodes {
			return nil, invalidInput("episodes are excluded by client configuration")
		}
		limit := request.Limit
		if limit == 0 {
			limit = 500
		}
		if request.Season < 1 || limit < 1 || request.Offset < 0 {
			return nil, invalidInput("season and limit must be positive and offset must not be negative")
		}
		params := url.Values{"end": {strconv.Itoa(limit)}, "start": {strconv.Itoa(request.Offset)}, "season": {strconv.Itoa(request.Season - 1)}, "tconst": {id}}
		if request.Region != "" {
			if !regionPattern.MatchString(request.Region) {
				return nil, invalidInput("region must be a two-letter uppercase country code")
			}
			params.Set("region", request.Region)
		}
		return c.get(ctx, c.config.BaseURL+"/template/imdb-ios-writable/tv-episodes-v2.jstl/render", params, true, false)
	case "get_title_top_crew":
		if err := validateIDFor(id, "tt"); err != nil {
			return nil, err
		}
		return c.get(ctx, c.config.BaseURL+"/template/imdb-android-writable/7.3.top-crew.jstl/render", url.Values{"tconst": {id}}, true, false)
	default:
		return nil, invalidInput(fmt.Sprintf("unknown operation %q", request.Operation))
	}
}

func (c *Client) fetchTitleAuxiliary(ctx context.Context, id string) (map[string]any, error) {
	return c.get(ctx, c.config.BaseURL+"/template/imdb-ios-writable/title-auxiliary-v31.jstl/render", url.Values{
		"inlineBannerAdWeblabOn": {"false"}, "minwidth": {"320"}, "osVersion": {"11.3.0"}, "region": {c.region}, "tconst": {id}, "today": {c.now().Format("2006-01-02")}}, true, true)
}

func (c *Client) GetTitle(ctx context.Context, id string) (map[string]any, error) {
	id = strings.ToLower(id)
	if err := validateIDFor(id, "tt"); err != nil {
		return nil, err
	}
	if err := c.rejectRedirection(ctx, id); err != nil {
		return nil, err
	}
	value, err := c.resource(ctx, "/title/"+id+"/auxiliary", true)
	if err != nil {
		return nil, err
	}
	result, err := asObject(value)
	if err != nil {
		return nil, err
	}
	if c.config.ExcludeEpisodes {
		if base, ok := result["base"].(map[string]any); ok && strings.EqualFold(fmt.Sprint(base["titleType"]), "tvEpisode") {
			return nil, &APIError{Code: "not_found", Message: "title is an episode and episodes are excluded", StatusCode: 404}
		}
	}
	return result, nil
}

func (c *Client) GetTitleAuxiliary(ctx context.Context, id string) (map[string]any, error) {
	id = strings.ToLower(id)
	if err := validateIDFor(id, "tt"); err != nil {
		return nil, err
	}
	if err := c.rejectRedirection(ctx, id); err != nil {
		return nil, err
	}
	result, err := c.fetchTitleAuxiliary(ctx, id)
	if err != nil {
		return nil, err
	}
	if c.config.ExcludeEpisodes && strings.EqualFold(fmt.Sprint(result["titleType"]), "tvEpisode") {
		return nil, &APIError{Code: "not_found", Message: "title is an episode and episodes are excluded", StatusCode: 404}
	}
	return result, nil
}

func (c *Client) TitleExists(ctx context.Context, id string) (bool, error) {
	id = strings.ToLower(id)
	if err := validateIDFor(id, "tt"); err != nil {
		return false, err
	}
	_, err := c.resource(ctx, "/title/"+id+"/auxiliary", false)
	if isNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

func (c *Client) IsRedirectionTitle(ctx context.Context, id string) (bool, error) {
	id = strings.ToLower(id)
	if err := ValidateIMDbID(id); err != nil {
		return false, err
	}
	var data map[string]any
	var err error
	if strings.HasPrefix(id, "nm") {
		var value any
		value, err = c.resource(ctx, "/name/"+id+"/fulldetails", true)
		if err == nil {
			data, err = asObject(value)
			if err == nil {
				data, _ = data["base"].(map[string]any)
				if data == nil {
					err = invalidResponse("IMDb name resource is missing its base object")
				}
			}
		}
	} else {
		data, err = c.fetchTitleAuxiliary(ctx, id)
	}
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	returned, _ := data["id"].(string)
	if match := returnedIDPattern.FindStringSubmatch(returned); len(match) > 1 {
		return match[1] != id, nil
	}
	return false, nil
}

func (c *Client) rejectRedirection(ctx context.Context, id string) error {
	redirected, err := c.IsRedirectionTitle(ctx, id)
	if err != nil {
		return err
	}
	if redirected {
		return &APIError{Code: "not_found", Message: id + " is a redirection IMDb ID", StatusCode: 404}
	}
	return nil
}

// Copyright 2026 IMDbPie Go contributors.
// Derived from IMDbPie, Copyright 2017 Richard O'Dwyer.
// SPDX-License-Identifier: Apache-2.0

package imdbpie

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Search text keeps Unicode letters and digits instead of transliterating them
// through Python's text-unidecode. This is an intentional compatibility change.
// The public suggestion CDN does not receive mobile temporary credentials.
func cleanQuery(query string) (string, string, error) {
	if !utf8.ValidString(query) || len(query) > 512 {
		return "", "", invalidInput("search query must be valid UTF-8 and at most 512 bytes")
	}
	var out strings.Builder
	separator := false
	var first rune
	for _, r := range query {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || (unicode.IsMark(r) && out.Len() > 0) {
			if separator && out.Len() > 0 {
				out.WriteByte('+')
			}
			separator = false
			out.WriteRune(r)
			if first == 0 && (unicode.IsLetter(r) || unicode.IsNumber(r)) {
				first = unicode.ToLower(r)
			}
		} else {
			separator = true
		}
	}
	if first == 0 {
		return "", "", invalidInput("search query must contain at least one letter or number")
	}
	return out.String(), string(first), nil
}

func (c *Client) suggest(ctx context.Context, query string) (map[string]any, error) {
	cleaned, first, err := cleanQuery(query)
	if err != nil {
		return nil, err
	}
	endpoint := c.config.SearchBaseURL + "/suggests/" + awsEscape(first) + "/" + awsEscape(cleaned) + ".json"
	return c.get(ctx, endpoint, nil, false, false)
}

func (c *Client) SearchForTitle(ctx context.Context, query string) ([]map[string]any, error) {
	data, err := c.suggest(ctx, query)
	if err != nil {
		return nil, err
	}
	entries, err := suggestEntries(data)
	if err != nil {
		return nil, err
	}
	results := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		id, _ := entry["id"].(string)
		if !strings.HasPrefix(id, "tt") {
			continue
		}
		label, ok := entry["l"].(string)
		if !ok {
			return nil, invalidResponse("IMDb suggestion is missing its title label")
		}
		var year any
		switch value := entry["y"].(type) {
		case json.Number:
			if value != "0" {
				year = value.String()
			}
		case string:
			if value != "" && value != "0" {
				year = value
			}
		case float64:
			if value != 0 {
				year = fmt.Sprint(value)
			}
		}
		results = append(results, map[string]any{"title": label, "year": year, "imdb_id": id, "type": entry["q"]})
	}
	return results, nil
}

func (c *Client) SearchForName(ctx context.Context, query string) ([]map[string]any, error) {
	data, err := c.suggest(ctx, query)
	if err != nil {
		return nil, err
	}
	entries, err := suggestEntries(data)
	if err != nil {
		return nil, err
	}
	results := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		id, _ := entry["id"].(string)
		if !strings.HasPrefix(id, "nm") {
			continue
		}
		label, ok := entry["l"].(string)
		if !ok {
			return nil, invalidResponse("IMDb suggestion is missing its name label")
		}
		results = append(results, map[string]any{"name": label, "imdb_id": id})
	}
	return results, nil
}

func suggestEntries(data map[string]any) ([]map[string]any, error) {
	if data["d"] == nil {
		return nil, nil
	}
	entries, ok := data["d"].([]any)
	if !ok {
		return nil, invalidResponse("IMDb suggestions must contain a result array")
	}
	result := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		object, ok := entry.(map[string]any)
		if !ok {
			return nil, invalidResponse("IMDb suggestion entry must be an object")
		}
		result = append(result, object)
	}
	return result, nil
}

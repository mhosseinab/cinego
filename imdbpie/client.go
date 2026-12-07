// Copyright 2026 IMDbPie Go contributors.
// Derived from IMDbPie, Copyright 2017 Richard O'Dwyer.
// SPDX-License-Identifier: Apache-2.0

// Package imdbpie implements IMDbPie's unofficial mobile JSON API in Go.
// The mobile service is controlled by IMDb and may change or reject requests.
package imdbpie

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL       = "https://api.imdbws.com"
	DefaultSearchBaseURL = "https://v2.sg.media-imdb.com"
	DefaultUserAgent     = "IMDb/8.3.1 (iPhone9,4; iOS 11.2.1)"
	DefaultAppKey        = "76a6cc20-6073-4290-8a2c-951b4580ae4a"
	maxResponseBytes     = 16 << 20
)

// Config is copied by NewClient. Start with DefaultConfig, then override fields.
// CredentialsFile is optional. Its contents contain temporary secrets, never
// executable objects. A zero CacheTTL disables the in-memory resource cache.
type Config struct {
	BaseURL         string
	SearchBaseURL   string
	AppKey          string
	UserAgent       string
	Locale          string
	CredentialsFile string
	ExcludeEpisodes bool
	CacheTTL        time.Duration
	CacheMaxEntries int
	HTTPClient      *http.Client
}

func DefaultConfig() Config {
	return Config{BaseURL: DefaultBaseURL, SearchBaseURL: DefaultSearchBaseURL,
		AppKey: DefaultAppKey, UserAgent: DefaultUserAgent, Locale: "en_US",
		CacheTTL: 5 * time.Minute, CacheMaxEntries: 128}
}

// Request uses the original Python client's operation names.
type Request struct {
	Operation string `json:"operation"`
	ID        string `json:"id,omitempty"`
	Query     string `json:"query,omitempty"`
	Season    int    `json:"season,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Offset    int    `json:"offset,omitempty"`
	Region    string `json:"region,omitempty"`
}

// APIError distinguishes input, upstream, authentication, and transport errors.
// Message never includes credentials or an untrusted upstream response body.
type APIError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	StatusCode int    `json:"status,omitempty"`
	Retryable  bool   `json:"retryable"`
	cause      error
}

func (e *APIError) Error() string { return e.Message }
func (e *APIError) Unwrap() error { return e.cause }

func invalidInput(message string) error { return &APIError{Code: "invalid_input", Message: message} }
func invalidResponse(message string) error {
	return &APIError{Code: "invalid_response", Message: message}
}

type cacheEntry struct {
	data     []byte
	expires  time.Time
	sequence uint64
}

// Client is safe for concurrent calls. Resource results are decoded separately
// for each caller, so modifying a returned map cannot alter cached data.
type Client struct {
	config        Config
	http          *http.Client
	region        string
	authGate      chan struct{}
	credentials   *temporaryCredentials
	cacheMu       sync.Mutex
	cache         map[string]cacheEntry
	cacheSequence uint64
	now           func() time.Time
}

func NewClient(config Config) (*Client, error) {
	defaults := DefaultConfig()
	if config.BaseURL == "" {
		config.BaseURL = defaults.BaseURL
	}
	if config.SearchBaseURL == "" {
		config.SearchBaseURL = defaults.SearchBaseURL
	}
	if config.AppKey == "" {
		config.AppKey = defaults.AppKey
	}
	if config.UserAgent == "" {
		config.UserAgent = defaults.UserAgent
	}
	if config.Locale == "" {
		config.Locale = defaults.Locale
	}
	if config.CacheMaxEntries == 0 {
		config.CacheMaxEntries = defaults.CacheMaxEntries
	}
	if config.CacheTTL < 0 || config.CacheMaxEntries < 1 {
		return nil, invalidInput("cache TTL must not be negative and cache size must be positive")
	}
	if strings.ContainsAny(config.UserAgent, "\r\n") {
		return nil, invalidInput("user agent must not contain newlines")
	}
	if !localePattern.MatchString(config.Locale) {
		return nil, invalidInput("locale must use a language and region, for example en_US")
	}
	for _, raw := range []string{config.BaseURL, config.SearchBaseURL} {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
			return nil, invalidInput("API base URLs must be HTTP(S) URLs without credentials, query, or fragment")
		}
		if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
			return nil, invalidInput("unencrypted API URLs are allowed only on loopback hosts")
		}
	}
	config.BaseURL = strings.TrimRight(config.BaseURL, "/")
	config.SearchBaseURL = strings.TrimRight(config.SearchBaseURL, "/")
	client := &http.Client{Timeout: 30 * time.Second}
	if config.HTTPClient != nil {
		copy := *config.HTTPClient
		client = &copy
		if client.Timeout <= 0 {
			client.Timeout = 30 * time.Second
		}
	}
	// Signed headers and temporary credentials must never follow redirects.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	parts := strings.FieldsFunc(config.Locale, func(r rune) bool { return r == '_' || r == '-' })
	c := &Client{config: config, http: client, region: strings.ToUpper(parts[len(parts)-1]),
		authGate: make(chan struct{}, 1), cache: make(map[string]cacheEntry), now: time.Now}
	c.authGate <- struct{}{}
	return c, nil
}

func isLoopbackHost(host string) bool {
	return strings.EqualFold(host, "localhost") || (net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback())
}

// ExcludesEpisodes reports the client's immutable episode filter.
func (c *Client) ExcludesEpisodes() bool { return c.config.ExcludeEpisodes }

func (c *Client) ClearCache() {
	c.cacheMu.Lock()
	c.cache = make(map[string]cacheEntry)
	c.cacheMu.Unlock()
}

func (c *Client) get(ctx context.Context, endpoint string, params url.Values, signed, cached bool) (map[string]any, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, invalidInput("invalid endpoint URL")
	}
	if params != nil {
		u.RawQuery = canonicalQuery(params)
	}
	key := u.String()
	if cached && c.config.CacheTTL > 0 {
		c.cacheMu.Lock()
		entry, ok := c.cache[key]
		c.cacheMu.Unlock()
		if ok && c.now().Before(entry.expires) {
			return decodeObject(entry.data, false)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, key, nil)
	if err != nil {
		return nil, invalidInput("could not create request")
	}
	req.Header.Set("User-Agent", c.config.UserAgent)
	req.Header.Set("Accept-Language", c.config.Locale)
	if signed {
		creds, err := c.getCredentials(ctx)
		if err != nil {
			return nil, err
		}
		signV4(req, creds, c.now(), "imdbapi", "us-east-1")
	}
	data, err := c.do(req, false)
	if err != nil {
		return nil, err
	}
	object, err := decodeObject(data, !signed)
	if err != nil {
		return nil, err
	}
	if payloadError(object["error"]) {
		return nil, &APIError{Code: "upstream_error", Message: "IMDb returned an error payload"}
	}
	if cached && c.config.CacheTTL > 0 {
		encoded, _ := json.Marshal(object)
		c.cacheMu.Lock()
		now := c.now()
		for oldKey, entry := range c.cache {
			if !now.Before(entry.expires) {
				delete(c.cache, oldKey)
			}
		}
		if _, present := c.cache[key]; !present && len(c.cache) >= c.config.CacheMaxEntries {
			var oldest string
			sequence := ^uint64(0)
			for k, entry := range c.cache {
				if entry.sequence < sequence {
					oldest = k
					sequence = entry.sequence
				}
			}
			delete(c.cache, oldest)
		}
		c.cacheSequence++
		c.cache[key] = cacheEntry{data: encoded, expires: now.Add(c.config.CacheTTL), sequence: c.cacheSequence}
		c.cacheMu.Unlock()
	}
	return object, nil
}

func payloadError(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		return x != "0"
	default:
		return true
	}
}

func (c *Client) do(req *http.Request, authentication bool) ([]byte, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		code, message, retryable := "request_failed", "request to IMDb failed", true
		if errors.Is(err, context.DeadlineExceeded) {
			code, message = "timeout", "IMDb request timed out"
		} else if errors.Is(err, context.Canceled) {
			code, message, retryable = "canceled", "IMDb request canceled", false
		} else {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				code, message = "timeout", "IMDb request timed out"
			}
		}
		return nil, &APIError{Code: code, Message: message, Retryable: retryable, cause: err}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, &APIError{Code: "request_failed", Message: "could not read IMDb response", Retryable: true, cause: err}
	}
	if len(data) > maxResponseBytes {
		return nil, invalidResponse("IMDb response exceeded the 16 MiB limit")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code := "upstream_http"
		if resp.StatusCode == http.StatusNotFound {
			code = "not_found"
		}
		if authentication {
			code = "authentication_error"
		}
		return nil, &APIError{Code: code, Message: fmt.Sprintf("IMDb %s returned HTTP %d", map[bool]string{true: "credential endpoint", false: "endpoint"}[authentication], resp.StatusCode), StatusCode: resp.StatusCode, Retryable: resp.StatusCode == 429 || resp.StatusCode >= 500}
	}
	return data, nil
}

func decodeObject(data []byte, allowJSONP bool) (map[string]any, error) {
	data = bytes.TrimSpace(data)
	if allowJSONP && bytes.HasPrefix(bytes.ToLower(data), []byte("imdb$")) {
		open := bytes.IndexByte(data, '(')
		data = bytes.TrimSpace(bytes.TrimSuffix(data, []byte(";")))
		if open < 6 || len(data) <= open+1 || data[len(data)-1] != ')' || !callbackPattern.Match(data[:open]) {
			return nil, invalidResponse("IMDb returned malformed JSONP")
		}
		data = data[open+1 : len(data)-1]
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var result map[string]any
	if err := decoder.Decode(&result); err != nil || result == nil {
		return nil, invalidResponse("IMDb returned invalid JSON object")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, invalidResponse("IMDb returned trailing data after JSON")
	}
	return result, nil
}

func (c *Client) resource(ctx context.Context, path string, cached bool) (any, error) {
	data, err := c.get(ctx, c.config.BaseURL+path, nil, true, cached)
	if err != nil {
		return nil, err
	}
	resource, present := data["resource"]
	if !present || resource == nil {
		return nil, invalidResponse("IMDb response is missing its resource field")
	}
	return resource, nil
}

func asObject(value any) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, invalidResponse("IMDb resource must be a JSON object")
	}
	return object, nil
}

func isNotFound(err error) bool {
	var api *APIError
	return errors.As(err, &api) && api.Code == "not_found"
}

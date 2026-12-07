// Copyright 2026 IMDbPie Go contributors.
// Adapted for CineGo. SPDX-License-Identifier: Apache-2.0

// Package liveapi exposes CineGo's optional IMDb mobile API as a JSON protocol.
// It does not open or modify CineGo's local dataset database.
package liveapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mhosseinab/cinego/imdbpie"
)

const maxInputBytes = 1 << 20

var localePattern = regexp.MustCompile(`^[A-Za-z]{2,3}[_-][A-Za-z]{2}$`)

type Input struct {
	imdbpie.Request
	Locale          string `json:"locale,omitempty"`
	ExcludeEpisodes bool   `json:"exclude_episodes,omitempty"`
	Format          string `json:"format,omitempty"`
	TimeoutSeconds  int    `json:"timeout_seconds,omitempty"`
}

type ErrorPayload struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Status    int    `json:"status,omitempty"`
	Retryable bool   `json:"retryable"`
}

type Envelope struct {
	OK        bool          `json:"ok"`
	Operation string        `json:"operation,omitempty"`
	Data      any           `json:"data,omitempty"`
	Error     *ErrorPayload `json:"error,omitempty"`
}

type clientKey struct {
	locale          string
	excludeEpisodes bool
}

// The server reuses clients, credential state and response caches across requests.
// Bounded keys prevent arbitrary locale values from growing memory indefinitely.
type Runner struct {
	config  imdbpie.Config
	mu      sync.Mutex
	clients map[clientKey]*imdbpie.Client
	order   []clientKey
}

func FromEnv() (*Runner, error) {
	cfg := imdbpie.DefaultConfig()
	if value := os.Getenv("CINEGO_IMDB_BASE_URL"); value != "" {
		cfg.BaseURL = value
	}
	if value := os.Getenv("CINEGO_IMDB_SEARCH_BASE_URL"); value != "" {
		cfg.SearchBaseURL = value
	}
	if value := os.Getenv("CINEGO_IMDB_LOCALE"); value != "" {
		cfg.Locale = value
	}
	if !localePattern.MatchString(cfg.Locale) {
		return nil, invalid("CINEGO_IMDB_LOCALE must be a locale such as en_US or de_AT")
	}
	cacheDir := os.Getenv("CINEGO_IMDB_CACHE_DIR")
	if cacheDir == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			cacheDir = filepath.Join(dir, "cinego", "imdb")
		}
	}
	if cacheDir != "" && cacheDir != "off" {
		// Separate credentials for admin-configured API origins.
		digest := sha256.Sum256([]byte(cfg.BaseURL + "\x00" + cfg.AppKey))
		cfg.CredentialsFile = filepath.Join(cacheDir, fmt.Sprintf("credentials-%x.json", digest[:8]))
	}
	return NewRunner(cfg)
}

func DecodeInput(reader io.Reader) (Input, error) {
	var in Input
	data, err := io.ReadAll(io.LimitReader(reader, maxInputBytes+1))
	if err != nil {
		return in, invalid("could not read JSON request")
	}
	if len(data) > maxInputBytes {
		return in, invalid("request exceeds 1 MiB")
	}
	if len(strings.TrimSpace(string(data))) == 0 || strings.TrimSpace(string(data))[0] != '{' {
		return in, invalid("request must be one JSON object")
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		return in, invalid("invalid JSON request: " + err.Error())
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return in, invalid("request must contain exactly one JSON object")
	}
	return in, nil
}

func (r *Runner) Execute(ctx context.Context, in Input) Envelope {
	if in.Operation == "" {
		return Failure("", invalid("operation is required; run 'cinego live operations' to list operations"))
	}
	if in.Format == "" {
		in.Format = "raw"
	}
	if in.Format != "raw" && in.Format != "normalized" {
		return Failure(in.Operation, invalid("format must be raw or normalized"))
	}
	if in.Locale == "" {
		in.Locale = r.config.Locale
	}
	if !localePattern.MatchString(in.Locale) {
		return Failure(in.Operation, invalid("locale must be a locale such as en_US or de_AT"))
	}
	if in.TimeoutSeconds == 0 {
		in.TimeoutSeconds = 30
	}
	if in.TimeoutSeconds < 1 || in.TimeoutSeconds > 300 {
		return Failure(in.Operation, invalid("timeout_seconds must be between 1 and 300"))
	}
	allowed := imdbpie.Operations()
	if in.Format == "normalized" {
		allowed = imdbpie.FacadeOperations()
	}
	if !contains(allowed, in.Operation) {
		return Failure(in.Operation, invalid("unsupported "+in.Format+" operation: "+in.Operation))
	}
	client, err := r.client(in.Locale, in.ExcludeEpisodes)
	if err != nil {
		return Failure(in.Operation, err)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(in.TimeoutSeconds)*time.Second)
	defer cancel()
	var result any
	if in.Format == "normalized" {
		result, err = imdbpie.NewFacade(client).Call(ctx, in.Request)
	} else {
		result, err = client.Call(ctx, in.Request)
	}
	if err != nil {
		return Failure(in.Operation, err)
	}
	return Envelope{OK: true, Operation: in.Operation, Data: result}
}

func (r *Runner) client(locale string, excludeEpisodes bool) (*imdbpie.Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := clientKey{locale, excludeEpisodes}
	if client, ok := r.clients[key]; ok {
		return client, nil
	}
	cfg := r.config
	cfg.Locale, cfg.ExcludeEpisodes = locale, excludeEpisodes
	client, err := imdbpie.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	if len(r.order) >= 16 {
		delete(r.clients, r.order[0])
		r.order = r.order[1:]
	}
	r.clients[key] = client
	r.order = append(r.order, key)
	return client, nil
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func invalid(message string) error {
	return &imdbpie.APIError{Code: "invalid_request", Message: message}
}

func IsInputError(code string) bool {
	switch code {
	case "invalid_request", "invalid_input", "invalid_id", "invalid_operation", "unsupported_operation", "unknown_operation":
		return true
	default:
		return false
	}
}

func Failure(operation string, err error) Envelope {
	result := Envelope{Operation: operation, Error: &ErrorPayload{Code: "internal_error", Message: err.Error()}}
	var apiError *imdbpie.APIError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		result.Error.Code, result.Error.Message, result.Error.Retryable = "timeout", "operation timed out", true
	case errors.Is(err, context.Canceled):
		result.Error.Code, result.Error.Message = "canceled", "operation canceled"
	case errors.As(err, &apiError):
		result.Error = &ErrorPayload{Code: apiError.Code, Message: apiError.Message, Status: apiError.StatusCode, Retryable: apiError.Retryable}
	}
	return result
}

func Operations() map[string]any {
	return map[string]any{"raw": imdbpie.Operations(), "normalized": imdbpie.FacadeOperations()}
}

func WriteJSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

// NewRunner validates immutable client configuration without contacting IMDb.
func NewRunner(config imdbpie.Config) (*Runner, error) {
	if config.Locale == "" {
		config.Locale = imdbpie.DefaultConfig().Locale
	}
	if _, err := imdbpie.NewClient(config); err != nil {
		return nil, err
	}
	return &Runner{config: config, clients: make(map[clientKey]*imdbpie.Client)}, nil
}

// ExitError carries the CLI status after a structured error has been written.
type ExitError struct{ Detail ErrorPayload }

func (e *ExitError) Error() string { return e.Detail.Message }
func (e *ExitError) ExitCode() int {
	if IsInputError(e.Detail.Code) {
		return 2
	}
	return 1
}

// WriteResult emits exactly one protocol envelope. Failure envelopes return an
// ExitError so the native CLI can retain the documented machine-readable status.
func WriteResult(writer io.Writer, result Envelope) error {
	if err := WriteJSON(writer, result); err != nil {
		return fmt.Errorf("write live result: %w", err)
	}
	if !result.OK {
		return &ExitError{Detail: *result.Error}
	}
	return nil
}

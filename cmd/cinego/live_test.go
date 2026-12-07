package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhosseinab/cinego/internal/liveapi"
)

func runLive(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	cmd := newRoot()
	var output, diagnostics bytes.Buffer
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&output)
	cmd.SetErr(&diagnostics)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return output.String(), err
}

func noDataset(t *testing.T) string {
	t.Helper()
	db := filepath.Join(t.TempDir(), "not-imported.db")
	t.Setenv("CINEGO_DB", "sqlite://"+db)
	t.Setenv("CINEGO_IMDB_CACHE_DIR", "off")
	return db
}

func assertNoDatabase(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("live command unexpectedly created/opened a dataset file: %v", err)
	}
}

func TestLiveRunJSONWithoutDataset(t *testing.T) {
	db := noDataset(t)
	out, err := runLive(t, `{"operation":"validate_imdb_id","id":"tt0133093"}`, "live", "run")
	if err != nil {
		t.Fatalf("live run: %v; output=%s", err, out)
	}
	decoder := json.NewDecoder(strings.NewReader(out))
	var result liveapi.Envelope
	if err := decoder.Decode(&result); err != nil || !result.OK || result.Operation != "validate_imdb_id" || result.Data != true {
		t.Fatalf("invalid JSON result: %+v %v", result, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("expected one JSON object, got trailing output: %v", err)
	}
	assertNoDatabase(t, db)
}

func TestLiveOperationsWithoutConfigurationOrDataset(t *testing.T) {
	db := noDataset(t)
	t.Setenv("CINEGO_IMDB_LOCALE", "invalid")
	out, err := runLive(t, "", "live", "operations")
	if err != nil {
		t.Fatalf("local operations registry depends on upstream configuration: %v", err)
	}
	var operations map[string][]string
	if err := json.Unmarshal([]byte(out), &operations); err != nil {
		t.Fatal(err)
	}
	if len(operations["raw"]) != 54 || len(operations["normalized"]) != 13 {
		t.Fatalf("incomplete operations: %v", operations)
	}
	assertNoDatabase(t, db)
}

func TestLiveDirectOperationIsNativeCobra(t *testing.T) {
	db := noDataset(t)
	out, err := runLive(t, "", "live", "validate_imdb_id", "--id", "tt0133093", "--format", "raw")
	if err != nil || !strings.Contains(out, `"data":true`) {
		t.Fatalf("native operation: %v %s", err, out)
	}
	help, err := runLive(t, "", "live", "get_title", "--help")
	if err != nil || !strings.Contains(help, "--format") || !strings.Contains(help, "--id") {
		t.Fatalf("native Cobra help missing: %v %s", err, help)
	}
	assertNoDatabase(t, db)
}

func TestLiveRunSearchUsesCanonicalEnvironment(t *testing.T) {
	db := noDataset(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/suggests/i/") || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected suggestion request: %s authorization=%t", r.URL.Path, r.Header.Get("Authorization") != "")
		}
		_, _ = io.WriteString(w, `imdb$interstellar({"d":[{"id":"tt0816692","l":"Interstellar","y":2014,"q":"feature"}]});`)
	}))
	defer server.Close()
	t.Setenv("CINEGO_IMDB_SEARCH_BASE_URL", server.URL)
	t.Setenv("CINEGO_IMDB_BASE_URL", server.URL)
	out, err := runLive(t, `{"operation":"search_for_title","query":"Interstellar"}`, "live", "run")
	if err != nil || !strings.Contains(out, `"imdb_id":"tt0816692"`) {
		t.Fatalf("live search: %v %s", err, out)
	}
	assertNoDatabase(t, db)
}

func TestLiveInvalidInputStatusAndEnvelope(t *testing.T) {
	noDataset(t)
	for _, data := range []string{
		`{"operation":"get_title","id":"tt01"}`,
		`{"operation":"execute_shell","query":"sh"}`,
		`{"operation":"get_title","id":"tt0111161","timeout_seconds":301}`,
		`{"operation":"get_title","id":"tt0111161","unexpected":true}`,
		`{} {}`,
		`null`,
	} {
		out, err := runLive(t, data, "live", "run")
		if commandExitCode(err) != 2 {
			t.Errorf("input %s: exit=%d, error=%v, output=%s", data, commandExitCode(err), err, out)
		}
		var result liveapi.Envelope
		if decodeErr := json.Unmarshal([]byte(out), &result); decodeErr != nil || result.OK || result.Error == nil {
			t.Fatalf("expected JSON error, got %s (%v)", out, decodeErr)
		}
	}
}

func TestLiveConfigurationFailureIncludesOperation(t *testing.T) {
	noDataset(t)
	t.Setenv("CINEGO_IMDB_LOCALE", "bad-locale-value")
	out, err := runLive(t, `{"operation":"validate_imdb_id","id":"tt0133093"}`, "live", "run")
	if commandExitCode(err) != 2 || !strings.Contains(out, `"operation":"validate_imdb_id"`) || !strings.Contains(out, "CINEGO_IMDB_LOCALE") {
		t.Fatalf("configuration error lost its context: %v %s", err, out)
	}
}

func TestLiveUpstreamErrorStatus(t *testing.T) {
	noDataset(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream denial", http.StatusForbidden)
	}))
	defer server.Close()
	t.Setenv("CINEGO_IMDB_BASE_URL", server.URL)
	t.Setenv("CINEGO_IMDB_SEARCH_BASE_URL", server.URL)
	out, err := runLive(t, `{"operation":"search_for_title","query":"Interstellar"}`, "live", "run")
	if commandExitCode(err) != 1 || !strings.Contains(out, `"status":403`) || strings.Contains(out, "upstream denial") {
		t.Fatalf("upstream error was not preserved/sanitized: %v %s", err, out)
	}
}

func TestLiveBadFlagsAndArgumentsHaveInputExitStatus(t *testing.T) {
	noDataset(t)
	for _, args := range [][]string{
		{"live", "run", "unexpected"},
		{"live", "get_title", "--unknown"},
		{"live", "get_title", "--timeout", "abc"},
		{"live", "not_an_operation"},
	} {
		out, err := runLive(t, "", args...)
		if commandExitCode(err) != 2 || !json.Valid([]byte(out)) {
			t.Errorf("args=%v: exit=%d error=%v output=%s", args, commandExitCode(err), err, out)
		}
	}
}

func TestDatasetCommandsDoNotReadLiveConfiguration(t *testing.T) {
	noDataset(t)
	t.Setenv("CINEGO_IMDB_LOCALE", "invalid")
	t.Setenv("CINEGO_IMDB_BASE_URL", "not-a-url")
	out, err := runLive(t, "", "--help")
	if err != nil || !strings.Contains(out, "live") || !strings.Contains(out, "personal and non-commercial use only") {
		t.Fatalf("root help changed unexpectedly: %v %s", err, out)
	}
	_, err = runLive(t, "", "get", "title", "tt0133093")
	if err == nil || !strings.Contains(err.Error(), "cinego import") || strings.Contains(err.Error(), "CINEGO_IMDB") || commandExitCode(err) != 1 {
		t.Fatalf("dataset command should retain its original missing-database error: %v", err)
	}
}

func TestCommandExitCodeKeepsDatasetBehavior(t *testing.T) {
	if commandExitCode(nil) != 0 || commandExitCode(errors.New("dataset error")) != 1 {
		t.Fatal("existing command exit statuses changed")
	}
}

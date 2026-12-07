// SPDX-License-Identifier: Apache-2.0
package liveapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mhosseinab/cinego/imdbpie"
)

type announcedAddress struct{ lines chan string }

func (w announcedAddress) Write(p []byte) (int, error) {
	w.lines <- string(p)
	return len(p), nil
}

func TestStandaloneServerLifecycle(t *testing.T) {
	runner, err := NewRunner(imdbpie.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	writer := announcedAddress{lines: make(chan string, 1)}
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, runner, "127.0.0.1:0", "test-token", "test-version", writer) }()
	var address string
	select {
	case announcement := <-writer.lines:
		fields := strings.Fields(announcement)
		address = fields[len(fields)-1]
	case err := <-done:
		t.Fatalf("server stopped before listening: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not start")
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://" + address + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	var health map[string]any
	err = json.NewDecoder(response.Body).Decode(&health)
	_ = response.Body.Close()
	if err != nil || response.StatusCode != 200 || health["service"] != "cinego-live" || health["version"] != "test-version" || health["upstream_checked"] != false {
		t.Fatalf("unexpected process health: %v, %v", health, err)
	}
	request, err := http.NewRequest(http.MethodPost, "http://"+address+"/v1/execute", strings.NewReader(`{"operation":"validate_imdb_id","id":"tt0133093"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer test-token")
	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	result, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil || response.StatusCode != 200 || !strings.Contains(string(result), `"data":true`) {
		t.Fatalf("DB-free execution failed: %s (%v)", result, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("graceful shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server ignored cancellation")
	}
}

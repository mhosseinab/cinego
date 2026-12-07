package imdbpie_test

import (
	"context"
	"os"
	"testing"
	"time"

	imdbpie "github.com/mhosseinab/cinego/imdbpie"
)

// Live tests make a few real IMDb requests. They are never part of offline CI.
// Run intentionally with CINEGO_IMDB_LIVE=1 go test -run TestLive -v ./imdbpie.
func liveClient(t *testing.T) (*imdbpie.Client, context.Context) {
	t.Helper()
	if os.Getenv("CINEGO_IMDB_LIVE") != "1" {
		t.Skip("set CINEGO_IMDB_LIVE=1 to contact the unofficial IMDb service")
	}
	client, err := imdbpie.NewClient(imdbpie.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	return client, ctx
}

func TestLiveSearch(t *testing.T) {
	client, ctx := liveClient(t)
	results, err := client.SearchForTitle(ctx, "Interstellar")
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range results {
		if result["imdb_id"] == "tt0816692" {
			t.Log("IMDb returned Interstellar (tt0816692)")
			return
		}
	}
	t.Fatal("IMDb search did not return expected title tt0816692")
}

func TestLiveSignedTitle(t *testing.T) {
	client, ctx := liveClient(t)
	result, err := client.GetTitle(ctx, "tt0111161")
	if err != nil {
		t.Fatal(err)
	}
	base, ok := result["base"].(map[string]any)
	if !ok || base["title"] != "The Shawshank Redemption" {
		t.Fatal("IMDb returned an unexpected title structure")
	}
	t.Log("temporary credentials, signed auxiliary request, and title resource succeeded")
}

func TestLiveNormalizedTitle(t *testing.T) {
	client, ctx := liveClient(t)
	result, err := imdbpie.NewFacade(client).Call(ctx, imdbpie.Request{Operation: "get_title", ID: "tt0111161"})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		t.Fatal("normalized title result was nil")
	}
	t.Log("normalized title fetch succeeded")
}

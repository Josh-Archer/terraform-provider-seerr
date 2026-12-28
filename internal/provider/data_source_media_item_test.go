package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestMediaItemDataSourceReadSuccess(t *testing.T) {
	api := newFakeSeerrMediaAPI(
		map[string]any{"id": 9, "tmdbId": 551, "mediaType": "tv", "status": 2, "status4k": 1},
		map[string]any{"id": 7, "tmdbId": 550, "tvdbId": 12345, "mediaType": "movie", "status": 5, "status4k": 1},
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !api.serve(w, r) {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	d := &MediaItemDataSource{
		client: NewClient(baseURL, "abc123", "test-agent", false, defaultRequestTimeout, 0, 0),
	}
	data := MediaItemDataSourceModel{ID: types.StringValue("7")}

	if err := d.refreshMediaItem(context.Background(), &data); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := data.TMDBID.ValueInt64(); got != 550 {
		t.Fatalf("expected tmdb_id 550, got %d", got)
	}
	if got := data.TVDBID.ValueInt64(); got != 12345 {
		t.Fatalf("expected tvdb_id 12345, got %d", got)
	}
	if got := data.MediaType.ValueString(); got != "movie" {
		t.Fatalf("expected media_type movie, got %q", got)
	}
	if got := data.Status.ValueInt64(); got != 5 {
		t.Fatalf("expected status 5, got %d", got)
	}
	if got := data.Status4k.ValueInt64(); got != 1 {
		t.Fatalf("expected status_4k 1, got %d", got)
	}
	if data.ResponseJSON.IsNull() || !strings.Contains(data.ResponseJSON.ValueString(), `"tmdbId":550`) {
		t.Fatalf("expected response_json to hold media 7's record, got %q", data.ResponseJSON.ValueString())
	}
}

func TestMediaItemDataSourceReadNotFound(t *testing.T) {
	api := newFakeSeerrMediaAPI(manyMedia(1, 3)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !api.serve(w, r) {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected path", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	d := &MediaItemDataSource{
		client: NewClient(baseURL, "abc123", "test-agent", false, defaultRequestTimeout, 0, 0),
	}
	data := MediaItemDataSourceModel{ID: types.StringValue("999")}

	err = d.refreshMediaItem(context.Background(), &data)
	if err == nil {
		t.Fatal("expected error for a missing media ID")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "not found") && !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected not-found diagnostic, got %v", err)
	}
}

package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runWatchlistCreate drives WatchlistResource.Create against a mock Seerr and
// returns the decoded POST body plus the resulting state.
func runWatchlistCreate(t *testing.T, tmdbID int64, mediaType string, lookup http.HandlerFunc) (map[string]any, WatchlistResourceModel) {
	t.Helper()
	var posted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/watchlist":
			body, _ := io.ReadAll(r.Body)
			require.NoError(t, json.Unmarshal(body, &posted))
			// Mirror Seerr: the response is the saved Watchlist entity, whose
			// title is whatever was posted (default '').
			title, _ := posted["title"].(string)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "tmdbId": posted["tmdbId"], "mediaType": posted["mediaType"], "title": title, "ratingKey": ""})
		case r.Method == http.MethodGet:
			lookup(w, r)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)
	r := &WatchlistResource{client: NewClient(baseURL, "REDACTED_TEST_VALUE", "test-agent", false, defaultRequestTimeout, 0, 0)}

	ctx := t.Context()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, plan.Set(ctx, &WatchlistResourceModel{
		ID:        types.StringUnknown(),
		TMDBID:    types.Int64Value(tmdbID),
		MediaType: types.StringValue(mediaType),
		Title:     types.StringUnknown(),
		Overview:  types.StringUnknown(),
	}).HasError())

	resp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

	var got WatchlistResourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	return posted, got
}

func TestWatchlistResource_Create_SendsResolvedMovieTitle(t *testing.T) {
	var lookedUp string
	posted, state := runWatchlistCreate(t, 550, "movie", func(w http.ResponseWriter, r *http.Request) {
		lookedUp = r.URL.Path
		_, _ = w.Write([]byte(`{"id":550,"title":"Fight Club","overview":"An insomniac office worker..."}`))
	})
	assert.Equal(t, "/api/v1/movie/550", lookedUp)
	assert.Equal(t, "Fight Club", posted["title"], "create must send the resolved title so Seerr does not store ''")
	assert.Equal(t, float64(550), posted["tmdbId"])
	assert.Equal(t, "movie", posted["mediaType"])
	assert.Equal(t, "550:movie", state.ID.ValueString())
	assert.Equal(t, "Fight Club", state.Title.ValueString())
	assert.Equal(t, "An insomniac office worker...", state.Overview.ValueString())
}

func TestWatchlistResource_Create_SendsResolvedTVName(t *testing.T) {
	var lookedUp string
	posted, state := runWatchlistCreate(t, 1396, "tv", func(w http.ResponseWriter, r *http.Request) {
		lookedUp = r.URL.Path
		_, _ = w.Write([]byte(`{"id":1396,"name":"Breaking Bad","overview":"A chemistry teacher..."}`))
	})
	assert.Equal(t, "/api/v1/tv/1396", lookedUp)
	assert.Equal(t, "Breaking Bad", posted["title"])
	assert.Equal(t, "Breaking Bad", state.Title.ValueString())
	assert.Equal(t, "A chemistry teacher...", state.Overview.ValueString())
}

func TestWatchlistResource_Create_LookupFailureFallsBack(t *testing.T) {
	posted, state := runWatchlistCreate(t, 42, "movie", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	_, hasTitle := posted["title"]
	assert.False(t, hasTitle, "failed lookup must omit title rather than send an empty one")
	assert.Equal(t, "movie (42)", state.Title.ValueString())
	assert.Equal(t, "", state.Overview.ValueString())
}

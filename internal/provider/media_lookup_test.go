package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// fakeSeerrMediaAPI mimics Seerr's media routes: GET /api/v1/media is a paged
// list ordered by id descending, and GET /api/v1/media/{id} does not exist
// (Seerr's OpenAPI validator answers 405 for it).
type fakeSeerrMediaAPI struct {
	mu        sync.Mutex
	items     map[int64]map[string]any
	listCalls int
	skips     []int
}

func newFakeSeerrMediaAPI(items ...map[string]any) *fakeSeerrMediaAPI {
	f := &fakeSeerrMediaAPI{items: map[int64]map[string]any{}}
	for _, item := range items {
		id, _ := int64ValueFromAny(item["id"])
		f.items[id] = item
	}
	return f
}

func (f *fakeSeerrMediaAPI) set(id int64, key string, value any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items[id][key] = value
}

// serve handles Seerr media read routes and reports whether it handled req.
func (f *fakeSeerrMediaAPI) serve(w http.ResponseWriter, req *http.Request) bool {
	if req.Method != http.MethodGet || !strings.HasPrefix(req.URL.Path, "/api/v1/media") {
		return false
	}
	if req.URL.Path != "/api/v1/media" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte(`{"message":"GET method not allowed"}`))
		return true
	}
	take, skip := 20, 0
	if v := req.URL.Query().Get("take"); v != "" {
		take, _ = strconv.Atoi(v)
	}
	if v := req.URL.Query().Get("skip"); v != "" {
		skip, _ = strconv.Atoi(v)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	f.skips = append(f.skips, skip)
	ids := make([]int64, 0, len(f.items))
	for id := range f.items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] > ids[j] })
	results := []map[string]any{}
	for i := skip; i < len(ids) && i < skip+take; i++ {
		results = append(results, f.items[ids[i]])
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"pageInfo": map[string]any{"pageSize": take, "results": len(ids), "page": skip/take + 1},
		"results":  results,
	})
	return true
}

func newMediaLookupClient(t *testing.T, handler http.HandlerFunc) *APIClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)
	return NewClient(baseURL, "test-key", "test-agent", false, defaultRequestTimeout, 0, 0)
}

func manyMedia(from, to int64) []map[string]any {
	items := []map[string]any{}
	for id := from; id <= to; id++ {
		items = append(items, map[string]any{"id": id, "tmdbId": 1000 + id, "mediaType": "movie", "status": 2, "status4k": 1})
	}
	return items
}

func TestFetchMediaByIDPagesThroughList(t *testing.T) {
	api := newFakeSeerrMediaAPI(manyMedia(1, 250)...)
	client := newMediaLookupClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !api.serve(w, r) {
			http.NotFound(w, r)
		}
	})

	raw, err := fetchMediaByID(context.Background(), client, "42")
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))
	require.EqualValues(t, 42, got["id"])
	require.EqualValues(t, 1042, got["tmdbId"])
	// 250..151 on page one, 150..51 on page two, 50..1 on page three.
	require.Equal(t, []int{0, 100, 200}, api.skips)
}

func TestFetchMediaByIDStopsOncePageIsBelowTarget(t *testing.T) {
	items := manyMedia(1, 250)
	api := newFakeSeerrMediaAPI(items...)
	delete(api.items, 200)
	client := newMediaLookupClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !api.serve(w, r) {
			http.NotFound(w, r)
		}
	})

	_, err := fetchMediaByID(context.Background(), client, "200")
	require.True(t, errors.Is(err, errMediaNotFound), "got %v", err)
	require.Equal(t, 1, api.listCalls, "ids are sorted descending, so the first page already passed 200")
}

func TestFetchMediaByIDNotFoundAtEndOfList(t *testing.T) {
	api := newFakeSeerrMediaAPI(manyMedia(1, 3)...)
	client := newMediaLookupClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !api.serve(w, r) {
			http.NotFound(w, r)
		}
	})
	_, err := fetchMediaByID(context.Background(), client, "999")
	require.True(t, errors.Is(err, errMediaNotFound), "got %v", err)
}

func TestFetchMediaByIDRejectsInvalidIDAndSurfacesAPIErrors(t *testing.T) {
	client := newMediaLookupClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	})
	_, err := fetchMediaByID(context.Background(), client, "abc")
	require.ErrorContains(t, err, "invalid Seerr media ID")
	_, err = fetchMediaByID(context.Background(), client, "7")
	require.ErrorContains(t, err, "status 403")
	require.False(t, errors.Is(err, errMediaNotFound))
}

func TestFakeSeerrMediaAPIRejectsSingleItemGet(t *testing.T) {
	api := newFakeSeerrMediaAPI(manyMedia(7, 7)...)
	client := newMediaLookupClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !api.serve(w, r) {
			http.NotFound(w, r)
		}
	})
	res, err := client.Request(context.Background(), "GET", "/api/v1/media/7", "", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
}

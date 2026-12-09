package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestBlocklistResourceSchema(t *testing.T) {
	t.Parallel()
	assertResourceSchemaContract(t, NewBlocklistResource(), map[string]resourceAttributeContract{
		"id":               computedString,
		"tmdb_id":          requiredInt64,
		"media_type":       requiredString,
		"title":            optionalComputedString,
		"user_id":          optionalComputedInt64,
		"blocklisted_tags": optionalComputedString,
		"created_at":       computedString,
	}, nil)
}

func TestBlocklistResourceSchemaRequiresReplace(t *testing.T) {
	t.Parallel()
	r := NewBlocklistResource()
	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	require.False(t, resp.Diagnostics.HasError())

	for _, attrName := range []string{"title", "blocklisted_tags", "tmdb_id", "media_type", "user_id"} {
		attr, ok := resp.Schema.Attributes[attrName]
		require.True(t, ok, "attribute %s not found", attrName)
		switch a := attr.(type) {
		case rschema.StringAttribute:
			require.NotEmpty(t, a.PlanModifiers, "string attribute %s missing plan modifiers", attrName)
		case rschema.Int64Attribute:
			require.NotEmpty(t, a.PlanModifiers, "int64 attribute %s missing plan modifiers", attrName)
		}
	}
}

func newBlocklistMock(t *testing.T, status int, body string, calls *int32) *BlocklistResource {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(calls, 1)
		if r.URL.Query().Get("mediaType") == "" {
			// Upstream Seerr rejects blocklist lookups without mediaType.
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)
	return &BlocklistResource{client: NewClient(baseURL, "k", "ua", false, defaultRequestTimeout, 0, 0)}
}

// Upstream Seerr does not persist the `user` relation from the POST body, so
// GET /blocklist/:id returns `user: null`.
func TestBlocklistRefreshKeepsConfiguredUserIDWhenAPIReturnsNull(t *testing.T) {
	t.Parallel()
	var calls int32
	r := newBlocklistMock(t, 200, `{"tmdbId":438631,"mediaType":"movie","title":"Dune","user":null,"blocklistedTags":null,"createdAt":"2025-01-01"}`, &calls)

	data := BlocklistModel{TMDBID: types.Int64Value(438631), MediaType: types.StringValue("movie"), UserID: types.Int64Value(5)}
	require.NoError(t, r.refreshBlocklist(context.Background(), &data))
	require.Equal(t, types.Int64Value(5), data.UserID)

	// After import there is no prior value: it stays null rather than unknown.
	imported := BlocklistModel{TMDBID: types.Int64Value(438631), MediaType: types.StringValue("movie"), UserID: types.Int64Null()}
	require.NoError(t, r.refreshBlocklist(context.Background(), &imported))
	require.True(t, imported.UserID.IsNull())
}

func TestBlocklistRefreshUsesAPIUserWhenPresent(t *testing.T) {
	t.Parallel()
	var calls int32
	r := newBlocklistMock(t, 200, `{"tmdbId":1,"mediaType":"tv","user":{"id":9}}`, &calls)
	data := BlocklistModel{TMDBID: types.Int64Value(1), MediaType: types.StringValue("tv"), UserID: types.Int64Value(5)}
	require.NoError(t, r.refreshBlocklist(context.Background(), &data))
	require.Equal(t, types.Int64Value(9), data.UserID)
}

func TestBlocklistRefreshDoesNotRetryWithoutMediaType(t *testing.T) {
	t.Parallel()
	var calls int32
	r := newBlocklistMock(t, 400, `{"message":"bad"}`, &calls)
	data := BlocklistModel{TMDBID: types.Int64Value(1), MediaType: types.StringValue("movie")}
	require.Error(t, r.refreshBlocklist(context.Background(), &data))
	require.EqualValues(t, 1, atomic.LoadInt32(&calls))
}

func TestBlocklistResourceWriteLifecycle(t *testing.T) {
	t.Parallel()
	const itemURI = "/api/v1/blocklist/1042?mediaType=movie"
	res := NewBlocklistResource()
	configureLifecycleHTTP(t, res,
		lifecycleHTTPExchange{
			method: http.MethodPost, uri: "/api/v1/blocklist", status: http.StatusCreated,
			requestBody: `{"tmdbId":1042,"mediaType":"movie","title":"Fixture title","user":7,"blocklistedTags":"fixture"}`,
		},
		lifecycleHTTPExchange{
			method: http.MethodGet, uri: itemURI, status: http.StatusOK,
			responseBody: `{"tmdbId":1042,"mediaType":"movie","title":"Fixture title","user":null,"blocklistedTags":"fixture","createdAt":"2026-01-01T00:00:00Z"}`,
		},
		lifecycleHTTPExchange{
			method: http.MethodGet, uri: itemURI, status: http.StatusOK,
			responseBody: `{"tmdbId":1042,"mediaType":"movie","title":"Renamed fixture","user":{"id":9},"createdAt":"2026-01-01T00:00:00Z"}`,
		},
		lifecycleHTTPExchange{method: http.MethodDelete, uri: itemURI, status: http.StatusNoContent},
	)

	model := BlocklistModel{
		ID: types.StringUnknown(), TMDBID: types.Int64Value(1042), MediaType: types.StringValue("movie"),
		Title: types.StringValue("Fixture title"), UserID: types.Int64Value(7),
		BlocklistedTags: types.StringValue("fixture"), CreatedAt: types.StringUnknown(),
	}
	created := resource.CreateResponse{State: lifecycleTypedState(t, res)}
	res.Create(t.Context(), resource.CreateRequest{Plan: lifecyclePlan(t, res, &model)}, &created)
	requireNoErrors(t, created.Diagnostics)
	model.ID = types.StringValue("movie:1042")
	model.CreatedAt = types.StringValue("2026-01-01T00:00:00Z")
	require.Equal(t, model, decodeState[BlocklistModel](t, created.State))

	updated := resource.UpdateResponse{State: created.State}
	res.Update(t.Context(), resource.UpdateRequest{State: created.State, Plan: lifecyclePlan(t, res, &model)}, &updated)
	requireNoErrors(t, updated.Diagnostics)
	model.Title = types.StringValue("Renamed fixture")
	model.UserID = types.Int64Value(9)
	model.BlocklistedTags = types.StringNull()
	require.Equal(t, model, decodeState[BlocklistModel](t, updated.State))

	var deleted resource.DeleteResponse
	res.Delete(t.Context(), resource.DeleteRequest{State: updated.State}, &deleted)
	requireNoErrors(t, deleted.Diagnostics)
}

func TestBlocklistResourceCreateConflict(t *testing.T) {
	t.Parallel()
	res := NewBlocklistResource()
	configureLifecycleHTTP(t, res, lifecycleHTTPExchange{
		method: http.MethodPost, uri: "/api/v1/blocklist", status: http.StatusConflict,
		requestBody: `{"tmdbId":1042,"mediaType":"tv"}`, responseBody: `{"message":"already blocklisted"}`,
	})
	model := BlocklistModel{TMDBID: types.Int64Value(1042), MediaType: types.StringValue("tv"), Title: types.StringUnknown()}
	initial := lifecycleTypedState(t, res)
	resp := resource.CreateResponse{State: initial}
	res.Create(t.Context(), resource.CreateRequest{Plan: lifecyclePlan(t, res, &model)}, &resp)
	require.True(t, resp.Diagnostics.HasError())
	require.Contains(t, diagnosticsText(resp.Diagnostics), `Create Failed: status 409: {"message":"already blocklisted"}`)
	require.True(t, resp.State.Raw.Equal(initial.Raw), "failed create published state")
}

func TestBlocklistResourceDeleteStatus(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{name: "already absent", status: http.StatusNotFound},
		{name: "forbidden", status: http.StatusForbidden, body: `{"message":"denied"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := NewBlocklistResource()
			configureLifecycleHTTP(t, res, lifecycleHTTPExchange{
				method: http.MethodDelete, uri: "/api/v1/blocklist/1042?mediaType=tv",
				status: tc.status, responseBody: tc.body,
			})
			state := lifecycleState(t, res, &BlocklistModel{
				ID: types.StringValue("tv:1042"), TMDBID: types.Int64Value(1042), MediaType: types.StringValue("tv"),
			})
			var resp resource.DeleteResponse
			res.Delete(t.Context(), resource.DeleteRequest{State: state}, &resp)
			if tc.status == http.StatusNotFound {
				requireNoErrors(t, resp.Diagnostics)
				return
			}
			require.True(t, resp.Diagnostics.HasError())
			require.Contains(t, diagnosticsText(resp.Diagnostics), `Delete Failed: status 403: {"message":"denied"}`)
		})
	}
}

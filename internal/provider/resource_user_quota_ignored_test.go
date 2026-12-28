package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// quotaSeerrMock follows upstream server/routes/user/usersettings.ts: POST
// /user/{id}/settings/main returns 200 but only saves the quota fields when
// the target user is not privileged (no MANAGE_USERS/ADMIN, not the requester).
func quotaSeerrMock(t *testing.T, privileged bool) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	stored := map[string]any{"movieQuotaLimit": nil, "movieQuotaDays": nil, "tvQuotaLimit": nil, "tvQuotaDays": nil}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/api/v1/user/3/settings/main" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			out := map[string]any{"username": "u3", "globalMovieQuotaLimit": 0, "globalMovieQuotaDays": 7, "globalTvQuotaLimit": 0, "globalTvQuotaDays": 7}
			for k, v := range stored {
				out[k] = v
			}
			_ = json.NewEncoder(w).Encode(out)
		case http.MethodPost:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if !privileged {
				for k := range stored {
					stored[k] = body[k]
				}
			}
			_, _ = w.Write([]byte(`{"username":"u3"}`))
		}
	}))
}

func runUserQuotaCreate(t *testing.T, privileged bool, plan UserQuotaModel) fwresource.CreateResponse {
	t.Helper()
	ctx := context.Background()
	srv := quotaSeerrMock(t, privileged)
	t.Cleanup(srv.Close)
	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)
	r := &UserQuotaResource{client: NewClient(baseURL, "tok", "agent", false, defaultRequestTimeout, 0, 0)}

	var schemaResp fwresource.SchemaResponse
	r.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	tfPlan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, tfPlan.Set(ctx, &plan).HasError())

	resp := fwresource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Create(ctx, fwresource.CreateRequest{Plan: tfPlan}, &resp)
	return resp
}

func quotaPlan() UserQuotaModel {
	return UserQuotaModel{
		ID:                    types.StringUnknown(),
		UserID:                types.Int64Value(3),
		MovieQuotaLimit:       types.Int64Value(5),
		MovieQuotaDays:        types.Int64Value(7),
		TvQuotaLimit:          types.Int64Null(),
		TvQuotaDays:           types.Int64Null(),
		GlobalMovieQuotaLimit: types.Int64Unknown(),
		GlobalMovieQuotaDays:  types.Int64Unknown(),
		GlobalTvQuotaLimit:    types.Int64Unknown(),
		GlobalTvQuotaDays:     types.Int64Unknown(),
	}
}

// #472: Seerr silently drops quotas for Manage Users/Admin users; Create must
// fail with an explanation instead of leaving the framework to report a
// generic "inconsistent result after apply".
func TestUserQuotaCreateExplainsQuotaIgnoredForPrivilegedUser(t *testing.T) {
	resp := runUserQuotaCreate(t, true, quotaPlan())
	require.True(t, resp.Diagnostics.HasError(), "expected an error when Seerr ignores the quota")
	msg := resp.Diagnostics.Errors()[0].Detail()
	for _, want := range []string{
		"did not save the quota for user 3",
		"movie_quota_limit (planned 5, Seerr has null (global default))",
		"movie_quota_days (planned 7, Seerr has null (global default))",
		"Manage Users or Admin",
	} {
		require.Contains(t, msg, want)
	}
	require.NotContains(t, msg, "tv_quota_limit", "fields that match the plan must not be reported")
}

func TestUserQuotaCreateSucceedsForRegularUser(t *testing.T) {
	resp := runUserQuotaCreate(t, false, quotaPlan())
	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	var got UserQuotaModel
	require.False(t, resp.State.Get(context.Background(), &got).HasError())
	require.Equal(t, int64(5), got.MovieQuotaLimit.ValueInt64())
	require.True(t, got.TvQuotaLimit.IsNull())
}

func TestCheckQuotaApplied(t *testing.T) {
	planned := UserQuotaModel{
		UserID:          types.Int64Value(9),
		MovieQuotaLimit: types.Int64Value(0),
		MovieQuotaDays:  types.Int64Null(),
		TvQuotaLimit:    types.Int64Value(3),
		TvQuotaDays:     types.Int64Value(14),
	}
	require.NoError(t, checkQuotaApplied(planned, planned))

	actual := planned
	actual.MovieQuotaLimit = types.Int64Null() // 0 (unlimited) vs null (global default) must differ
	actual.TvQuotaDays = types.Int64Value(7)
	err := checkQuotaApplied(planned, actual)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "movie_quota_limit (planned 0, Seerr has null (global default))"), err.Error())
	require.True(t, strings.Contains(err.Error(), "tv_quota_days (planned 14, Seerr has 7)"), err.Error())
	require.False(t, strings.Contains(err.Error(), "tv_quota_limit"), err.Error())
}

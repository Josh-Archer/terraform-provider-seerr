package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestBackupSettingsApplyDecodedSettings(t *testing.T) {
	r := &BackupSettingsResource{}
	data := BackupSettingsModel{
		Schedule:    types.StringValue("0 0 * * *"),
		Retention:   types.Int64Value(10),
		StoragePath: types.StringValue("/backups"),
	}

	r.applyDecodedSettings(&data, map[string]any{
		"schedule":     "0 1 * * *",
		"retention":    float64(20),
		"storage_path": "/mnt/backups",
	})

	if got := data.Schedule.ValueString(); got != "0 1 * * *" {
		t.Fatalf("expected schedule 0 1 * * *, got %q", got)
	}
	if got := data.Retention.ValueInt64(); got != 20 {
		t.Fatalf("expected retention 20, got %d", got)
	}
	if got := data.StoragePath.ValueString(); got != "/mnt/backups" {
		t.Fatalf("expected storage_path /mnt/backups, got %q", got)
	}
}

func TestBackupSettingsApplyDecodedSettingsClearsMissingValues(t *testing.T) {
	r := &BackupSettingsResource{}
	data := BackupSettingsModel{
		Schedule:    types.StringValue("0 0 * * *"),
		Retention:   types.Int64Value(10),
		StoragePath: types.StringValue("/backups"),
	}

	r.applyDecodedSettings(&data, map[string]any{
		"schedule": "0 1 * * *",
	})

	if got := data.Schedule.ValueString(); got != "0 1 * * *" {
		t.Fatalf("expected schedule 0 1 * * *, got %q", got)
	}
	if !data.Retention.IsNull() {
		t.Fatalf("expected retention to become null when omitted from response")
	}
	if !data.StoragePath.IsNull() {
		t.Fatalf("expected storage_path to become null when omitted from response")
	}
}

func TestBackupSettingsRefreshState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/v1/settings/backups" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"schedule":"0 2 * * *",
			"retention":30,
			"storage_path":"/var/lib/os/backups"
		}`))
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	r := &BackupSettingsResource{
		client: NewClient(baseURL, "abc123", "test-agent", false, defaultRequestTimeout, 0, 0),
	}
	data := BackupSettingsModel{}

	if err := r.refreshState(context.Background(), &data); err != nil {
		t.Fatal(err)
	}

	if got := data.Schedule.ValueString(); got != "0 2 * * *" {
		t.Fatalf("expected schedule 0 2 * * *, got %q", got)
	}
	if got := data.Retention.ValueInt64(); got != 30 {
		t.Fatalf("expected retention 30, got %d", got)
	}
	if got := data.StoragePath.ValueString(); got != "/var/lib/os/backups" {
		t.Fatalf("expected storage_path /var/lib/os/backups, got %q", got)
	}
}

func TestBackupSettingsResourceWriteLifecycle(t *testing.T) {
	t.Parallel()
	const endpoint = "/api/v1/settings/backups"
	const createdJSON = `{"schedule":"0 2 * * *","retention":5,"storage_path":"/fixture/backups"}`
	const updatedJSON = `{"schedule":"0 2 * * *","retention":8,"storage_path":"/fixture/backups"}`
	res := NewBackupSettingsResource()
	configureLifecycleHTTP(t, res,
		lifecycleHTTPExchange{
			method: http.MethodPost, uri: endpoint, status: http.StatusCreated,
			requestBody: `{"schedule":"0 2 * * *"}`, responseBody: `{}`,
		},
		lifecycleHTTPExchange{method: http.MethodGet, uri: endpoint, status: http.StatusOK, responseBody: createdJSON},
		lifecycleHTTPExchange{
			method: http.MethodPost, uri: endpoint, status: http.StatusAccepted,
			requestBody: `{"retention":8,"storage_path":"/fixture/backups"}`, responseBody: `{}`,
		},
		lifecycleHTTPExchange{method: http.MethodGet, uri: endpoint, status: http.StatusOK, responseBody: updatedJSON},
	)

	model := BackupSettingsModel{
		ID: types.StringUnknown(), Schedule: types.StringValue("0 2 * * *"),
		Retention: types.Int64Unknown(), StoragePath: types.StringNull(),
		ResponseJSON: types.StringUnknown(), StatusCode: types.Int64Unknown(),
	}
	created := resource.CreateResponse{State: lifecycleTypedState(t, res)}
	res.Create(t.Context(), resource.CreateRequest{Plan: lifecyclePlan(t, res, &model)}, &created)
	requireNoErrors(t, created.Diagnostics)
	want := BackupSettingsModel{
		ID: types.StringValue("backups"), Schedule: types.StringValue("0 2 * * *"),
		Retention: types.Int64Value(5), StoragePath: types.StringValue("/fixture/backups"),
		ResponseJSON: types.StringValue(createdJSON), StatusCode: types.Int64Value(http.StatusOK),
	}
	require.Equal(t, want, decodeState[BackupSettingsModel](t, created.State))

	model.ID = want.ID
	model.Schedule = types.StringUnknown()
	model.Retention = types.Int64Value(8)
	model.StoragePath = want.StoragePath
	updated := resource.UpdateResponse{State: created.State}
	res.Update(t.Context(), resource.UpdateRequest{State: created.State, Plan: lifecyclePlan(t, res, &model)}, &updated)
	requireNoErrors(t, updated.Diagnostics)
	want.Retention = types.Int64Value(8)
	want.ResponseJSON = types.StringValue(updatedJSON)
	require.Equal(t, want, decodeState[BackupSettingsModel](t, updated.State))

	// The singleton has no delete API. The fixture rejects any extra request.
	var deleted resource.DeleteResponse
	res.Delete(t.Context(), resource.DeleteRequest{State: updated.State}, &deleted)
	requireNoErrors(t, deleted.Diagnostics)
}

func TestBackupSettingsResourceUpdateFailureKeepsState(t *testing.T) {
	t.Parallel()
	const endpoint = "/api/v1/settings/backups"
	for _, tc := range []struct {
		name           string
		status         int
		body           string
		refreshStatus  int
		refreshBody    string
		wantDiagnostic string
	}{
		{
			name: "write rejected", status: http.StatusBadRequest, body: `{"message":"invalid retention"}`,
			wantDiagnostic: `Update Failed: status 400: {"message":"invalid retention"}`,
		},
		{
			name: "malformed write response", status: http.StatusOK, body: `{`,
			wantDiagnostic: "Update Failed: failed to decode response",
		},
		{
			name: "refresh rejected", status: http.StatusOK, body: `{}`,
			refreshStatus: http.StatusForbidden, refreshBody: `{"message":"denied"}`,
			wantDiagnostic: `Update Failed: status 403: {"message":"denied"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := NewBackupSettingsResource()
			exchanges := []lifecycleHTTPExchange{{
				method: http.MethodPost, uri: endpoint, status: tc.status,
				requestBody: `{"retention":8}`, responseBody: tc.body,
			}}
			if tc.refreshStatus != 0 {
				exchanges = append(exchanges, lifecycleHTTPExchange{
					method: http.MethodGet, uri: endpoint, status: tc.refreshStatus, responseBody: tc.refreshBody,
				})
			}
			configureLifecycleHTTP(t, res, exchanges...)
			prior := lifecycleState(t, res, &BackupSettingsModel{ID: types.StringValue("backups"), Retention: types.Int64Value(5)})
			plan := lifecyclePlan(t, res, &BackupSettingsModel{ID: types.StringValue("backups"), Retention: types.Int64Value(8)})
			resp := resource.UpdateResponse{State: prior}
			res.Update(t.Context(), resource.UpdateRequest{State: prior, Plan: plan}, &resp)
			require.True(t, resp.Diagnostics.HasError())
			require.Contains(t, diagnosticsText(resp.Diagnostics), tc.wantDiagnostic)
			require.True(t, resp.State.Raw.Equal(prior.Raw), "failed update changed state")
		})
	}
}

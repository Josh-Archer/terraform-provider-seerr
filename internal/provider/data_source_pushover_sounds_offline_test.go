package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestPushoverSoundsReadOffline(t *testing.T) {
	for _, tc := range []struct {
		name      string
		token     tftypes.Value
		userID    tftypes.Value
		status    int
		body      string
		wantPath  string
		wantQuery string
		wantError bool
		wantCount int
	}{
		{"token", tftypes.NewValue(tftypes.String, "tok en"), tftypes.NewValue(tftypes.Number, nil), 200, `[{"name":"pushover","description":"Pushover (default)"}]`, "/api/v1/settings/notifications/pushover/sounds", "token=tok+en", false, 1},
		{"user_id", tftypes.NewValue(tftypes.String, nil), tftypes.NewValue(tftypes.Number, 3), 200, `[{"name":"bike","description":"Bike"},{"name":"cash","description":"Cash Register"}]`, "/api/v1/user/3/settings/notifications/pushover/sounds", "", false, 2},
		{"user_id_no_saved_token", tftypes.NewValue(tftypes.String, nil), tftypes.NewValue(tftypes.Number, 4), 200, `[]`, "/api/v1/user/4/settings/notifications/pushover/sounds", "", false, 0},
		{"user_id_forbidden", tftypes.NewValue(tftypes.String, nil), tftypes.NewValue(tftypes.Number, 5), 403, `{"message":"Forbidden"}`, "/api/v1/user/5/settings/notifications/pushover/sounds", "", true, 0},
		{"neither", tftypes.NewValue(tftypes.String, nil), tftypes.NewValue(tftypes.Number, nil), 200, `[]`, "", "", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotQuery string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
				if r.Method != "GET" {
					t.Errorf("unexpected method %s", r.Method)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			base, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			d := &PushoverSoundsDataSource{client: NewClient(base, "dummy-api-key", "unit-test", false, defaultRequestTimeout, 0, 0)}
			ctx := context.Background()
			var schemaResp datasource.SchemaResponse
			d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
			objType, ok := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
			if !ok {
				t.Fatalf("schema type is not a tftypes.Object")
			}
			cfg := tftypes.NewValue(objType, map[string]tftypes.Value{
				"id":      tftypes.NewValue(tftypes.String, nil),
				"token":   tc.token,
				"user_id": tc.userID,
				"sounds":  tftypes.NewValue(objType.AttributeTypes["sounds"], nil),
			})
			req := datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: cfg}}
			resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			d.Read(ctx, req, &resp)
			if resp.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if tc.wantPath == "" {
				if gotPath != "" {
					t.Fatalf("unexpected request to %s", gotPath)
				}
				return
			}
			if gotPath != tc.wantPath || gotQuery != tc.wantQuery {
				t.Fatalf("request %s?%s, want %s?%s", gotPath, gotQuery, tc.wantPath, tc.wantQuery)
			}
			if !tc.wantError {
				var data PushoverSoundsDataSourceModel
				if diags := resp.State.Get(ctx, &data); diags.HasError() {
					t.Fatal(diags)
				}
				if data.ID.ValueString() != "pushover_sounds" || len(data.Sounds) != tc.wantCount {
					t.Fatalf("unexpected state %+v", data)
				}
			}
		})
	}
}

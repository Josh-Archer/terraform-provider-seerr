package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestJobScheduleCreateReadbackFailurePreservesOriginal(t *testing.T) {
	for _, tc := range []struct {
		name       string
		postStatus int
		readStatus int
		readBody   string
		wantState  bool
	}{
		{"read forbidden", 200, 403, "{}", true},
		{"read malformed", 200, 200, "not json", true},
		{"write rejected", 400, 200, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			schedule := "0 3 * * *"
			changed := false
			failRead := true
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				switch {
				case req.Method == http.MethodGet && req.URL.Path == "/api/v1/settings/jobs":
					if changed && failRead {
						w.WriteHeader(tc.readStatus)
						_, _ = w.Write([]byte(tc.readBody))
						return
					}
					_ = json.NewEncoder(w).Encode([]map[string]string{{"id": "plex-sync", "schedule": schedule}})
				case req.Method == http.MethodPost && req.URL.Path == "/api/v1/settings/jobs/plex-sync/schedule":
					if tc.postStatus != 200 {
						w.WriteHeader(tc.postStatus)
						return
					}
					var body map[string]string
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						t.Error(err)
						w.WriteHeader(400)
						return
					}
					schedule = body["schedule"]
					changed = true
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			base, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			r := &JobScheduleResource{client: NewClient(base, "dummy", "offline-test", false, defaultRequestTimeout, 0, 0)}
			ctx := context.Background()
			var sr resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &sr)
			initial := tfsdk.State{Schema: sr.Schema}
			plan := JobScheduleModel{ID: types.StringUnknown(), JobID: types.StringValue("plex-sync"), Schedule: types.StringValue("0 4 * * *"), PreviousSchedule: types.StringUnknown()}
			if d := initial.Set(ctx, &plan); d.HasError() {
				t.Fatal(d)
			}
			created := resource.CreateResponse{State: tfsdk.State{Schema: sr.Schema, Raw: tftypes.NewValue(sr.Schema.Type().TerraformType(ctx), nil)}}
			r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: sr.Schema, Raw: initial.Raw}}, &created)
			if !created.Diagnostics.HasError() {
				t.Fatal("expected an error diagnostic")
			}
			if !tc.wantState {
				if !created.State.Raw.IsNull() {
					t.Fatal("rejected schedule change must not save state")
				}
				return
			}
			if created.State.Raw.IsNull() {
				t.Fatal("schedule was changed, but failed read-back saved no state and lost the original schedule")
			}
			var got JobScheduleModel
			if d := created.State.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			if got.ID.ValueString() != "plex-sync" || got.PreviousSchedule.ValueString() != "0 3 * * *" {
				t.Fatalf("unexpected partial state: %+v", got)
			}
			mu.Lock()
			failRead = false
			mu.Unlock()
			read := resource.ReadResponse{State: created.State}
			r.Read(ctx, resource.ReadRequest{State: created.State}, &read)
			if read.Diagnostics.HasError() {
				t.Fatal(read.Diagnostics)
			}
			del := resource.DeleteResponse{State: read.State}
			r.Delete(ctx, resource.DeleteRequest{State: read.State}, &del)
			if del.Diagnostics.HasError() {
				t.Fatal(del.Diagnostics)
			}
			mu.Lock()
			defer mu.Unlock()
			if schedule != "0 3 * * *" {
				t.Fatalf("destroy left schedule %q, want original schedule", schedule)
			}
		})
	}
}

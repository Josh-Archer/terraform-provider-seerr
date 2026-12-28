package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type fakeDiscoverSlider struct {
	ID        int64   `json:"id"`
	Type      int64   `json:"type"`
	Enabled   bool    `json:"enabled"`
	IsBuiltIn bool    `json:"isBuiltIn"`
	Title     *string `json:"title"`
	Data      *string `json:"data"`
	Order     int     `json:"order"`
}

// fakeDiscoverServer mirrors upstream server/routes/settings/discover.ts:
// POST / only upserts and reorders (it never removes rows), and
// DELETE /:id removes a non-built-in slider or answers 404.
type fakeDiscoverServer struct {
	mu      sync.Mutex
	sliders []*fakeDiscoverSlider
	nextID  int64
	deletes []int64
}

func newFakeDiscoverServer(t *testing.T, sliders ...*fakeDiscoverSlider) (*fakeDiscoverServer, *DiscoverSliderResource) {
	t.Helper()
	f := &fakeDiscoverServer{sliders: sliders, nextID: 100}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	base, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return f, &DiscoverSliderResource{client: NewClient(base, "abc123", "test-agent", false, defaultRequestTimeout, 0, 0)}
}

func (f *fakeDiscoverServer) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/settings/discover":
		out := append([]*fakeDiscoverSlider(nil), f.sliders...)
		sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
		_ = json.NewEncoder(w).Encode(out)
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/settings/discover":
		body, _ := io.ReadAll(r.Body)
		var in []struct {
			ID      *int64  `json:"id"`
			Type    int64   `json:"type"`
			Enabled bool    `json:"enabled"`
			Title   *string `json:"title"`
			Data    *string `json:"data"`
		}
		if err := json.Unmarshal(body, &in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for x, s := range in {
			var existing *fakeDiscoverSlider
			for _, e := range f.sliders {
				if s.ID != nil && e.ID == *s.ID {
					existing = e
				}
			}
			if existing != nil {
				existing.Enabled = s.Enabled
				existing.Order = x
				if !existing.IsBuiltIn {
					existing.Title, existing.Data, existing.Type = s.Title, s.Data, s.Type
				}
				continue
			}
			f.sliders = append(f.sliders, &fakeDiscoverSlider{ID: f.nextID, Type: s.Type, Enabled: s.Enabled, Title: s.Title, Data: s.Data, Order: x})
			f.nextID++
		}
		_, _ = w.Write(body)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/settings/discover/"):
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/v1/settings/discover/"), 10, 64)
		f.deletes = append(f.deletes, id)
		for i, e := range f.sliders {
			if e.ID == id && !e.IsBuiltIn {
				f.sliders = append(f.sliders[:i], f.sliders[i+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Slider not found or cannot be deleted."}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeDiscoverServer) ids() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]int64, 0, len(f.sliders))
	for _, s := range f.sliders {
		out = append(out, s.ID)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func strPtr(s string) *string { return &s }

func discoverSliderState(t *testing.T, r *DiscoverSliderResource, sliders []DiscoverSliderItemModel) tfsdk.State {
	t.Helper()
	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(context.Background(), &DiscoverSliderModel{ID: types.StringValue("settings"), Sliders: sliders}); diags.HasError() {
		t.Fatalf("set state: %v", diags)
	}
	return state
}

func builtInSliderModel(id, typ int64, enabled bool) DiscoverSliderItemModel {
	return DiscoverSliderItemModel{ID: types.Int64Value(id), Type: types.Int64Value(typ), IsBuiltIn: types.BoolValue(true), Enabled: types.BoolValue(enabled), Title: types.StringNull(), Data: types.StringNull()}
}

// customSliderModel builds a custom (type 7, TMDB-genre style) slider.
func customSliderModel(id int64, title, data string) DiscoverSliderItemModel {
	m := DiscoverSliderItemModel{ID: types.Int64Null(), Type: types.Int64Value(7), IsBuiltIn: types.BoolValue(false), Enabled: types.BoolValue(true), Title: types.StringValue(title), Data: types.StringValue(data)}
	if id > 0 {
		m.ID = types.Int64Value(id)
	}
	return m
}

func TestDiscoverSliderDeleteRemovesManagedCustomSliders(t *testing.T) {
	f, r := newFakeDiscoverServer(t,
		&fakeDiscoverSlider{ID: 1, Type: 1, Enabled: true, IsBuiltIn: true, Order: 0},
		&fakeDiscoverSlider{ID: 2, Type: 2, Enabled: true, IsBuiltIn: true, Order: 1},
		&fakeDiscoverSlider{ID: 3, Type: 7, Enabled: true, Title: strPtr("Managed"), Data: strPtr("18"), Order: 2},
		&fakeDiscoverSlider{ID: 4, Type: 7, Enabled: true, Title: strPtr("Unmanaged"), Data: strPtr("27"), Order: 3},
	)
	state := discoverSliderState(t, r, []DiscoverSliderItemModel{
		builtInSliderModel(1, 1, true),
		customSliderModel(3, "Managed", "18"),
	})

	resp := resource.DeleteResponse{State: state}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if got, want := f.ids(), []int64{1, 2, 4}; !equalInt64s(got, want) {
		t.Fatalf("sliders after destroy = %v, want %v (managed custom slider 3 must be deleted; built-ins and unmanaged custom kept)", got, want)
	}
	if got, want := f.deletes, []int64{3}; !equalInt64s(got, want) {
		t.Fatalf("DELETE calls = %v, want %v (built-in sliders must not be deleted)", got, want)
	}
}

func TestDiscoverSliderDeleteTreatsMissingSliderAsGone(t *testing.T) {
	f, r := newFakeDiscoverServer(t,
		&fakeDiscoverSlider{ID: 1, Type: 1, Enabled: true, IsBuiltIn: true, Order: 0},
	)
	state := discoverSliderState(t, r, []DiscoverSliderItemModel{
		customSliderModel(3, "Gone", "18"),
	})

	resp := resource.DeleteResponse{State: state}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if len(f.deletes) != 0 {
		t.Fatalf("expected no DELETE for a slider that is already absent, got %v", f.deletes)
	}
}

func TestDiscoverSliderUpdateDeletesRemovedCustomSlider(t *testing.T) {
	f, r := newFakeDiscoverServer(t,
		&fakeDiscoverSlider{ID: 1, Type: 1, Enabled: true, IsBuiltIn: true, Order: 0},
		&fakeDiscoverSlider{ID: 2, Type: 2, Enabled: true, IsBuiltIn: true, Order: 1},
		&fakeDiscoverSlider{ID: 3, Type: 7, Enabled: true, Title: strPtr("Removed"), Data: strPtr("18"), Order: 2},
		&fakeDiscoverSlider{ID: 4, Type: 7, Enabled: true, Title: strPtr("Unmanaged"), Data: strPtr("27"), Order: 3},
	)
	prior := discoverSliderState(t, r, []DiscoverSliderItemModel{
		builtInSliderModel(1, 1, true),
		builtInSliderModel(2, 2, true),
		customSliderModel(3, "Removed", "18"),
	})
	// Built-in slider 2 and custom slider 3 are dropped from config.
	planState := discoverSliderState(t, r, []DiscoverSliderItemModel{
		builtInSliderModel(1, 1, false),
	})
	plan := tfsdk.Plan(planState)

	resp := resource.UpdateResponse{State: prior}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: prior}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if got, want := f.ids(), []int64{1, 2, 4}; !equalInt64s(got, want) {
		t.Fatalf("sliders after update = %v, want %v (removed custom slider 3 must be deleted)", got, want)
	}
	if got, want := f.deletes, []int64{3}; !equalInt64s(got, want) {
		t.Fatalf("DELETE calls = %v, want %v", got, want)
	}

	var data DiscoverSliderModel
	if diags := resp.State.Get(context.Background(), &data); diags.HasError() {
		t.Fatalf("get state: %v", diags)
	}
	if len(data.Sliders) != 1 || data.Sliders[0].ID.ValueInt64() != 1 || data.Sliders[0].Enabled.ValueBool() {
		t.Fatalf("unexpected managed sliders after update: %+v", data.Sliders)
	}
}

func TestDiscoverSliderUpdateKeepsReorderedCustomSliders(t *testing.T) {
	f, r := newFakeDiscoverServer(t,
		&fakeDiscoverSlider{ID: 3, Type: 7, Enabled: true, Title: strPtr("A"), Data: strPtr("18"), Order: 0},
		&fakeDiscoverSlider{ID: 4, Type: 7, Enabled: true, Title: strPtr("B"), Data: strPtr("27"), Order: 1},
	)
	prior := discoverSliderState(t, r, []DiscoverSliderItemModel{
		customSliderModel(3, "A", "18"),
		customSliderModel(4, "B", "27"),
	})
	planState := discoverSliderState(t, r, []DiscoverSliderItemModel{
		customSliderModel(4, "B", "27"),
		customSliderModel(3, "A", "18"),
	})
	plan := tfsdk.Plan(planState)

	resp := resource.UpdateResponse{State: prior}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: prior}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if len(f.deletes) != 0 {
		t.Fatalf("reordering must not delete sliders, got DELETE %v", f.deletes)
	}
	if got, want := f.ids(), []int64{3, 4}; !equalInt64s(got, want) {
		t.Fatalf("sliders after reorder = %v, want %v", got, want)
	}
}

func equalInt64s(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

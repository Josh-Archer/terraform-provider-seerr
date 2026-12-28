package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &DiscoverSliderResource{}
var _ resource.ResourceWithImportState = &DiscoverSliderResource{}

type DiscoverSliderResource struct {
	client *APIClient
}

type DiscoverSliderItemModel struct {
	ID        types.Int64  `tfsdk:"id"`
	Type      types.Int64  `tfsdk:"type"`
	IsBuiltIn types.Bool   `tfsdk:"is_built_in"`
	Enabled   types.Bool   `tfsdk:"enabled"`
	Title     types.String `tfsdk:"title"`
	Data      types.String `tfsdk:"data"`
}

type DiscoverSliderModel struct {
	ID      types.String              `tfsdk:"id"`
	Sliders []DiscoverSliderItemModel `tfsdk:"sliders"`
}

func NewDiscoverSliderResource() resource.Resource { return &DiscoverSliderResource{} }

func (r *DiscoverSliderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_discover_slider"
}

func (r *DiscoverSliderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage discovery sliders in Seerr via `/api/v1/settings/discover`. This is a singleton resource that manages the entire list of sliders to ensure consistent ordering. Custom sliders removed from `sliders`, and every managed custom slider on destroy, are deleted with `DELETE /api/v1/settings/discover/{id}`. Seerr does not allow built-in sliders to be deleted, so built-in sliders keep their last applied state after they are removed from `sliders` or the resource is destroyed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			"sliders": schema.ListNestedBlock{
				MarkdownDescription: "The list of discovery sliders. The order of this list determines the display order in Seerr.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.Int64Attribute{
							Computed:            true,
							MarkdownDescription: "The internal ID of the slider.",
							PlanModifiers: []planmodifier.Int64{
								int64planmodifier.UseStateForUnknown(),
							},
						},
						"type": schema.Int64Attribute{
							Required:            true,
							MarkdownDescription: "The type of the slider (e.g., 1 for TV, 2 for Movie).",
							PlanModifiers: []planmodifier.Int64{
								int64planmodifier.RequiresReplace(),
							},
						},
						"is_built_in": schema.BoolAttribute{
							Computed:            true,
							MarkdownDescription: "Whether this is a built-in slider.",
						},
						"enabled": schema.BoolAttribute{
							Required:            true,
							MarkdownDescription: "Whether the slider is enabled.",
						},
						"title": schema.StringAttribute{
							Optional:            true,
							MarkdownDescription: "The title of the slider (only for custom sliders).",
						},
						"data": schema.StringAttribute{
							Optional:            true,
							MarkdownDescription: "The data/query for the slider (only for custom sliders).",
						},
					},
				},
			},
		},
	}
}

func (r *DiscoverSliderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*APIClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Configure Type", fmt.Sprintf("Expected *APIClient, got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *DiscoverSliderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DiscoverSliderModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.updateSliders(ctx, data.Sliders, nil); err != nil {
		resp.Diagnostics.AddError("Create Failed", err.Error())
		return
	}

	data.ID = types.StringValue("settings")
	resp.Diagnostics.Append(r.readManagedSliders(ctx, data.Sliders, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *DiscoverSliderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DiscoverSliderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Discover settings is a singleton list endpoint. An empty managed list is a
	// valid intentional configuration (sliders = []), so keep the resource in
	// state with id = "settings" after a successful read.
	data.ID = types.StringValue("settings")
	resp.Diagnostics.Append(r.readManagedSliders(ctx, data.Sliders, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DiscoverSliderResource) readManagedSliders(ctx context.Context, managed []DiscoverSliderItemModel, data *DiscoverSliderModel) diag.Diagnostics {
	var diags diag.Diagnostics

	allSliders, err := r.fetchSliders(ctx)
	if err != nil {
		diags.AddError("Read Failed", err.Error())
		return diags
	}

	data.Sliders = filterManagedSliders(allSliders, managed)
	return diags
}

func (r *DiscoverSliderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DiscoverSliderModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	var prior DiscoverSliderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.updateSliders(ctx, data.Sliders, prior.Sliders); err != nil {
		resp.Diagnostics.AddError("Update Failed", err.Error())
		return
	}

	data.ID = types.StringValue("settings")
	resp.Diagnostics.Append(r.readManagedSliders(ctx, data.Sliders, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DiscoverSliderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state DiscoverSliderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	unlock := r.client.LockEndpoint("/api/v1/settings/discover")
	defer unlock()

	current, err := r.fetchSliders(ctx)
	if errors.Is(err, ErrNotFound) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Delete Failed", err.Error())
		return
	}

	// POST /api/v1/settings/discover only upserts and reorders; leaving a
	// slider out of the payload does not remove it. Custom sliders must be
	// deleted one by one. Seerr refuses to delete built-in sliders.
	for _, slider := range filterManagedSliders(current, state.Sliders) {
		if err := r.deleteCustomSlider(ctx, slider); err != nil {
			resp.Diagnostics.AddError("Delete Failed", err.Error())
			return
		}
	}
}

func (r *DiscoverSliderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// updateSliders writes the desired managed sliders. prior is the previously
// managed list (nil on create); custom sliders that were managed before but
// are no longer desired are deleted, because the bulk POST cannot remove them.
func (r *DiscoverSliderResource) updateSliders(ctx context.Context, sliders, prior []DiscoverSliderItemModel) error {
	unlock := r.client.LockEndpoint("/api/v1/settings/discover")
	defer unlock()

	current, err := r.fetchSliders(ctx)
	if err != nil {
		return err
	}

	resolved := resolveSliderIDs(current, sliders)
	managedKeys := make([]sliderKey, 0, len(resolved))
	keptIDs := make(map[int64]bool, len(resolved))
	for _, slider := range resolved {
		managedKeys = append(managedKeys, sliderIdentity(slider))
		if !slider.ID.IsNull() && !slider.ID.IsUnknown() {
			keptIDs[slider.ID.ValueInt64()] = true
		}
	}

	removedIDs := make(map[int64]bool)
	for _, slider := range filterManagedSliders(current, prior) {
		if slider.ID.IsNull() || slider.ID.IsUnknown() || slider.IsBuiltIn.ValueBool() || keptIDs[slider.ID.ValueInt64()] {
			continue
		}
		if err := r.deleteCustomSlider(ctx, slider); err != nil {
			return err
		}
		removedIDs[slider.ID.ValueInt64()] = true
	}

	payload := make([]DiscoverSliderItemModel, 0, len(resolved)+len(current))
	payload = append(payload, resolved...)
	for _, slider := range current {
		if slices.Contains(managedKeys, sliderIdentity(slider)) {
			continue
		}
		if !slider.ID.IsNull() && !slider.ID.IsUnknown() && removedIDs[slider.ID.ValueInt64()] {
			continue
		}
		payload = append(payload, slider)
	}

	return r.replaceSliders(ctx, payload)
}

// deleteCustomSlider removes a non-built-in slider. Built-in sliders and
// sliders without a known ID are skipped; a 404 means it is already gone.
func (r *DiscoverSliderResource) deleteCustomSlider(ctx context.Context, slider DiscoverSliderItemModel) error {
	if slider.ID.IsNull() || slider.ID.IsUnknown() || slider.IsBuiltIn.ValueBool() {
		return nil
	}
	id := slider.ID.ValueInt64()
	res, err := r.client.Request(ctx, "DELETE", fmt.Sprintf("/api/v1/settings/discover/%d", id), "", nil)
	if err != nil {
		return fmt.Errorf("delete discover slider %d: %w", id, err)
	}
	if res.StatusCode == 404 || StatusIsOK(res.StatusCode) {
		return nil
	}
	return fmt.Errorf("delete discover slider %d: status %d: %s", id, res.StatusCode, string(res.Body))
}

func (r *DiscoverSliderResource) replaceSliders(ctx context.Context, sliders []DiscoverSliderItemModel) error {
	payload := make([]map[string]any, 0, len(sliders))
	for _, s := range sliders {
		item := map[string]any{
			"type":    s.Type.ValueInt64(),
			"enabled": s.Enabled.ValueBool(),
		}
		if !s.ID.IsNull() && !s.ID.IsUnknown() {
			item["id"] = s.ID.ValueInt64()
		}
		if !s.Title.IsNull() && !s.Title.IsUnknown() {
			item["title"] = s.Title.ValueString()
		} else {
			item["title"] = ""
		}
		if !s.Data.IsNull() && !s.Data.IsUnknown() {
			item["data"] = s.Data.ValueString()
		} else {
			item["data"] = ""
		}
		payload = append(payload, item)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	res, err := r.client.Request(ctx, "POST", "/api/v1/settings/discover", string(body), nil)
	if err != nil {
		return err
	}
	if !StatusIsOK(res.StatusCode) {
		return fmt.Errorf("status %d: %s", res.StatusCode, string(res.Body))
	}

	return nil
}

func (r *DiscoverSliderResource) fetchSliders(ctx context.Context) ([]DiscoverSliderItemModel, error) {
	res, err := r.client.Request(ctx, "GET", "/api/v1/settings/discover", "", nil)
	if err != nil {
		return nil, err
	}

	if res.StatusCode == 404 {
		return nil, ErrNotFound
	}
	if !StatusIsOK(res.StatusCode) {
		return nil, fmt.Errorf("status %d: %s", res.StatusCode, string(res.Body))
	}

	var apiSliders []map[string]any
	if err := json.Unmarshal(res.Body, &apiSliders); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	sliders := make([]DiscoverSliderItemModel, 0, len(apiSliders))
	for _, s := range apiSliders {
		item := DiscoverSliderItemModel{
			ID:      r.toInt64(s["id"]),
			Type:    r.toInt64(s["type"]),
			Enabled: r.toBool(s["enabled"]),
		}
		if v, ok := s["isBuiltIn"].(bool); ok {
			item.IsBuiltIn = types.BoolValue(v)
		}
		item.Title = discoverOptionalString(s["title"])
		item.Data = discoverOptionalString(s["data"])
		sliders = append(sliders, item)
	}

	return sliders, nil
}

type sliderKey struct {
	ID    int64
	Type  int64
	Title string
	Data  string
}

func sliderIdentity(slider DiscoverSliderItemModel) sliderKey {
	key := sliderKey{
		Type:  slider.Type.ValueInt64(),
		Title: sliderStringValue(slider.Title),
		Data:  sliderStringValue(slider.Data),
	}
	if !slider.ID.IsNull() && !slider.ID.IsUnknown() {
		key.ID = slider.ID.ValueInt64()
	}
	return key
}

func sliderStringValue(v types.String) string {
	if v.IsNull() || v.IsUnknown() {
		return ""
	}
	return v.ValueString()
}

func slidersMatch(a, b DiscoverSliderItemModel) bool {
	if !a.ID.IsNull() && !a.ID.IsUnknown() && !b.ID.IsNull() && !b.ID.IsUnknown() {
		return a.ID.ValueInt64() == b.ID.ValueInt64()
	}

	return a.Type.ValueInt64() == b.Type.ValueInt64() &&
		sliderStringValue(a.Title) == sliderStringValue(b.Title) &&
		sliderStringValue(a.Data) == sliderStringValue(b.Data)
}

func resolveSliderIDs(current, desired []DiscoverSliderItemModel) []DiscoverSliderItemModel {
	resolved := make([]DiscoverSliderItemModel, 0, len(desired))
	used := make([]bool, len(current))

	for _, slider := range desired {
		resolvedSlider := slider
		for idx, existing := range current {
			if used[idx] || !slidersMatch(existing, slider) {
				continue
			}
			used[idx] = true
			resolvedSlider.ID = existing.ID
			resolvedSlider.IsBuiltIn = existing.IsBuiltIn
			break
		}
		resolved = append(resolved, resolvedSlider)
	}

	return resolved
}

func filterManagedSliders(current, managed []DiscoverSliderItemModel) []DiscoverSliderItemModel {
	filtered := make([]DiscoverSliderItemModel, 0, len(managed))
	used := make([]bool, len(current))

	for _, target := range managed {
		for idx, existing := range current {
			if used[idx] || !slidersMatch(existing, target) {
				continue
			}
			used[idx] = true
			filtered = append(filtered, existing)
			break
		}
	}

	return filtered
}

func (r *DiscoverSliderResource) toInt64(v any) types.Int64 {
	switch val := v.(type) {
	case float64:
		return types.Int64Value(int64(val))
	case int64:
		return types.Int64Value(val)
	case int:
		return types.Int64Value(int64(val))
	}
	return types.Int64Null()
}

func (r *DiscoverSliderResource) toBool(v any) types.Bool {
	if b, ok := v.(bool); ok {
		return types.BoolValue(b)
	}
	return types.BoolNull()
}

func discoverOptionalString(v any) types.String {
	str, ok := v.(string)
	if !ok || str == "" {
		return types.StringNull()
	}
	return types.StringValue(str)
}

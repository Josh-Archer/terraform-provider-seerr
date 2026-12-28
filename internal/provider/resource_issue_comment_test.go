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

func TestIssueCommentResourceSchema(t *testing.T) {
	t.Parallel()
	assertResourceSchemaContract(t, NewIssueCommentResource(), map[string]resourceAttributeContract{
		"id":         computedString,
		"issue_id":   requiredInt64,
		"message":    requiredString,
		"user_id":    computedInt64,
		"created_at": computedString,
		"updated_at": computedString,
	}, nil)
}

func TestIssueCommentReadPopulatesFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/issueComment/99" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": 99,
			"message": "Looks like audio is desynced",
			"createdAt": "2026-01-01T00:00:00.000Z",
			"updatedAt": "2026-01-02T00:00:00.000Z",
			"user": {
				"id": 4,
				"username": "admin"
			}
		}`))
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	resource := &IssueCommentResource{
		client: NewClient(baseURL, "abc123", "test-agent", false, defaultRequestTimeout, 0, 0),
	}

	data := IssueCommentModel{
		ID:      types.StringValue("99"),
		IssueID: types.Int64Value(12),
	}

	if err := resource.readCommentDetails(context.Background(), &data); err != nil {
		t.Fatal(err)
	}

	if got := data.ID.ValueString(); got != "99" {
		t.Fatalf("expected ID 99, got %q", got)
	}
	if got := data.Message.ValueString(); got != "Looks like audio is desynced" {
		t.Fatalf("expected message, got %q", got)
	}
	if got := data.UserID.ValueInt64(); got != 4 {
		t.Fatalf("expected user_id 4, got %d", got)
	}
	if got := data.CreatedAt.ValueString(); got != "2026-01-01T00:00:00.000Z" {
		t.Fatalf("expected createdAt timestamp, got %q", got)
	}
	if got := data.UpdatedAt.ValueString(); got != "2026-01-02T00:00:00.000Z" {
		t.Fatalf("expected updatedAt timestamp, got %q", got)
	}
	if got := data.IssueID.ValueInt64(); got != 12 {
		t.Fatalf("expected issue_id 12 to be kept, got %d", got)
	}
}

func TestIssueCommentReadMarksMissingOn404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	resource := &IssueCommentResource{
		client: NewClient(baseURL, "abc123", "test-agent", false, defaultRequestTimeout, 0, 0),
	}

	data := IssueCommentModel{
		ID: types.StringValue("99"),
	}

	if err := resource.readCommentDetails(context.Background(), &data); err != nil {
		t.Fatal(err)
	}

	if !data.ID.IsNull() {
		t.Fatalf("expected ID to be null after 404, got %q", data.ID.ValueString())
	}
}

// upstreamIssueCommentBody mirrors Seerr's GET /api/v1/issueComment/{id}: the
// issue relation is not eager, so the response has no issue/issueId field.
const upstreamIssueCommentBody = `{
	"id": 101,
	"message": "existing comment",
	"createdAt": "2026-12-01T00:00:00.000Z",
	"updatedAt": "2026-12-01T00:00:00.000Z",
	"user": {"id": 1, "username": "admin"}
}`

func TestIssueCommentImportByCommentIDResolvesIssueID(t *testing.T) {
	res := NewIssueCommentResource()
	configureLifecycleHTTP(t, res,
		lifecycleHTTPExchange{method: "GET", uri: "/api/v1/issueComment/101", status: http.StatusOK, responseBody: upstreamIssueCommentBody},
		lifecycleHTTPExchange{method: "GET", uri: "/api/v1/issue?skip=0&take=100", status: http.StatusOK, responseBody: `{
			"pageInfo": {"pages": 1, "pageSize": 100, "results": 2, "page": 1},
			"results": [
				{"id": 22, "comments": [{"id": 100, "message": "other"}]},
				{"id": 23, "comments": [{"id": 99}, {"id": 101, "message": "existing comment"}]}
			]
		}`},
	)

	imported := lifecycleImport(t, res, "101")
	requireNoErrors(t, imported.Diagnostics)
	resp := lifecycleRead(t, res, imported.State)
	requireNoErrors(t, resp.Diagnostics)

	got := decodeState[IssueCommentModel](t, resp.State)
	assertString(t, got.ID, false, "101")
	if got.IssueID.IsNull() || got.IssueID.ValueInt64() != 23 {
		t.Fatalf("issue_id = %s, want 23", got.IssueID)
	}
	if got.UserID.ValueInt64() != 1 {
		t.Fatalf("user_id = %s, want 1", got.UserID)
	}
}

func TestIssueCommentImportByCommentIDErrorsWhenNoIssueOwnsIt(t *testing.T) {
	res := NewIssueCommentResource()
	configureLifecycleHTTP(t, res,
		lifecycleHTTPExchange{method: "GET", uri: "/api/v1/issueComment/101", status: http.StatusOK, responseBody: upstreamIssueCommentBody},
		lifecycleHTTPExchange{method: "GET", uri: "/api/v1/issue?skip=0&take=100", status: http.StatusOK, responseBody: `{
			"pageInfo": {"pages": 1, "pageSize": 100, "results": 1, "page": 1},
			"results": [{"id": 22, "comments": [{"id": 100}]}]
		}`},
	)

	imported := lifecycleImport(t, res, "101")
	requireNoErrors(t, imported.Diagnostics)
	resp := lifecycleRead(t, res, imported.State)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error when no issue lists the comment")
	}
	if !strings.Contains(diagnosticsText(resp.Diagnostics), "<issue_id>/<comment_id>") {
		t.Fatalf("expected the error to suggest the composite import ID, got %s", diagnosticsText(resp.Diagnostics))
	}
}

func TestIssueCommentImportCompositeIDSkipsLookup(t *testing.T) {
	res := NewIssueCommentResource()
	// Only the comment GET is allowed; an /api/v1/issue scan would fail the test.
	configureLifecycleHTTP(t, res,
		lifecycleHTTPExchange{method: "GET", uri: "/api/v1/issueComment/101", status: http.StatusOK, responseBody: upstreamIssueCommentBody},
	)

	imported := lifecycleImport(t, res, "23/101")
	requireNoErrors(t, imported.Diagnostics)
	resp := lifecycleRead(t, res, imported.State)
	requireNoErrors(t, resp.Diagnostics)

	got := decodeState[IssueCommentModel](t, resp.State)
	assertString(t, got.ID, false, "101")
	if got.IssueID.ValueInt64() != 23 {
		t.Fatalf("issue_id = %s, want 23", got.IssueID)
	}
}

func TestIssueCommentImportRejectsMalformedIDs(t *testing.T) {
	for _, id := range []string{"", "abc", "12abc", "0", "23/", "/101", "x/101", "23/101/5", "-1"} {
		t.Run(id, func(t *testing.T) {
			resp := lifecycleImport(t, NewIssueCommentResource(), id)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected import ID %q to be rejected", id)
			}
		})
	}
}

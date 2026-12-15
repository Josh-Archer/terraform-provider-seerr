package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestOverrideRulePayloadJoinsLanguagesWithPipe(t *testing.T) {
	langs, diags := types.ListValueFrom(context.Background(), types.StringType, []string{"ja", "ko"})
	if diags.HasError() {
		t.Fatal(diags)
	}
	data := OverrideRuleModel{Language: types.StringUnknown(), Languages: langs}
	payload := buildOverrideRulePayload(&data)
	if got := payload["language"]; got != "ja|ko" {
		t.Fatalf("language payload = %#v, want %q (Seerr splits override rule languages on |)", got, "ja|ko")
	}
}

func TestOverrideRuleReadSplitsLanguageOnPipeOnly(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want []string
	}{
		{"seerr_ui_pipe", "ja|ko", []string{"ja", "ko"}},
		{"single", "ja", []string{"ja"}},
		{"padded", " ja | ko |", []string{"ja", "ko"}},
		// A value written by older provider versions stays one element so it
		// diffs against ["ja","ko"] and gets rewritten on the next apply.
		{"legacy_comma", "ja,ko", []string{"ja,ko"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data OverrideRuleModel
			body, _ := json.Marshal(map[string]any{"id": 1, "language": tc.raw})
			if err := applyOverrideRuleBody(&data, body); err != nil {
				t.Fatal(err)
			}
			var got []string
			if diags := data.Languages.ElementsAs(context.Background(), &got, false); diags.HasError() {
				t.Fatal(diags)
			}
			if strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
				t.Fatalf("languages = %q, want %q", got, tc.want)
			}
			if data.Language.ValueString() != tc.raw {
				t.Fatalf("language = %q, want raw %q", data.Language.ValueString(), tc.raw)
			}
		})
	}
}

func TestOverrideRuleReadLanguagesArrayRejoinsWithPipe(t *testing.T) {
	var data OverrideRuleModel
	if err := applyOverrideRuleBody(&data, []byte(`{"id":1,"languages":["ja","ko"]}`)); err != nil {
		t.Fatal(err)
	}
	if got := data.Language.ValueString(); got != "ja|ko" {
		t.Fatalf("language = %q, want ja|ko", got)
	}
}

// fakeOverrideRuleSeerr mimics Seerr's /api/v1/overrideRule routes: it only
// persists the entity columns and matches language the way
// server/lib/overrideRules.ts does (split on "|").
type fakeOverrideRuleSeerr struct {
	mu     sync.Mutex
	nextID int
	rules  map[int]map[string]any
}

func newFakeOverrideRuleSeerr() *fakeOverrideRuleSeerr {
	return &fakeOverrideRuleSeerr{nextID: 1, rules: map[int]map[string]any{}}
}

func (f *fakeOverrideRuleSeerr) seed(language string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.nextID
	f.nextID++
	f.rules[id] = map[string]any{"id": id, "language": language, "profileId": 7, "radarrServiceId": 0,
		"createdAt": "2026-12-15T00:00:00.000Z", "updatedAt": "2026-12-15T00:00:00.000Z"}
	return id
}

func (f *fakeOverrideRuleSeerr) language(id int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, _ := f.rules[id]["language"].(string)
	return s
}

// matches reports whether Seerr would apply rule id to media whose TMDB
// original_language is lang.
func (f *fakeOverrideRuleSeerr) matches(id int, lang string) bool {
	for _, l := range strings.Split(f.language(id), "|") {
		if l == lang {
			return true
		}
	}
	return false
}

func (f *fakeOverrideRuleSeerr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	writeJSON := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	columns := []string{"users", "genre", "language", "keywords", "profileId", "rootFolder", "tags", "radarrServiceId", "sonarrServiceId"}
	assign := func(rule map[string]any, body map[string]any) {
		for _, c := range columns {
			if v, ok := body[c]; ok && v != nil {
				rule[c] = v
			} else {
				delete(rule, c)
			}
		}
		rule["updatedAt"] = "2026-12-15T00:00:01.000Z"
	}
	switch {
	case r.URL.Path == "/api/v1/overrideRule" && r.Method == http.MethodGet:
		list := []map[string]any{}
		for i := 1; i < f.nextID; i++ {
			if rule, ok := f.rules[i]; ok {
				list = append(list, rule)
			}
		}
		writeJSON(list)
	case r.URL.Path == "/api/v1/overrideRule" && r.Method == http.MethodPost:
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		id := f.nextID
		f.nextID++
		rule := map[string]any{"id": id, "createdAt": "2026-12-15T00:00:00.000Z"}
		assign(rule, body)
		f.rules[id] = rule
		writeJSON(rule)
	case strings.HasPrefix(r.URL.Path, "/api/v1/overrideRule/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/api/v1/overrideRule/"))
		rule, ok := f.rules[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			writeJSON(map[string]any{"message": "Override Rule not found."})
			return
		}
		switch r.Method {
		case http.MethodPut:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			assign(rule, body)
			writeJSON(rule)
		case http.MethodDelete:
			delete(f.rules, id)
			writeJSON(rule)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	default:
		writeJSON(map[string]any{})
	}
}

func overrideRuleLanguagesConfig(url string) string {
	return fmt.Sprintf(`
provider "seerr" {
  url     = %q
  api_key = "fixture-key"
}

resource "seerr_override_rule" "anime" {
  languages         = ["ja", "ko"]
  profile_id        = 7
  radarr_service_id = 0
}
`, url)
}

// TestOverrideRuleLanguagesLifecycleOffline runs the real Terraform/OpenTofu
// lifecycle against a fake Seerr that matches languages like upstream does.
func TestOverrideRuleLanguagesLifecycleOffline(t *testing.T) {
	fake := newFakeOverrideRuleSeerr()
	srv := httptest.NewServer(fake)
	defer srv.Close()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: overrideRuleLanguagesConfig(srv.URL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("seerr_override_rule.anime", "id", "1"),
					resource.TestCheckResourceAttr("seerr_override_rule.anime", "language", "ja|ko"),
					resource.TestCheckResourceAttr("seerr_override_rule.anime", "languages.#", "2"),
					func(*terraform.State) error {
						if got := fake.language(1); got != "ja|ko" {
							return fmt.Errorf("Seerr stored language %q, want ja|ko", got)
						}
						if !fake.matches(1, "ja") || !fake.matches(1, "ko") || fake.matches(1, "en") {
							return fmt.Errorf("Seerr matcher would not apply rule for ja/ko (stored %q)", fake.language(1))
						}
						return nil
					},
				),
			},
			{
				ResourceName:      "seerr_override_rule.anime",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestOverrideRuleLanguagesRepairsLegacyCommaOffline imports a rule written by
// an older provider ("ja,ko"), and checks the next apply rewrites it as "ja|ko".
// It also imports a rule saved from the Seerr UI ("ja|ko") and expects no diff.
func TestOverrideRuleLanguagesRepairsLegacyCommaOffline(t *testing.T) {
	for _, tc := range []struct {
		name     string
		seeded   string
		wantDiff bool
	}{
		{"legacy_comma", "ja,ko", true},
		{"seerr_ui_pipe", "ja|ko", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeOverrideRuleSeerr()
			id := fake.seed(tc.seeded)
			srv := httptest.NewServer(fake)
			defer srv.Close()
			cfg := overrideRuleLanguagesConfig(srv.URL)

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config:             cfg,
						ResourceName:       "seerr_override_rule.anime",
						ImportState:        true,
						ImportStateId:      strconv.Itoa(id),
						ImportStatePersist: true,
					},
					{
						Config:             cfg,
						PlanOnly:           true,
						ExpectNonEmptyPlan: tc.wantDiff,
					},
					{
						Config: cfg,
						Check: resource.ComposeAggregateTestCheckFunc(
							resource.TestCheckResourceAttr("seerr_override_rule.anime", "language", "ja|ko"),
							func(*terraform.State) error {
								if got := fake.language(id); got != "ja|ko" {
									return fmt.Errorf("Seerr stored language %q after apply, want ja|ko", got)
								}
								if !fake.matches(id, "ja") {
									return fmt.Errorf("Seerr matcher would still skip ja")
								}
								return nil
							},
						),
					},
				},
			})
		})
	}
}

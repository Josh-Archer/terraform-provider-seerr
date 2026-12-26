package workflows

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Protect the bot-merge release path independently of the ordinary push path.
func TestReleasePleaseSurvivesSuppressedBotPush(t *testing.T) {
	raw, err := os.ReadFile("../../.github/workflows/release-please.yml")
	require.NoError(t, err)
	var workflow struct {
		On struct {
			Dispatch *yaml.Node `yaml:"workflow_dispatch"`
			Run      struct {
				Workflows []string `yaml:"workflows"`
				Types     []string `yaml:"types"`
			} `yaml:"workflow_run"`
			Schedule []struct {
				Cron string `yaml:"cron"`
			} `yaml:"schedule"`
		} `yaml:"on"`
		Concurrency struct {
			Group  string `yaml:"group"`
			Cancel bool   `yaml:"cancel-in-progress"`
		} `yaml:"concurrency"`
		Jobs map[string]struct {
			If    string `yaml:"if"`
			Steps []struct {
				Uses string `yaml:"uses"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &workflow))
	require.Contains(t, workflow.On.Run.Workflows, "CI")
	require.Equal(t, []string{"completed"}, workflow.On.Run.Types)
	require.NotEmpty(t, workflow.On.Schedule, "delayed merges need recovery")
	// A null YAML value still declares a manual trigger.
	var document map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &document))
	triggers, ok := document["on"].(map[string]any)
	require.True(t, ok)
	require.Contains(t, triggers, "workflow_dispatch")
	require.NotEmpty(t, workflow.Concurrency.Group)
	require.False(t, workflow.Concurrency.Cancel, "do not cancel an in-progress release")
	job := workflow.Jobs["release-please"]
	require.Contains(t, job.If, "github.event.workflow_run.conclusion == 'success'")
	require.Contains(t, job.If, "github.event.workflow_run.head_repository.full_name == github.repository")
	var dispatchesRelease bool
	for _, step := range job.Steps {
		require.NotContains(t, step.Uses, "actions/checkout", "privileged completion handler must not execute PR code")
		if step.Run != "" && strings.Contains(step.Run, "gh workflow run release.yml") {
			dispatchesRelease = true
		}
	}
	require.True(t, dispatchesRelease, "GITHUB_TOKEN-created releases need explicit publication dispatch")
}

func TestReleasePleaseGuardsAgainstDraftReleasePRRace(t *testing.T) {
	raw, err := os.ReadFile("../../.github/workflows/release-please.yml")
	require.NoError(t, err)
	content := string(raw)
	require.Contains(t, content, "skip-github-pull-request:")
	require.Contains(t, content, "has_draft=")
	require.Contains(t, content, "Closing premature candidate release PR")
	require.Contains(t, content, "Guard candidate release PR against empty major bumps")
	require.Contains(t, content, "GH_REPO: ${{ github.repository }}", "gh runs without a checkout")
	require.Less(t, strings.Index(content, "Guard candidate release PR against empty major bumps"), strings.Index(content, "Enable auto-merge on the release PR"), "guard must run before auto-merge")
	require.NotContains(t, content, "--state open --json number --jq '.[0].number' 2>/dev/null || true", "lookup errors must not masquerade as a missing PR")

	releaseRaw, err := os.ReadFile("../../.github/workflows/release.yml")
	require.NoError(t, err)
	releaseContent := string(releaseRaw)
	require.Contains(t, releaseContent, "Clean up premature candidate release PRs")
}

// GoReleaser owns publication, after signed assets have been uploaded.
func TestReleasePleaseHandsDraftToGoReleaser(t *testing.T) {
	raw, err := os.ReadFile("../../.github/release-please-config.json")
	require.NoError(t, err)
	var config struct {
		Packages map[string]struct {
			Draft bool `json:"draft"`
		} `json:"packages"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))
	require.True(t, config.Packages["."].Draft, "publishing an empty release conflicts with GoReleaser's draft handoff")
	raw, err = os.ReadFile("../../.goreleaser.yml")
	require.NoError(t, err)
	var goreleaser struct {
		Release struct {
			UseDraft bool `yaml:"use_existing_draft"`
		} `yaml:"release"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &goreleaser))
	require.True(t, goreleaser.Release.UseDraft)
}

func TestPipelineOnlyChangesDoNotCreateProviderReleases(t *testing.T) {
	raw, err := os.ReadFile("../../.github/release-please-config.json")
	require.NoError(t, err)
	var config struct {
		Sections []struct {
			Type   string `json:"type"`
			Hidden bool   `json:"hidden"`
		} `json:"changelog-sections"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))
	sections := map[string]bool{}
	for _, section := range config.Sections {
		sections[section.Type] = section.Hidden
	}
	require.Contains(t, sections, "ci")
	require.True(t, sections["ci"], "visible ci entries generate patch releases even without provider changes")
	for _, kind := range []string{"feat", "fix", "perf"} {
		require.Contains(t, sections, kind)
		require.False(t, sections[kind], "provider changes must still create releases")
	}
}

// Dependabot commit types decide whether a dependency bump cuts a release.
func TestDependabotPipelineBumpsDoNotCreateProviderReleases(t *testing.T) {
	raw, err := os.ReadFile("../../.github/release-please-config.json")
	require.NoError(t, err)
	var config struct {
		Sections []struct {
			Type   string `json:"type"`
			Hidden bool   `json:"hidden"`
		} `json:"changelog-sections"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))
	hidden := map[string]bool{}
	for _, section := range config.Sections {
		hidden[section.Type] = section.Hidden
	}

	raw, err = os.ReadFile("../../.github/dependabot.yml")
	require.NoError(t, err)
	var dependabot struct {
		Updates []struct {
			Ecosystem     string `yaml:"package-ecosystem"`
			CommitMessage struct {
				Prefix string `yaml:"prefix"`
			} `yaml:"commit-message"`
		} `yaml:"updates"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &dependabot))
	prefixes := map[string]string{}
	for _, update := range dependabot.Updates {
		prefix := update.CommitMessage.Prefix
		if prefix == "" {
			// Dependabot falls back to chore when the repo uses conventional commits.
			prefix = "chore"
		}
		prefixes[update.Ecosystem] = prefix
	}
	for _, ecosystem := range []string{"github-actions", "docker-compose"} {
		prefix, ok := prefixes[ecosystem]
		require.True(t, ok, "%s updates must stay configured", ecosystem)
		require.Contains(t, hidden, prefix, "%s prefix must map to a changelog section", ecosystem)
		require.True(t, hidden[prefix], "%s bumps ship nothing to users and must not cut a release", ecosystem)
	}
	gomod, ok := prefixes["gomod"]
	require.True(t, ok, "gomod updates must stay configured")
	require.Contains(t, hidden, gomod)
	require.False(t, hidden[gomod], "Go module bumps change the shipped binary and must still release")
}

func TestReleaseWorkflowsFailClosedWithoutSigningKeysOnUpstreamRepo(t *testing.T) {
	releaseRaw, err := os.ReadFile("../../.github/workflows/release.yml")
	require.NoError(t, err)
	releaseContent := string(releaseRaw)
	require.Contains(t, releaseContent, "Require signing secrets on upstream repository")
	require.Contains(t, releaseContent, "Require imported GPG key fingerprint")
	require.Contains(t, releaseContent, "Verify signed checksums on release")
	require.NotContains(t, releaseContent, "Run GoReleaser (unsigned fallback)")

	prereleaseRaw, err := os.ReadFile("../../.github/workflows/prerelease.yml")
	require.NoError(t, err)
	prereleaseContent := string(prereleaseRaw)
	require.Contains(t, prereleaseContent, "Require signing secrets on upstream repository")
	require.Contains(t, prereleaseContent, "Require imported GPG key fingerprint")
	require.NotContains(t, prereleaseContent, "Run GoReleaser prerelease (unsigned fallback)")

	testRaw, err := os.ReadFile("../../.github/workflows/test.yml")
	require.NoError(t, err)
	require.Contains(t, string(testRaw), "release --snapshot --clean --skip=sign")
}

func TestReleaseWorkflowVerifiesHashiCorpRegistryAndAssetCompleteness(t *testing.T) {
	releaseRaw, err := os.ReadFile("../../.github/workflows/release.yml")
	require.NoError(t, err)
	releaseContent := string(releaseRaw)
	require.Contains(t, releaseContent, "bash release-control/scripts/check-release-state.sh")
	require.Contains(t, releaseContent, "Verify HashiCorp registry indexing")
	require.Contains(t, releaseContent, "bash release-control/scripts/verify-terraform-registry.sh")
	require.NotContains(t, releaseContent, "verify-terraform-registry.sh || true", "unreachable or missing registry version must fail closed")

	installRaw, err := os.ReadFile("../../.github/workflows/registry-install.yml")
	require.NoError(t, err)
	require.Contains(t, string(installRaw), "docs/release-gates.md")
}

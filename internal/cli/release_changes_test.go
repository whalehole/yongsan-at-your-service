package cli

import (
	"encoding/json"
	stdhtml "html"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func editedChangesYAML() string {
	content := strings.Replace(renderYAMLFixture, "components:\n", "changes:\n  - id: 17\n    description: Fix duplicate REST API request bug\n    breaking: true\n    breaking_notes: Update API clients before deploying this release.\n    change_request: 256\n    incident: 128\n  - id: 21\n    description: Prepare the new deployment contract\n    breaking: false\n    breaking_notes: \"\"\n    change_request: null\n    incident: null\ncomponents:\n", 1)
	content = strings.ReplaceAll(content, "        change_request: 256\n", "")
	content = strings.ReplaceAll(content, "        incident: 128\n", "")
	content = strings.Replace(content, `title: "fix: restore checkout"`, "title: \"fix: restore checkout\"\n        change_id: 17", 1)
	return strings.Replace(content, `title: "fix: retry checkout"`, "title: \"fix: retry checkout\"\n        change_id: 17", 1)
}

func TestReleaseRenderGroupsGlobalChangesAcrossRepositoriesWithoutEditingInput(t *testing.T) {
	workingDirectory(t)
	input := editedChangesYAML()
	if err := os.WriteFile("release.yaml", []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	output, _, err := executeTest([]string{"release", "render", "--input", "release.yaml", "--group-by", "change", "--output", "release.html", "--format", "json"}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	var summary struct {
		GroupBy string `json:"group_by"`
		Commits int    `json:"commits"`
	}
	if err := json.Unmarshal([]byte(output), &summary); err != nil || summary.GroupBy != "change" || summary.Commits != 3 {
		t.Fatalf("unexpected single-file summary: %s (%v)", output, err)
	}
	html := readReportHTML(t, "release.html")
	for _, required := range []string{`<option value="change" selected>Change</option>`, `id="change-17"`, `id="change-21"`, `class="group-kicker">Change · #17</p>`, "No change assigned", "Fix duplicate REST API request bug", "Breaking", "No commits linked yet."} {
		if !strings.Contains(html, required) {
			t.Errorf("release HTML omitted %q", required)
		}
	}
	view := html[strings.Index(html, `<section id="view-change"`):]
	if strings.Contains(view, `href="#change-17"`) || !strings.Contains(view, "group/service-a") || !strings.Contains(view, "group/service-b") || !strings.Contains(view, `class="group-count">2 commits</span>`) {
		t.Fatal("one global change did not retain both repositories' commit associations")
	}
	if original, err := os.ReadFile("release.yaml"); err != nil || string(original) != input {
		t.Fatalf("rendering modified the release YAML: %v", err)
	}
}

func TestReleaseRenderContinuesAfterUndefinedGlobalChangeReference(t *testing.T) {
	workingDirectory(t)
	for name, content := range map[string]string{"valid.yaml": editedChangesYAML(), "invalid.yaml": strings.Replace(editedChangesYAML(), "change_id: 17", "change_id: 999", 1)} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	output, _, err := executeTest([]string{"release", "render", "--input", "invalid.yaml", "--input", "valid.yaml", "--output-dir", "rendered", "--group-by", "change", "--format", "json"}, "", false)
	if ExitCode(err) != 1 {
		t.Fatalf("an undefined change reference must fail its input: %v", err)
	}
	var outcomes []struct{ Status, Error string }
	if err := json.Unmarshal([]byte(output), &outcomes); err != nil || len(outcomes) != 2 || outcomes[0].Status != "failed" || !strings.Contains(outcomes[0].Error, "999") || outcomes[1].Status != "rendered" {
		t.Fatalf("per-file outcomes lost validation or continuation: %s (%v)", output, err)
	}
	if _, err := os.Stat(filepath.Join("rendered", "invalid.html")); !os.IsNotExist(err) {
		t.Fatalf("invalid annotations produced an HTML file: %v", err)
	}
	if _, err := os.Stat(filepath.Join("rendered", "valid.html")); err != nil {
		t.Fatalf("valid file was not rendered after an invalid reference: %v", err)
	}
}

func TestReleaseRenderSummaryCountsCompactResultsAndKeepsInputUnchanged(t *testing.T) {
	workingDirectory(t)
	const input = `schema_version: 1
release:
  version: 2.2.8
  environment: Prod
  date_time: "2026-11-28T20:00:00+08:00"
  draft: true
changes: []
components:
  - project: team/changed
    status: changed
    commits:
      - sha: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
        title: Fix duplicate API requests
        change_id: null
scan_results:
  - project: team/unchanged
    status: unchanged
  - project: team/unavailable
    status: failed
    error: Baseline tag could not be read.
`
	if err := os.WriteFile("compact.yaml", []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	output, _, err := executeTest([]string{"release", "render", "--input", "compact.yaml", "--output", "compact.html", "--format", "json"}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	var summary struct {
		Repositories       int `json:"repositories"`
		Commits            int `json:"commits"`
		FailedRepositories int `json:"failed_repositories"`
	}
	if err := json.Unmarshal([]byte(output), &summary); err != nil || summary.Repositories != 3 || summary.Commits != 1 || summary.FailedRepositories != 1 {
		t.Fatalf("summary lost compact repository outcomes: %s (%v)", output, err)
	}
	html := readReportHTML(t, "compact.html")
	visible := stdhtml.UnescapeString(html)
	for _, value := range []string{"Prod", "2026-11-28T20:00:00+08:00", "team/unchanged", "team/unavailable", "Baseline tag could not be read.", "Incomplete scan"} {
		if !strings.Contains(visible, value) {
			t.Errorf("HTML omitted %q", value)
		}
	}
	if source, err := os.ReadFile("compact.yaml"); err != nil || string(source) != input {
		t.Fatalf("rendering rewrote the YAML: %v", err)
	}
}

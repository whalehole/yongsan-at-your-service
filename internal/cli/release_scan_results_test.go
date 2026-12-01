package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func readCompactReleaseDraft(t *testing.T, filename string) (map[string]any, *yaml.Node) {
	t.Helper()
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatalf("invalid draft YAML: %v\n%s", err, data)
	}
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		t.Fatal(err)
	}
	if len(node.Content) != 1 || node.Content[0].Kind != yaml.MappingNode {
		t.Fatal("draft did not contain one root mapping")
	}
	return document, node.Content[0]
}

func compactDraftSequence(t *testing.T, document map[string]any, key string) []any {
	t.Helper()
	sequence, ok := document[key].([]any)
	if !ok {
		t.Fatalf("%s must be a YAML sequence, including [] when empty: %#v", key, document[key])
	}
	return sequence
}

func assertCompactScanResults(t *testing.T, entries []any, projects, statuses []string) {
	t.Helper()
	if len(entries) != len(projects) {
		t.Fatalf("scan_results=%+v, want %d compact entries", entries, len(projects))
	}
	for i, entry := range entries {
		result, ok := entry.(map[string]any)
		if !ok || result["project"] != projects[i] || result["status"] != statuses[i] {
			t.Fatalf("compact scan result %d lost project/status order: %#v", i, entry)
		}
		for key := range result {
			if key != "project" && key != "status" && key != "error" {
				t.Errorf("compact result for %s contains detailed/empty metadata %q: %#v", projects[i], key, result)
			}
		}
		if statuses[i] == "failed" {
			if message, ok := result["error"].(string); !ok || strings.TrimSpace(message) == "" {
				t.Errorf("failed compact result lost its explanation: %#v", result)
			}
		} else if message, exists := result["error"]; exists && message != "" {
			t.Errorf("unchanged result has an unexpected error: %#v", result)
		}
	}
}

func assertBlankManualStarterChange(t *testing.T, document map[string]any) {
	t.Helper()
	changes := compactDraftSequence(t, document, "changes")
	if len(changes) != 1 {
		t.Fatalf("draft must retain one manual starter change: %#v", changes)
	}
	starter, ok := changes[0].(map[string]any)
	if !ok || starter["id"] != 1 || starter["description"] != "" || starter["breaking"] != false || starter["breaking_notes"] != "" {
		t.Fatalf("scan inferred editorial change content or omitted its blank fields: %#v", changes[0])
	}
	for _, key := range []string{"change_request", "incident"} {
		if value, exists := starter[key]; !exists || value != nil {
			t.Errorf("manual starter %s must remain an explicit null: %#v", key, starter)
		}
	}
}

func TestReleaseScanPartitionsCommitRepositoriesAndCompactResultsWithoutLosingJSON(t *testing.T) {
	workingDirectory(t)
	fixture := newReleaseScanFixture(t, map[string]string{
		"group/unchanged": "unchanged", "group/denied": "denied", "group/empty-range": "empty-range", "group/missing": "missing",
	})
	projects := []string{"group/unchanged", "group/z-changed", "group/denied", "group/a-changed", "group/empty-range", "group/missing"}
	var repositories strings.Builder
	repositories.WriteString("release:\n  repositories:\n")
	for _, project := range projects {
		fmt.Fprintf(&repositories, "    - project: %s\n", project)
	}
	writeConfig(t, fixture.server.URL, repositories.String())
	output, _, err := executeTest([]string{"release", "scan", "--from", "2.2.7", "--to", "2.2.8", "--output", "partitioned.yaml", "--format", "json", "--no-progress"}, "", false)
	if ExitCode(err) != 1 {
		t.Fatalf("mixed failed scans must retain exit 1: %v", err)
	}
	document, root := readCompactReleaseDraft(t, "partitioned.yaml")
	components := compactDraftSequence(t, document, "components")
	if len(components) != 2 {
		t.Fatalf("components retained unchanged/failed repositories: %#v", components)
	}
	for i, project := range []string{"group/z-changed", "group/a-changed"} {
		component := components[i].(map[string]any)
		if component["project"] != project || component["status"] != "changed" || component["from_commit"] != releaseFromSHA || component["to_commit"] != releaseToSHA {
			t.Fatalf("changed component lost its ordered commit provenance: %#v", component)
		}
		if _, exists := component["commits"]; exists {
			t.Fatal("component duplicates author review commits")
		}
	}
	authors := compactDraftSequence(t, document, "authors")
	if len(authors) != 1 || authors[0].(map[string]any)["author"] != "Release Author" {
		t.Fatalf("expected one author across both repositories: %#v", authors)
	}
	commits := compactDraftSequence(t, authors[0].(map[string]any), "commits")
	if len(commits) != 4 {
		t.Fatalf("author section dropped commits: %#v", commits)
	}
	for i, project := range []string{"group/a-changed", "group/a-changed", "group/z-changed", "group/z-changed"} {
		if commits[i].(map[string]any)["project"] != project {
			t.Errorf("author commits are not sorted by repository: %#v", commits)
		}
	}
	assertCompactScanResults(t, compactDraftSequence(t, document, "scan_results"),
		[]string{"group/unchanged", "group/denied", "group/empty-range", "group/missing"},
		[]string{"unchanged", "failed", "unchanged", "failed"})
	positions := map[string]int{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		positions[root.Content[i].Value] = i
	}
	if positions["components"] >= positions["scan_results"] {
		t.Fatal("compact scan results must follow editable components in the draft")
	}
	scan := document["scan"].(map[string]any)
	for key, expected := range map[string]int{"total": 6, "changed": 2, "unchanged": 2, "failed": 2} {
		if scan[key] != expected {
			t.Errorf("partitioning changed scan.%s: got=%v want=%d", key, scan[key], expected)
		}
	}
	assertBlankManualStarterChange(t, document)
	var results []releaseComponentProbe
	if err := json.Unmarshal([]byte(output), &results); err != nil || len(results) != len(projects) {
		t.Fatalf("JSON output dropped summary-only repositories: %v\n%s", err, output)
	}
	wantProjects := []string{"group/z-changed", "group/a-changed", "group/denied", "group/missing", "group/unchanged", "group/empty-range"}
	for i, project := range wantProjects {
		if results[i].Project != project {
			t.Errorf("JSON presentation priority or stable order changed: result %d=%+v want=%q", i, results[i], project)
		}
	}
	if results[0].Status != "changed" || results[0].FromCommit == "" || results[2].Status != "failed" || !strings.Contains(results[2].Error, "403") || results[5].Status != "unchanged" || results[5].FromCommit == results[5].ToCommit || !strings.Contains(results[3].Error, "404") {
		t.Fatalf("compact YAML partition incorrectly changed full terminal JSON results: %s", output)
	}
}

func TestReleaseScanAllNonCommitRepositoriesHaveEmptyComponentsAndCompactCoverage(t *testing.T) {
	for _, tc := range []struct {
		name      string
		behavior  map[string]string
		statuses  []string
		exit      int
		unchanged int
		failed    int
	}{
		{name: "all unchanged", behavior: map[string]string{"group/first": "unchanged", "group/second": "empty-range"}, statuses: []string{"unchanged", "unchanged"}, unchanged: 2},
		{name: "all failed", behavior: map[string]string{"group/first": "missing", "group/second": "denied"}, statuses: []string{"failed", "failed"}, exit: 1, failed: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workingDirectory(t)
			fixture := newReleaseScanFixture(t, tc.behavior)
			writeConfig(t, fixture.server.URL, "release:\n  repositories:\n    - project: group/first\n    - project: group/second\n")
			output, _, err := executeTest([]string{"release", "scan", "--from", "2.2.7", "--to", "2.2.8", "--output", "compact.yaml", "--format", "json", "--no-progress"}, "", false)
			if ExitCode(err) != tc.exit {
				t.Fatalf("scan exit=%d want=%d: %v", ExitCode(err), tc.exit, err)
			}
			document, _ := readCompactReleaseDraft(t, "compact.yaml")
			if components := compactDraftSequence(t, document, "components"); len(components) != 0 {
				t.Fatalf("non-commit repositories polluted editable components: %#v", components)
			}
			assertCompactScanResults(t, compactDraftSequence(t, document, "scan_results"), []string{"group/first", "group/second"}, tc.statuses)
			scan := document["scan"].(map[string]any)
			if scan["total"] != 2 || scan["changed"] != 0 || scan["unchanged"] != tc.unchanged || scan["failed"] != tc.failed {
				t.Fatalf("all-non-commit scan counts changed: %#v", scan)
			}
			assertBlankManualStarterChange(t, document)
			var results []releaseComponentProbe
			if err := json.Unmarshal([]byte(output), &results); err != nil || len(results) != 2 || results[0].Status != tc.statuses[0] || results[1].Status != tc.statuses[1] {
				t.Fatalf("all-non-commit JSON lost outcomes: %s (%v)", output, err)
			}
		})
	}
}

func TestReleaseScanEnvironmentAndReleaseDateTimeRemainEditableUnlessPrefilled(t *testing.T) {
	for _, tc := range []struct {
		name, environment, dateTime string
		flags                       []string
	}{
		{name: "blank defaults"},
		{name: "production", environment: "Prod", dateTime: "2026-11-28T14:30:00+08:00", flags: []string{"--environment", "Prod", "--release-date-time", "2026-11-28T14:30:00+08:00"}},
		{name: "free-form staging", environment: "QA / Staging", dateTime: "2026-11-28T06:30:00Z", flags: []string{"--environment", "QA / Staging", "--release-date-time", "2026-11-28T06:30:00Z"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workingDirectory(t)
			fixture := newReleaseScanFixture(t, nil)
			writeConfig(t, fixture.server.URL, "release:\n  repositories:\n    - project: group/changed\n")
			args := append([]string{"release", "scan", "--from", "2.2.7", "--to", "2.2.8", "--output", "metadata.yaml", "--no-progress"}, tc.flags...)
			_, _, err := executeTest(args, "", false)
			if err != nil {
				t.Fatal(err)
			}
			document, _ := readCompactReleaseDraft(t, "metadata.yaml")
			metadata := document["release"].(map[string]any)
			if value, exists := metadata["environment"]; !exists || value != tc.environment {
				t.Errorf("release.environment=%#v, want visible editable %q", value, tc.environment)
			}
			if value, exists := metadata["date_time"]; !exists || value != tc.dateTime {
				t.Errorf("release.date_time=%#v, want visible editable %q", value, tc.dateTime)
			}
			if value, exists := metadata["date"]; exists {
				t.Errorf("new scan draft still emitted the old automatically generated date: %#v", value)
			}
			if results := compactDraftSequence(t, document, "scan_results"); len(results) != 0 {
				t.Fatalf("changed-only scan generated compact repository summaries: %#v", results)
			}
			assertBlankManualStarterChange(t, document)
		})
	}
}

func TestReleaseScanRejectsInvalidReleaseDateTimeBeforeGitLab(t *testing.T) {
	for _, value := range []string{"2026-11-28", "2026-11-28T14:30:00", "2026-13-28T14:30:00+08:00", "tomorrow afternoon"} {
		t.Run(value, func(t *testing.T) {
			workingDirectory(t)
			fixture := newReleaseScanFixture(t, nil)
			writeConfig(t, fixture.server.URL, "release:\n  repositories:\n    - project: group/changed\n")
			_, _, err := executeTest([]string{"release", "scan", "--from", "2.2.7", "--to", "2.2.8", "--output", "invalid-date.yaml", "--release-date-time", value}, "", false)
			if ExitCode(err) != 2 || !strings.Contains(err.Error(), "release-date-time") || fixture.requests.Load() != 0 {
				t.Fatalf("invalid release date/time reached GitLab or was not identified: %v; requests=%d", err, fixture.requests.Load())
			}
			if _, err := os.Stat("invalid-date.yaml"); !os.IsNotExist(err) {
				t.Fatalf("invalid date/time created an output draft: %v", err)
			}
		})
	}
}

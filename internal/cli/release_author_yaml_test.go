package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yongsan/yongsan-at-your-service/internal/release"
	"go.yaml.in/yaml/v3"
)

func TestReleaseDraftGroupsAuthorsAcrossRepositoriesWithoutDuplicatingCommits(t *testing.T) {
	changeID, requestID, incidentID := int64(7), int64(256), int64(128)
	document := release.Document{
		SchemaVersion: 1,
		Release:       release.Metadata{Title: "Release 2.2.8", Version: "2.2.8", Environment: "Staging", DateTime: "2026-11-29T20:00:00+08:00", Summary: "Review by author", Draft: true, From: "2.2.7", To: "2.2.8"},
		Scan:          release.ScanMetadata{Total: 4, Changed: 2, Unchanged: 1, Failed: 1},
		Changes:       []release.Change{{ID: changeID, Description: "Fix request duplication", Breaking: true, BreakingNotes: "Restart services.", ChangeRequest: &requestID, Incident: &incidentID}},
		Components: []release.Component{
			{Project: "team/z-api", FromRef: "2.2.7", ToRef: "2.2.8", FromCommit: releaseFromSHA, ToCommit: releaseToSHA, ToKind: "tag", Status: "changed", Duration: "1s", Commits: []release.Commit{
				{SHA: "z-bob", Title: "Bob's fix", Author: "Bob"},
				{SHA: "shared", Title: "Alice's fix", Author: "Alice", Remarks: "Reviewed\nReady", Change: &changeID, Message: "Fix duplication\n\nDetails: preserved", CommittedAt: "2026-11-29T10:00:00Z", URL: "https://gitlab.example/team/z-api/-/commit/shared"},
				{SHA: "z-lower", Title: "Another identity", Author: "alice"},
				{SHA: "z-alice-second", Title: "Second Alice fix", Author: "Alice"},
				{SHA: "z-unknown", Title: "Missing author"},
			}},
			{Project: "team/a-web", Status: "changed", Commits: []release.Commit{
				{SHA: "a-zoe", Title: "Zoe's fix", Author: "zoe"},
				{SHA: "shared", Title: "Related Alice fix", Author: "Alice", Change: &changeID},
				{SHA: "a-whitespace", Title: "Whitespace author", Author: "  "},
			}},
		},
		ScanResults:  []release.RepositoryScanResult{{Project: "team/unchanged", Status: "unchanged"}, {Project: "team/denied", Status: "failed", Error: "Access denied"}},
		UpgradeNotes: []string{"Review the breaking change."}, KnownIssues: []string{"None reported."},
	}
	before, _ := json.Marshal(document)
	path := filepath.Join(t.TempDir(), "release.yaml")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeReleaseDocument(file, document); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var review struct {
		Authors []release.AuthorGroup `yaml:"authors"`
	}
	if err := yaml.Unmarshal(data, &review); err != nil {
		t.Fatal(err)
	}
	wantAuthors := []string{"Alice", "alice", "Bob", "zoe", "", "  "}
	wantCommits := [][]string{{"team/a-web:shared", "team/z-api:shared", "team/z-api:z-alice-second"}, {"team/z-api:z-lower"}, {"team/z-api:z-bob"}, {"team/a-web:a-zoe"}, {"team/z-api:z-unknown"}, {"team/a-web:a-whitespace"}}
	if len(review.Authors) != len(wantAuthors) {
		t.Fatalf("author identities were lost or merged: %+v", review.Authors)
	}
	for i, author := range review.Authors {
		if author.Author != wantAuthors[i] {
			t.Errorf("author %d=%q, want %q", i, author.Author, wantAuthors[i])
		}
		var commits []string
		for _, entry := range author.Commits {
			commits = append(commits, entry.Project+":"+entry.SHA)
			if entry.Author != "" {
				t.Error("commit redundantly repeats its parent author")
			}
		}
		if !reflect.DeepEqual(commits, wantCommits[i]) {
			t.Errorf("author %q commit order=%v, want %v", author.Author, commits, wantCommits[i])
		}
	}
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	for _, item := range raw["components"].([]any) {
		if _, exists := item.(map[string]any)["commits"]; exists {
			t.Error("editable commits duplicated under repository metadata")
		}
	}
	loaded, err := release.ReadDocument(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	// Only review order changes. All original commit text, annotations and
	// provenance must survive joining authors back into repositories.
	want := document
	want.Components = append([]release.Component{}, document.Components...)
	want.Components[0].Commits = []release.Commit{document.Components[0].Commits[1], document.Components[0].Commits[3], document.Components[0].Commits[2], document.Components[0].Commits[0], document.Components[0].Commits[4]}
	want.Components[1].Commits = []release.Commit{document.Components[1].Commits[1], document.Components[1].Commits[0], document.Components[1].Commits[2]}
	if !reflect.DeepEqual(loaded, want) {
		t.Fatalf("review round trip lost metadata or edits:\ngot  %+v\nwant %+v", loaded, want)
	}
	after, _ := json.Marshal(document)
	if !bytes.Equal(before, after) {
		t.Fatal("writing the author layout mutated scan results")
	}
	var output bytes.Buffer
	if err := writeReleaseResults(&output, "json", document.Components); err != nil {
		t.Fatal(err)
	}
	var results []release.Component
	if err := json.Unmarshal(output.Bytes(), &results); err != nil || !reflect.DeepEqual(results, document.Components) {
		t.Fatalf("YAML ordering changed JSON scan output: %v\n%s", err, output.String())
	}
	for _, group := range []release.GroupBy{release.GroupRepository, release.GroupChange, release.GroupChangeRequest, release.GroupIncident, release.GroupRemarks, release.GroupAuthor} {
		var actual, expected bytes.Buffer
		if err := release.RenderHTML(&actual, loaded, group); err != nil {
			t.Fatal(err)
		}
		if err := release.RenderHTML(&expected, want, group); err != nil || actual.String() != expected.String() {
			t.Fatalf("author review YAML changed HTML for %s: %v", group, err)
		}
	}
}

func TestReleaseDraftWithoutNewCommitsHasEmptyAuthors(t *testing.T) {
	document := release.Document{SchemaVersion: 1, Release: release.Metadata{Version: "2.2.8"}, Components: []release.Component{}, ScanResults: []release.RepositoryScanResult{{Project: "team/api", Status: "unchanged"}}}
	node, err := releaseReviewYAML(document)
	if err != nil {
		t.Fatal(err)
	}
	data, err := yaml.Marshal(node)
	if err != nil || !strings.Contains(string(data), "authors: []") || !strings.Contains(string(data), "components: []") {
		t.Fatalf("empty review sections are missing: %v\n%s", err, data)
	}
	loaded, err := release.ReadDocument(bytes.NewReader(data))
	if err != nil || len(loaded.Components) != 0 || len(loaded.ScanResults) != 1 {
		t.Fatalf("no-change release cannot be read: %+v %v", loaded, err)
	}
}

func TestReleaseRenderAcceptsAuthorReviewYAMLWithoutRewritingIt(t *testing.T) {
	workingDirectory(t)
	const input = `schema_version: 1
release: {version: 2.2.8, environment: Prod, date_time: "2026-11-29T20:00:00+08:00"}
changes: [{id: 7, description: Fix duplicate requests, change_request: 256, incident: 128}]
authors:
  - author: Alice
    commits:
      - {project: team/api, sha: api-fix, title: API fix, remarks: Reviewed, change_id: 7}
      - {project: team/web, sha: web-fix, title: Web fix, change_id: 7}
  - author: Bob
    commits:
      - {project: team/api, sha: docs, title: Update documentation}
components:
  - {project: team/api, status: changed, from_ref: 2.2.7, to_ref: 2.2.8}
  - {project: team/web, status: changed, from_ref: 2.2.7, to_ref: 2.2.8}
scan_results: [{project: team/unchanged, status: unchanged}]
`
	if err := os.WriteFile("authors.yaml", []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	output, _, err := executeTest([]string{"release", "render", "--input", "authors.yaml", "--output", "authors.html", "--format", "json", "--non-interactive"}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Repositories int    `json:"repositories"`
		Commits      int    `json:"commits"`
		GroupBy      string `json:"group_by"`
	}
	if err := json.Unmarshal([]byte(output), &result); err != nil || result.Repositories != 3 || result.Commits != 3 || result.GroupBy != "repository" {
		t.Fatalf("author draft render summary=%s, error=%v", output, err)
	}
	html, err := os.ReadFile("authors.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"Alice", "Bob", "API fix", "Web fix", "Update documentation", "Prod", "Fix duplicate requests", "team/unchanged"} {
		if !strings.Contains(string(html), value) {
			t.Errorf("render omitted %q", value)
		}
	}
	after, err := os.ReadFile("authors.yaml")
	if err != nil || string(after) != input {
		t.Fatalf("render rewrote the review YAML: %v", err)
	}
}

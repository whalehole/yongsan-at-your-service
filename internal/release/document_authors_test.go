package release

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestReadDocumentAuthorGroupsJoinRepositoriesAndPreserveMetadata(t *testing.T) {
	const input = `schema_version: 1
release:
  title: Release 2.2.8
  version: 2.2.8
  environment: " Production "
  date_time: "2026-11-28T17:30:15+08:00"
  summary: Improve checkout.
  draft: false
  from: 2.2.7
  to: release/2.2
scan: {started_at: "2026-11-28T01:00:00Z", finished_at: "2026-11-28T01:00:05Z", concurrency: 8, timeout: 2m, total: 3, changed: 2, unchanged: 1, failed: 0}
changes:
  - {id: 17, description: Improve checkout across services., breaking: true, breaking_notes: Restart both services., change_request: 256, incident: 128}
authors:
  - author: Alice
    commits:
      - project: team/api
        sha: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
        title: "Fix <checkout> & preserve carts"
        remarks: " Keep exact spacing "
        change_id: 17
        change_request: 256
        message: "Fix checkout\n\nPreserve existing carts."
        committed_at: "2026-11-26T10:15:00+08:00"
        url: https://gitlab.example.com/team/api/-/commit/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
      - {project: team/web, sha: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb, title: Fix checkout UI, change: 17}
  - author: Bob
    commits:
      - {project: team/api, sha: cccccccccccccccccccccccccccccccccccccccc, title: Add monitoring, change_id: null, author: Bob}
  - author: ""
    commits:
      - {project: team/web, sha: dddddddddddddddddddddddddddddddddddddddd, title: Commit without an author, change_id: null}
components:
  - project: team/web
    from_ref: 2.2.7
    to_ref: release/2.2
    from_commit: eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
    to_commit: ffffffffffffffffffffffffffffffffffffffff
    to_kind: branch
    status: changed
    duration: 2s
  - project: team/api
    from_ref: 2.2.7
    to_ref: release/2.2
    from_commit: 1111111111111111111111111111111111111111
    to_commit: 2222222222222222222222222222222222222222
    to_kind: branch
    status: changed
    error: Retain this diagnostic.
    duration: 3s
scan_results: [{project: team/unchanged, status: unchanged}]
upgrade_notes: [Restart both services.]
known_issues: []
`
	document, err := ReadDocument(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if document.Release.Title != "Release 2.2.8" || document.Release.Environment != " Production " || document.Release.DateTime != "2026-11-28T17:30:15+08:00" || document.Release.Draft || document.Scan.Total != 3 || document.Scan.Timeout != "2m" || len(document.ScanResults) != 1 || len(document.UpgradeNotes) != 1 {
		t.Fatalf("author input lost document metadata: %+v", document)
	}
	if len(document.Components) != 2 || document.Components[0].Project != "team/web" || document.Components[1].Project != "team/api" {
		t.Fatalf("repository identity or order changed: %+v", document.Components)
	}
	web, api := document.Components[0], document.Components[1]
	if web.FromRef != "2.2.7" || web.ToRef != "release/2.2" || web.FromCommit != strings.Repeat("e", 40) || web.ToCommit != strings.Repeat("f", 40) || web.ToKind != "branch" || web.Duration != "2s" || api.Error != "Retain this diagnostic." || api.Duration != "3s" {
		t.Fatalf("repository provenance changed: %+v", document.Components)
	}
	if len(api.Commits) != 2 || len(web.Commits) != 2 || api.Commits[0].Author != "Alice" || api.Commits[1].Author != "Bob" || web.Commits[0].Author != "Alice" || web.Commits[1].Author != "" {
		t.Fatalf("cross-repository author associations changed: %+v", document.Components)
	}
	commit := api.Commits[0]
	if commit.SHA != strings.Repeat("a", 40) || commit.Title != "Fix <checkout> & preserve carts" || commit.Remarks != " Keep exact spacing " || commit.Message != "Fix checkout\n\nPreserve existing carts." || commit.CommittedAt != "2026-11-26T10:15:00+08:00" || commit.URL == "" || commit.Change == nil || *commit.Change != 17 || commit.ChangeRequest != nil {
		t.Fatalf("author commit metadata or linked legacy migration changed: %+v", commit)
	}
	if web.Commits[0].Change == nil || *web.Commits[0].Change != 17 || document.Changes[0].ChangeRequest == nil || *document.Changes[0].ChangeRequest != 256 || document.Changes[0].Incident == nil || *document.Changes[0].Incident != 128 {
		t.Fatalf("global change links or annotations were lost: %+v", document)
	}
	encoded, err := yaml.Marshal(document)
	if err != nil || strings.Contains(string(encoded), "\nauthors:") {
		t.Fatalf("reader retained a duplicate editable author list: %s error=%v", encoded, err)
	}
	roundTrip, err := ReadDocument(strings.NewReader(string(encoded)))
	if err != nil || !reflect.DeepEqual(roundTrip, document) {
		t.Fatalf("canonical repository model lost author draft data: %+v error=%v", roundTrip, err)
	}
}

func TestReadDocumentAuthorDraftKeepsOldRepositoryYAMLCompatible(t *testing.T) {
	for _, authors := range []string{"", "authors: []\n", "authors: null\n"} {
		input := "schema_version: 1\nrelease: {version: 2.2.8}\n" + authors + "components:\n  - project: team/api\n    status: changed\n    commits: [{sha: abc, author: ' Legacy Ada ', remarks: Keep old edits., change_id: null, incident: 0}]\n"
		document, err := ReadDocument(strings.NewReader(input))
		if err != nil || len(document.Components) != 1 || len(document.Components[0].Commits) != 1 {
			t.Fatalf("legacy repository YAML no longer reads: %+v error=%v", document, err)
		}
		commit := document.Components[0].Commits[0]
		if commit.Author != " Legacy Ada " || commit.Remarks != "Keep old edits." || commit.Change != nil || commit.Incident == nil || *commit.Incident != 0 {
			t.Fatalf("legacy commit edits changed: %+v", commit)
		}
	}
}

func TestReadDocumentAuthorDraftRejectsInvalidOrAmbiguousInput(t *testing.T) {
	const minimal = "schema_version: 1\nrelease: {version: 2.2.8}\n"
	const component = "components: [{project: team/api, status: changed}]\n"
	for _, tc := range []struct{ name, body, want string }{
		{"unknown repository", component + "authors: [{author: Alice, commits: [{project: other/api, sha: abc}]}]\n", "does not match a repository in components"},
		{"missing repository", component + "authors: [{author: Alice, commits: [{sha: abc}]}]\n", "authors[0].commits[0].project is required"},
		{"blank repository", component + "authors: [{author: Alice, commits: [{project: '  ', sha: abc}]}]\n", "project is required"},
		{"null commit", component + "authors: [{author: Alice, commits: [null]}]\n", "project is required"},
		{"null group", component + "authors: [null]\n", "authors[0] must be an author group"},
		{"wrong groups shape", component + "authors: {}\n", "cannot unmarshal"},
		{"duplicate repository metadata", "components: [{project: team/api, status: changed}, {project: team/api, status: changed}]\nauthors: [{author: Alice, commits: []}]\n", "authors requires unique component projects"},
		{"mixed commit locations", "components: [{project: team/api, status: changed, commits: [{sha: old}]}]\nauthors: [{author: Alice, commits: [{project: team/api, sha: new}]}]\n", "authors cannot be combined with nonempty components[].commits"},
		{"duplicate within author", component + "authors: [{author: Alice, commits: [{project: team/api, sha: abc}, {project: team/api, sha: abc}]}]\n", "duplicates commit"},
		{"duplicate across authors case insensitive", component + "authors: [{author: Alice, commits: [{project: team/api, sha: abcdef}]}, {author: Bob, commits: [{project: team/api, sha: ABCDEF}]}]\n", "duplicates commit"},
		{"mismatched author", component + "authors: [{author: Alice, commits: [{project: team/api, sha: abc, author: Bob}]}]\n", "author must match its parent author"},
		{"mismatched unknown author", component + "authors: [{author: '', commits: [{project: team/api, sha: abc, author: Alice}]}]\n", "author must match its parent author"},
		{"author whitespace differs", component + "authors: [{author: Alice, commits: [{project: team/api, sha: abc, author: ' Alice '}]}]\n", "author must match its parent author"},
		{"unknown group field", component + "authors: [{author: Alice, typo: true, commits: []}]\n", "field typo"},
		{"unknown commit field", component + "authors: [{author: Alice, commits: [{project: team/api, sha: abc, typo: true}]}]\n", "field typo"},
		{"summary cannot own author commit", component + "scan_results: [{project: team/unchanged, status: unchanged}]\nauthors: [{author: Alice, commits: [{project: team/unchanged, sha: abc}]}]\n", "does not match a repository in components"},
		{"unknown change reference", component + "authors: [{author: Alice, commits: [{project: team/api, sha: abc, change_id: 99}]}]\n", "undefined release-wide change ID 99"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ReadDocument(strings.NewReader(minimal + tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v want=%q", err, tc.want)
			}
		})
	}
}

func TestReadDocumentAuthorDraftAllowsSameCommitSHAInDifferentRepositories(t *testing.T) {
	const input = `schema_version: 1
release: {version: 2.2.8}
authors:
  - author: " Exact author text "
    commits:
      - {project: team/api, sha: abc, author: "", change_id: null}
      - {project: team/web, sha: abc, author: " Exact author text ", change_id: null}
components:
  - {project: team/api, status: changed}
  - {project: team/web, status: changed}
`
	document, err := ReadDocument(strings.NewReader(input))
	if err != nil || len(document.Components) != 2 {
		t.Fatalf("same SHA across repositories was rejected: %+v error=%v", document, err)
	}
	for _, component := range document.Components {
		if len(component.Commits) != 1 || component.Commits[0].Author != " Exact author text " || component.Commits[0].SHA != "abc" {
			t.Fatalf("author or repository identity was normalized unexpectedly: %+v", component)
		}
	}
}

func TestReadDocumentAuthorDraftValidatesAnnotationScalarsAndLegacyAlias(t *testing.T) {
	const prefix = "schema_version: 1\nrelease: {version: 2.2.8}\nchanges: [{id: 1, description: Change}]\ncomponents: [{project: team/api, status: changed}]\n"
	for _, field := range []string{"change_id", "change", "change_request", "incident"} {
		for _, scalar := range []string{"1.5", "1.0", "true", "'1'", "[]", "{}"} {
			input := prefix + fmt.Sprintf("authors: [{author: Alice, commits: [{project: team/api, sha: abc, %s: %s}]}]\n", field, scalar)
			if _, err := ReadDocument(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "authors[0].commits[0]."+field+" must be an integer or null") {
				t.Errorf("%s=%s bypassed author annotation validation: %v", field, scalar, err)
			}
		}
	}
	for _, field := range []string{"change", "change_id"} {
		input := prefix + fmt.Sprintf("authors: [{author: Alice, commits: [{project: team/api, sha: abc, %s: 1}]}]\n", field)
		document, err := ReadDocument(strings.NewReader(input))
		if err != nil || document.Components[0].Commits[0].Change == nil || *document.Components[0].Commits[0].Change != 1 {
			t.Fatalf("valid %s link was lost: %+v error=%v", field, document, err)
		}
		encoded, err := yaml.Marshal(document)
		if err != nil || !strings.Contains(string(encoded), "change_id: 1") || strings.Contains(string(encoded), "change: 1") {
			t.Fatalf("author draft did not normalize to the canonical link: %s error=%v", encoded, err)
		}
	}
	for _, entry := range []string{
		"      - {project: team/api, sha: abc, change: 1, change_id: 1}\n",
		"      - project: team/api\n        sha: abc\n        <<: {change: 1}\n        change_id: 1\n",
	} {
		input := prefix + "authors:\n  - author: Alice\n    commits:\n" + entry
		if _, err := ReadDocument(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "authors[0].commits[0] cannot contain both change and change_id") {
			t.Errorf("ambiguous author link was accepted: %v", err)
		}
	}
}

func TestReadDocumentAuthorDraftRejectsFractionalLinksThroughAliasesAndMerges(t *testing.T) {
	const prefix = "schema_version: 1\nrelease: {version: 2.2.8}\nchanges: [{id: 1, description: Change}]\ncomponents: [{project: team/api, status: changed}]\nauthors:\n  - author: Alice\n    commits:\n"
	for _, entries := range []string{
		"      - project: team/api\n        sha: abc\n        <<: {change_id: 1.5}\n",
		"      - project: team/api\n        sha: abc\n        title: &fraction 1.5\n        change_id: *fraction\n",
		"      - project: team/api\n        sha: abc\n        ? &change_key change_id\n        : null\n      - project: team/api\n        sha: def\n        ? *change_key\n        : 1.5\n",
	} {
		if _, err := ReadDocument(strings.NewReader(prefix + entries)); err == nil || !strings.Contains(err.Error(), "change_id must be an integer or null") {
			t.Errorf("fractional author link was coerced through YAML indirection: %v", err)
		}
	}
}

func TestReadDocumentAuthorValidationPointsToEditableSource(t *testing.T) {
	const prefix = `schema_version: 1
release: {version: 2.2.8}
changes: [{id: 1, description: Fix checkout, change_request: 256}]
components:
  - {project: team/web, status: changed}
  - {project: team/api, status: changed}
authors:
  - author: Alice
    commits: [{project: team/api, sha: alice}]
  - author: Bob
    commits:
      - {project: team/api, sha: bob}
      - {project: team/web, sha: web, `
	for _, tc := range []struct{ fields, want string }{
		{"change_id: 0", "authors[1].commits[1].change_id must be a positive integer or null"},
		{"change_id: 2", "authors[1].commits[1].change_id references undefined release-wide change ID 2"},
		{"change_id: 1, change_request: 999", "authors[1].commits[1].change_request conflicts with changes[0].change_request"},
	} {
		_, err := ReadDocument(strings.NewReader(prefix + tc.fields + "}\n"))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("source field=%s, error=%v, want=%q", tc.fields, err, tc.want)
		}
	}
}

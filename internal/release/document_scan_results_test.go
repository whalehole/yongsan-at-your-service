package release

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestReadDocumentCompactResultsAndReleaseMetadataRoundTrip(t *testing.T) {
	const input = `schema_version: 1
release:
  version: 2.2.8
  environment: " Production / Singapore "
  date_time: "2026-11-28T17:30:15.125+08:00"
scan:
  total: 3
  changed: 1
  unchanged: 1
  failed: 1
changes: []
components:
  - project: team/changed
    status: changed
    from_ref: 2.2.7
    to_ref: 2.2.8
    commits: [{sha: abc, title: Fix checkout, change_id: null}]
scan_results:
  - project: team/unchanged
    status: unchanged
  - project: team/unavailable
    status: failed
    error: GitLab denied access.
upgrade_notes: []
known_issues: []
`
	document, err := ReadDocument(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if document.Release.Environment != " Production / Singapore " || document.Release.DateTime != "2026-11-28T17:30:15.125+08:00" || document.Release.Date != "" || len(document.Components) != 1 || len(document.ScanResults) != 2 {
		t.Fatalf("release metadata or compact inventory changed: %+v", document)
	}
	results := document.RepositoryResults()
	if len(results) != 3 || results[0].Project != "team/changed" || len(results[0].Commits) != 1 || results[1].Status != "unchanged" || results[2].Error != "GitLab denied access." {
		t.Fatalf("combined repository view=%+v", results)
	}
	for _, result := range results[1:] {
		if result.Commits == nil || len(result.Commits) != 0 || result.FromRef != "" || result.ToRef != "" || result.FromCommit != "" || result.ToCommit != "" {
			t.Fatalf("compact result invented provenance or commits: %+v", result)
		}
	}
	encoded, err := yaml.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := ReadDocument(strings.NewReader(string(encoded)))
	if err != nil || !reflect.DeepEqual(roundTrip, document) {
		t.Fatalf("compact release document did not round trip: %+v error=%v", roundTrip, err)
	}
	componentsAt := strings.Index(string(encoded), "\ncomponents:")
	resultsAt := strings.Index(string(encoded), "\nscan_results:")
	notesAt := strings.Index(string(encoded), "\nupgrade_notes:")
	if componentsAt < 0 || resultsAt <= componentsAt || notesAt <= resultsAt || strings.Contains(string(encoded), "\n    date:") {
		t.Fatalf("compact results or metadata scaffold is misplaced: %s", encoded)
	}
}

func TestReadDocumentPreservesLegacyComponentCoverageAndDate(t *testing.T) {
	const input = `schema_version: 1
release: {version: 2.2.8, date: "2026-11-27"}
scan: {started_at: "2026-11-28T01:00:00Z"}
components:
  - {project: team/unchanged, status: unchanged, commits: []}
  - {project: team/failed, status: failed, error: Access denied., commits: []}
`
	document, err := ReadDocument(strings.NewReader(input))
	if err != nil || document.Release.Date != "2026-11-27" || document.Release.DateTime != "" || document.Release.Environment != "" || document.ScanResults == nil || len(document.ScanResults) != 0 {
		t.Fatalf("legacy release document changed: %+v error=%v", document, err)
	}
	if results := document.RepositoryResults(); len(results) != 2 || results[0].Status != "unchanged" || results[1].Status != "failed" || results[1].Error != "Access denied." {
		t.Fatalf("legacy component coverage was lost: %+v", results)
	}
	encoded, err := yaml.Marshal(document)
	if err != nil || !strings.Contains(string(encoded), "scan_results: []") || !strings.Contains(string(encoded), `date_time: ""`) || !strings.Contains(string(encoded), `environment: ""`) || !strings.Contains(string(encoded), `date: "2026-11-27"`) {
		t.Fatalf("legacy date or new blank scaffold changed: %s error=%v", encoded, err)
	}
}

func TestReadDocumentRejectsInvalidCompactResults(t *testing.T) {
	const minimal = "schema_version: 1\nrelease: {version: 2.2.8}\n"
	for _, tc := range []struct{ input, want string }{
		{"scan_results: [{}]\n", "scan_results[0].project is required"},
		{"scan_results: [null]\n", "scan_results[0].project is required"},
		{"scan_results: [{project: '  ', status: unchanged}]\n", "scan_results[0].project is required"},
		{"scan_results: [{project: team/service}]\n", "scan_results[0].status must be unchanged or failed"},
		{"scan_results: [{project: team/service, status: changed}]\n", "scan_results[0].status must be unchanged or failed"},
		{"scan_results: [{project: team/service, status: failed}, {project: team/service, status: unchanged}]\n", "duplicates repository \"team/service\" in scan_results"},
		{"components: [{project: team/service, status: changed}]\nscan_results: [{project: team/service, status: unchanged}]\n", "duplicates repository \"team/service\" in components"},
		{"components: [{project: team/service, status: failed}]\nscan_results: [{project: team/service, status: failed}]\n", "duplicates repository \"team/service\" in components"},
		{"scan_results: [{project: team/service, status: unchanged, commits: []}]\n", "field commits"},
		{"scan_results: [{project: team/service, status: failed, from_commit: abc}]\n", "field from_commit"},
		{"scan_results: {}\n", "cannot unmarshal"},
	} {
		if _, err := ReadDocument(strings.NewReader(minimal + tc.input)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("input=%q error=%v want=%q", tc.input, err, tc.want)
		}
	}
	for _, suffix := range []string{"", "scan_results: null\n", "scan_results: []\n"} {
		document, err := ReadDocument(strings.NewReader(minimal + suffix))
		if err != nil || document.ScanResults == nil || len(document.ScanResults) != 0 {
			t.Fatalf("empty compact result scaffold changed: %+v error=%v", document, err)
		}
	}
}

func TestValidateMetadataRequiresRFC3339TimezoneAndKeepsExactText(t *testing.T) {
	for _, value := range []string{"", "2026-11-28T17:30:15Z", "2026-11-28T17:30:15+08:00", "2026-11-28T17:30:15.123456789-05:30"} {
		metadata := Metadata{Environment: " Unrestricted environment text <production> ", DateTime: value, Date: "legacy date stays untouched"}
		if err := ValidateMetadata(metadata); err != nil {
			t.Errorf("valid metadata %+v was rejected: %v", metadata, err)
		}
	}
	for _, value := range []string{"2026-11-28", "2026-11-28T17:30:15", "2026-11-28 17:30:15+08:00", "2026-02-30T17:30:15Z", "2026-11-28T17:30:15+0800", "2026-11-28T17:30:15+24:00", "2026-11-28T17:30:15+08:60", "2026-11-28T7:30:15Z", "   "} {
		if err := ValidateMetadata(Metadata{DateTime: value}); err == nil || !strings.Contains(err.Error(), "release.date_time") || !strings.Contains(err.Error(), "timezone") {
			t.Errorf("invalid release date_time %q was accepted or misdiagnosed: %v", value, err)
		}
		input := "schema_version: 1\nrelease: {version: 2.2.8, date_time: '" + value + "'}\n"
		if _, err := ReadDocument(strings.NewReader(input)); err == nil {
			t.Errorf("reader accepted invalid date_time %q", value)
		}
	}
}

func TestRepositoryResultsAndNormalizationDoNotMutateInput(t *testing.T) {
	document := Document{
		Components: []Component{{Project: "team/changed", Status: "changed", Commits: []Commit{{SHA: "abc", Title: "Keep original"}}}},
		ScanResults: []RepositoryScanResult{
			{Project: "team/unchanged", Status: "unchanged"},
			{Project: "team/failed", Status: "failed", Error: "Keep failure"},
		},
	}
	before, _ := json.Marshal(document)
	results := document.RepositoryResults()
	results[0].Commits[0].Title = "Edit returned view"
	results[1].Project = "Edit returned summary"
	normalized, err := NormalizeChanges(document)
	if err != nil {
		t.Fatal(err)
	}
	normalized.ScanResults[1].Error = "Edit normalized copy"
	after, _ := json.Marshal(document)
	if string(after) != string(before) {
		t.Fatalf("repository view or normalization mutated input: before=%s after=%s", before, after)
	}
	if results := (Document{}).RepositoryResults(); results == nil || len(results) != 0 {
		t.Fatalf("empty document produced a missing or nonempty repository view: %+v", results)
	}
	for _, invalid := range []Document{
		{Release: Metadata{DateTime: "missing timezone"}},
		{ScanResults: []RepositoryScanResult{{Project: "team/service", Status: "changed"}}},
	} {
		if _, err := NormalizeChanges(invalid); err == nil {
			t.Fatalf("programmatic rendering input skipped metadata or summary validation: %+v", invalid)
		}
	}
}

package release

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func documentChangeID(id int64) *int64 { return &id }

func TestReadDocumentReleaseWideChangesSpanRepositoriesAndRoundTrip(t *testing.T) {
	const input = `schema_version: 1
release: {version: 2.2.8}
changes:
  - id: 17
    description: " Restore checkout across services \n"
    breaking: true
  - id: 31
    description: Improve monitoring.
    breaking: false
components:
  - project: team/api
    status: changed
    commits:
      - sha: api-fix
        title: Fix API
        change: 17
        change_request: 0
      - sha: unassigned
        change: null
  - project: team/web
    status: changed
    commits:
      - sha: web-fix
        title: Fix checkout UI
        change: 17
      - sha: web-monitoring
        change: 31
upgrade_notes: []
known_issues: []
`
	document, err := ReadDocument(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{{ID: 17, Description: " Restore checkout across services \n", Breaking: true, ChangeRequest: documentChangeID(0)}, {ID: 31, Description: "Improve monitoring."}}
	if !reflect.DeepEqual(document.Changes, want) {
		t.Fatalf("release-wide changes changed: %+v", document.Changes)
	}
	if *document.Components[0].Commits[0].Change != 17 || document.Components[0].Commits[1].Change != nil || *document.Components[1].Commits[0].Change != 17 || *document.Components[1].Commits[1].Change != 31 || document.Components[0].Commits[0].ChangeRequest != nil {
		t.Fatalf("cross-repository change associations changed: %+v", document.Components)
	}
	encoded, err := yaml.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := ReadDocument(strings.NewReader(string(encoded)))
	if err != nil || !reflect.DeepEqual(roundTrip, document) {
		t.Fatalf("release-wide change round trip changed the document: %+v error=%v", roundTrip, err)
	}
	commitJSON, err := json.Marshal(document.Components[0].Commits)
	if err != nil || !strings.Contains(string(commitJSON), `"change_id":17`) || !strings.Contains(string(commitJSON), `"change_id":null`) || strings.Contains(string(commitJSON), `"change":`) || strings.Contains(string(commitJSON), `"change_request":`) {
		t.Fatalf("change annotations lost their JSON schema: %s error=%v", commitJSON, err)
	}
	changeJSON, err := json.Marshal(document.Changes[0])
	if err != nil || string(changeJSON) != `{"id":17,"description":" Restore checkout across services \n","breaking":true,"breaking_notes":"","change_request":0,"incident":null}` {
		t.Fatalf("change definition lost its JSON schema: %s error=%v", changeJSON, err)
	}
}

func TestReadDocumentOldSchemaAndEmptyDraftChanges(t *testing.T) {
	for _, changes := range []string{"", "changes: []\n", "changes: null\n"} {
		input := "schema_version: 1\nrelease: {version: 2.2.8}\n" + changes + "components: [{project: team/service, status: changed, commits: [{sha: abc, remarks: Keep the old notes.}]}]\n"
		document, err := ReadDocument(strings.NewReader(input))
		if err != nil || document.Changes == nil || len(document.Changes) != 0 || document.Components[0].Commits[0].Change != nil {
			t.Fatalf("old release YAML is incompatible: %+v error=%v", document, err)
		}
		encoded, err := yaml.Marshal(document)
		if err != nil || !strings.Contains(string(encoded), "changes: []") || !strings.Contains(string(encoded), "change_id: null") || strings.Contains(string(encoded), "change: null") {
			t.Fatalf("empty draft scaffolding is missing: %s error=%v", encoded, err)
		}
	}
	draft := Document{SchemaVersion: 1, Release: Metadata{Version: "2.2.8"}}
	encoded, err := yaml.Marshal(draft)
	if err != nil || !strings.Contains(string(encoded), "changes: []") {
		t.Fatalf("uninitialized empty draft does not expose release-wide changes: %s error=%v", encoded, err)
	}
}

func TestValidateChangesRejectsInvalidDefinitionsAndGlobalReferences(t *testing.T) {
	valid := func() Document {
		return Document{
			Changes: []Change{{ID: 7, Description: "Improve checkout"}},
			Components: []Component{
				{Project: "team/api", Commits: []Commit{{Change: documentChangeID(7)}}},
				{Project: "team/web", Commits: []Commit{{Change: documentChangeID(7)}, {}}},
			},
		}
	}
	if err := ValidateChanges(valid()); err != nil {
		t.Fatalf("one change cannot span repositories: %v", err)
	}
	if err := ValidateChanges(Document{}); err != nil {
		t.Fatalf("legacy document without changes was rejected: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*Document)
		want   string
	}{
		{"zero ID", func(d *Document) { d.Changes[0].ID = 0 }, "changes[0].id must be a positive integer"},
		{"negative ID", func(d *Document) { d.Changes[0].ID = -1 }, "changes[0].id must be a positive integer"},
		{"blank description", func(d *Document) { d.Changes[0].Description = " \n\t" }, "changes[0].description is required"},
		{"duplicate global ID", func(d *Document) { d.Changes = append(d.Changes, Change{ID: 7, Description: "Another change"}) }, "changes[1].id duplicates release-wide change ID 7"},
		{"zero reference", func(d *Document) { d.Components[1].Commits[0].Change = documentChangeID(0) }, "components[1].commits[0].change_id must be a positive integer or null"},
		{"negative reference", func(d *Document) { d.Components[1].Commits[0].Change = documentChangeID(-1) }, "components[1].commits[0].change_id must be a positive integer or null"},
		{"unknown reference", func(d *Document) { d.Components[1].Commits[0].Change = documentChangeID(8) }, "components[1].commits[0].change_id references undefined release-wide change ID 8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := valid()
			tc.mutate(&document)
			if err := ValidateChanges(document); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v want=%q", err, tc.want)
			}
		})
	}
}

func TestReadDocumentChangesEnforcesIDsDescriptionsAndReferences(t *testing.T) {
	const minimal = "schema_version: 1\nrelease: {version: 2.2.8}\n"
	for _, tc := range []struct{ body, want string }{
		{"changes: [{id: 0, description: Change}]\n", "changes[0].id must be a positive integer"},
		{"changes: [{id: -1, description: Change}]\n", "changes[0].id must be a positive integer"},
		{"changes: [{description: Change}]\n", "changes[0].id must be a positive integer"},
		{"changes: [{id: 1, description: '   '}]\n", "changes[0].description is required"},
		{"changes: [{id: 1, description: First}, {id: 1, description: Second}]\n", "duplicates release-wide change ID 1"},
		{"components: [{project: team/service, status: changed, commits: [{change: 1}]}]\n", "references undefined release-wide change ID 1"},
		{"components: [{project: team/service, status: changed, commits: [{change: 0}]}]\n", "change_id must be a positive integer or null"},
		{"components: [{project: team/service, status: changed, changes: []}]\n", "field changes"},
		{"changes: [{id: 1, description: Change, typo: true}]\n", "field typo"},
	} {
		if _, err := ReadDocument(strings.NewReader(minimal + tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("body=%q error=%v want=%q", tc.body, err, tc.want)
		}
	}
}

func TestReadDocumentChangeIDsAndReferencesRejectScalarCoercion(t *testing.T) {
	for _, scalar := range []string{"1.5", "1.0", "1e0", "true", "'1'", "[]", "{}", "null"} {
		input := "schema_version: 1\nrelease: {version: 2.2.8}\nchanges: [{id: " + scalar + ", description: Change}]\n"
		if _, err := ReadDocument(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "changes[0].id must be an integer") {
			t.Errorf("change ID %s was coerced: %v", scalar, err)
		}
		if scalar == "null" {
			continue
		}
		for _, field := range []string{"change", "change_id"} {
			input = "schema_version: 1\nrelease: {version: 2.2.8}\nchanges: [{id: 1, description: Change}]\ncomponents: [{project: team/service, status: changed, commits: [{" + field + ": " + scalar + "}]}]\n"
			if _, err := ReadDocument(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "components[0].commits[0]."+field+" must be an integer or null") {
				t.Errorf("commit %s reference %s was coerced: %v", field, scalar, err)
			}
		}
	}
	for _, scalar := range []string{"1", "1.0", "'true'", "yes", "on", "null", "[]", "{}"} {
		input := "schema_version: 1\nrelease: {version: 2.2.8}\nchanges: [{id: 1, description: Change, breaking: " + scalar + "}]\n"
		if _, err := ReadDocument(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "changes[0].breaking must be a boolean") {
			t.Errorf("breaking flag %s was coerced: %v", scalar, err)
		}
	}
	input := "schema_version: 1\nrelease: {version: 2.2.8, id: 1.5}\n"
	if _, err := ReadDocument(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "field id") {
		t.Fatalf("change ID validation escaped its schema path: %v", err)
	}
}

func TestNormalizeChangesMigratesLinkedLegacyEventsWithoutMutatingInput(t *testing.T) {
	document := Document{
		Changes: []Change{{ID: 1, Description: "Improve checkout", Breaking: true}},
		Components: []Component{
			{Project: "team/api", Commits: []Commit{{Change: documentChangeID(1), ChangeRequest: documentChangeID(0), Incident: documentChangeID(17)}}},
			{Project: "team/web", Commits: []Commit{
				{Change: documentChangeID(1), ChangeRequest: documentChangeID(0), Incident: documentChangeID(17)},
				{ChangeRequest: documentChangeID(999), Incident: documentChangeID(0)},
			}},
		},
	}
	before, _ := json.Marshal(document)
	normalized, err := NormalizeChanges(document)
	if err != nil {
		t.Fatal(err)
	}
	change := normalized.Changes[0]
	if change.ChangeRequest == nil || *change.ChangeRequest != 0 || change.Incident == nil || *change.Incident != 17 || change.BreakingNotes != "" {
		t.Fatalf("legacy events were not moved to the global change: %+v", change)
	}
	for _, commit := range []Commit{normalized.Components[0].Commits[0], normalized.Components[1].Commits[0]} {
		if commit.ChangeRequest != nil || commit.Incident != nil || commit.Change == nil || *commit.Change != 1 {
			t.Fatalf("linked commit kept duplicate event annotations or lost its reference: %+v", commit)
		}
	}
	unlinked := normalized.Components[1].Commits[1]
	if unlinked.Change != nil || unlinked.ChangeRequest == nil || *unlinked.ChangeRequest != 999 || unlinked.Incident == nil || *unlinked.Incident != 0 {
		t.Fatalf("unlinked legacy events were lost: %+v", unlinked)
	}
	after, _ := json.Marshal(document)
	if string(after) != string(before) {
		t.Fatalf("normalization mutated its input: before=%s after=%s", before, after)
	}
	again, err := NormalizeChanges(normalized)
	if err != nil || !reflect.DeepEqual(again, normalized) {
		t.Fatalf("normalization is not stable: %+v error=%v", again, err)
	}
}

func TestNormalizeChangesRejectsConflictingLegacyEventsWithoutMutatingInput(t *testing.T) {
	for _, event := range []string{"change_request", "incident"} {
		for _, existing := range []bool{false, true} {
			document := Document{Changes: []Change{{ID: 1, Description: "Change"}}, Components: []Component{{Project: "team/service", Commits: []Commit{{Change: documentChangeID(1)}, {Change: documentChangeID(1)}}}}}
			first, second, change := &document.Components[0].Commits[0], &document.Components[0].Commits[1], &document.Changes[0]
			if event == "change_request" {
				first.ChangeRequest, second.ChangeRequest = documentChangeID(7), documentChangeID(8)
				if existing {
					change.ChangeRequest = documentChangeID(9)
				}
			} else {
				first.Incident, second.Incident = documentChangeID(7), documentChangeID(8)
				if existing {
					change.Incident = documentChangeID(9)
				}
			}
			before, _ := json.Marshal(document)
			_, err := NormalizeChanges(document)
			if err == nil || !strings.Contains(err.Error(), event+" conflicts with changes[0]."+event) || !strings.Contains(err.Error(), "change ID 1") {
				t.Fatalf("conflicting %s events were lost: %v", event, err)
			}
			after, _ := json.Marshal(document)
			if string(after) != string(before) {
				t.Fatalf("failed migration mutated input: before=%s after=%s", before, after)
			}
		}
	}
}

func TestReadDocumentCanonicalChangeMetadataAndLegacyMigration(t *testing.T) {
	const input = `schema_version: 1
release: {version: 2.2.8}
changes:
  - id: 1
    description: Improve checkout
    breaking: true
    breaking_notes: "Run the migration before restarting <API>.\n"
    change_request: 0
    incident: null
components:
  - project: team/api
    status: changed
    commits: [{sha: api, change_id: 1, change_request: 0, incident: 17}]
  - project: team/web
    status: changed
    commits: [{sha: web, change: 1, incident: 17}]
upgrade_notes: []
known_issues: []
`
	document, err := ReadDocument(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	change := document.Changes[0]
	if change.BreakingNotes != "Run the migration before restarting <API>.\n" || change.ChangeRequest == nil || *change.ChangeRequest != 0 || change.Incident == nil || *change.Incident != 17 {
		t.Fatalf("canonical metadata or legacy migration changed: %+v", change)
	}
	for _, component := range document.Components {
		commit := component.Commits[0]
		if commit.Change == nil || *commit.Change != 1 || commit.ChangeRequest != nil || commit.Incident != nil {
			t.Fatalf("linked legacy metadata was not normalized: %+v", commit)
		}
	}
	encoded, err := yaml.Marshal(document)
	if err != nil || strings.Contains(string(encoded), "        change:") || strings.Count(string(encoded), "change_id: 1") != 2 {
		t.Fatalf("canonical YAML contains old association aliases: %s error=%v", encoded, err)
	}
	roundTrip, err := ReadDocument(strings.NewReader(string(encoded)))
	if err != nil || !reflect.DeepEqual(roundTrip, document) {
		t.Fatalf("canonical migrated document changed on round trip: %+v error=%v YAML=%s", roundTrip, err, encoded)
	}
	leadingNotes := strings.Replace(input, `breaking_notes: "Run`, `breaking_notes: " Run`, 1)
	withLeadingSpace, err := ReadDocument(strings.NewReader(leadingNotes))
	if err != nil || withLeadingSpace.Changes[0].BreakingNotes != " Run the migration before restarting <API>.\n" {
		t.Fatalf("reader changed exact breaking-notes whitespace: %+v error=%v", withLeadingSpace, err)
	}
	conflicting := strings.Replace(input, "change_request: 0, incident: 17", "change_request: 2, incident: 17", 1)
	if _, err := ReadDocument(strings.NewReader(conflicting)); err == nil || !strings.Contains(err.Error(), "change_request conflicts") {
		t.Fatalf("reader accepted conflicting migrated IDs: %v", err)
	}
}

func TestReadDocumentRejectsAmbiguousLegacyAndCanonicalChangeKeys(t *testing.T) {
	const prefix = "schema_version: 1\nrelease: {version: 2.2.8}\nchanges: [{id: 1, description: Change}]\ncomponents:\n  - project: team/service\n    status: changed\n    commits:\n"
	for _, commits := range []string{
		"      - {change: 1, change_id: 1}\n",
		"      - {change: null, change_id: null}\n",
		"      - <<: {change: 1}\n        change_id: 1\n",
		"      - <<: [{change: 1}, {change_id: 1}]\n",
		"      - ? &canonical_key change_id\n        : null\n      - change: 1\n        ? *canonical_key\n        : 1\n",
	} {
		if _, err := ReadDocument(strings.NewReader(prefix + commits)); err == nil || !strings.Contains(err.Error(), "cannot contain both change and change_id") {
			t.Errorf("ambiguous association keys were accepted: %v", err)
		}
	}
}

func TestReadDocumentChangeEventIDsRequireIntegerOrNull(t *testing.T) {
	for _, field := range []string{"change_request", "incident"} {
		for _, value := range []string{"1.5", "1.0", "true", "'17'", "[]", "{}"} {
			input := "schema_version: 1\nrelease: {version: 2.2.8}\nchanges: [{id: 1, description: Change, " + field + ": " + value + "}]\n"
			if _, err := ReadDocument(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "changes[0]."+field+" must be an integer or null") {
				t.Errorf("%s=%s was coerced: %v", field, value, err)
			}
		}
	}
}

func TestReadDocumentRejectsCoercedChangeScalarsThroughAliasesAndMerges(t *testing.T) {
	const minimal = "schema_version: 1\nrelease: {version: 2.2.8}\n"
	for _, body := range []string{
		"changes:\n  - <<: {id: 1.5}\n    description: Change\n",
		"changes:\n  - <<: [{id: 1.5}, {description: Change}]\n",
		"changes:\n  - id: 1\n    description: &not_bool 'true'\n    breaking: *not_bool\n",
		"changes: [{id: 1, description: Change}]\ncomponents:\n  - project: team/service\n    status: changed\n    commits:\n      - <<: {change: 1.5}\n",
		"changes: [{id: 1, description: Change}]\ncomponents:\n  - project: team/service\n    status: changed\n    commits:\n      - title: &fraction 1.5\n        change: *fraction\n",
	} {
		if _, err := ReadDocument(strings.NewReader(minimal + body)); err == nil || !strings.Contains(err.Error(), "must be") {
			t.Errorf("change scalar was coerced through an alias or merge: %v", err)
		}
	}
}

func TestReadDocumentChangeScalarValidationResolvesAliasedMappingKeys(t *testing.T) {
	const minimal = "schema_version: 1\nrelease: {version: 2.2.8}\n"
	for _, tc := range []struct{ body, want string }{
		{
			"changes:\n  - ? &id_key id\n    : 1\n    description: First\n  - ? *id_key\n    : 2.5\n    description: Second\n",
			"changes[1].id must be an integer",
		},
		{
			"changes: [{id: 1, description: Change}]\ncomponents:\n  - project: team/service\n    status: changed\n    commits:\n      - ? &change_key change\n        : null\n      - ? *change_key\n        : 1.5\n",
			"components[0].commits[1].change must be an integer or null",
		},
		{
			"changes:\n  - id: 1\n    description: First\n    ? &breaking_key breaking\n    : false\n  - id: 2\n    description: Second\n    ? *breaking_key\n    : yes\n",
			"changes[1].breaking must be a boolean",
		},
	} {
		if _, err := ReadDocument(strings.NewReader(minimal + tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("aliased key bypassed scalar validation: error=%v want=%q", err, tc.want)
		}
	}
	const valid = "changes:\n  - ? &id_key id\n    : 1\n    description: First\n  - ? *id_key\n    : 2\n    description: Second\n"
	document, err := ReadDocument(strings.NewReader(minimal + valid))
	if err != nil || len(document.Changes) != 2 || document.Changes[1].ID != 2 {
		t.Fatalf("valid aliased keys were rejected: %+v error=%v", document, err)
	}
}

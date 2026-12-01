package cli

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestResultsByOutcomeKeepsStableTiesAndAllMetadata(t *testing.T) {
	input := []result{
		{Project: "skip-one", Status: "skipped", ImageID: "existing-image", BuildStatus: "skipped", SaveStatus: "saved", Archive: "/images/existing.tar"},
		{Project: "fail-one", Status: "failed", Error: "save failed", BuildStatus: "built", SaveStatus: "failed", Commit: testSHA},
		{Project: "plan-one", Status: "planned", Reference: "main"},
		{Project: "success-one", Status: "built", Image: "one:v1", CommitTitle: "First build", BatchID: "batch-id"},
		{Project: "success-two", Status: "created", Tag: "v1", Message: "Created"},
		{Project: "fail-two", Status: "failed", Commit: testSHA, AccompanyingTagsStatus: "failed", AccompanyingTagsError: "incomplete"},
		{Project: "success-three", Status: "deleted", Image: "three:v1"},
		{Project: "unknown", Status: "unknown", Error: "unrecognized result"},
		{Project: "skip-two", Status: "skipped", Tag: "absent"},
		{Project: "plan-two", Status: "planned", Image: "future:v1"},
		{Project: "success-four", Status: "found", AccompanyingTags: []string{"v1", "deployment"}},
	}
	before, _ := json.Marshal(input)
	ordered := resultsByOutcome(input)
	wantIndices := []int{3, 4, 6, 10, 1, 5, 7, 0, 8, 2, 9}
	for i, original := range wantIndices {
		if !reflect.DeepEqual(ordered[i], input[original]) {
			t.Errorf("position %d lost stable outcome order or metadata: got=%+v want=%+v", i, ordered[i], input[original])
		}
	}
	after, _ := json.Marshal(input)
	if !bytes.Equal(before, after) {
		t.Fatal("sorting presentation changed the original results")
	}
	ordered[0].Status = "modified"
	if input[3].Status != "built" {
		t.Fatal("sorted results share the caller's backing slice")
	}
	if resultsByOutcome(nil) != nil {
		t.Fatal("nil results changed shape")
	}
	if empty := resultsByOutcome([]result{}); empty == nil || len(empty) != 0 {
		t.Fatal("empty result array changed shape")
	}
}

func TestRepositoryResultsPresentMatchedThenFailuresThenAbsentWithoutMutation(t *testing.T) {
	input := []result{
		{Project: "team/absent-one", Operation: "repo-list", Status: "skipped", Tag: "v1"},
		{Project: "team/incomplete-one", Operation: "repo-list", Status: "failed", Tag: "v1", Commit: testSHA, CommitTitle: "Confirmed commit", AccompanyingTagsStatus: "failed", AccompanyingTagsError: "listing interrupted"},
		{Project: "team/matched-one", Operation: "repo-list", Status: "found", Tag: "v1", Commit: testSHA, CommitTitle: "Matched commit", AccompanyingTagsStatus: "complete", AccompanyingTags: []string{"deployment"}},
		{Project: "team/failed-two", Operation: "repo-list", Status: "failed", Tag: "v1", Error: "access denied"},
		{Project: "team/absent-two", Operation: "repo-list", Status: "skipped", Tag: "v1"},
		{Project: "team/matched-two", Operation: "repo-list", Status: "found", Tag: "v1", Commit: testSHA},
	}
	want := []string{"team/matched-one", "team/matched-two", "team/incomplete-one", "team/failed-two", "team/absent-one", "team/absent-two"}
	before, _ := json.Marshal(input)
	var text, encoded, html bytes.Buffer
	if err := writeResults(&text, "text", input); err != nil {
		t.Fatal(err)
	}
	if err := writeResults(&encoded, "json", input); err != nil {
		t.Fatal(err)
	}
	var decoded []result
	if err := json.Unmarshal(encoded.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	for i, project := range want {
		if decoded[i].Project != project {
			t.Errorf("JSON position %d=%q, want %q", i, decoded[i].Project, project)
		}
	}
	report := exampleBatchReport()
	report.Operation, report.Results = "repo-list", input
	if err := renderBatchReport(&html, report); err != nil {
		t.Fatal(err)
	}
	for format, output := range map[string]string{"terminal": text.String(), "report": html.String()} {
		position := -1
		for _, project := range want {
			index := strings.Index(output, project)
			if index <= position {
				t.Fatalf("%s output is not grouped by outcome at %s: %s", format, project, output)
			}
			position = index
		}
	}
	for _, value := range []string{"Confirmed commit", "Matched commit", "deployment", "access denied"} {
		if !strings.Contains(text.String(), value) || !strings.Contains(html.String(), value) {
			t.Errorf("sorting lost row metadata %q", value)
		}
	}
	after, _ := json.Marshal(input)
	if !bytes.Equal(before, after) {
		t.Fatal("formatting mutated the caller's source results")
	}
}

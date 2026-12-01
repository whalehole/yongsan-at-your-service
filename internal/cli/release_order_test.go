package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yongsan/yongsan-at-your-service/internal/release"
	"go.yaml.in/yaml/v3"
)

func TestWriteReleaseResultsSortsPresentationStablyAndPreservesMetadata(t *testing.T) {
	statuses := []string{"unchanged", "failed", "changed", "unknown", "planned", "changed", "failed", "unchanged", "planned"}
	components := make([]release.Component, len(statuses))
	for i, status := range statuses {
		components[i] = release.Component{
			Project: fmt.Sprintf("team/repository-%d", i), Status: status,
			FromRef: fmt.Sprintf("from-%d", i), ToRef: fmt.Sprintf("to-%d", i), FromCommit: fmt.Sprintf("old-sha-%d", i), ToCommit: fmt.Sprintf("new-sha-%d", i),
			ToKind: "tag", Error: fmt.Sprintf("diagnostic-%d", i), Duration: fmt.Sprintf("%ds", i),
			Commits: []release.Commit{{SHA: fmt.Sprintf("first-%d", i), Title: "Keep source commit order", Author: "Author"}, {SHA: fmt.Sprintf("second-%d", i), Remarks: "Keep edited remarks"}},
		}
	}
	before, _ := json.Marshal(components)
	document := release.Document{SchemaVersion: 1, Release: release.Metadata{Version: "2.2.8"}, Components: components}
	beforeNode, err := releaseReviewYAML(document)
	if err != nil {
		t.Fatal(err)
	}
	beforeYAML, err := yaml.Marshal(beforeNode)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]release.Component, 0, len(components))
	for _, i := range []int{2, 5, 1, 3, 6, 0, 7, 4, 8} {
		want = append(want, components[i])
	}
	for _, format := range []string{"json", "text"} {
		var output bytes.Buffer
		if err := writeReleaseResults(&output, format, components); err != nil {
			t.Fatal(err)
		}
		if format == "json" {
			var actual []release.Component
			if err := json.Unmarshal(output.Bytes(), &actual); err != nil || !reflect.DeepEqual(actual, want) {
				t.Fatalf("JSON priority, stability, or provenance changed: %+v error=%v", actual, err)
			}
		} else {
			last := -1
			for _, component := range want {
				position := strings.Index(output.String(), component.Project)
				if position <= last {
					t.Fatalf("text rows are not in stable priority order: %s", output.String())
				}
				last = position
			}
		}
		after, _ := json.Marshal(components)
		if !bytes.Equal(before, after) {
			t.Fatalf("%s presentation reordered or modified source scan results", format)
		}
	}
	afterNode, err := releaseReviewYAML(document)
	if err != nil {
		t.Fatal(err)
	}
	afterYAML, err := yaml.Marshal(afterNode)
	if err != nil || !bytes.Equal(beforeYAML, afterYAML) {
		t.Fatalf("presentation sorting changed the draft review YAML: error=%v\nbefore=%s\nafter=%s", err, beforeYAML, afterYAML)
	}
}

func TestWriteReleaseResultsPreservesNilAndEmptyJSONShapes(t *testing.T) {
	for _, tc := range []struct {
		components []release.Component
		want       string
	}{
		{nil, "null\n"},
		{[]release.Component{}, "[]\n"},
	} {
		var output bytes.Buffer
		if err := writeReleaseResults(&output, "json", tc.components); err != nil || output.String() != tc.want {
			t.Fatalf("empty scan JSON shape changed: got=%q want=%q error=%v", output.String(), tc.want, err)
		}
	}
}

func TestReleaseRenderMultiResultsPrioritizeSuccessWithoutChangingExecutionOrInputs(t *testing.T) {
	for _, format := range []string{"json", "text"} {
		t.Run(format, func(t *testing.T) {
			workingDirectory(t)
			for _, name := range []string{"z-success.yaml", "a-success.yaml"} {
				writeRenderFixture(t, name)
			}
			const invalid = "invalid: [\n"
			if err := os.WriteFile("a-invalid.yaml", []byte(invalid), 0600); err != nil {
				t.Fatal(err)
			}
			out, logs, err := executeTest([]string{"release", "render", "--input", "z-missing.yaml", "--input", "z-success.yaml", "--input", "a-invalid.yaml", "--input", "a-success.yaml", "--output-dir", "published", "--group-by", "author", "--format", format}, "", false)
			if ExitCode(err) != 1 {
				t.Fatalf("mixed render results lost their failure status: %v", err)
			}
			wantNames := []string{"z-success.yaml", "a-success.yaml", "z-missing.yaml", "a-invalid.yaml"}
			if format == "json" {
				results := batchRenderResults(t, out)
				if len(results) != len(wantNames) {
					t.Fatalf("lost render outcomes: %s", out)
				}
				for i, result := range results {
					if filepath.Base(result.Input) != wantNames[i] || result.GroupBy != "author" || filepath.Base(result.Output) != strings.TrimSuffix(wantNames[i], ".yaml")+".html" {
						t.Errorf("result metadata moved to another input: %+v", result)
					}
					if i < 2 && (result.Status != "rendered" || result.Commits != 3 || result.Repositories != 4 || result.Error != "") {
						t.Errorf("successful result lost metadata: %+v", result)
					}
					if i >= 2 && (result.Status != "failed" || result.Error == "") {
						t.Errorf("failure result was omitted: %+v", result)
					}
				}
			} else {
				last := -1
				for _, name := range wantNames {
					position := strings.Index(out, name)
					if position <= last {
						t.Fatalf("text render outcomes lost stable priority order: %s", out)
					}
					last = position
				}
			}
			if first, second := strings.Index(logs, "z-success.html"), strings.Index(logs, "a-success.html"); first < 0 || second <= first {
				t.Fatalf("final result sorting changed render execution order: %s", logs)
			}
			for name, expected := range map[string]string{"z-success.yaml": renderYAMLFixture, "a-success.yaml": renderYAMLFixture, "a-invalid.yaml": invalid} {
				data, err := os.ReadFile(name)
				if err != nil || string(data) != expected {
					t.Fatalf("render presentation modified input %q: error=%v", name, err)
				}
			}
		})
	}
}

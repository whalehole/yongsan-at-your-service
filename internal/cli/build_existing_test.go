package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const buildExistingImageID = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func setupBuildExistingCLI(t *testing.T, references ...string) *saveCLIEnvironment {
	t.Helper()
	fixture := setupSaveCLI(t)
	var inventory strings.Builder
	for _, reference := range references {
		colon := strings.LastIndexByte(reference, ':')
		if colon < 0 {
			t.Fatalf("test image lacks a tag: %s", reference)
		}
		entry := map[string]string{"Repository": reference[:colon], "Tag": reference[colon+1:], "ID": buildExistingImageID}
		data, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		inventory.Write(data)
		inventory.WriteByte('\n')
	}
	const script = `#!/bin/sh
printf '%s\n' "$*" >> "$YAS_SAVE_TEST_LOG"
if [ "$1" = image ] && [ "$2" = ls ]; then
  if [ "$YAS_BUILD_EXISTING_LOOKUP_FAIL" = 1 ]; then printf 'Cannot connect to Docker daemon\n' >&2; exit 7; fi
  printf '%s' "$YAS_BUILD_EXISTING_INVENTORY"
  exit 0
fi
if [ "$1" = build ]; then
  if [ "$YAS_SAVE_TEST_BUILD_FAIL" = 1 ]; then exit 9; fi
  exit 0
fi
if [ "$1" = image ] && [ "$2" = save ]; then
  printf 'fake reused or built image archive\n' > "$4"
  if [ "$5" = "$YAS_SAVE_TEST_FAIL_IMAGE" ]; then exit 8; fi
  exit 0
fi
printf 'Unexpected Docker command\n' >&2
exit 90
`
	if err := os.WriteFile(filepath.Join(fixture.directory, "docker"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YAS_BUILD_EXISTING_INVENTORY", inventory.String())
	t.Setenv("YAS_BUILD_EXISTING_LOOKUP_FAIL", "")
	return fixture
}

func buildExistingCommands(t *testing.T, fixture *saveCLIEnvironment) []string {
	t.Helper()
	data, err := os.ReadFile(fixture.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestBuildExistingImageOverwriteDefaultsAndExplicitChoices(t *testing.T) {
	for _, tc := range []struct {
		name   string
		flags  []string
		reused bool
	}{
		{name: "default overwrites without inspecting"},
		{name: "explicit overwrite without inspecting", flags: []string{"--overwrite-images=true"}},
		{name: "explicit reuse", flags: []string{"--overwrite-images=false"}, reused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := setupBuildExistingCLI(t, "service:test")
			args := append([]string{"build", "one", "--project", "group/service", "--tag", "v1", "--image", "service:test", "--format", "json", "--no-progress"}, tc.flags...)
			output, logs, err := executeTest(args, "", false)
			if err != nil {
				t.Fatalf("build option failed: %v\n%s", err, logs)
			}
			results := decodeSaveResults(t, output)
			if len(results) != 1 || results[0].Commit != testSHA || results[0].Image != "service:test" {
				t.Fatalf("source resolution or exact image target was lost: %s", output)
			}
			r := results[0]
			commands := buildExistingCommands(t, fixture)
			if tc.reused {
				if r.Status != "skipped" || r.BuildStatus != "skipped" || r.ImageID != buildExistingImageID || fixture.archiveRequests.Load() != 0 || fixture.requests.Load() != 1 || len(commands) != 1 || !strings.HasPrefix(commands[0], "image ls ") || !strings.Contains(commands[0], "reference=service:test") {
					t.Fatalf("existing image was rebuilt, source was not resolved, or wrong image reused: result=%+v commands=%v archives=%d requests=%d", r, commands, fixture.archiveRequests.Load(), fixture.requests.Load())
				}
			} else if r.Status != "built" || r.BuildStatus != "built" || fixture.archiveRequests.Load() != 1 || len(commands) != 1 || !strings.HasPrefix(commands[0], "build ") {
				t.Fatalf("overwrite mode inspected/reused instead of building: result=%+v commands=%v archives=%d", r, commands, fixture.archiveRequests.Load())
			}
		})
	}
}

func TestBuildBatchReusesOnlyExistingExactReferencesAndReportsResume(t *testing.T) {
	fixture := setupBuildExistingCLI(t, "a:v1", "other/team/b:v1", "b:older")
	output, _, err := executeTest([]string{"build", "batch", "--tag", "v1", "--overwrite-images=false", "--concurrency", "1", "--report", "resume.html", "--format", "json", "--no-progress"}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	results := decodeSaveResults(t, output)
	if len(results) != 2 || results[0].Project != "group/b" || results[0].Image != "b:v1" || results[0].Status != "built" || results[0].BuildStatus != "built" || results[1].Project != "group/a" || results[1].Image != "a:v1" || results[1].Status != "skipped" || results[1].BuildStatus != "skipped" || results[1].ImageID != buildExistingImageID {
		t.Fatalf("mixed batch did not resume correctly: %s", output)
	}
	if fixture.archiveRequests.Load() != 1 {
		t.Fatalf("reused source was downloaded or missing image source was skipped: %d archives", fixture.archiveRequests.Load())
	}
	commands := buildExistingCommands(t, fixture)
	if len(commands) != 3 || !strings.HasPrefix(commands[0], "image ls ") || !strings.Contains(commands[0], "reference=a:v1") || !strings.HasPrefix(commands[1], "image ls ") || !strings.Contains(commands[1], "reference=b:v1") || !strings.HasPrefix(commands[2], "build ") || !strings.Contains(commands[2], "b:v1") {
		t.Fatalf("batch inspected/built the wrong references: %v", commands)
	}
	report := readReportHTML(t, "resume.html")
	for _, text := range []string{"group/a", "a:v1", "skipped", "group/b", "b:v1", testSHA} {
		if !strings.Contains(report, text) {
			t.Errorf("resume report omitted %q", text)
		}
	}
}

func TestBuildExistingImageRequiresFullNameAndExactTag(t *testing.T) {
	for _, reference := range []string{"service:test", "registry.example:5000/another/service:test", "registry.example:5000/team/service:testing"} {
		t.Run(reference, func(t *testing.T) {
			fixture := setupBuildExistingCLI(t, reference)
			const wanted = "registry.example:5000/team/service:test"
			output, _, err := executeTest([]string{"build", "one", "--project", "group/service", "--tag", "v1", "--image", wanted, "--overwrite-images=false", "--format", "json", "--no-progress"}, "", false)
			if err != nil {
				t.Fatal(err)
			}
			results := decodeSaveResults(t, output)
			commands := buildExistingCommands(t, fixture)
			if len(results) != 1 || results[0].Status != "built" || results[0].BuildStatus != "built" || fixture.archiveRequests.Load() != 1 || len(commands) != 2 || !strings.Contains(commands[0], "reference="+wanted) || !strings.HasPrefix(commands[1], "build ") {
				t.Fatalf("a basename or different tag was wrongly reused: %s; commands=%v", output, commands)
			}
		})
	}
}

func TestBuildExistingImageLookupFailureDoesNotDownloadBuildOrSave(t *testing.T) {
	fixture := setupBuildExistingCLI(t, "service:test")
	t.Setenv("YAS_BUILD_EXISTING_LOOKUP_FAIL", "1")
	output, _, err := executeTest([]string{"build", "one", "--project", "group/service", "--tag", "v1", "--image", "service:test", "--overwrite-images=false", "--save", "--format", "json", "--no-progress"}, "", false)
	if ExitCode(err) != 1 {
		t.Fatalf("lookup failure did not fail the job: %v", err)
	}
	results := decodeSaveResults(t, output)
	commands := buildExistingCommands(t, fixture)
	if len(results) != 1 || results[0].Status != "failed" || results[0].BuildStatus != "not-run" || results[0].SaveStatus != "not-run" || results[0].Error == "" || results[0].Commit != testSHA || fixture.archiveRequests.Load() != 0 || len(commands) != 1 || !strings.HasPrefix(commands[0], "image ls ") {
		t.Fatalf("failed inventory lookup was treated as absent/reused or proceeded to build/export: %s; commands=%v", output, commands)
	}
	if _, err := os.Stat("images"); !os.IsNotExist(err) {
		t.Fatalf("failed lookup created an archive directory: %v", err)
	}
}

func TestBuildReusedImageCanBeSavedAndRetainsSkippedBuildOnExportFailure(t *testing.T) {
	for _, failSave := range []bool{false, true} {
		t.Run(fmt.Sprintf("save_failure=%v", failSave), func(t *testing.T) {
			fixture := setupBuildExistingCLI(t, "service:test")
			if failSave {
				t.Setenv("YAS_SAVE_TEST_FAIL_IMAGE", "service:test")
			}
			output, _, err := executeTest([]string{"build", "one", "--project", "group/service", "--tag", "v1", "--image", "service:test", "--overwrite-images=false", "--save", "--format", "json", "--no-progress"}, "", false)
			if failSave && ExitCode(err) != 1 || !failSave && err != nil {
				t.Fatalf("unexpected export result: %v", err)
			}
			results := decodeSaveResults(t, output)
			if len(results) != 1 || results[0].BuildStatus != "skipped" || results[0].ImageID != buildExistingImageID || results[0].Commit != testSHA || fixture.archiveRequests.Load() != 0 {
				t.Fatalf("exporting an existing image rebuilt it or lost provenance: %s", output)
			}
			r := results[0]
			if failSave {
				if r.Status != "failed" || r.SaveStatus != "failed" || r.SaveError == "" || r.Archive != "" {
					t.Fatalf("export failure lost the reused-build outcome: %+v", r)
				}
			} else {
				if r.Status != "skipped" || r.SaveStatus != "saved" || r.Archive == "" || r.SaveError != "" {
					t.Fatalf("successful reused-image export has wrong outcome: %+v", r)
				}
				if data, err := os.ReadFile(r.Archive); err != nil || len(data) == 0 {
					t.Fatalf("reused-image archive missing: %v", err)
				}
			}
			commands := buildExistingCommands(t, fixture)
			if len(commands) != 2 || !strings.HasPrefix(commands[0], "image ls ") || !strings.HasPrefix(commands[1], "image save --output ") || !strings.HasSuffix(commands[1], " service:test") {
				t.Fatalf("existing image was not exported directly: %v", commands)
			}
		})
	}
}

func TestBuildOverwritePromptFollowsSaveChoiceAndExplicitFlagsBypassIt(t *testing.T) {
	const prompt = "Overwrite local images with the exact same name and tag?"
	for _, tc := range []struct {
		name, input string
		flags       []string
		reused      bool
		saved       bool
		prompts     int
	}{
		{name: "blank overwrites", input: "\n\n", prompts: 1},
		{name: "no reuses", input: "n\nno\n", reused: true, prompts: 1},
		{name: "save then reuse", input: "yes\nno\n", reused: true, saved: true, prompts: 1},
		{name: "invalid answer retries", input: "no\nmaybe\nno\n", reused: true, prompts: 2},
		{name: "explicit reuse bypasses", flags: []string{"--save=false", "--overwrite-images=false"}, reused: true},
		{name: "explicit overwrite bypasses", flags: []string{"--save=false", "--overwrite-images=true"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := setupBuildExistingCLI(t, "service:test")
			args := append([]string{"build", "one", "--project", "group/service", "--tag", "v1", "--image", "service:test", "--context", ".", "--format", "json", "--no-progress"}, tc.flags...)
			output, logs, err := executeTest(args, tc.input, true)
			if err != nil {
				t.Fatalf("interactive build failed: %v\n%s", err, logs)
			}
			results := decodeSaveResults(t, output)
			want := "built"
			if tc.reused {
				want = "skipped"
			}
			if len(results) != 1 || results[0].Status != want || strings.Count(logs, prompt) != tc.prompts {
				t.Fatalf("overwrite answer or prompt count was ignored: %s\n%s", output, logs)
			}
			if tc.prompts > 0 && (strings.Index(logs, "Save built images as .tar files after build?") < 0 || strings.Index(logs, prompt) < strings.Index(logs, "Save built images as .tar files after build?")) {
				t.Fatalf("overwrite choice came before the existing save prompt: %s", logs)
			}
			if saved := results[0].SaveStatus == "saved"; saved != tc.saved {
				t.Fatalf("save answer changed while selecting reuse: %+v", results[0])
			}
			if tc.reused && fixture.archiveRequests.Load() != 0 {
				t.Fatal("interactive reuse still downloaded source")
			}
		})
	}
}

func TestBuildBatchAsksOverwriteOnceForTheWholeSelection(t *testing.T) {
	fixture := setupBuildExistingCLI(t, "a:v1", "b:v1")
	output, logs, err := executeTest([]string{"build", "batch", "--all-groups", "--tag", "v1", "--context", ".", "--no-image-prefix", "--no-report", "--format", "json", "--no-progress"}, "no\nno\n", true)
	if err != nil {
		t.Fatal(err)
	}
	results := decodeSaveResults(t, output)
	if len(results) != 2 || results[0].Status != "skipped" || results[1].Status != "skipped" || strings.Count(logs, "Overwrite local images with the exact same name and tag?") != 1 || fixture.archiveRequests.Load() != 0 {
		t.Fatalf("batch repeated or ignored the overwrite choice: %s\n%s", output, logs)
	}
}

func TestBuildReuseDryRunChecksNeitherDockerInventoryNorSources(t *testing.T) {
	for _, name := range []string{"one", "batch"} {
		t.Run(name, func(t *testing.T) {
			fixture := setupBuildExistingCLI(t, "service:test", "a:v1", "b:v1")
			args := []string{"build", name, "--tag", "v1", "--overwrite-images=false", "--dry-run", "--save", "--save-dir", "planned images", "--format", "json", "--no-progress"}
			want := 2
			if name == "one" {
				args = append(args, "--project", "group/service", "--image", "service:test")
				want = 1
			} else {
				args = append(args, "--no-report")
			}
			output, _, err := executeTest(args, "", false)
			if err != nil {
				t.Fatal(err)
			}
			results := decodeSaveResults(t, output)
			if len(results) != want {
				t.Fatalf("dry-run selection changed: %s", output)
			}
			for _, r := range results {
				if r.Status != "planned" || r.BuildStatus != "planned" || r.SaveStatus != "planned" || r.Commit != testSHA || r.Archive != "" || !strings.Contains(strings.ToLower(r.Message), "if") || !strings.Contains(strings.ToLower(r.Message), "exist") {
					t.Fatalf("dry run claimed unconditional build/reuse or lost provenance: %+v", r)
				}
			}
			if commands := buildExistingCommands(t, fixture); len(commands) != 0 || fixture.archiveRequests.Load() != 0 {
				t.Fatalf("dry run contacted Docker or fetched source: commands=%v archives=%d", commands, fixture.archiveRequests.Load())
			}
			if _, err := os.Stat("planned images"); !os.IsNotExist(err) {
				t.Fatalf("dry run created archive directories: %v", err)
			}
		})
	}
}

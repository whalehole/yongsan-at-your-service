package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBatchFromTagResolvesEachRepositoryAndKeepsExistingTags(t *testing.T) {
	workingDirectory(t)
	otherSHA := strings.Repeat("b", 40)
	var writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		project, endpoint, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/v4/projects/"), "/repository/")
		sha := testSHA
		if project == "other/b" {
			sha = otherSHA
		}
		switch r.Method + " " + endpoint {
		case "GET tags/1.2.0":
			if project == "team/missing" || project == "team/denied" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			// An annotated tag's object ID is different from its commit ID.
			fmt.Fprintf(w, `{"target":%q,"commit":{"id":%q,"title":"Fix for %s"}}`, strings.Repeat("c", 40), sha, project)
		case "GET ":
			if project == "team/denied" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			fmt.Fprint(w, `{"id":123}`)
		case "GET tags":
			if project != "team/missing" || r.URL.Query().Get("per_page") != "1" {
				t.Errorf("unexpected tag list: %s", r.URL)
			}
			fmt.Fprint(w, "[]")
		case "GET tags/1.2.1":
			switch project {
			case "team/conflict":
				fmt.Fprintf(w, `{"commit":{"id":%q}}`, otherSHA)
			case "team/same":
				fmt.Fprintf(w, `{"commit":{"id":%q}}`, testSHA)
			case "team/a", "other/b":
				w.WriteHeader(http.StatusNotFound)
			default:
				t.Errorf("destination lookup without a source: %s", r.URL)
			}
		case "POST tags":
			writes.Add(1)
			if (project != "team/a" && project != "other/b") || r.PostFormValue("ref") != sha ||
				r.PostFormValue("tag_name") != "1.2.1" || r.PostFormValue("message") != "Patch release" {
				t.Errorf("wrong tag request for %s: %v", project, r.PostForm)
			}
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	writeConfig(t, server.URL, `tagging:
  concurrency: 3
  defaults:
    tag: old
  repositories:
    - project: team/missing
    - project: team/conflict
    - project: team/same
    - project: team/a
      commit: abcdef0
      tag: another
    - project: team/denied
    - project: other/b
`)
	out, logs, err := executeTest([]string{"tag", "batch", "--all-groups", "--from-tag", "1.2.0", "--tag", "1.2.1",
		"--message", "Patch release", "--format", "json", "--report", "report.html", "--non-interactive"}, "", false)
	if ExitCode(err) != 1 || writes.Load() != 2 || !strings.Contains(logs, "concurrency=3") {
		t.Fatalf("writes=%d err=%v output=%s logs=%s", writes.Load(), err, out, logs)
	}
	var results []result
	if err := json.Unmarshal([]byte(out), &results); err != nil || len(results) != 6 {
		t.Fatalf("output=%s err=%v", out, err)
	}
	want := []struct{ project, status, commit string }{
		{"team/a", "created", testSHA},
		{"other/b", "created", otherSHA},
		{"team/conflict", "failed", testSHA},
		{"team/denied", "failed", ""},
		{"team/missing", "absent", ""},
		{"team/same", "skipped", testSHA},
	}
	for i, expected := range want {
		got := results[i]
		if got.Project != expected.project || got.Status != expected.status || got.Commit != expected.commit ||
			got.Reference != "1.2.0" || got.ReferenceType != "tag" || got.Tag != "1.2.1" {
			t.Errorf("result %d: %+v, expected %+v", i, got, expected)
		}
	}
	var table strings.Builder
	if err := writeResults(&table, "text", results); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(table.String(), "\n")
	if len(lines) <= len(want) || !strings.Contains(table.String(), "HTTP 403") || !strings.Contains(table.String(), "was not moved") {
		t.Fatalf("incomplete terminal results: %s", table.String())
	}
	for i, expected := range want {
		line := lines[i+1]
		if !strings.HasPrefix(line, expected.project) || strings.Index(line, "1.2.1") != strings.Index(lines[0], "DESTINATION TAG") {
			t.Fatalf("misaligned result for %s: %s", expected.project, table.String())
		}
	}
	if !strings.Contains(results[2].Error, "was not moved") || !strings.Contains(results[3].Error, "HTTP 403") ||
		!strings.Contains(results[3].Error, "Cannot confirm") || !strings.Contains(results[4].Message, `Source tag "1.2.0" is absent`) {
		t.Errorf("incorrect conflict, permission or missing-tag explanation: %s", out)
	}
	html := readReportHTML(t, "report.html")
	for _, expected := range []string{"Source tag / commit", "Destination tag", "1.2.0", "1.2.1", "Fix for other/b", otherSHA,
		">PASS</span>", ">SKIPPED</span>", ">ABSENT</span>", ">FAILED</span>", "HTTP 403", "was not moved",
		"<strong>1</strong><span>Absent", "<strong>1</strong><span>Skipped", "<strong>2</strong><span>Failed"} {
		if !strings.Contains(html, expected) {
			t.Errorf("missing %q from report", expected)
		}
	}
}

func TestBatchFromTagSameNameIsReadOnly(t *testing.T) {
	workingDirectory(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/tags/v1") {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		fmt.Fprintf(w, `{"commit":{"id":%q}}`, testSHA)
	}))
	defer server.Close()
	writeConfig(t, server.URL, "tagging:\n  repositories:\n    - project: team/a\n")
	out, _, err := executeTest([]string{"tag", "batch", "--from-tag", "v1", "--tag", "v1", "--no-report"}, "", false)
	if err != nil || requests.Load() != 1 || !strings.Contains(out, "1 skipped") {
		t.Fatalf("requests=%d out=%s err=%v", requests.Load(), out, err)
	}
}

func TestBatchFromTagInteractiveAndDryRun(t *testing.T) {
	workingDirectory(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected mutation: %s %s", r.Method, r.URL)
		}
		switch r.URL.EscapedPath() {
		case "/api/v4/projects/team%2Fa/repository/tags/release%2F1.2.0":
			fmt.Fprintf(w, `{"commit":{"id":%q}}`, testSHA)
		case "/api/v4/projects/team%2Fa/repository/tags/1.2.1":
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("unexpected request: %s", r.URL)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	writeConfig(t, server.URL, "tagging:\n  repositories:\n    - project: team/a\n    - project: other/b\n")
	out, prompts, err := executeTest([]string{"--dry-run", "--no-progress"}, "2\n1\n2\nbad..tag\nrelease/1.2.0\n1.2.1\n", true)
	if err != nil {
		t.Fatalf("interactive batch: %v prompts=%s", err, prompts)
	}
	last := -1
	for _, label := range []string{"Select a group", "Select tag source", "1) Branch", "2) Existing tag", "Existing Git tag", "valid, nonempty Git reference", "New Git tag name"} {
		pos := strings.Index(prompts, label)
		if pos <= last {
			t.Fatalf("missing or out of order %q: %s", label, prompts)
		}
		last = pos
	}
	for _, expected := range []string{"SOURCE TAG", "DESTINATION TAG", "team/a", "release/1.2.0", "1.2.1", testSHA, "1 planned"} {
		if !strings.Contains(out, expected) {
			t.Errorf("missing %q in output: %s", expected, out)
		}
	}
	if strings.Contains(out, "other/b") || strings.Contains(prompts, "Source branch") {
		t.Fatalf("unexpected selection: %s %s", out, prompts)
	}
	// Explicit flags bypass the source prompt. A configured destination still works.
	writeConfig(t, server.URL, "tagging:\n  defaults:\n    tag: 1.2.1\n  repositories:\n    - project: team/a\n")
	out, prompts, err = executeTest([]string{"tag", "batch", "--only", "team/a", "--from-tag", "release/1.2.0", "--dry-run", "--no-progress", "--no-report"}, "", true)
	if err != nil || prompts != "" || !strings.Contains(out, "1 planned") {
		t.Fatalf("output=%s prompts=%s err=%v", out, prompts, err)
	}
}

func TestBatchFromTagConfirmedAbsenceIsNonfatal(t *testing.T) {
	workingDirectory(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected write: %s", r.URL)
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/tags/missing"):
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(r.URL.Path, "/tags"):
			fmt.Fprint(w, "[]")
		case strings.HasSuffix(r.URL.Path, "/team/a"):
			fmt.Fprint(w, `{"id":123}`)
		default:
			t.Errorf("unexpected request: %s", r.URL)
		}
	}))
	defer server.Close()
	writeConfig(t, server.URL, "tagging:\n  repositories:\n    - project: team/a\n")
	out, _, err := executeTest([]string{"tag", "batch", "--from-tag", "missing", "--tag", "v2", "--no-report"}, "", false)
	if err != nil || !strings.Contains(out, "0 skipped, 1 absent") || !strings.Contains(out, `Source tag "missing"`) {
		t.Fatalf("out=%s err=%v", out, err)
	}
}

func TestBatchFromTagRejectsInvalidFlagsBeforeLookup(t *testing.T) {
	workingDirectory(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL)
	}))
	defer server.Close()
	writeConfig(t, server.URL, "tagging:\n  repositories:\n    - project: team/a\n")
	for _, flags := range [][]string{
		{"--from-tag", "v1", "--branch", "main", "--tag", "v2"},
		{"--from-tag", "", "--tag", "v2"},
		{"--from-tag", "bad..tag", "--tag", "v2"},
		{"--from-tag", "v1", "--tag", "bad..tag"},
		{"--from-tag", "v1"},
	} {
		args := append([]string{"tag", "batch", "--non-interactive"}, flags...)
		if _, logs, err := executeTest(args, "", true); ExitCode(err) != 2 || logs != "" {
			t.Errorf("flags=%v logs=%s err=%v", flags, logs, err)
		}
	}
}

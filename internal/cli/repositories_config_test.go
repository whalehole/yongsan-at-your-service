package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type repositoryConfigFixture struct {
	*repositoryListFixture
	started chan string
	release chan struct{}
	once    sync.Once
	active  atomic.Int32
	peak    atomic.Int32
}

func newRepositoryConfigFixture(t *testing.T, gated bool) *repositoryConfigFixture {
	t.Helper()
	fixture := &repositoryConfigFixture{repositoryListFixture: &repositoryListFixture{}}
	if gated {
		fixture.started, fixture.release = make(chan string, 12), make(chan struct{})
	}
	fixture.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fixture.mu.Lock()
		fixture.requests = append(fixture.requests, r.Method+" "+r.URL.Path)
		fixture.mu.Unlock()
		if r.Method != http.MethodGet || r.Header.Get("PRIVATE-TOKEN") != "test-token" {
			t.Errorf("unexpected method or authentication: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/api/v4/groups/" + repositoryListGroup:
			fmt.Fprintf(w, `{"id":77,"full_path":%q}`, repositoryListGroup)
			return
		case "/api/v4/groups/77/projects":
			projects := make([]map[string]any, 12)
			for i := range projects {
				projects[i] = map[string]any{"id": i + 1, "path_with_namespace": fmt.Sprintf("%s/service-%02d", repositoryListGroup, i), "namespace": map[string]any{"id": 77}}
			}
			_ = json.NewEncoder(w).Encode(projects)
			return
		}
		prefix := "/api/v4/projects/" + repositoryListGroup + "/service-"
		if strings.HasPrefix(r.URL.Path, prefix) && strings.HasSuffix(r.URL.Path, "/repository/tags/"+repositoryListTag) {
			if gated {
				active := fixture.active.Add(1)
				for peak := fixture.peak.Load(); active > peak && !fixture.peak.CompareAndSwap(peak, active); peak = fixture.peak.Load() {
				}
				fixture.started <- r.URL.Path
				select {
				case <-fixture.release:
				case <-r.Context().Done():
				}
				fixture.active.Add(-1)
			}
			fmt.Fprintf(w, `{"commit":{"id":%q,"title":"Configured lookup"}}`, testSHA)
			return
		}
		if strings.HasPrefix(r.URL.Path, prefix) && strings.HasSuffix(r.URL.Path, "/repository/tags") {
			fmt.Fprintf(w, `[{"name":%q,"commit":{"id":%q}}]`, repositoryListTag, testSHA)
			return
		}
		t.Errorf("unexpected configured lookup request: %s", r.URL)
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(func() {
		fixture.unblock()
		fixture.server.Close()
	})
	return fixture
}

func (fixture *repositoryConfigFixture) unblock() {
	if fixture.release != nil {
		fixture.once.Do(func() { close(fixture.release) })
	}
}

func assertRepositoryConfigResults(t *testing.T, output, directory string, concurrency int) {
	t.Helper()
	results := decodeImageDeleteResults(t, output)
	if len(results) != 12 {
		t.Fatalf("configured listing lost discovered repositories: %s", output)
	}
	for _, result := range results {
		if result.Status != "found" || result.AccompanyingTagsStatus != "complete" {
			t.Fatalf("config test did not complete a read-only tag lookup: %+v", result)
		}
	}
	paths, err := filepath.Glob(filepath.Join(directory, "reports", "*.html"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("expected one saved lookup report: %v (%v)", paths, err)
	}
	if report := readReportHTML(t, paths[0]); !strings.Contains(report, fmt.Sprintf("<dt>Concurrency</dt><dd>%d</dd>", concurrency)) {
		t.Fatalf("report did not record effective concurrency %d", concurrency)
	}
}

func TestRepositoryListConfigConcurrencyPrecedenceAndDefault(t *testing.T) {
	for _, tc := range []struct {
		name, settings, override string
		want                     int
	}{
		{name: "omitted defaults to eight", want: 8},
		{name: "configured two", settings: "repo_list: {concurrency: 2}\n", want: 2},
		{name: "configured serial", settings: "repo_list: {concurrency: 1}\n", want: 1},
		{name: "configured count capped by matches", settings: "repo_list: {concurrency: 20}\n", want: 12},
		{name: "CLI overrides config", settings: "repo_list: {concurrency: 2}\n", override: "4", want: 4},
		{name: "CLI overrides default", override: "3", want: 3},
		{name: "CLI repairs configured zero", settings: "repo_list: {concurrency: 0}\n", override: "2", want: 2},
		{name: "CLI repairs configured negative", settings: "repo_list: {concurrency: -3}\n", override: "3", want: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := workingDirectory(t)
			fixture := newRepositoryConfigFixture(t, false)
			writeConfig(t, fixture.server.URL, "  groups: [team/sub]\n"+tc.settings)
			args := []string{"repo", "list", "--group", repositoryListGroup, "--tag", repositoryListTag, "--format", "json", "--no-progress"}
			if tc.override != "" {
				args = append(args, "--concurrency", tc.override)
			}
			output, logs, err := executeTest(args, "", false)
			if err != nil {
				t.Fatalf("configured lookup rejected effective settings: %v\n%s", err, logs)
			}
			assertRepositoryConfigResults(t, output, directory, tc.want)
		})
	}
}

func TestRepositoryListInvalidConcurrencyConfigStopsBeforeGitLabWithoutReports(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		flags          []string
	}{
		{name: "zero", settings: "repo_list: {concurrency: 0}\n"},
		{name: "negative", settings: "repo_list: {concurrency: -2}\n"},
		{name: "fractional", settings: "repo_list: {concurrency: 1.5}\n"},
		{name: "wrong type cannot be repaired", settings: "repo_list: {concurrency: fast}\n", flags: []string{"--concurrency", "2"}},
		{name: "invalid zero CLI override", settings: "repo_list: {concurrency: 2}\n", flags: []string{"--concurrency", "0"}},
		{name: "invalid negative CLI override", settings: "repo_list: {concurrency: 2}\n", flags: []string{"--concurrency", "-1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workingDirectory(t)
			fixture := newRepositoryConfigFixture(t, false)
			writeConfig(t, fixture.server.URL, "  groups: [team/sub]\n"+tc.settings)
			args := append([]string{"repo", "list", "--group", repositoryListGroup, "--tag", repositoryListTag, "--no-report", "--no-progress"}, tc.flags...)
			_, _, err := executeTest(args, "", false)
			if ExitCode(err) != 2 || len(fixture.requested()) != 0 {
				t.Fatalf("invalid execution settings reached GitLab: %v; requests=%v", err, fixture.requested())
			}
			if _, err := os.Stat("reports"); !os.IsNotExist(err) {
				t.Fatalf("invalid settings generated report artifacts: %v", err)
			}
		})
	}
}

func TestRepositoryListConcurrencyUsesOperationalWorkspaceConfig(t *testing.T) {
	caller := workingDirectory(t)
	fixture := newRepositoryConfigFixture(t, false)
	workspace, binaryDirectory := t.TempDir(), t.TempDir()
	bootstrap := filepath.Join(binaryDirectory, "yas.yaml")
	if err := os.WriteFile(bootstrap, []byte(fmt.Sprintf("working_directory: %q\nrepo_list: {concurrency: 11}\n", workspace)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caller, "yas.yaml"), []byte("wrong: [\n"), 0600); err != nil {
		t.Fatal(err)
	}
	configuration := fmt.Sprintf("version: 1\ngitlab: {url: %q, token: test-token, groups: [team/sub]}\nrepo_list: {concurrency: 2}\n", fixture.server.URL)
	if err := os.WriteFile(filepath.Join(workspace, "yas.yaml"), []byte(configuration), 0600); err != nil {
		t.Fatal(err)
	}
	output, logs, err := workspaceCommand(t, bootstrap, "repo", "list", "--group", repositoryListGroup, "--tag", repositoryListTag, "--format", "json", "--no-progress")
	if err != nil {
		t.Fatalf("workspace execution settings failed: %v\n%s", err, logs)
	}
	assertRepositoryConfigResults(t, output, workspace, 2)
	for _, directory := range []string{caller, binaryDirectory} {
		if _, err := os.Stat(filepath.Join(directory, "reports")); !os.IsNotExist(err) {
			t.Errorf("lookup wrote report outside working directory: %s (%v)", directory, err)
		}
	}
}

func TestRepositoryListConfiguredConcurrencyBoundsActualOverlappingLookups(t *testing.T) {
	for _, tc := range []struct {
		name, override string
		workers        int
	}{
		{name: "configured two", workers: 2},
		{name: "CLI override serial", override: "1", workers: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := workingDirectory(t)
			fixture := newRepositoryConfigFixture(t, true)
			writeConfig(t, fixture.server.URL, "  groups: [team/sub]\nrepo_list: {concurrency: 2}\n")
			var stdout, stderr bytes.Buffer
			command := New(Options{ConfigPath: "yas.yaml", In: strings.NewReader(""), Out: &stdout, Err: &stderr})
			args := []string{"repo", "list", "--group", repositoryListGroup, "--tag", repositoryListTag, "--format", "json", "--no-progress"}
			if tc.override != "" {
				args = append(args, "--concurrency", tc.override)
			}
			command.SetArgs(args)
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			var commandErr error
			go func() {
				commandErr = command.ExecuteContext(ctx)
				close(done)
			}()
			t.Cleanup(func() {
				fixture.unblock()
				cancel()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Error("configured lookup workers did not stop")
				}
			})
			deadline := time.NewTimer(5 * time.Second)
			defer deadline.Stop()
			for i := 0; i < tc.workers; i++ {
				select {
				case <-fixture.started:
				case <-done:
					t.Fatalf("command stopped before the configured lookups overlapped: %v", commandErr)
				case <-deadline.C:
					t.Fatalf("only %d/%d configured lookup requests reached the barrier", i, tc.workers)
				}
			}
			if active := fixture.active.Load(); active != int32(tc.workers) {
				t.Fatalf("active lookups=%d, want the configured %d blocked workers", active, tc.workers)
			}
			fixture.unblock()
			select {
			case <-done:
			case <-deadline.C:
				t.Fatal("lookups did not finish after releasing the barrier")
			}
			if commandErr != nil {
				t.Fatalf("configured concurrent lookup failed: %v\n%s", commandErr, stderr.String())
			}
			if peak := fixture.peak.Load(); peak != int32(tc.workers) || fixture.active.Load() != 0 {
				t.Fatalf("actual worker concurrency exceeded or missed the configured limit: peak=%d, active=%d, want=%d", peak, fixture.active.Load(), tc.workers)
			}
			assertRepositoryConfigResults(t, stdout.String(), directory, tc.workers)
		})
	}
}

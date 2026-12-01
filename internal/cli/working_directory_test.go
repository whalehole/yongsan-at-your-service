package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func workspaceCommand(t *testing.T, configFile string, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := New(Options{ConfigPath: configFile, In: strings.NewReader(""), Out: &stdout, Err: &stderr})
	command.SetArgs(args)
	err := command.ExecuteContext(context.Background())
	return stdout.String(), stderr.String(), err
}

func writeOutputConfig(t *testing.T, binaryDirectory, workingDirectory string, settings ...string) string {
	t.Helper()
	if err := os.MkdirAll(binaryDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(binaryDirectory, "yas.yaml")
	contents := fmt.Sprintf("version: 1\nworking_directory: %q\n", workingDirectory) + strings.Join(settings, "\n")
	if err := os.WriteFile(filename, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return filename
}

func TestWorkingDirectoryInitializesAndLoadsOnlyExecutableConfig(t *testing.T) {
	workingDirectory(t)
	caller, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	binaryDirectory := filepath.Join(root, "binary")
	workspace := filepath.Join(root, "workspace", "nested")
	configFile := filepath.Join(binaryDirectory, "yas.yaml")
	if err := os.WriteFile("yas.yaml", []byte("malformed: [\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, _, err = workspaceCommand(t, configFile, "config", "validate")
	if ExitCode(err) != 2 || !strings.Contains(err.Error(), configFile) || !strings.Contains(err.Error(), "yas config init") {
		t.Fatalf("missing executable-side config was not reported: %v", err)
	}
	out, _, err := workspaceCommand(t, configFile, "config", "init")
	if err != nil || !strings.Contains(out, configFile) {
		t.Fatalf("config init output=%q error=%v", out, err)
	}
	if _, _, err := workspaceCommand(t, configFile, "config", "validate"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YAS_WORKSPACE_AUTH_TEST", "")
	contents := fmt.Sprintf("version: 1\nworking_directory: %q\ngitlab:\n  token_env: YAS_WORKSPACE_AUTH_TEST\n", filepath.Join("..", "workspace", "nested"))
	if err := os.WriteFile(configFile, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspaceCommand(t, configFile, "config", "validate"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspaceCommand(t, configFile, "config", "init"); ExitCode(err) != 2 || !strings.Contains(err.Error(), "not overwritten") || !strings.Contains(err.Error(), configFile) {
		t.Fatalf("executable-side config was not protected: %v", err)
	}
	if _, err := os.Stat(workspace); !os.IsNotExist(err) {
		t.Fatalf("config commands created the output directory: %v", err)
	}
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	for _, ignored := range []string{"malformed: [\n", "version: 1\ngitlab:\n  token_env: YAS_IGNORED_OUTPUT_TOKEN\n"} {
		if err := os.WriteFile(filepath.Join(workspace, "yas.yaml"), []byte(ignored), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := workspaceCommand(t, configFile, "config", "validate"); err != nil {
			t.Fatalf("validation loaded the output-directory config: %v", err)
		}
		_, _, err = workspaceCommand(t, configFile, "tag", "one", "--project", "group/service", "--branch", "main", "--tag", "v1", "--non-interactive")
		if ExitCode(err) != 2 || !strings.Contains(err.Error(), "YAS_WORKSPACE_AUTH_TEST") {
			t.Fatalf("operation did not use executable-side GitLab settings: %v", err)
		}
	}
	if after, err := os.ReadFile(configFile); err != nil || string(after) != contents {
		t.Fatalf("executable-side config was changed: %v", err)
	}
	current, err := os.Getwd()
	if err != nil || current != caller {
		t.Fatalf("command changed process cwd: %q %v", current, err)
	}
}

func TestWorkingDirectoryRoutesReleaseInputAndAllOutputChoices(t *testing.T) {
	caller := workingDirectory(t)
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	bootstrap := writeOutputConfig(t, filepath.Join(root, "binary"), workspace)
	input := filepath.Join(workspace, "drafts", "release.yaml")
	writeRenderFixture(t, input)
	if err := os.MkdirAll("drafts", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("drafts", "release.yaml"), []byte("wrong caller input\n"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, input, output, want string
	}{
		{name: "default", input: filepath.Join("drafts", "release.yaml"), want: filepath.Join(workspace, filepath.FromSlash(releaseHTMLDirectory), "release.html")},
		{name: "relative output", input: filepath.Join("drafts", "release.yaml"), output: filepath.Join("published", "notes.html"), want: filepath.Join(workspace, "published", "notes.html")},
		{name: "absolute output", input: input, output: filepath.Join(root, "explicit", "notes.html"), want: filepath.Join(root, "explicit", "notes.html")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"release", "render", "--input", tc.input, "--format", "json"}
			if tc.output != "" {
				args = append(args, "--output", tc.output)
			}
			out, _, err := workspaceCommand(t, bootstrap, args...)
			if err != nil {
				t.Fatal(err)
			}
			var result struct{ Input, Output string }
			if err := json.Unmarshal([]byte(out), &result); err != nil || result.Input != input || result.Output != tc.want {
				t.Fatalf("wrong workspace paths: %s error=%v", out, err)
			}
			if _, err := os.Stat(tc.want); err != nil {
				t.Fatal(err)
			}
		})
	}
	external := filepath.Join(root, "external", "external-release.yaml")
	writeRenderFixture(t, external)
	if _, _, err := workspaceCommand(t, bootstrap, "release", "render", "--input", external); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(releaseHTMLDirectory), "external-release.html")); err != nil {
		t.Fatalf("default HTML did not use working directory for external input: %v", err)
	}
	for _, unexpected := range []string{
		filepath.Join(caller, "release.html"), filepath.Join(caller, "published"),
		filepath.Join(root, "binary", "release.html"), filepath.Join(root, "external", "external-release.html"),
		filepath.Join(workspace, "yas.yaml"),
	} {
		if _, err := os.Stat(unexpected); !os.IsNotExist(err) {
			t.Fatalf("unexpected config or output at %s: %v", unexpected, err)
		}
	}
	data, err := os.ReadFile(input)
	if err != nil || string(data) != renderYAMLFixture {
		t.Fatalf("release input was changed: %v", err)
	}
}

func TestWorkingDirectoryDefaultsLocalRenderingToBinaryDirectory(t *testing.T) {
	caller := workingDirectory(t)
	binaryDirectory := t.TempDir()
	bootstrap := filepath.Join(binaryDirectory, "yas.yaml") // No config exists beside the binary.
	writeRenderFixture(t, filepath.Join(binaryDirectory, "release.yaml"))
	if _, _, err := workspaceCommand(t, bootstrap, "release", "render", "--input", "release.yaml"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(binaryDirectory, filepath.FromSlash(releaseHTMLDirectory), "release.html")); err != nil {
		t.Fatalf("default output did not use binary directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(caller, "release.html")); !os.IsNotExist(err) {
		t.Fatalf("default output used caller directory: %v", err)
	}
	if _, err := os.Stat(bootstrap); !os.IsNotExist(err) {
		t.Fatalf("local render created an unwanted config file: %v", err)
	}
}

func TestWorkingDirectoryRoutesReleaseScanDraft(t *testing.T) {
	caller := workingDirectory(t)
	fixture := newReleaseScanFixture(t, nil)
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	settings := fmt.Sprintf("gitlab:\n  url: %s\n  token: test-token\nrelease:\n  repositories:\n    - project: group/changed\n", fixture.server.URL)
	bootstrap := writeOutputConfig(t, filepath.Join(root, "binary"), workspace, settings)
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "yas.yaml"), []byte("malformed: [\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := workspaceCommand(t, bootstrap, "release", "scan", "--from", "2.2.7", "--to", "2.2.8", "--no-progress"); err != nil {
		t.Fatal(err)
	}
	draft := readReleaseDraft(t, filepath.Join(workspace, filepath.FromSlash(releaseYAMLDirectory), "release-notes-2.2.8.yaml"))
	if len(draft.Components) != 1 || draft.Components[0].Status != "changed" {
		t.Fatalf("wrong executable-config scan result: %+v", draft)
	}
	if _, err := os.Stat(filepath.Join(caller, "release-notes-2.2.8.yaml")); !os.IsNotExist(err) {
		t.Fatalf("draft leaked into caller directory: %v", err)
	}
}

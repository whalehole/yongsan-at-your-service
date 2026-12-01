package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeLocationConfig(t *testing.T, filename, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func locationTestWorkingDirectory(t *testing.T, directory string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(directory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Error(err)
		}
	})
}

func TestResolveLocationDefaultsWithoutCreatingFiles(t *testing.T) {
	directory := t.TempDir()
	filename := filepath.Join(directory, Filename)
	location, err := ResolveLocation(filename)
	if err != nil || location != (Location{ConfigPath: filename, WorkingDirectory: directory}) {
		t.Fatalf("default location=%+v error=%v", location, err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 {
		t.Fatalf("resolving a missing configuration wrote files: %v; %v", entries, err)
	}
	executableConfig, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	location, err = ResolveLocation("")
	if err != nil || location.WorkingDirectory != filepath.Dir(executableConfig) || location.ConfigPath != executableConfig {
		t.Fatalf("default process location=%+v error=%v", location, err)
	}
}

func TestResolveLocationAnchorsRelativeWorkspaceToBinaryDirectory(t *testing.T) {
	root := t.TempDir()
	binaryDirectory := filepath.Join(root, "binary directory")
	callerDirectory := filepath.Join(root, "caller")
	if err := os.MkdirAll(callerDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	locationTestWorkingDirectory(t, callerDirectory)
	writeLocationConfig(t, filepath.Join(callerDirectory, Filename), "working_directory: wrong-caller-workspace\n")
	filename := filepath.Join(binaryDirectory, Filename)
	for _, tc := range []struct{ setting, want string }{
		{"", binaryDirectory},
		{".", binaryDirectory},
		{"workspace", filepath.Join(binaryDirectory, "workspace")},
		{"../shared workspace", filepath.Join(root, "shared workspace")},
		{filepath.Join(root, "absolute workspace"), filepath.Join(root, "absolute workspace")},
	} {
		writeLocationConfig(t, filename, fmt.Sprintf("working_directory: %q\n", tc.setting))
		location, err := ResolveLocation(filename)
		if err != nil || location.WorkingDirectory != tc.want || location.ConfigPath != filename {
			t.Errorf("setting=%q location=%+v error=%v", tc.setting, location, err)
		}
	}
	writeLocationConfig(t, filename, "working_directory: null\n")
	location, err := ResolveLocation(filename)
	if err != nil || location.WorkingDirectory != binaryDirectory || location.ConfigPath != filename {
		t.Fatalf("null workspace did not retain the default: %+v; %v", location, err)
	}
}

func TestResolveLocationKeepsAllSettingsInTheExecutableConfiguration(t *testing.T) {
	root := t.TempDir()
	binaryDirectory := filepath.Join(root, "bin")
	workspace := filepath.Join(root, "workspace")
	filename := filepath.Join(binaryDirectory, Filename)
	outputConfig := filepath.Join(workspace, Filename)
	writeLocationConfig(t, filename, "working_directory: ../workspace\nversion: 1\nrepo_list: {concurrency: 3}\nrelease:\n  repositories:\n    - project: binary-group/selected\n")
	writeLocationConfig(t, outputConfig, "version: 1\nworking_directory: ../must-not-follow\nrepo_list: {concurrency: 99}\nrelease:\n  repositories:\n    - project: wrong-group/selected\n")
	location, err := ResolveLocation(filename)
	if err != nil || location.WorkingDirectory != workspace || location.ConfigPath != filename {
		t.Fatalf("output directory relocated the configuration: %+v; %v", location, err)
	}
	cfg, err := LoadFile(location.ConfigPath)
	if err != nil || len(cfg.Release.Repositories) != 1 || cfg.Release.Repositories[0].Project != "binary-group/selected" || cfg.RepoList.Concurrency != 3 || cfg.WorkingDirectory != "../workspace" {
		t.Fatalf("settings were loaded from another config: %+v; %v", cfg, err)
	}
	writeLocationConfig(t, outputConfig, "malformed: [\n")
	if got, err := ResolveLocation(filename); err != nil || got != location {
		t.Fatalf("resolver interpreted an output-directory configuration: %+v; %v", got, err)
	}
}

func TestResolveLocationDoesNotValidateUnrelatedOperationSettings(t *testing.T) {
	root := t.TempDir()
	filename := filepath.Join(root, "bin", Filename)
	writeLocationConfig(t, filename, "working_directory: ../outputs\nversion: 99\ngitlab: {url: not-a-url, token_env: BAD-NAME}\ntagging: {concurrency: 0, timeout: invalid}\nbuilding: {concurrency: 0}\nrelease: {concurrency: 0}\n")
	location, err := ResolveLocation(filename)
	if err != nil || location.ConfigPath != filename || location.WorkingDirectory != filepath.Join(root, "outputs") {
		t.Fatalf("unrelated operation settings blocked local output resolution: %+v error=%v", location, err)
	}
}

func TestResolveLocationPreservesAnExplicitConfigurationFilename(t *testing.T) {
	root := t.TempDir()
	filename := filepath.Join(root, "settings.yaml")
	writeLocationConfig(t, filename, "working_directory: outputs\n")
	writeLocationConfig(t, filepath.Join(root, Filename), "malformed: [\n")
	location, err := ResolveLocation(filename)
	if err != nil || location.ConfigPath != filename || location.WorkingDirectory != filepath.Join(root, "outputs") {
		t.Fatalf("explicit configuration path was replaced: %+v error=%v", location, err)
	}
}

func TestResolveLocationAllowsMissingOutputDirectoriesWithoutCreatingThem(t *testing.T) {
	root := t.TempDir()
	filename := filepath.Join(root, "bin", Filename)
	workspace := filepath.Join(root, "not-created", "nested workspace")
	writeLocationConfig(t, filename, "working_directory: ../not-created/nested workspace\n")
	location, err := ResolveLocation(filename)
	if err != nil || location.WorkingDirectory != workspace || location.ConfigPath != filename {
		t.Fatalf("missing workspace was rejected: %+v; %v", location, err)
	}
	if _, err := os.Stat(filepath.Join(root, "not-created")); !os.IsNotExist(err) {
		t.Fatalf("resolver created a workspace directory: %v", err)
	}
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveLocation(filename); err != nil || got != location {
		t.Fatalf("existing output directory without a configuration was rejected: %+v; %v", got, err)
	}
}

func TestResolveLocationRejectsInvalidConfigurationOrOutputDirectory(t *testing.T) {
	root := t.TempDir()
	filename := filepath.Join(root, "bin", Filename)
	workspaceFile := filepath.Join(root, "workspace-file")
	if err := os.WriteFile(workspaceFile, []byte("preserve existing file"), 0600); err != nil {
		t.Fatal(err)
	}
	writeLocationConfig(t, filename, "working_directory: ../workspace-file\n")
	if _, err := ResolveLocation(filename); err == nil || !strings.Contains(err.Error(), "working_directory") || !strings.Contains(err.Error(), workspaceFile) || !strings.Contains(err.Error(), "directory") {
		t.Fatalf("file workspace error was unclear: %v", err)
	}
	for _, content := range []string{
		"malformed: [\n", "working_directory: ../work\nunknown: true\n", "working_directory: '   '\n", "working_directory: \"bad\\x00path\"\n",
	} {
		writeLocationConfig(t, filename, content)
		if _, err := ResolveLocation(filename); err == nil || !strings.Contains(err.Error(), filename) {
			t.Fatalf("invalid configuration was ignored or lost its path: %v", err)
		}
	}
}

func TestWorkingDirectoryRequiresAStringAndValidPathText(t *testing.T) {
	for _, value := range []string{"123", "true", "1.5", "[]", "{}"} {
		if _, err := Parse(strings.NewReader("version: 1\nworking_directory: " + value + "\n")); err == nil || !strings.Contains(err.Error(), "working_directory must be a string") {
			t.Errorf("non-string working_directory %q was accepted: %v", value, err)
		}
	}
	for _, directory := range []string{"   ", "bad\x00path", "line\nbreak"} {
		cfg := mustParse(t, "version: 1\n")
		cfg.WorkingDirectory = directory
		if err := cfg.ValidateCommon(); err == nil || !strings.Contains(err.Error(), "working_directory") {
			t.Errorf("invalid workspace path %q was accepted: %v", directory, err)
		}
	}
	for _, input := range []string{
		"working_directory: ../workspace\nunknown: true\n",
		"working_directory: ../workspace\n---\nworking_directory: other\n",
		"gitlab: {url: &number 123}\nworking_directory: *number\n",
		"<<: {working_directory: 123}\n",
	} {
		if _, err := Parse(strings.NewReader(input)); err == nil {
			t.Errorf("workspace setting bypassed strict parsing: %s", input)
		}
	}
}

func TestResolveLocationDoesNotTreatBrokenConfigurationSymlinkAsAbsent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks can require additional Windows privileges")
	}
	root := t.TempDir()
	filename := filepath.Join(root, Filename)
	if err := os.Symlink(filepath.Join(root, "missing-config.yaml"), filename); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveLocation(filename); err == nil || !strings.Contains(err.Error(), filename) {
		t.Fatalf("broken executable configuration symlink was silently ignored: %v", err)
	}
}

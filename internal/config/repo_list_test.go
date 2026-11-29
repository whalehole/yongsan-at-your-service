package config

import (
	"strings"
	"testing"
)

func TestRepoListConcurrencyDefaultsAndPositiveOverrides(t *testing.T) {
	if DefaultRepoListConcurrency != 8 {
		t.Fatalf("default repo-list concurrency=%d want 8", DefaultRepoListConcurrency)
	}
	for _, tc := range []struct {
		name, settings string
		want           int
	}{
		{"omitted", "", 8},
		{"empty section", "repo_list: {}\n", 8},
		{"null section", "repo_list: null\n", 8},
		{"blank section", "repo_list:\n", 8},
		{"null concurrency", "repo_list: {concurrency: null}\n", 8},
		{"blank concurrency", "repo_list: {concurrency: }\n", 8},
		{"serial", "repo_list: {concurrency: 1}\n", 1},
		{"small batch", "repo_list: {concurrency: 3}\n", 3},
		{"large positive value", "repo_list: {concurrency: 4096}\n", 4096},
		{"merged integer", "repo_list: {<<: {concurrency: 5}}\n", 5},
		{"aliased section", "tagging: &settings {concurrency: 6}\nrepo_list: *settings\n", 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := mustParse(t, "version: 1\n"+tc.settings)
			if cfg.RepoList.Concurrency != tc.want {
				t.Fatalf("repo_list.concurrency=%d want %d", cfg.RepoList.Concurrency, tc.want)
			}
			for _, validate := range []func() error{cfg.ValidateRepoList, cfg.Validate} {
				if err := validate(); err != nil {
					t.Fatalf("valid repo-list settings rejected: %v", err)
				}
			}
		})
	}
}

func TestRepoListConcurrencyRejectsExplicitZeroAndNegative(t *testing.T) {
	for _, settings := range []string{"repo_list: {concurrency: 0}\n", "repo_list: {concurrency: -1}\n", "repo_list: {<<: {concurrency: -20}}\n"} {
		cfg := mustParse(t, "version: 1\n"+settings)
		if cfg.RepoList.Concurrency > 0 {
			t.Fatalf("explicit nonpositive concurrency was replaced by its default: %+v", cfg.RepoList)
		}
		for _, validate := range []func() error{cfg.ValidateRepoList, cfg.Validate} {
			if err := validate(); err == nil || !strings.Contains(err.Error(), "repo_list.concurrency") {
				t.Errorf("nonpositive concurrency was accepted or misdiagnosed: %v", err)
			}
		}
	}
}

func TestRepoListConcurrencyRejectsNonintegerYAMLScalars(t *testing.T) {
	for _, value := range []string{"1.5", "1.0", "1e0", "true", "false", "'8'", "many", "[]", "[8]", "{}", "{workers: 8}"} {
		input := "version: 1\nrepo_list:\n  concurrency: " + value + "\n"
		if _, err := Parse(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "repo_list.concurrency must be an integer") {
			t.Errorf("repo_list.concurrency=%s was coerced or misdiagnosed: %v", value, err)
		}
	}
}

func TestRepoListConcurrencyRejectsNonintegerAliasesAndMerges(t *testing.T) {
	for _, settings := range []string{
		"tagging: {concurrency: &workers 1.5}\nrepo_list: {concurrency: *workers}\n",
		"tagging: &settings {concurrency: 1.0}\nrepo_list: *settings\n",
		"repo_list:\n  <<: {concurrency: 1.5}\n",
		"repo_list:\n  <<: &settings {concurrency: 1.0}\n",
		"repo_list:\n  <<: [{concurrency: 1.5}]\n",
		"tagging: &settings {concurrency: 1.5}\nrepo_list:\n  <<: *settings\n",
		"<<: {repo_list: {concurrency: 1.5}}\n",
		"tagging:\n  ? &worker_key concurrency\n  : 1\nrepo_list:\n  ? *worker_key\n  : 1.5\n",
		"gitlab: {url: &section_key repo_list}\n? *section_key\n: {concurrency: 1.5}\n",
	} {
		if _, err := Parse(strings.NewReader("version: 1\n" + settings)); err == nil || !strings.Contains(err.Error(), "repo_list.concurrency must be an integer") {
			t.Errorf("noninteger repo-list concurrency bypassed scalar validation: settings=%q error=%v", settings, err)
		}
	}
}

func TestRepoListConfigurationRejectsUnknownFields(t *testing.T) {
	for _, settings := range []string{
		"repo_list: {workers: 8}\n",
		"repo_list: {concurrency: 8, timeout: 2m}\n",
		"repo_list: {concurrency: 8, repositories: []}\n",
	} {
		if _, err := Parse(strings.NewReader("version: 1\n" + settings)); err == nil || !strings.Contains(err.Error(), "field ") {
			t.Errorf("unknown repo-list field was accepted: settings=%q error=%v", settings, err)
		}
	}
}

func TestRepoListValidationIsIndependentOfOtherOperations(t *testing.T) {
	cfg := mustParse(t, "version: 1\nrepo_list: {concurrency: 3}\n")
	cfg.Tagging.Concurrency = 0
	cfg.Building.Concurrency = 0
	cfg.Release.Concurrency = 0
	cfg.ImageDeletion.Concurrency = 0
	if err := cfg.ValidateRepoList(); err != nil {
		t.Fatalf("unrelated operation settings blocked repo-list validation: %v", err)
	}
	cfg.RepoList.Concurrency = 0
	if err := cfg.ValidateRepoList(); err == nil || !strings.Contains(err.Error(), "repo_list.concurrency") {
		t.Fatalf("direct repo-list validation did not reject its own invalid setting: %v", err)
	}
}

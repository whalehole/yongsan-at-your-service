package release

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Document is the editable release-notes YAML produced by a release scan.
type Document struct {
	SchemaVersion int                    `yaml:"schema_version"`
	Release       Metadata               `yaml:"release"`
	Scan          ScanMetadata           `yaml:"scan"`
	Changes       []Change               `yaml:"changes" json:"changes"`
	Components    []Component            `yaml:"components"`
	ScanResults   []RepositoryScanResult `yaml:"scan_results"`
	UpgradeNotes  []string               `yaml:"upgrade_notes"`
	KnownIssues   []string               `yaml:"known_issues"`
}

// AuthorGroup is the author-first YAML view used for editable scan drafts.
// ReadDocument joins these commits back into their component repositories.
type AuthorGroup struct {
	Author  string         `yaml:"author"`
	Commits []AuthorCommit `yaml:"commits"`
}

type AuthorCommit struct {
	Project string `yaml:"project"`
	Commit  `yaml:",inline"`
}

type Metadata struct {
	Title       string `yaml:"title"`
	Version     string `yaml:"version"`
	Environment string `yaml:"environment"`
	DateTime    string `yaml:"date_time"`
	Date        string `yaml:"date,omitempty"`
	Summary     string `yaml:"summary"`
	Draft       bool   `yaml:"draft"`
	From        string `yaml:"from,omitempty"`
	To          string `yaml:"to"`
}

// RepositoryScanResult records a repository with no editable commit entries.
type RepositoryScanResult struct {
	Project string `yaml:"project"`
	Status  string `yaml:"status"`
	Error   string `yaml:"error,omitempty"`
}

// RepositoryResults returns the complete scan coverage in document order.
// Compact results are converted without inventing references or commit data.
func (d Document) RepositoryResults() []Component {
	results := make([]Component, 0, len(d.Components)+len(d.ScanResults))
	for _, component := range d.Components {
		if component.Commits != nil {
			component.Commits = append([]Commit{}, component.Commits...)
		}
		results = append(results, component)
	}
	for _, result := range d.ScanResults {
		results = append(results, Component{Project: result.Project, Status: result.Status, Error: result.Error, Commits: []Commit{}})
	}
	return results
}

// ValidateMetadata checks user-supplied release time metadata. Scan timestamps
// and the former date-only field do not determine a release date and time.
func ValidateMetadata(metadata Metadata) error {
	if metadata.DateTime != "" {
		if _, err := time.Parse(time.RFC3339, metadata.DateTime); err != nil || !releaseDateTimePattern.MatchString(metadata.DateTime) {
			return errors.New("release.date_time must be an RFC3339 date and time with a timezone, for example 2026-11-28T10:00:00+08:00")
		}
	}
	return nil
}

// time.Parse also accepts single-digit hours and out-of-range zone components;
// this pattern keeps user-supplied metadata within RFC3339's explicit syntax.
var releaseDateTimePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]+)?(?:Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])$`)

type ScanMetadata struct {
	StartedAt   string `yaml:"started_at"`
	FinishedAt  string `yaml:"finished_at"`
	Concurrency int    `yaml:"concurrency"`
	Timeout     string `yaml:"timeout"`
	Total       int    `yaml:"total"`
	Changed     int    `yaml:"changed"`
	Unchanged   int    `yaml:"unchanged"`
	Failed      int    `yaml:"failed"`
}

// Separate input shapes accept the former commit "change" key without adding
// an alias to canonical output or bypassing the decoder's strict field checks.
type documentInput struct {
	SchemaVersion int                     `yaml:"schema_version"`
	Release       Metadata                `yaml:"release"`
	Scan          ScanMetadata            `yaml:"scan"`
	Changes       []Change                `yaml:"changes"`
	Authors       []*authorGroupInput     `yaml:"authors"`
	Components    []componentInput        `yaml:"components"`
	ScanResults   []*RepositoryScanResult `yaml:"scan_results"`
	UpgradeNotes  []string                `yaml:"upgrade_notes"`
	KnownIssues   []string                `yaml:"known_issues"`
}

type componentInput struct {
	Project    string        `yaml:"project"`
	FromRef    string        `yaml:"from_ref"`
	ToRef      string        `yaml:"to_ref"`
	FromCommit string        `yaml:"from_commit"`
	ToCommit   string        `yaml:"to_commit"`
	ToKind     string        `yaml:"to_kind"`
	Status     string        `yaml:"status"`
	Error      string        `yaml:"error"`
	Commits    []commitInput `yaml:"commits"`
	Duration   string        `yaml:"duration"`
}

type commitInput struct {
	Commit       `yaml:",inline"`
	LegacyChange *int64 `yaml:"change"`
}

type authorGroupInput struct {
	Author  string               `yaml:"author"`
	Commits []*authorCommitInput `yaml:"commits"`
}

type authorCommitInput struct {
	Project     string `yaml:"project"`
	commitInput `yaml:",inline"`
}

func (input documentInput) document() (Document, error) {
	document := Document{
		SchemaVersion: input.SchemaVersion, Release: input.Release, Scan: input.Scan,
		Changes: input.Changes, UpgradeNotes: input.UpgradeNotes, KnownIssues: input.KnownIssues,
	}
	if input.ScanResults != nil {
		document.ScanResults = make([]RepositoryScanResult, len(input.ScanResults))
	}
	for i, result := range input.ScanResults {
		if result != nil {
			document.ScanResults[i] = *result
		}
	}
	if input.Components != nil {
		document.Components = make([]Component, len(input.Components))
	}
	for i, inputComponent := range input.Components {
		component := Component{
			Project: inputComponent.Project, FromRef: inputComponent.FromRef, ToRef: inputComponent.ToRef,
			FromCommit: inputComponent.FromCommit, ToCommit: inputComponent.ToCommit, ToKind: inputComponent.ToKind,
			Status: inputComponent.Status, Error: inputComponent.Error, Duration: inputComponent.Duration,
		}
		if inputComponent.Commits != nil {
			component.Commits = make([]Commit, len(inputComponent.Commits))
		}
		for j, inputCommit := range inputComponent.Commits {
			component.Commits[j] = inputCommit.Commit
			if inputCommit.Change == nil {
				component.Commits[j].Change = inputCommit.LegacyChange
			}
		}
		document.Components[i] = component
	}
	if len(input.Authors) > 0 {
		indices := make(map[string]int, len(document.Components))
		for i, component := range document.Components {
			if _, duplicate := indices[component.Project]; duplicate {
				return Document{}, fmt.Errorf("components[%d].project duplicates repository %q; authors requires unique component projects", i, component.Project)
			}
			if len(component.Commits) > 0 {
				return Document{}, errors.New("authors cannot be combined with nonempty components[].commits; keep editable commits in one location")
			}
			indices[component.Project] = i
		}
		type commitKey struct{ project, sha string }
		seen := make(map[commitKey]bool)
		for i, group := range input.Authors {
			if group == nil {
				return Document{}, fmt.Errorf("authors[%d] must be an author group", i)
			}
			for j, entry := range group.Commits {
				if entry == nil || strings.TrimSpace(entry.Project) == "" {
					return Document{}, fmt.Errorf("authors[%d].commits[%d].project is required", i, j)
				}
				index, exists := indices[entry.Project]
				if !exists {
					return Document{}, fmt.Errorf("authors[%d].commits[%d].project %q does not match a repository in components", i, j, entry.Project)
				}
				commit := entry.Commit
				if commit.Change == nil {
					commit.Change = entry.LegacyChange
				}
				if commit.Author != "" && commit.Author != group.Author {
					return Document{}, fmt.Errorf("authors[%d].commits[%d].author must match its parent author", i, j)
				}
				key := commitKey{project: entry.Project, sha: strings.ToLower(commit.SHA)}
				if seen[key] {
					return Document{}, fmt.Errorf("authors[%d].commits[%d] duplicates commit %q in repository %q", i, j, commit.SHA, entry.Project)
				}
				seen[key] = true
				commit.Author = group.Author
				document.Components[index].Commits = append(document.Components[index].Commits, commit)
			}
		}
	}
	return document, nil
}

// Resolve validation locations in the editable source layout. This is called
// only on error, after document() has checked all author/project associations.
func (input documentInput) commitPath(component, commit int) string {
	if len(input.Authors) > 0 {
		project := input.Components[component].Project
		position := 0
		for i, group := range input.Authors {
			for j, entry := range group.Commits {
				if entry.Project != project {
					continue
				}
				if position == commit {
					return fmt.Sprintf("authors[%d].commits[%d]", i, j)
				}
				position++
			}
		}
	}
	return componentCommitPath(component, commit)
}

func componentCommitPath(component, commit int) string {
	return fmt.Sprintf("components[%d].commits[%d]", component, commit)
}

// ReadDocument reads one strict release-notes document. It preserves edited
// commit text and annotations, including empty lists for no-change releases.
func ReadDocument(reader io.Reader) (Document, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return Document{}, fmt.Errorf("read release-notes YAML: %w", err)
	}
	var source yaml.Node
	if err := yaml.Unmarshal(data, &source); err != nil {
		return Document{}, fmt.Errorf("decode release-notes YAML: %w", err)
	}
	if err := validateAnnotationScalars(&source); err != nil {
		return Document{}, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var input *documentInput
	if err := decoder.Decode(&input); err != nil {
		if errors.Is(err, io.EOF) {
			return Document{}, errors.New("release-notes document is empty")
		}
		return Document{}, fmt.Errorf("decode release-notes YAML: %w", err)
	}
	if input == nil {
		return Document{}, errors.New("release-notes document is empty or null")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return Document{}, fmt.Errorf("decode trailing release-notes YAML: %w", err)
		}
		return Document{}, errors.New("only one release-notes YAML document is allowed")
	}
	document, err := input.document()
	if err != nil {
		return Document{}, err
	}
	if document.SchemaVersion != 1 {
		return Document{}, errors.New("release-notes schema_version must be 1")
	}
	if strings.TrimSpace(document.Release.Version) == "" {
		return Document{}, errors.New("release.version is required in the release-notes document")
	}
	for i, component := range document.Components {
		if strings.TrimSpace(component.Project) == "" {
			return Document{}, fmt.Errorf("components[%d].project is required", i)
		}
		switch component.Status {
		case "changed", "unchanged", "failed":
		default:
			return Document{}, fmt.Errorf("components[%d].status must be changed, unchanged, or failed", i)
		}
	}
	document, err = normalizeChanges(document, input.commitPath)
	if err != nil {
		return Document{}, err
	}
	if document.Changes == nil {
		document.Changes = []Change{}
	}
	if document.ScanResults == nil {
		document.ScanResults = []RepositoryScanResult{}
	}
	return document, nil
}

// NormalizeChanges returns a copy with linked legacy commit event IDs migrated
// onto their release-wide change. It never changes the caller's slices or IDs.
// Unlinked legacy event IDs remain available for older-file grouping fallback.
func NormalizeChanges(document Document) (Document, error) {
	return normalizeChanges(document, componentCommitPath)
}

func normalizeChanges(document Document, commitPath func(int, int) string) (Document, error) {
	if err := ValidateMetadata(document.Release); err != nil {
		return Document{}, err
	}
	if err := validateScanResults(document); err != nil {
		return Document{}, err
	}
	if err := validateChanges(document, commitPath); err != nil {
		return Document{}, err
	}
	if document.Changes != nil {
		document.Changes = append([]Change{}, document.Changes...)
	}
	if document.Components != nil {
		document.Components = append([]Component{}, document.Components...)
	}
	if document.ScanResults != nil {
		document.ScanResults = append([]RepositoryScanResult{}, document.ScanResults...)
	}
	indices := make(map[int64]int, len(document.Changes))
	for i, change := range document.Changes {
		indices[change.ID] = i
	}
	for i := range document.Components {
		component := &document.Components[i]
		if component.Commits != nil {
			component.Commits = append([]Commit{}, component.Commits...)
		}
		for j := range component.Commits {
			commit := &component.Commits[j]
			if commit.Change == nil {
				continue
			}
			index := indices[*commit.Change]
			change := &document.Changes[index]
			for _, event := range []struct {
				name   string
				legacy *int64
				target **int64
			}{
				{"change_request", commit.ChangeRequest, &change.ChangeRequest},
				{"incident", commit.Incident, &change.Incident},
			} {
				if event.legacy == nil {
					continue
				}
				if *event.target != nil && **event.target != *event.legacy {
					return Document{}, fmt.Errorf("%s.%s conflicts with changes[%d].%s for release-wide change ID %d", commitPath(i, j), event.name, index, event.name, change.ID)
				}
				if *event.target == nil {
					*event.target = event.legacy
				}
			}
			commit.ChangeRequest, commit.Incident = nil, nil
		}
	}
	return document, nil
}

func validateScanResults(document Document) error {
	components := make(map[string]bool, len(document.Components))
	for _, component := range document.Components {
		components[component.Project] = true
	}
	seen := make(map[string]bool, len(document.ScanResults))
	for i, result := range document.ScanResults {
		if strings.TrimSpace(result.Project) == "" {
			return fmt.Errorf("scan_results[%d].project is required", i)
		}
		switch result.Status {
		case "unchanged", "failed":
		default:
			return fmt.Errorf("scan_results[%d].status must be unchanged or failed", i)
		}
		if seen[result.Project] {
			return fmt.Errorf("scan_results[%d].project duplicates repository %q in scan_results", i, result.Project)
		}
		if components[result.Project] {
			return fmt.Errorf("scan_results[%d].project duplicates repository %q in components", i, result.Project)
		}
		seen[result.Project] = true
	}
	return nil
}

// ValidateChanges checks release-wide change definitions and commit references.
// It can also validate documents constructed in memory before rendering them.
func ValidateChanges(document Document) error {
	return validateChanges(document, componentCommitPath)
}

func validateChanges(document Document, commitPath func(int, int) string) error {
	ids := make(map[int64]bool, len(document.Changes))
	for i, change := range document.Changes {
		if change.ID <= 0 {
			return fmt.Errorf("changes[%d].id must be a positive integer", i)
		}
		if ids[change.ID] {
			return fmt.Errorf("changes[%d].id duplicates release-wide change ID %d", i, change.ID)
		}
		if strings.TrimSpace(change.Description) == "" {
			return fmt.Errorf("changes[%d].description is required", i)
		}
		ids[change.ID] = true
	}
	for i, component := range document.Components {
		for j, commit := range component.Commits {
			if commit.Change == nil {
				continue
			}
			if *commit.Change <= 0 {
				return fmt.Errorf("%s.change_id must be a positive integer or null", commitPath(i, j))
			}
			if !ids[*commit.Change] {
				return fmt.Errorf("%s.change_id references undefined release-wide change ID %d", commitPath(i, j), *commit.Change)
			}
		}
	}
	return nil
}

// Inspect annotations before decoding int64 fields: yaml.v3 otherwise accepts
// floating-point scalars by truncating them, which could select the wrong ID.
// This pass leaves strict field validation to the typed decoder above.
func validateAnnotationScalars(root *yaml.Node) error {
	visited := map[*yaml.Node]bool{}
	var walk func(*yaml.Node, string) error
	walk = func(node *yaml.Node, path string) error {
		node = annotationNode(node)
		if node == nil || visited[node] {
			return nil
		}
		visited[node] = true
		switch node.Kind {
		case yaml.MappingNode:
			if commitAnnotationPath(path) {
				legacy, canonical := commitChangeAliases(node)
				if legacy && canonical {
					return fmt.Errorf("%s cannot contain both change and change_id; use change_id", path)
				}
			}
			for i := 0; i+1 < len(node.Content); i += 2 {
				key, value := annotationNode(node.Content[i]), node.Content[i+1]
				field := ""
				if key != nil {
					field = key.Value
				}
				if field == "<<" {
					merged := annotationNode(value)
					if merged != nil && merged.Kind == yaml.SequenceNode {
						for _, entry := range merged.Content {
							if err := walk(entry, path); err != nil {
								return err
							}
						}
					} else if err := walk(value, path); err != nil {
						return err
					}
					continue
				}
				location := field
				if path != "" {
					location = path + "." + field
				}
				if field == "change_request" || field == "incident" {
					scalar := annotationNode(value)
					if scalar == nil || scalar.Kind != yaml.ScalarNode || scalar.ShortTag() != "!!int" && scalar.ShortTag() != "!!null" {
						return fmt.Errorf("%s must be an integer or null", location)
					}
				}
				if (field == "change" || field == "change_id") && commitAnnotationPath(path) {
					scalar := annotationNode(value)
					if scalar == nil || scalar.Kind != yaml.ScalarNode || scalar.ShortTag() != "!!int" && scalar.ShortTag() != "!!null" {
						return fmt.Errorf("%s must be an integer or null", location)
					}
				}
				if sequenceEntryPath(path, "changes") && (field == "id" || field == "breaking") {
					scalar, tag, kind := annotationNode(value), "!!int", "an integer"
					if field == "breaking" {
						tag, kind = "!!bool", "a boolean"
					}
					if scalar == nil || scalar.Kind != yaml.ScalarNode || scalar.ShortTag() != tag {
						return fmt.Errorf("%s must be %s", location, kind)
					}
				}
				if err := walk(value, location); err != nil {
					return err
				}
			}
		case yaml.SequenceNode:
			for i, child := range node.Content {
				if err := walk(child, fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		case yaml.DocumentNode:
			for _, child := range node.Content {
				if err := walk(child, path); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(root, "")
}

func commitChangeAliases(root *yaml.Node) (legacy, canonical bool) {
	visited := make(map[*yaml.Node]bool)
	var walk func(*yaml.Node)
	walk = func(node *yaml.Node) {
		node = annotationNode(node)
		if node == nil || visited[node] {
			return
		}
		visited[node] = true
		switch node.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(node.Content); i += 2 {
				key := annotationNode(node.Content[i])
				if key == nil {
					continue
				}
				switch key.Value {
				case "change":
					legacy = true
				case "change_id":
					canonical = true
				case "<<":
					walk(node.Content[i+1])
				}
			}
		case yaml.SequenceNode:
			for _, child := range node.Content {
				walk(child)
			}
		}
	}
	walk(root)
	return legacy, canonical
}

func sequenceEntryPath(path, sequence string) bool {
	entry, found := strings.CutPrefix(path, sequence+"[")
	if !found || !strings.HasSuffix(entry, "]") {
		return false
	}
	index := strings.TrimSuffix(entry, "]")
	if index == "" {
		return false
	}
	for _, ch := range index {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func commitAnnotationPath(path string) bool {
	component, commit, found := strings.Cut(path, ".commits")
	return found && (sequenceEntryPath(component, "components") || sequenceEntryPath(component, "authors")) && sequenceEntryPath(commit, "")
}

func annotationNode(node *yaml.Node) *yaml.Node {
	seen := map[*yaml.Node]bool{}
	for node != nil && node.Kind == yaml.AliasNode {
		if seen[node] {
			return nil
		}
		seen[node] = true
		node = node.Alias
	}
	return node
}

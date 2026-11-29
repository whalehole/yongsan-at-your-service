package release

import (
	_ "embed"
	"html/template"
	"io"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

//go:embed release.html.tmpl
var releaseHTML string

type htmlGrouping struct {
	By       GroupBy
	Label    string
	Selected bool
	Groups   []CommitGroup
}

type htmlRepository struct {
	Component
	Label, Class string
	Compact      bool
}

type htmlChange struct {
	Change
	Commits      int
	Repositories []string
}

type htmlStatistics struct {
	Repositories, Commits, ChangeRequests, Incidents int
	Changed, Unchanged, Failed                       int
	BreakingChanges                                  int
}

// RenderHTML produces a standalone release document. All input text is escaped;
// the embedded script switches already-rendered views without interpolating it.
func RenderHTML(writer io.Writer, document Document, by GroupBy) error {
	by, err := ParseGroupBy(string(by))
	if err != nil {
		return err
	}
	document, err = NormalizeChanges(document)
	if err != nil {
		return err
	}
	data := struct {
		Document
		Title, InitialLabel string
		Views               []htmlGrouping
		Repositories        []htmlRepository
		ChangeOverview      []htmlChange
		Stats               htmlStatistics
	}{Document: document, Title: document.Release.Title}
	if data.Title == "" {
		data.Title = "Release " + document.Release.Version
		if document.Release.Version == "" {
			data.Title = "Release notes"
		}
	}
	changeRequests, incidents := map[int64]bool{}, map[int64]bool{}
	changeIndices := make(map[int64]int, len(document.Changes))
	changeRepositories := make(map[int64]map[string]bool, len(document.Changes))
	for i, change := range document.Changes {
		changeIndices[change.ID] = i
		changeRepositories[change.ID] = map[string]bool{}
		data.ChangeOverview = append(data.ChangeOverview, htmlChange{Change: change})
		if change.Breaking {
			data.Stats.BreakingChanges++
		}
		if change.ChangeRequest != nil {
			changeRequests[*change.ChangeRequest] = true
		}
		if change.Incident != nil {
			incidents[*change.Incident] = true
		}
	}
	repositoryResults := document.RepositoryResults()
	data.Stats.Repositories = len(repositoryResults)
	for i, component := range repositoryResults {
		repository := htmlRepository{Component: component, Compact: i >= len(document.Components)}
		switch component.Status {
		case "changed":
			data.Stats.Changed++
			repository.Label, repository.Class = "New commits", "complete"
		case "unchanged":
			data.Stats.Unchanged++
			repository.Label, repository.Class = "No new commits", "neutral"
		default:
			data.Stats.Failed++
			repository.Label, repository.Class = "Incomplete", "incomplete"
		}
		data.Repositories = append(data.Repositories, repository)
		data.Stats.Commits += len(component.Commits)
		for _, commit := range component.Commits {
			if commit.Change != nil {
				index := changeIndices[*commit.Change]
				data.ChangeOverview[index].Commits++
				if !changeRepositories[*commit.Change][component.Project] {
					changeRepositories[*commit.Change][component.Project] = true
					data.ChangeOverview[index].Repositories = append(data.ChangeOverview[index].Repositories, component.Project)
				}
			}
			if commit.Change == nil && commit.ChangeRequest != nil {
				changeRequests[*commit.ChangeRequest] = true
			}
			if commit.Change == nil && commit.Incident != nil {
				incidents[*commit.Incident] = true
			}
		}
	}
	for i := range data.ChangeOverview {
		sort.Strings(data.ChangeOverview[i].Repositories)
	}
	data.Stats.ChangeRequests, data.Stats.Incidents = len(changeRequests), len(incidents)
	for _, view := range []struct {
		by    GroupBy
		label string
	}{
		{GroupRepository, "Repository"}, {GroupChangeRequest, "Change request"},
		{GroupIncident, "Incident"}, {GroupRemarks, "Remarks"}, {GroupAuthor, "Author"},
		{GroupChange, "Change"},
	} {
		selected := view.by == by
		if selected {
			data.InitialLabel = view.label
		}
		data.Views = append(data.Views, htmlGrouping{By: view.by, Label: view.label, Selected: selected, Groups: GroupCommits(document, view.by)})
	}
	return releaseHTMLTemplate.Execute(writer, data)
}

func safeCommitURL(value string) string {
	if value == "" || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\x00\r\n\t") {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Opaque != "" || parsed.Hostname() == "" || parsed.User != nil || (!strings.EqualFold(parsed.Scheme, "https") && !strings.EqualFold(parsed.Scheme, "http")) {
		return ""
	}
	return value
}

var releaseHTMLTemplate = template.Must(template.New("release-notes").Funcs(template.FuncMap{
	"safeURL": safeCommitURL,
	"hasText": func(value string) bool { return strings.TrimSpace(value) != "" },
	"shortSHA": func(value string) string {
		if len(value) > 12 {
			return value[:12]
		}
		return value
	},
	"eventID": func(value *int64) string {
		if value == nil {
			return "Not linked"
		}
		return strconv.FormatInt(*value, 10)
	},
}).Parse(releaseHTML))

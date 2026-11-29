package release

import (
	"fmt"
	"sort"
	"strconv"
)

type GroupBy string

const (
	GroupRepository    GroupBy = "repository"
	GroupChange        GroupBy = "change"
	GroupChangeRequest GroupBy = "change-request"
	GroupIncident      GroupBy = "incident"
	GroupRemarks       GroupBy = "remarks"
	GroupAuthor        GroupBy = "author"
)

func ParseGroupBy(value string) (GroupBy, error) {
	if value == "" {
		return GroupRepository, nil
	}
	group := GroupBy(value)
	switch group {
	case GroupRepository, GroupChange, GroupChangeRequest, GroupIncident, GroupRemarks, GroupAuthor:
		return group, nil
	default:
		return "", fmt.Errorf("invalid grouping %q; choose repository, change, change-request, incident, remarks, or author", value)
	}
}

type GroupedCommit struct {
	Repository string
	Commit     Commit
	Change     *Change
}

type CommitGroup struct {
	Value   string
	Missing bool
	Commits []GroupedCommit
	Change  *Change
}

// GroupCommits keeps groups in first-encounter order and every commit in its
// repository. Commits within each group are sorted by repository path, retaining
// their source order within a repository.
// Empty or unrecognized modes use repository grouping; ParseGroupBy validates
// user-facing options. Remarks and authors match exactly, without normalization.
func GroupCommits(document Document, by GroupBy) []CommitGroup {
	type key struct {
		value   string
		missing bool
		change  int64
	}
	changes := make(map[int64]*Change, len(document.Changes))
	for i := range document.Changes {
		change := &document.Changes[i]
		if change.ID <= 0 {
			continue
		}
		if _, duplicate := changes[change.ID]; duplicate {
			// ReadDocument and RenderHTML reject duplicates. Keep standalone
			// grouping of invalid data from selecting an arbitrary definition.
			changes[change.ID] = nil
		} else {
			changes[change.ID] = change
		}
	}
	groups := make([]CommitGroup, 0)
	indices := map[key]int{}
	for _, component := range document.Components {
		for _, commit := range component.Commits {
			var change *Change
			if commit.Change != nil {
				change = changes[*commit.Change]
			}
			// Linked changes own these annotations. Legacy commit annotations
			// remain usable only for commits without a change reference.
			var changeRequest, incident *int64
			if commit.Change == nil {
				changeRequest, incident = commit.ChangeRequest, commit.Incident
			} else if change != nil {
				changeRequest, incident = change.ChangeRequest, change.Incident
			}
			group := key{value: component.Project}
			switch by {
			case GroupChange:
				switch {
				case commit.Change == nil:
					group.value, group.missing = "No change assigned", true
				case change == nil:
					group.value, group.missing = fmt.Sprintf("Unknown change #%d", *commit.Change), true
				default:
					group.value, group.change = change.Description, change.ID
				}
			case GroupChangeRequest:
				group.value, group.missing = "No change request", changeRequest == nil
				if !group.missing {
					group.value = strconv.FormatInt(*changeRequest, 10)
				}
			case GroupIncident:
				group.value, group.missing = "No incident", incident == nil
				if !group.missing {
					group.value = strconv.FormatInt(*incident, 10)
				}
			case GroupRemarks:
				group.value = commit.Remarks
				if group.value == "" {
					group.value, group.missing = "No remarks", true
				}
			case GroupAuthor:
				group.value = commit.Author
				if group.value == "" {
					group.value, group.missing = "Unknown author", true
				}
			}
			index, exists := indices[group]
			if !exists {
				index = len(groups)
				indices[group] = index
				groups = append(groups, CommitGroup{Value: group.value, Missing: group.missing, Commits: []GroupedCommit{}})
				if by == GroupChange {
					groups[index].Change = change
				}
			}
			groups[index].Commits = append(groups[index].Commits, GroupedCommit{Repository: component.Project, Commit: commit, Change: change})
		}
	}
	for i := range groups {
		sort.SliceStable(groups[i].Commits, func(a, b int) bool {
			return groups[i].Commits[a].Repository < groups[i].Commits[b].Repository
		})
	}
	return groups
}

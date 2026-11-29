package release

import (
	"reflect"
	"testing"
)

func groupID(value int64) *int64 { return &value }

func groupingDocument() Document {
	return Document{Components: []Component{
		{Project: "team/a", Status: "changed", Commits: []Commit{
			{SHA: "a1", Remarks: "Restart", Author: "Ada", ChangeRequest: groupID(7)},
			{SHA: "a2", Incident: groupID(0)},
			{SHA: "a3", Remarks: " Restart", Author: "ada", ChangeRequest: groupID(0), Incident: groupID(17)},
		}},
		{Project: "team/no-change", Status: "unchanged", Commits: []Commit{}},
		{Project: "team/b", Status: "changed", Commits: []Commit{
			{SHA: "b1", Remarks: "Restart", Author: "Ada", ChangeRequest: groupID(7), Incident: groupID(17)},
			{SHA: "b2", Remarks: "Restart ", Author: "Unknown author"},
			{SHA: "b3", Remarks: "No remarks", Author: " Ada ", ChangeRequest: groupID(-1), Incident: groupID(0)},
		}},
		{Project: "team/failed", Status: "failed", Commits: []Commit{{SHA: "f1", Remarks: "restart", Author: " ", ChangeRequest: groupID(0)}}},
	}}
}

func TestGroupCommitsAllModesPreserveExactValuesOrderAndRepository(t *testing.T) {
	type expected struct {
		value   string
		missing bool
		shas    []string
	}
	for _, tc := range []struct {
		by   GroupBy
		want []expected
	}{
		{GroupRepository, []expected{
			{"team/a", false, []string{"a1", "a2", "a3"}}, {"team/b", false, []string{"b1", "b2", "b3"}}, {"team/failed", false, []string{"f1"}},
		}},
		{GroupChangeRequest, []expected{
			{"7", false, []string{"a1", "b1"}}, {"No change request", true, []string{"a2", "b2"}}, {"0", false, []string{"a3", "f1"}}, {"-1", false, []string{"b3"}},
		}},
		{GroupIncident, []expected{
			{"No incident", true, []string{"a1", "b2", "f1"}}, {"0", false, []string{"a2", "b3"}}, {"17", false, []string{"a3", "b1"}},
		}},
		{GroupRemarks, []expected{
			{"Restart", false, []string{"a1", "b1"}}, {"No remarks", true, []string{"a2"}}, {" Restart", false, []string{"a3"}}, {"Restart ", false, []string{"b2"}}, {"No remarks", false, []string{"b3"}}, {"restart", false, []string{"f1"}},
		}},
		{GroupAuthor, []expected{
			{"Ada", false, []string{"a1", "b1"}}, {"Unknown author", true, []string{"a2"}}, {"ada", false, []string{"a3"}}, {"Unknown author", false, []string{"b2"}}, {" Ada ", false, []string{"b3"}}, {" ", false, []string{"f1"}},
		}},
	} {
		t.Run(string(tc.by), func(t *testing.T) {
			document := groupingDocument()
			originals := map[string]GroupedCommit{}
			for _, component := range document.Components {
				for _, commit := range component.Commits {
					originals[commit.SHA] = GroupedCommit{Repository: component.Project, Commit: commit}
				}
			}
			groups := GroupCommits(document, tc.by)
			if len(groups) != len(tc.want) {
				t.Fatalf("groups=%+v want=%+v", groups, tc.want)
			}
			seen := map[string]bool{}
			for i, group := range groups {
				want := tc.want[i]
				if group.Value != want.value || group.Missing != want.missing {
					t.Errorf("group %d=%+v want=%+v", i, group, want)
				}
				var shas []string
				for _, item := range group.Commits {
					shas = append(shas, item.Commit.SHA)
					if seen[item.Commit.SHA] || !reflect.DeepEqual(item, originals[item.Commit.SHA]) {
						t.Fatalf("commit duplicated, changed, or detached from repository: %+v", item)
					}
					seen[item.Commit.SHA] = true
				}
				if !reflect.DeepEqual(shas, want.shas) {
					t.Errorf("group %q commit order=%v want=%v", group.Value, shas, want.shas)
				}
			}
			if len(seen) != len(originals) {
				t.Fatalf("grouping dropped commits: retained=%d original=%d", len(seen), len(originals))
			}
		})
	}
}

func TestGroupingDoesNotDeduplicateSharedCommitSHAsAcrossRepositories(t *testing.T) {
	document := Document{Components: []Component{
		{Project: "team/a", Commits: []Commit{{SHA: "shared", Remarks: "Same deployment"}}},
		{Project: "team/b", Commits: []Commit{{SHA: "shared", Remarks: "Same deployment"}}},
	}}
	groups := GroupCommits(document, GroupRemarks)
	if len(groups) != 1 || len(groups[0].Commits) != 2 || groups[0].Commits[0].Repository != "team/a" || groups[0].Commits[1].Repository != "team/b" {
		t.Fatalf("shared SHA lost repository provenance: %+v", groups)
	}
}

func TestParseGroupByAcceptsOnlyExactOptions(t *testing.T) {
	for _, mode := range []GroupBy{GroupRepository, GroupChange, GroupChangeRequest, GroupIncident, GroupRemarks, GroupAuthor} {
		if got, err := ParseGroupBy(string(mode)); err != nil || got != mode {
			t.Errorf("ParseGroupBy(%q)=%q error=%v", mode, got, err)
		}
	}
	if got, err := ParseGroupBy(""); err != nil || got != GroupRepository {
		t.Fatalf("default grouping=%q error=%v", got, err)
	}
	for _, value := range []string{"Repository", "Change", "changes", "change_request", "remarks ", " remarks", "authors", "unknown"} {
		if got, err := ParseGroupBy(value); err == nil || got != "" {
			t.Errorf("invalid grouping %q accepted: %q error=%v", value, got, err)
		}
	}
}

func TestGroupChangeUsesReleaseWideIDsAndPreservesRepositoryProvenance(t *testing.T) {
	document := Document{
		Changes: []Change{
			{ID: 2, Description: "Fix duplicate REST API request bug"},
			{ID: 1, Description: "Fix duplicate REST API request bug", Breaking: true},
			{ID: 3, Description: "An editorial change without linked commits"},
		},
		Components: []Component{
			{Project: "team/api", Commits: []Commit{
				{SHA: "shared", Title: "Fix request handling", Change: groupID(1)},
				{SHA: "unassigned-a", Title: "Update documentation"},
				{SHA: "other-a", Title: "Fix a separate issue", Change: groupID(2)},
			}},
			{Project: "team/client", Commits: []Commit{
				{SHA: "shared", Title: "Fix client retries", Change: groupID(1)},
				{SHA: "other-b", Title: "Handle another request", Change: groupID(2)},
				{SHA: "unassigned-b", Title: "Update tests"},
			}},
		},
	}
	groups := GroupCommits(document, GroupChange)
	if len(groups) != 3 {
		t.Fatalf("distinct IDs were merged, unassigned commits were lost, or an empty group was added: %+v", groups)
	}
	for i, want := range []struct {
		id      int64
		missing bool
		shas    []string
	}{
		{id: 1, shas: []string{"shared", "shared"}},
		{missing: true, shas: []string{"unassigned-a", "unassigned-b"}},
		{id: 2, shas: []string{"other-a", "other-b"}},
	} {
		group := groups[i]
		if group.Missing != want.missing || len(group.Commits) != 2 {
			t.Fatalf("group %d lost membership: %+v", i, group)
		}
		if want.missing {
			if group.Change != nil || group.Value != "No change assigned" {
				t.Fatalf("unassigned group was incorrectly linked: %+v", group)
			}
		} else if group.Change == nil || group.Change.ID != want.id || group.Change.Breaking != (want.id == 1) || group.Value != document.Changes[0].Description {
			t.Fatalf("group %d lost its release-wide change definition: %+v", i, group)
		}
		for j, item := range group.Commits {
			if item.Commit.SHA != want.shas[j] || item.Repository != document.Components[j].Project {
				t.Fatalf("commit order or shared-SHA provenance was lost: %+v", item)
			}
			if want.missing && item.Change != nil || !want.missing && (item.Change == nil || item.Change.ID != want.id) {
				t.Fatalf("commit %s has the wrong resolved change metadata: %+v", item.Commit.SHA, item)
			}
		}
	}
	// Equal descriptions refer to different editorial changes, so they must not
	// be collapsed merely because their heading text is identical.
	if groups[0].Value != groups[2].Value || groups[0].Change.ID == groups[2].Change.ID {
		t.Fatal("test did not retain separate changes with the same description")
	}
	for _, mode := range []GroupBy{GroupRepository, GroupChangeRequest, GroupIncident, GroupRemarks, GroupAuthor} {
		count := 0
		for _, group := range GroupCommits(document, mode) {
			if group.Change != nil {
				t.Errorf("%s grouping incorrectly attached a change to its group header", mode)
			}
			for _, item := range group.Commits {
				count++
				if item.Commit.Change == nil {
					if item.Change != nil {
						t.Errorf("%s grouping assigned an unlinked commit", mode)
					}
				} else if item.Change == nil || item.Change.ID != *item.Commit.Change {
					t.Errorf("%s grouping lost commit change metadata: %+v", mode, item)
				}
			}
		}
		if count != 6 {
			t.Errorf("%s grouping dropped or duplicated linked commits: %d", mode, count)
		}
	}
}

func TestGroupChangeKeepsMissingLiteralAndInvalidReferencesDistinct(t *testing.T) {
	document := Document{
		Changes: []Change{
			{ID: 1, Description: "No change assigned"},
			{ID: 2, Description: "First conflicting definition"},
			{ID: 2, Description: "Second conflicting definition"},
		},
		Components: []Component{{Project: "team/service", Commits: []Commit{
			{SHA: "missing"}, {SHA: "literal", Change: groupID(1)},
			{SHA: "unknown", Change: groupID(99)}, {SHA: "ambiguous", Change: groupID(2)},
		}}},
	}
	groups := GroupCommits(document, GroupChange)
	if len(groups) != 4 || !groups[0].Missing || groups[0].Value != "No change assigned" || groups[1].Missing || groups[1].Change == nil || groups[1].Change.ID != 1 {
		t.Fatalf("missing and literal descriptions were merged: %+v", groups)
	}
	for i, want := range []string{"Unknown change #99", "Unknown change #2"} {
		group := groups[i+2]
		if !group.Missing || group.Value != want || group.Change != nil || len(group.Commits) != 1 || group.Commits[0].Change != nil {
			t.Fatalf("invalid programmatic reference was dropped or associated with an arbitrary definition: %+v", group)
		}
	}
}

func TestGroupCommitsSortsRepositoriesStablyInEveryGroupingWithoutMutatingInput(t *testing.T) {
	fixture := func() Document {
		commit := func(sha string) Commit {
			return Commit{SHA: sha, Change: groupID(1), Author: "Shared author", Remarks: "Shared remarks"}
		}
		return Document{
			Changes: []Change{{ID: 1, Description: "Shared change", ChangeRequest: groupID(71), Incident: groupID(19)}},
			Components: []Component{
				{Project: "team/z-service", Commits: []Commit{commit("z-first"), commit("z-second")}},
				{Project: "team/a-service", Commits: []Commit{commit("a-first"), commit("a-second")}},
				{Project: "team/m-service", Commits: []Commit{commit("m-first"), commit("m-second")}},
				{Project: "team/z-service", Commits: []Commit{commit("z-third")}},
			},
		}
	}
	for _, mode := range []GroupBy{GroupRepository, GroupChange, GroupChangeRequest, GroupIncident, GroupRemarks, GroupAuthor} {
		t.Run(string(mode), func(t *testing.T) {
			document, before := fixture(), fixture()
			groups := GroupCommits(document, mode)
			if !reflect.DeepEqual(document, before) {
				t.Fatal("group sorting mutated the YAML document or original commit slices")
			}
			if mode == GroupRepository {
				if len(groups) != 3 || groups[0].Value != "team/z-service" || groups[1].Value != "team/a-service" || groups[2].Value != "team/m-service" {
					t.Fatalf("sorting commits changed the first-encounter group order: %+v", groups)
				}
				for i, want := range [][]string{{"z-first", "z-second", "z-third"}, {"a-first", "a-second"}, {"m-first", "m-second"}} {
					var actual []string
					for _, item := range groups[i].Commits {
						actual = append(actual, item.Commit.SHA)
					}
					if !reflect.DeepEqual(actual, want) {
						t.Fatalf("within-repository source order changed: got=%v want=%v", actual, want)
					}
				}
				return
			}
			if len(groups) != 1 {
				t.Fatalf("shared grouping unexpectedly split: %+v", groups)
			}
			var actual []string
			for _, item := range groups[0].Commits {
				actual = append(actual, item.Commit.SHA)
			}
			want := []string{"a-first", "a-second", "m-first", "m-second", "z-first", "z-second", "z-third"}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("commits were not sorted stably by full repository path: got=%v want=%v", actual, want)
			}
		})
	}
}

func TestEventGroupingUsesChangeAnnotationsAndFallsBackOnlyForUnlinkedCommits(t *testing.T) {
	document := Document{
		Changes: []Change{
			{ID: 1, Description: "Shared remediation", ChangeRequest: groupID(256), Incident: groupID(128)},
			{ID: 2, Description: "A change with no linked external records"},
		},
		Components: []Component{
			{Project: "team/z-api", Commits: []Commit{
				{SHA: "linked-z", Change: groupID(1), ChangeRequest: groupID(999), Incident: groupID(998)},
				{SHA: "empty-change", Change: groupID(2), ChangeRequest: groupID(997), Incident: groupID(996)},
				{SHA: "legacy", ChangeRequest: groupID(256), Incident: groupID(128)},
				{SHA: "unknown", Change: groupID(100), ChangeRequest: groupID(995), Incident: groupID(994)},
			}},
			{Project: "team/a-client", Commits: []Commit{{SHA: "linked-a", Change: groupID(1)}}},
		},
	}
	for _, tc := range []struct {
		mode           GroupBy
		value, missing string
	}{
		{GroupChangeRequest, "256", "No change request"},
		{GroupIncident, "128", "No incident"},
	} {
		t.Run(string(tc.mode), func(t *testing.T) {
			groups := GroupCommits(document, tc.mode)
			if len(groups) != 2 || groups[0].Value != tc.value || groups[0].Missing || groups[1].Value != tc.missing || !groups[1].Missing {
				t.Fatalf("change-level IDs were ignored or stale linked-commit IDs were used: %+v", groups)
			}
			var linked, missing []string
			for _, item := range groups[0].Commits {
				linked = append(linked, item.Commit.SHA)
			}
			for _, item := range groups[1].Commits {
				missing = append(missing, item.Commit.SHA)
			}
			if !reflect.DeepEqual(linked, []string{"linked-a", "linked-z", "legacy"}) || !reflect.DeepEqual(missing, []string{"empty-change", "unknown"}) {
				t.Fatalf("cross-repository change IDs, legacy fallback, or stable sorting failed: linked=%v missing=%v", linked, missing)
			}
		})
	}
}

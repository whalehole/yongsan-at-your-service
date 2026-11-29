package release

import (
	"bytes"
	stdhtml "html"
	"regexp"
	"strings"
	"testing"
)

func changeHTMLFixture() Document {
	document := htmlFixture()
	document.Changes = []Change{
		{ID: 42, Description: "Fix duplicate REST API request bug", ChangeRequest: groupID(256), Incident: groupID(128)},
		{ID: 9, Description: "Remove the deprecated request format", Breaking: true, BreakingNotes: "Update all clients to API v2 before deploying.\nThe old request format is no longer accepted."},
		{ID: 81, Description: "Prepare the new deployment contract", Breaking: true},
	}
	for i := range document.Components {
		for j := range document.Components[i].Commits {
			document.Components[i].Commits[j].ChangeRequest = nil
			document.Components[i].Commits[j].Incident = nil
		}
	}
	document.Components[0].Commits[0].Change = groupID(42)
	document.Components[0].Commits[1].Change = groupID(9)
	document.Components[1].Commits[0].Change = groupID(42)
	document.Components[1].Commits = append(document.Components[1].Commits, Commit{
		SHA: strings.Repeat("e", 40), Title: "docs: update release instructions",
	})
	return document
}

func TestReleaseHTMLChangesSpanRepositoriesAndRetainUnassignedCommits(t *testing.T) {
	document := changeHTMLFixture()
	output := renderTestHTML(t, document, GroupChange)
	if !strings.Contains(output, `<option value="change" selected>Change</option>`) {
		t.Fatal("the Change grouping was not selected")
	}
	overview := output[strings.Index(output, `<section class="change-overview"`):]
	overview = overview[:strings.Index(overview, "</section>")]
	for _, required := range []string{
		`id="change-42"`, `id="change-9"`, `id="change-81"`, "Fix duplicate REST API request bug",
		"2 linked commits", "platform/checkout", "platform/worker", "No commits linked yet.",
		`class="badge breaking-change">Breaking</span>`,
		`<strong>Change request</strong>256`, `<strong>Incident</strong>128`,
		document.Changes[1].BreakingNotes, "Breaking change notes",
	} {
		if !strings.Contains(overview, required) {
			t.Errorf("release-wide overview omitted %q", required)
		}
	}
	if strings.Count(output, `id="change-42"`) != 1 || strings.Index(overview, `id="change-42"`) > strings.Index(overview, `id="change-9"`) {
		t.Fatal("change anchors were duplicated or definitions were reordered")
	}
	view := viewHTML(t, output, GroupChange)
	for _, required := range []string{
		`class="group-kicker">Change · #42</p>`, `class="group-kicker">Change · #9</p>`,
		`class="group-value">No change assigned</h3>`, `class="group-count">2 commits</span>`,
		"feat: improve checkout", "fix: retry settlement", "docs: update release instructions",
	} {
		if !strings.Contains(view, required) {
			t.Errorf("Change view omitted %q", required)
		}
	}
	for _, mode := range []GroupBy{GroupRepository, GroupChangeRequest, GroupIncident, GroupRemarks, GroupAuthor, GroupChange} {
		view := viewHTML(t, output, mode)
		if strings.Count(view, `<article class="commit">`) != 4 {
			t.Errorf("grouping %s lost a commit", mode)
		}
		for _, commit := range regexp.MustCompile(`(?s)<article class="commit">(.*?)</article>`).FindAllString(view, -1) {
			for _, removed := range []string{`<strong>Change</strong>`, `<strong>Change request</strong>`, `<strong>Incident</strong>`, `href="#change-`} {
				if strings.Contains(commit, removed) {
					t.Errorf("grouping %s still shows removed per-commit tag %q", mode, removed)
				}
			}
			if !strings.Contains(commit, `<strong>Author</strong>`) || strings.Contains(commit, document.Changes[1].BreakingNotes) {
				t.Error("author tag was removed or breaking notes leaked into a commit component")
			}
		}
	}
	if document.Components[0].Commits[0].Remarks != "  Improve checkout  " || *document.Components[1].Commits[0].Change != 42 {
		t.Fatal("rendering modified commit annotations")
	}
}

func TestReleaseHTMLChangesEscapeDescriptionsAndValidateBeforeWriting(t *testing.T) {
	document := changeHTMLFixture()
	document.Changes[0].Description = `<img src=x onerror="bad"> & a "quoted" change`
	document.Changes[1].BreakingNotes = `<script>unsafe action notes</script>`
	output := renderTestHTML(t, document, GroupChange)
	if strings.Contains(output, `<img src=x`) || strings.Contains(output, `<script>unsafe action notes`) || !strings.Contains(stdhtml.UnescapeString(output), document.Changes[0].Description) || !strings.Contains(output, "&lt;script&gt;unsafe action notes") || strings.Count(output, "<script>") != 1 {
		t.Fatal("a change description became markup or was lost")
	}
	document.Components[0].Commits[0].Change = groupID(999)
	var buffer bytes.Buffer
	if err := RenderHTML(&buffer, document, GroupChange); err == nil || !strings.Contains(err.Error(), "999") || buffer.Len() != 0 {
		t.Fatalf("invalid references produced a partial HTML document: %v (%d bytes)", err, buffer.Len())
	}
}

func TestReleaseHTMLBreakingNotesOnlyAppearForBreakingChanges(t *testing.T) {
	document := changeHTMLFixture()
	document.Changes[0].BreakingNotes = "nonbreaking note should not appear as breaking guidance"
	output := renderTestHTML(t, document, GroupChange)
	if strings.Contains(output, document.Changes[0].BreakingNotes) || !strings.Contains(output, "Add the impact and any actions required before adopting this change.") {
		t.Fatal("breaking guidance was missing or applied to a nonbreaking change")
	}
	for _, mode := range []GroupBy{GroupRepository, GroupChangeRequest, GroupIncident, GroupRemarks, GroupAuthor, GroupChange} {
		if strings.Contains(viewHTML(t, output, mode), "Breaking change notes") {
			t.Errorf("breaking notes were repeated inside the %s commit grouping", mode)
		}
	}
}

func TestReleaseHTMLChangeDefinitionsWithoutCommitsRemainVisible(t *testing.T) {
	document := Document{Changes: []Change{{ID: 7, Description: "Introduce a new API contract", Breaking: true}}}
	output := renderTestHTML(t, document, GroupChange)
	for _, required := range []string{`id="change-7"`, "Introduce a new API contract", ">Breaking</span>", "No commits linked yet.", "No commit entries recorded"} {
		if !strings.Contains(output, required) {
			t.Errorf("unlinked high-level change omitted %q", required)
		}
	}
}

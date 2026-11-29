package cli

import (
	"bytes"
	stdhtml "html"
	"strings"
	"testing"
)

func TestBatchHTMLReportReusedImageSeparatesRequestedSourceAndSaveOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, saveStatus, archive, saveError string
		failed                               bool
	}{
		{name: "kept without export"},
		{name: "kept but export failed", saveStatus: "failed", archive: "/images/stale-incomplete.tar", saveError: "Docker image save failed: disk full", failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const project = "group/reused"
			const image = "registry.example.com/team/service:v2"
			imageID := "sha256:" + strings.Repeat("a", 64)
			r := result{
				Project: project, Operation: "build", Reference: "v2", Commit: testSHA, CommitTitle: "Requested source update",
				Image: image, ImageID: imageID, Status: "skipped", BuildStatus: "skipped",
				SaveStatus: tc.saveStatus, Archive: tc.archive, SaveError: tc.saveError,
			}
			if tc.failed {
				r.Status = "failed"
			}
			report := exampleBatchReport()
			report.Results = []result{r}
			var out bytes.Buffer
			if err := renderBatchReport(&out, report); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			start := strings.Index(html, project)
			if start < 0 {
				t.Fatal("reused image row is missing")
			}
			row := html[start:]
			end := strings.Index(row, "</tr>")
			if end < 0 {
				t.Fatal("reused image result row is incomplete")
			}
			row = row[:end]
			for _, expected := range []string{
				`<span class="stage-label">Build</span> <span class="badge skipped">SKIPPED</span>`,
				"Requested source commit", "Requested source update", testSHA,
				"Existing local image ID", imageID, image,
			} {
				if !strings.Contains(row, expected) {
					t.Errorf("reused image row missing %q: %s", expected, row)
				}
			}
			if strings.Contains(row, `<span class="stage-label">Build</span> <span class="badge pass">PASS</span>`) {
				t.Error("kept local image was presented as a successful rebuild")
			}
			if !strings.Contains(html, "<strong>0</strong><span>Passed</span>") {
				t.Error("reused image was counted as an executed successful build")
			}
			if tc.failed {
				for _, expected := range []string{
					"<strong>1</strong><span>Failed</span>", "<span>1 failed</span>", tc.saveError,
					`<span class="stage-label">Docker save</span> <span class="badge fail">FAIL</span>`,
				} {
					if !strings.Contains(html, expected) {
						t.Errorf("failed export missing %q", expected)
					}
				}
				if strings.Contains(row, tc.archive) || strings.Contains(row, `Image archive</span>`) || strings.Contains(row, ">SAVED</span>") {
					t.Error("failed export was presented as a completed archive")
				}
			} else {
				if !strings.Contains(html, "<strong>1</strong><span>Skipped</span>") {
					t.Error("successful reuse workflow was not counted as skipped")
				}
				plainRow := stdhtml.UnescapeString(row)
				for _, expected := range []string{"Existing local image", "was kept", "requested source was not rebuilt", "contents were not compared"} {
					if !strings.Contains(plainRow, expected) {
						t.Errorf("reuse fallback lacks %q: %s", expected, plainRow)
					}
				}
				if strings.Contains(html, `aria-label="Docker save totals"`) {
					t.Error("unrequested image export was included in save totals")
				}
			}
		})
	}
}

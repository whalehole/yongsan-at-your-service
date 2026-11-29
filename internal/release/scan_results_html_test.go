package release

import (
	"bytes"
	stdhtml "html"
	"strings"
	"testing"
)

func TestHTMLIncludesCompactScanCoverageAndReleaseMetadata(t *testing.T) {
	document := Document{
		Release: Metadata{Version: "2.2.8", Environment: "Staging", DateTime: "2026-11-28T20:00:00+08:00", Date: "2025-01-01"},
		Components: []Component{{Project: "team/changed", Status: "changed", FromRef: "2.2.7", ToRef: "2.2.8", Commits: []Commit{
			{SHA: targetSHA, Title: "Fix duplicate requests"},
		}}},
		ScanResults: []RepositoryScanResult{
			{Project: "team/unchanged", Status: "unchanged"},
			{Project: "team/failed", Status: "failed", Error: "GitLab denied access to the baseline tag."},
		},
	}
	output := renderTestHTML(t, document, GroupRepository)
	visible := stdhtml.UnescapeString(output)
	for _, value := range []string{
		"<dt>Environment</dt><dd>Staging</dd>", "<dt>Release date/time</dt>",
		`<time datetime="2026-11-28T20:00:00+08:00">2026-11-28T20:00:00+08:00</time>`,
		"<strong>3</strong><span>Repositories</span>", "1 with new commits · 1 without new commits · 1 incomplete",
		"Incomplete scan · 1 repository scan failed", "team/unchanged", "team/failed", document.ScanResults[1].Error,
		"Not included in compact scan result.",
	} {
		if !strings.Contains(visible, value) {
			t.Errorf("HTML omitted complete scan coverage or metadata %q", value)
		}
	}
	view := viewHTML(t, output, GroupRepository)
	if strings.Count(view, `<article class="commit">`) != 1 || strings.Contains(view, "team/unchanged") || strings.Contains(view, "team/failed") || strings.Contains(output, document.Release.Date) {
		t.Fatal("compact results entered commit groups or the legacy date overrode the release date/time")
	}
}

func TestHTMLCompactOnlyScansRemainVisibleAndDistinguishFailures(t *testing.T) {
	for _, failed := range []bool{false, true} {
		document := Document{ScanResults: []RepositoryScanResult{{Project: "team/service", Status: "unchanged"}}}
		if failed {
			document.ScanResults[0].Status, document.ScanResults[0].Error = "failed", "The release tag could not be read."
		}
		output := renderTestHTML(t, document, GroupRepository)
		if !strings.Contains(output, "team/service") || !strings.Contains(output, "<strong>1</strong><span>Repositories</span>") || !strings.Contains(output, "No commit entries recorded") || strings.Contains(output, "No repository scans were recorded") {
			t.Fatalf("compact-only coverage was lost: failed=%v", failed)
		}
		if strings.Contains(output, "Incomplete scan") != failed {
			t.Fatalf("a failed scan was confused with no changes: failed=%v", failed)
		}
	}
}

func TestHTMLReleaseMetadataEscapesEnvironmentAndRetainsLegacyDate(t *testing.T) {
	document := htmlFixture()
	document.Release.Environment = `<img src=x onerror="unsafe">`
	output := renderTestHTML(t, document, GroupRepository)
	if strings.Contains(output, `<img src=x`) || !strings.Contains(output, "&lt;img src=x") || !strings.Contains(output, "<dt>Release date</dt><dd>"+document.Release.Date+"</dd>") {
		t.Fatal("release metadata was not escaped or legacy date-only input was lost")
	}
	document.Release.DateTime = "2026-11-28 20:00"
	var outputBuffer bytes.Buffer
	if err := RenderHTML(&outputBuffer, document, GroupRepository); err == nil || !strings.Contains(err.Error(), "date_time") || outputBuffer.Len() != 0 {
		t.Fatalf("an ambiguous release timestamp produced partial HTML: %v (%d bytes)", err, outputBuffer.Len())
	}
}

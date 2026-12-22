package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
	"unicode"
)

type result struct {
	Project                string   `json:"project"`
	Operation              string   `json:"operation"`
	Reference              string   `json:"reference,omitempty"`
	ReferenceType          string   `json:"reference_type,omitempty"`
	Commit                 string   `json:"commit,omitempty"`
	CommitTitle            string   `json:"commit_title,omitempty"`
	Tag                    string   `json:"tag,omitempty"`
	AccompanyingTags       []string `json:"accompanying_tags,omitempty"`
	AccompanyingTagsStatus string   `json:"accompanying_tags_status,omitempty"`
	AccompanyingTagsError  string   `json:"accompanying_tags_error,omitempty"`
	Image                  string   `json:"image,omitempty"`
	ImageID                string   `json:"image_id,omitempty"`
	BuildStatus            string   `json:"build_status,omitempty"`
	SaveStatus             string   `json:"save_status,omitempty"`
	Archive                string   `json:"archive,omitempty"`
	SaveError              string   `json:"save_error,omitempty"`
	BatchID                string   `json:"batch_id,omitempty"`
	ArchiveDirectory       string   `json:"archive_directory,omitempty"`
	Status                 string   `json:"status"`
	Error                  string   `json:"error,omitempty"`
	Message                string   `json:"message,omitempty"`
	Duration               string   `json:"duration"`
}

func (r result) taggingFromExistingTag() bool {
	return r.Operation == "tag" && r.ReferenceType == "tag"
}

type job func(context.Context) result

// Results retain configuration order even when jobs finish in a different order.
func runJobs(ctx context.Context, jobs []job, concurrency int, timeout time.Duration) []result {
	results := make([]result, len(jobs))
	if len(jobs) == 0 {
		return results
	}
	if concurrency > len(jobs) {
		concurrency = len(jobs)
	}
	if concurrency < 1 {
		concurrency = 1
	}
	indices := make(chan int, len(jobs))
	for i := range jobs {
		indices <- i
	}
	close(indices)
	var wg sync.WaitGroup
	for worker := 0; worker < concurrency; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range indices {
				start := time.Now()
				jobCtx, cancel := context.WithTimeout(ctx, timeout)
				r := jobs[i](jobCtx)
				cancel()
				r.Duration = time.Since(start).Round(time.Millisecond).String()
				results[i] = r
			}
		}()
	}
	wg.Wait()
	return results
}

func writeResults(out io.Writer, format string, results []result) error {
	results = resultsByOutcome(results)
	if format == "json" {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(results)
	}
	if len(results) == 0 {
		_, err := fmt.Fprintln(out, "0 total; no jobs were selected.")
		return err
	}
	if results[0].taggingFromExistingTag() {
		return writeTagCopyResults(out, results)
	}
	for _, r := range results {
		if r.BatchID != "" {
			if _, err := fmt.Fprintf(out, "Image archive batch: %s\nArchive directory: %s\n\n", r.BatchID, r.ArchiveDirectory); err != nil {
				return err
			}
			break
		}
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	imageDeletion := len(results) > 0 && results[0].Operation == "image-delete"
	repositoryLookup := results[0].Operation == "repo-list"
	if repositoryLookup {
		fmt.Fprintln(w, "REPOSITORY\tSTATUS\tTAG\tCOMMIT\tTITLE")
	} else if imageDeletion {
		fmt.Fprintln(w, "IMAGE REPOSITORY\tSTATUS\tIMAGE ID\tIMAGE")
	} else {
		fmt.Fprintln(w, "PROJECT\tSTATUS\tCOMMIT\tTARGET")
	}
	counts := map[string]int{}
	confirmedTags, incompleteTagLists := 0, 0
	saveCounts := map[string]int{}
	completedBuilds, skippedBuilds, requestedSaves := 0, 0, 0
	for _, r := range results {
		target := r.Tag
		if r.Image != "" {
			target = r.Image
		}
		identifier := r.Commit
		if imageDeletion {
			identifier = r.ImageID
		}
		if repositoryLookup {
			status, title := r.Status, ""
			if status == "skipped" {
				status = "absent"
			}
			if r.Commit != "" {
				title = r.CommitTitle
				if strings.TrimSpace(title) == "" {
					title = "Commit title unavailable"
				}
				title = terminalTableText(title)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.Project, status, terminalTableText(r.Tag), r.Commit, title)
			if r.Status == "found" || r.Commit != "" {
				confirmedTags++
			}
			if r.AccompanyingTagsStatus == "complete" {
				if len(r.AccompanyingTags) == 0 {
					fmt.Fprintln(w, "  No other tags on this commit.")
				} else {
					labels := make([]string, len(r.AccompanyingTags))
					for i, tag := range r.AccompanyingTags {
						labels[i] = terminalTableText(tag)
					}
					fmt.Fprintf(w, "  Other tags on this commit: %s\n", strings.Join(labels, ", "))
				}
			} else if r.AccompanyingTagsStatus == "failed" {
				incompleteTagLists++
				fmt.Fprintln(w, "  Selected tag confirmed; accompanying tags could not be retrieved completely.")
			}
		} else {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.Project, r.Status, identifier, target)
		}
		if r.SaveStatus != "" {
			requestedSaves++
			saveCounts[r.SaveStatus]++
			fmt.Fprintf(w, "  Build: %s; Docker save: %s\n", r.BuildStatus, r.SaveStatus)
			if r.Archive != "" {
				fmt.Fprintf(w, "  Archive: %s\n", r.Archive)
			}
		}
		if r.BuildStatus == "built" {
			completedBuilds++
		} else if r.BuildStatus == "skipped" {
			skippedBuilds++
		}
		if r.Error != "" {
			fmt.Fprintf(w, "  %s\n", r.Error)
		} else if r.Message != "" {
			fmt.Fprintf(w, "  %s\n", r.Message)
		}
		counts[r.Status]++
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if repositoryLookup {
		_, err := fmt.Fprintf(out, "\n%d checked; %d found, %d absent, %d failed.\n", len(results), confirmedTags, counts["skipped"], counts["failed"])
		if err == nil && incompleteTagLists > 0 {
			_, err = fmt.Fprintln(out, "Found includes confirmed selected tags whose accompanying-tag lookup failed; these rows are also counted as failed.")
		}
		if err == nil && confirmedTags == 0 {
			message := "No checked repositories contain the selected Git tag.\n"
			if counts["failed"] > 0 {
				message = "No matching repositories were confirmed; tag presence remains unknown for failed lookups.\n"
			}
			_, err = io.WriteString(out, message)
		}
		return err
	}
	_, err := fmt.Fprintf(out, "\n%d total; %d created, %d deleted, %d built, %d skipped, %d planned, %d failed.\n",
		len(results), counts["created"], counts["deleted"], counts["built"], counts["skipped"], counts["planned"], counts["failed"])
	if err == nil && skippedBuilds > 0 {
		_, err = fmt.Fprintf(out, "%d build(s) skipped; existing local images with the exact name and tag were kept.\n", skippedBuilds)
	}
	if err == nil && requestedSaves > 0 {
		_, err = fmt.Fprintf(out, "%d image build(s) completed; Docker save: %d saved, %d failed, %d planned, %d not run.\n",
			completedBuilds, saveCounts["saved"], saveCounts["failed"], saveCounts["planned"], saveCounts["not-run"])
	}
	return err
}

func writeTagCopyResults(out io.Writer, results []result) error {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "PROJECT\tSTATUS\tSOURCE TAG\tCOMMIT\tDESTINATION TAG")
	counts := map[string]int{}
	for _, r := range results {
		commit := r.Commit
		if commit == "" {
			commit = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.Project, r.Status, terminalTableText(r.Reference), commit, terminalTableText(r.Tag))
		counts[r.Status]++
	}
	if err := w.Flush(); err != nil {
		return err
	}
	for _, r := range results {
		if r.Error != "" {
			if _, err := fmt.Fprintf(out, "\n%s — %s\n", r.Project, r.Error); err != nil {
				return err
			}
		}
	}
	if counts["absent"] > 0 {
		if _, err := fmt.Fprintf(out, "\nSource tag %q was missing in repositories marked absent. No tag was created there.\n", results[0].Reference); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "\n%d total; %d created, %d failed, %d skipped, %d absent, %d planned.\n",
		len(results), counts["created"], counts["failed"], counts["skipped"], counts["absent"], counts["planned"])
	return err
}

func terminalTableText(value string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) || char == '\u2028' || char == '\u2029' {
			return ' '
		}
		return char
	}, value)
}

// Every complete Docker log line is labeled and written under a shared lock.
type lineWriter struct {
	mu      sync.Mutex
	sinkMu  *sync.Mutex
	out     io.Writer
	prefix  string
	pending string
}

func (w *lineWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending += string(data)
	for {
		index := strings.IndexByte(w.pending, '\n')
		if index < 0 {
			break
		}
		if err := w.emit(w.pending[:index]); err != nil {
			return 0, err
		}
		w.pending = w.pending[index+1:]
	}
	// Bound buffering for commands that emit very long lines or progress updates.
	if len(w.pending) > 64*1024 {
		if err := w.emit(w.pending); err != nil {
			return 0, err
		}
		w.pending = ""
	}
	return len(data), nil
}

func (w *lineWriter) emit(line string) error {
	w.sinkMu.Lock()
	defer w.sinkMu.Unlock()
	_, err := fmt.Fprintf(w.out, "[%s] %s\n", w.prefix, strings.TrimSuffix(line, "\r"))
	return err
}

func (w *lineWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending == "" {
		return nil
	}
	err := w.emit(w.pending)
	w.pending = ""
	return err
}

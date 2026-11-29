package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yongsan/yongsan-at-your-service/internal/release"
	"go.yaml.in/yaml/v3"
)

// releaseReviewYAML changes only the editable YAML layout. The scan results
// remain in repository/source order for terminal and JSON output.
func releaseReviewYAML(document releaseDocument) (*yaml.Node, error) {
	authors := make([]release.AuthorGroup, 0)
	indices := make(map[string]int)
	for _, component := range document.Components {
		for _, commit := range component.Commits {
			index, exists := indices[commit.Author]
			if !exists {
				index = len(authors)
				indices[commit.Author] = index
				authors = append(authors, release.AuthorGroup{Author: commit.Author, Commits: []release.AuthorCommit{}})
			}
			entry := release.AuthorCommit{Project: component.Project, Commit: commit}
			entry.Commit.Author = "" // The parent author is the single source of this value.
			authors[index].Commits = append(authors[index].Commits, entry)
		}
	}
	sort.SliceStable(authors, func(i, j int) bool {
		left, right := authors[i].Author, authors[j].Author
		leftMissing, rightMissing := strings.TrimSpace(left) == "", strings.TrimSpace(right) == ""
		if leftMissing != rightMissing {
			return !leftMissing
		}
		if lowerLeft, lowerRight := strings.ToLower(left), strings.ToLower(right); lowerLeft != lowerRight {
			return lowerLeft < lowerRight
		}
		return left < right
	})
	for i := range authors {
		sort.SliceStable(authors[i].Commits, func(left, right int) bool {
			return authors[i].Commits[left].Project < authors[i].Commits[right].Project
		})
	}
	var documentNode, authorsNode yaml.Node
	if err := documentNode.Encode(document); err != nil {
		return nil, fmt.Errorf("prepare release draft YAML: %w", err)
	}
	if err := authorsNode.Encode(authors); err != nil {
		return nil, fmt.Errorf("prepare author review sections: %w", err)
	}
	// Keep all existing repository metadata, without duplicating editable commits.
	for i := 0; i+1 < len(documentNode.Content); i += 2 {
		if documentNode.Content[i].Value != "components" {
			continue
		}
		for _, component := range documentNode.Content[i+1].Content {
			fields := make([]*yaml.Node, 0, len(component.Content))
			for field := 0; field+1 < len(component.Content); field += 2 {
				if component.Content[field].Value != "commits" {
					fields = append(fields, component.Content[field], component.Content[field+1])
				}
			}
			component.Content = fields
		}
		fields := make([]*yaml.Node, 0, len(documentNode.Content)+2)
		fields = append(fields, documentNode.Content[:i]...)
		fields = append(fields, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "authors"}, &authorsNode)
		fields = append(fields, documentNode.Content[i:]...)
		documentNode.Content = fields
		return &documentNode, nil
	}
	return nil, fmt.Errorf("prepare release draft YAML: components section is missing")
}

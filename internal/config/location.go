package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Location is the fixed configuration and artifact workspace for an invocation.
// Only BootstrapPath supplies working_directory; ConfigPath never redirects it.
type Location struct {
	BootstrapPath    string
	ConfigPath       string
	WorkingDirectory string
}

// ResolveLocation reads the executable-side locator without validating GitLab
// authentication or operation settings. Missing files/directories are allowed
// so config init and local rendering can use the chosen workspace.
func ResolveLocation(bootstrapPath string) (Location, error) {
	if bootstrapPath == "" {
		var err error
		bootstrapPath, err = Path()
		if err != nil {
			return Location{}, err
		}
	}
	absolute, err := filepath.Abs(bootstrapPath)
	if err != nil {
		return Location{}, fmt.Errorf("resolve bootstrap configuration path %q: %w", bootstrapPath, err)
	}
	baseDirectory := filepath.Dir(absolute)
	location := Location{BootstrapPath: absolute, ConfigPath: filepath.Join(baseDirectory, Filename), WorkingDirectory: baseDirectory}
	_, statErr := os.Lstat(absolute)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return Location{}, fmt.Errorf("check bootstrap configuration %q: %w", absolute, statErr)
	}
	if statErr == nil {
		bootstrap, err := LoadFile(absolute)
		if err != nil {
			return Location{}, fmt.Errorf("read bootstrap configuration %q: %w", absolute, err)
		}
		if err := validateWorkingDirectory(bootstrap.WorkingDirectory); err != nil {
			return Location{}, fmt.Errorf("bootstrap configuration %q: %w", absolute, err)
		}
		if bootstrap.WorkingDirectory != "" {
			directory := bootstrap.WorkingDirectory
			if !filepath.IsAbs(directory) {
				directory = filepath.Join(baseDirectory, directory)
			}
			location.WorkingDirectory = filepath.Clean(directory)
			location.ConfigPath = filepath.Join(location.WorkingDirectory, Filename)
		}
	}
	if err := checkWorkingDirectory(location.WorkingDirectory); err != nil {
		return Location{}, err
	}
	return location, nil
}

func validateWorkingDirectory(directory string) error {
	if strings.ContainsAny(directory, "\x00\r\n") {
		return errors.New("working_directory must not contain NUL or newline characters")
	}
	if directory != "" && strings.TrimSpace(directory) == "" {
		return errors.New("working_directory must be empty for the executable directory, or name a directory")
	}
	return nil
}

func checkWorkingDirectory(directory string) error {
	info, err := os.Stat(directory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("check working_directory %q: %w", directory, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("working_directory %q must be a directory, but it is a file", directory)
	}
	return nil
}

// YAML coerces numbers and Booleans into strings, and truncates floats when
// decoding integers. Check scalar types that must not use these conversions;
// the normal typed decoder still enforces known configuration fields.
func validateConfigScalarTypes(data []byte) error {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("decode YAML: %w", err)
	}
	seen := map[*yaml.Node]bool{}
	var walk func(*yaml.Node) error
	walk = func(node *yaml.Node) error {
		if node == nil || seen[node] {
			return nil
		}
		seen[node] = true
		if node.Kind == yaml.AliasNode {
			return walk(node.Alias)
		}
		if node.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(node.Content); i += 2 {
				key := configScalarNode(node.Content[i])
				if key == nil {
					continue
				}
				if key.Value == "image_deletion" || key.Value == "repo_list" {
					if err := validateConcurrencyScalarTypes(node.Content[i+1], key.Value, map[*yaml.Node]bool{}); err != nil {
						return err
					}
				}
				if key.Value != "working_directory" {
					continue
				}
				value := configScalarNode(node.Content[i+1])
				if value == nil || value.Kind != yaml.ScalarNode || value.ShortTag() != "!!str" && value.ShortTag() != "!!null" {
					return errors.New("working_directory must be a string path or null for the executable directory")
				}
			}
		}
		for _, child := range node.Content {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(&root)
}

func validateConcurrencyScalarTypes(node *yaml.Node, section string, seen map[*yaml.Node]bool) error {
	if node == nil || seen[node] {
		return nil
	}
	seen[node] = true
	if node.Kind == yaml.AliasNode {
		return validateConcurrencyScalarTypes(node.Alias, section, seen)
	}
	if node.Kind == yaml.SequenceNode {
		for _, child := range node.Content {
			if err := validateConcurrencyScalarTypes(child, section, seen); err != nil {
				return err
			}
		}
	}
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := configScalarNode(node.Content[i]), node.Content[i+1]
			if key == nil {
				continue
			}
			if key.Value == "<<" {
				if err := validateConcurrencyScalarTypes(value, section, seen); err != nil {
					return err
				}
			}
			if key.Value != "concurrency" {
				continue
			}
			value = configScalarNode(value)
			if value == nil || value.Kind != yaml.ScalarNode || value.ShortTag() != "!!int" && value.ShortTag() != "!!null" {
				return fmt.Errorf("%s.concurrency must be an integer", section)
			}
		}
	}
	return nil
}

func configScalarNode(node *yaml.Node) *yaml.Node {
	seen := map[*yaml.Node]bool{}
	for node != nil && node.Kind == yaml.AliasNode && !seen[node] {
		seen[node] = true
		node = node.Alias
	}
	return node
}

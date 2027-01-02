// Package config loads the linter's project configuration and decides which
// rules apply to each file.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/go-thx/thx/internal/lint"
)

// fileNames are the configuration files looked up next to go.mod. Both may
// hold comments and trailing commas.
var fileNames = []string{".thx-lint.jsonc", ".thx-lint.json"}

// Settings are the options that both the command line and the configuration
// file can set. A nil list means the option is not set.
type Settings struct {
	// Extensions names the htmx extensions the app loads, instead of detecting
	// them.
	Extensions []string `json:"extensions"`
	// DenyElements lists tag names html/denied-element reports.
	DenyElements []string `json:"denyElements"`
	// ClassesFrom lists stylesheets whose classes html/unknown-class accepts.
	ClassesFrom []string `json:"classesFrom"`
	// Disable lists rule names to skip.
	Disable []string `json:"disable"`
}

// replacedBy returns the settings with every option set in other replaced.
func (s Settings) replacedBy(other Settings) Settings {
	return Settings{
		Extensions:   firstSet(other.Extensions, s.Extensions),
		DenyElements: firstSet(other.DenyElements, s.DenyElements),
		ClassesFrom:  firstSet(other.ClassesFrom, s.ClassesFrom),
		Disable:      firstSet(other.Disable, s.Disable),
	}
}

func firstSet(preferred, fallback []string) []string {
	if preferred != nil {
		return preferred
	}

	return fallback
}

// Override disables further rules for the files its patterns match.
type Override struct {
	// Files holds patterns relative to the configuration file, in the form the
	// command line takes: "dir/...", "dir" or "dir/file.templ".
	Files   []string `json:"files"`
	Disable []string `json:"disable"`
}

func (o Override) validate() error {
	if len(o.Files) == 0 {
		return errors.New(`"files" is empty`)
	}

	for _, pattern := range o.Files {
		if err := validatePattern(pattern); err != nil {
			return err
		}
	}

	return nil
}

func validatePattern(pattern string) error {
	if strings.Contains(pattern, "*") {
		return fmt.Errorf("pattern %q: globs are not supported, use \"dir/...\" to match a directory tree", pattern)
	}

	root, _ := lint.RecursiveRoot(pattern)
	if !filepath.IsLocal(filepath.FromSlash(root)) {
		return fmt.Errorf("pattern %q: must be a path below the directory of the config file", pattern)
	}

	return nil
}

// matches reports whether a pattern covers the file at relativePath, which is
// slash-separated and relative to the configuration file.
func (o Override) matches(relativePath string) bool {
	for _, pattern := range o.Files {
		if matchesPattern(pattern, relativePath) {
			return true
		}
	}

	return false
}

func matchesPattern(pattern, relativePath string) bool {
	root, isRecursive := lint.RecursiveRoot(pattern)
	root = path.Clean(root)

	if isRecursive {
		return root == "." || strings.HasPrefix(relativePath, root+"/")
	}

	return relativePath == root || path.Dir(relativePath) == root
}

// projectConfig is the content of a configuration file.
type projectConfig struct {
	Settings
	Overrides []Override `json:"overrides"`
}

// findConfigFile returns the path of the configuration file in root, or an
// empty path when there is none. Having more than one is an error, as either
// would silently shadow the other.
func findConfigFile(root string) (string, error) {
	var found []string
	for _, name := range fileNames {
		configPath := filepath.Join(root, name)

		_, err := os.Stat(configPath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return "", fmt.Errorf("stat config: %w", err)
		}

		found = append(found, configPath)
	}

	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("more than one config file, keep only one of: %s", strings.Join(found, ", "))
	}
}

// loadProjectConfig reads the configuration file at configPath.
func loadProjectConfig(configPath string) (projectConfig, error) {
	content, err := os.ReadFile(configPath)
	if err != nil {
		return projectConfig{}, fmt.Errorf("read config: %w", err)
	}

	config, err := parseProjectConfig(content)
	if err != nil {
		return projectConfig{}, err
	}

	for index, stylesheet := range config.ClassesFrom {
		if !filepath.IsAbs(stylesheet) {
			config.ClassesFrom[index] = filepath.Join(filepath.Dir(configPath), stylesheet)
		}
	}

	return config, nil
}

func parseProjectConfig(content []byte) (projectConfig, error) {
	decoder := json.NewDecoder(bytes.NewReader(standardize(content)))
	decoder.DisallowUnknownFields()

	var config projectConfig
	if err := decoder.Decode(&config); err != nil {
		return projectConfig{}, decodeError(content, err)
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return projectConfig{}, errors.New("decode config: unexpected content after the top-level object")
	}

	for index, override := range config.Overrides {
		if err := override.validate(); err != nil {
			return projectConfig{}, fmt.Errorf("overrides[%d]: %w", index, err)
		}
	}

	return config, nil
}

// decodeError adds the line number when the decoder knows the offset.
func decodeError(content []byte, err error) error {
	var syntaxError *json.SyntaxError
	if errors.As(err, &syntaxError) {
		return fmt.Errorf("decode config: line %d: %w", lineAt(content, syntaxError.Offset), err)
	}

	var typeError *json.UnmarshalTypeError
	if errors.As(err, &typeError) {
		return fmt.Errorf("decode config: line %d: %w", lineAt(content, typeError.Offset), err)
	}

	return fmt.Errorf("decode config: %w", err)
}

// lineAt returns the 1-based line of the last of the first offset bytes.
func lineAt(content []byte, offset int64) int {
	lastByte := min(max(offset-1, 0), int64(len(content)))

	return bytes.Count(content[:lastByte], []byte("\n")) + 1
}

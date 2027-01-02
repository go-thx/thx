package lint

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	templExtension   = ".templ"
	recursiveSuffix  = "/..."
	recursivePattern = "..."
	goModFile        = "go.mod"
)

// skippedDirNames are never descended into by a recursive pattern, mirroring
// the go tool (vendor, testdata) plus frontend dependency folders.
var skippedDirNames = map[string]bool{
	"node_modules": true,
	"testdata":     true,
	"vendor":       true,
}

// CollectFiles expands go-style patterns into a deduplicated list of .templ
// files:
//
//   - "dir/..." walks dir recursively, skipping hidden, underscore-prefixed,
//     node_modules, testdata and vendor directories below it
//   - "dir" lists the .templ files directly inside dir
//   - "file.templ" is taken as is
func CollectFiles(patterns []string) ([]string, error) {
	collector := fileCollector{seen: make(map[string]bool)}

	for _, pattern := range patterns {
		if err := collector.addPattern(pattern); err != nil {
			return nil, err
		}
	}

	return collector.files, nil
}

// collectModuleFiles lists the .templ files of the module rooted at root,
// stopping at nested modules like the go tool's ./... does.
func collectModuleFiles(root string) ([]string, error) {
	collector := fileCollector{seen: make(map[string]bool), stopsAtModules: true}
	if err := collector.addTree(root); err != nil {
		return nil, err
	}

	return collector.files, nil
}

type fileCollector struct {
	seen  map[string]bool
	files []string
	// stopsAtModules leaves out directories that hold their own go.mod.
	stopsAtModules bool
}

func (c *fileCollector) addPattern(pattern string) error {
	if root, isRecursive := RecursiveRoot(pattern); isRecursive {
		return c.addTree(root)
	}

	info, err := os.Stat(pattern)
	if err != nil {
		return fmt.Errorf("stat %s: %w", pattern, err)
	}

	if info.IsDir() {
		return c.addDir(pattern)
	}

	c.add(pattern)

	return nil
}

// RecursiveRoot splits "dir/..." into its directory. It reports false, and
// returns the pattern unchanged, when the pattern is not recursive.
func RecursiveRoot(pattern string) (root string, isRecursive bool) {
	if pattern == recursivePattern {
		return ".", true
	}

	root, isRecursive = strings.CutSuffix(pattern, recursiveSuffix)
	if isRecursive && root == "" {
		root = "."
	}

	return root, isRecursive
}

func (c *fileCollector) addDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read dir %s: %w", dir, err)
	}

	for _, entry := range entries {
		if isTemplFile(entry) {
			c.add(filepath.Join(dir, entry.Name()))
		}
	}

	return nil
}

func (c *fileCollector) addTree(root string) error {
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() && path != root && c.skipsDir(path, entry.Name()) {
			return filepath.SkipDir
		}

		if isTemplFile(entry) {
			c.add(path)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("walk %s: %w", root, err)
	}

	return nil
}

func (c *fileCollector) skipsDir(path, name string) bool {
	if isSkippedDir(name) {
		return true
	}

	return c.stopsAtModules && isModuleRoot(path)
}

func isModuleRoot(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, goModFile))

	return err == nil
}

// add records path once, however it was spelled: "./a.templ" from an explicit
// argument and "a.templ" from a walk are the same file. The first spelling is
// kept for reporting.
func (c *fileCollector) add(path string) {
	identity := fileIdentity(path)
	if c.seen[identity] {
		return
	}

	c.seen[identity] = true
	c.files = append(c.files, path)
}

func fileIdentity(path string) string {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}

	return absolutePath
}

func isTemplFile(entry fs.DirEntry) bool {
	return !entry.IsDir() && filepath.Ext(entry.Name()) == templExtension
}

func isSkippedDir(name string) bool {
	return skippedDirNames[name] || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

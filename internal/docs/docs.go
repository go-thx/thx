// Package docs reads the thx documentation and finds sections in it.
package docs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/go-thx/thx/internal/golist"
)

const (
	thxModulePath = "github.com/go-thx/thx"
	readmeFile    = "README.md"
)

// referencesSection compares thx with other frameworks. It names their APIs,
// which would be mistaken for thx's own.
const referencesSection = "references-and-inspiration"

// Load reads the documentation of the thx version that the module containing
// dir depends on.
func Load(dir string) (*Document, error) {
	// -mod=readonly finds the module in the module cache even when the project
	// vendors its dependencies, which leaves out the documentation.
	moduleDir, err := golist.Module(dir, thxModulePath, "{{.Dir}}", "-mod=readonly")
	if err != nil {
		return nil, fmt.Errorf("locate %s: %w", thxModulePath, err)
	}

	if moduleDir == "" {
		return nil, errors.New("thx is not in the module cache, run: go mod download " + thxModulePath)
	}

	source, err := os.ReadFile(filepath.Join(moduleDir, readmeFile))
	if err != nil {
		return nil, fmt.Errorf("read documentation: %w", err)
	}

	document := Parse(string(source))
	document.remove(referencesSection)

	return document, nil
}

// remove drops a section together with its subsections.
func (d *Document) remove(id string) {
	index := d.indexOf(id)
	if index < 0 {
		return
	}

	d.sections = slices.Delete(d.sections, index, d.endOf(index))
}

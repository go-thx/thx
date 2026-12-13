// Package gomod finds the Go module a file belongs to, caching per directory.
package gomod

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/mod/modfile"
)

const goModFile = "go.mod"

// Module is a Go module root and its module path.
type Module struct {
	Root string
	Path string
}

// Finder locates modules by walking up to the nearest go.mod.
type Finder struct {
	modules map[string]*Module
	errors  []error
}

// NewFinder creates an empty finder.
func NewFinder() *Finder {
	return &Finder{modules: map[string]*Module{}}
}

// ForDir returns the module containing dir, or nil when there is none.
func (f *Finder) ForDir(dir string) *Module {
	absoluteDir, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}

	if cached, isCached := f.modules[absoluteDir]; isCached {
		return cached
	}

	found := f.find(absoluteDir)
	f.modules[absoluteDir] = found

	return found
}

// Errors returns go.mod files that could not be read or parsed.
func (f *Finder) Errors() []error {
	return f.errors
}

func (f *Finder) find(dir string) *Module {
	for {
		content, err := os.ReadFile(filepath.Join(dir, goModFile))
		if err == nil {
			return f.parse(dir, content)
		}

		if !errors.Is(err, os.ErrNotExist) {
			f.errors = append(f.errors, fmt.Errorf("read %s in %s: %w", goModFile, dir, err))
			return nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}

		dir = parent
	}
}

func (f *Finder) parse(dir string, content []byte) *Module {
	modulePath := modfile.ModulePath(content)
	if modulePath == "" {
		f.errors = append(f.errors, fmt.Errorf("no module path in %s", filepath.Join(dir, goModFile)))
		return nil
	}

	return &Module{Root: dir, Path: modulePath}
}

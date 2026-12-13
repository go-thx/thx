package routetable

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/go-thx/thx/internal/lint/gomod"
)

// Loader finds and parses generated routes packages, caching per directory.
// Routes packages are located through go.mod alone: the import path must lie
// inside the module that contains the templ file.
type Loader struct {
	modules *gomod.Finder
	tables  map[string]*Table
	errors  []error
}

// Import is one import of a templ file.
type Import struct {
	// Name is the explicit alias, or "" for the package's own name.
	Name string
	Path string
}

// NewLoader creates an empty loader that locates modules through modules.
func NewLoader(modules *gomod.Finder) *Loader {
	return &Loader{
		modules: modules,
		tables:  map[string]*Table{},
	}
}

// ForFile returns the routes used by a templ file, or nil when none of its
// imports is a generated routes package.
func (l *Loader) ForFile(templPath string, imports []Import) *FileRoutes {
	owner := l.modules.ForDir(filepath.Dir(templPath))
	if owner == nil {
		return nil
	}

	for _, imported := range imports {
		table := l.tableFor(owner, imported.Path)
		if table == nil {
			continue
		}

		importName := imported.Name
		if importName == "" {
			importName = table.PackageName
		}

		return &FileRoutes{ImportName: importName, Table: table}
	}

	return nil
}

// Errors returns problems met while parsing generated packages. Files using
// such a package are linted without route checks.
func (l *Loader) Errors() []error {
	return l.errors
}

func (l *Loader) tableFor(owner *gomod.Module, importPath string) *Table {
	relativePath, isInModule := strings.CutPrefix(importPath, owner.Path+"/")
	if !isInModule {
		return nil
	}

	dir := filepath.Join(owner.Root, filepath.FromSlash(relativePath))
	if table, isCached := l.tables[dir]; isCached {
		return table
	}

	table := l.parseIfGenerated(dir)
	l.tables[dir] = table

	return table
}

func (l *Loader) parseIfGenerated(dir string) *Table {
	if !isGeneratedDir(dir) {
		return nil
	}

	table, err := parseTable(dir)
	if err != nil {
		l.errors = append(l.errors, fmt.Errorf("load generated routes in %s: %w", dir, err))
		return nil
	}

	return table
}

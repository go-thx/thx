package routetable

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

const goModFile = "go.mod"

// Import is one import of a templ file.
type Import struct {
	// Name is the explicit alias, or "" for the package's own name.
	Name string
	Path string
}

// module is a Go module root and its module path.
type module struct {
	root string
	path string
}

// Loader finds and parses generated routes packages, caching per directory.
// Routes packages are located through go.mod alone: the import path must lie
// inside the module that contains the templ file.
type Loader struct {
	modules map[string]*module
	tables  map[string]*Table
	errors  []error
}

// NewLoader creates an empty loader.
func NewLoader() *Loader {
	return &Loader{
		modules: map[string]*module{},
		tables:  map[string]*Table{},
	}
}

// ForFile returns the routes used by a templ file, or nil when none of its
// imports is a generated routes package.
func (l *Loader) ForFile(templPath string, imports []Import) *FileRoutes {
	owner := l.moduleFor(filepath.Dir(templPath))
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

func (l *Loader) tableFor(owner *module, importPath string) *Table {
	relativePath, isInModule := strings.CutPrefix(importPath, owner.path+"/")
	if !isInModule {
		return nil
	}

	dir := filepath.Join(owner.root, filepath.FromSlash(relativePath))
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

// moduleFor finds the module containing dir by walking up to the nearest
// go.mod.
func (l *Loader) moduleFor(dir string) *module {
	absoluteDir, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}

	if cached, isCached := l.modules[absoluteDir]; isCached {
		return cached
	}

	found := l.findModule(absoluteDir)
	l.modules[absoluteDir] = found

	return found
}

func (l *Loader) findModule(dir string) *module {
	for {
		content, err := os.ReadFile(filepath.Join(dir, goModFile))
		if err == nil {
			return l.parseModule(dir, content)
		}

		if !errors.Is(err, os.ErrNotExist) {
			l.errors = append(l.errors, fmt.Errorf("read %s in %s: %w", goModFile, dir, err))
			return nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}

		dir = parent
	}
}

func (l *Loader) parseModule(dir string, content []byte) *module {
	modulePath := modfile.ModulePath(content)
	if modulePath == "" {
		l.errors = append(l.errors, fmt.Errorf("no module path in %s", filepath.Join(dir, goModFile)))
		return nil
	}

	return &module{root: dir, path: modulePath}
}

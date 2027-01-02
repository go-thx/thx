package lint

import (
	"fmt"
	"path/filepath"
	"sort"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint/gomod"
	"github.com/go-thx/thx/internal/lint/routetable"
)

// Engine runs rules over parsed templ files. It caches what files of the same
// module share, so one engine should lint a whole run.
type Engine struct {
	modules *gomod.Finder
	routes  *routetable.Loader
	// projects caches one project per module root.
	projects map[string]*Project
	// templates caches parsed files by absolute path, shared by linting and
	// project collection.
	templates map[string]parsedTemplate
	notices   []error
}

type parsedTemplate struct {
	file *parser.TemplateFile
	err  error
}

// New creates an engine with empty caches.
func New() *Engine {
	modules := gomod.NewFinder()

	return &Engine{
		modules:   modules,
		routes:    routetable.NewLoader(modules),
		projects:  map[string]*Project{},
		templates: map[string]parsedTemplate{},
	}
}

// RunFile parses the templ file at path and lints it with the given rules.
func (e *Engine) RunFile(path string, rules []Rule) (FileDiagnostics, error) {
	templateFile, err := e.parse(path)
	if err != nil {
		return FileDiagnostics{}, err
	}

	file := &File{
		Path:     path,
		Template: templateFile,
		Routes:   e.routes.ForFile(path, fileImports(templateFile)),
		Project:  e.projectFor(path),
	}

	return FileDiagnostics{File: path, Diags: e.Run(file, rules)}, nil
}

// Notices returns problems that made the engine skip project-aware checks,
// such as a generated routes package it could not parse.
func (e *Engine) Notices() []error {
	var notices []error
	notices = append(notices, e.modules.Errors()...)
	notices = append(notices, e.routes.Errors()...)

	return append(notices, e.notices...)
}

// Run walks every node of the file and collects diagnostics from the rules,
// sorted by position. Diagnostics silenced by an ignore directive are dropped.
func (e *Engine) Run(file *File, rules []Rule) []Diagnostic {
	return collectSuppressions(file.Template).filter(check(file, rules))
}

func check(file *File, rules []Rule) []Diagnostic {
	var diagnostics []Diagnostic
	collect := func(diagnostic Diagnostic) {
		diagnostics = append(diagnostics, diagnostic)
	}

	passes := make([]*Pass, len(rules))
	for index, rule := range rules {
		passes[index] = &Pass{File: file, rule: rule, report: collect}
	}

	Walk(file.Template, func(node parser.Node) {
		for _, pass := range passes {
			pass.rule.Check(pass, node)
		}
	})

	sort.SliceStable(diagnostics, func(i, j int) bool {
		return isBefore(diagnostics[i].Range.From, diagnostics[j].Range.From)
	})

	return diagnostics
}

func (e *Engine) parse(path string) (*parser.TemplateFile, error) {
	key := fileIdentity(path)
	if cached, isCached := e.templates[key]; isCached {
		return cached.file, cached.err
	}

	templateFile, err := parser.Parse(path)
	if err != nil {
		err = fmt.Errorf("parse %s: %w", path, err)
	}

	e.templates[key] = parsedTemplate{file: templateFile, err: err}

	return templateFile, err
}

func (e *Engine) projectFor(path string) *Project {
	module := e.modules.ForDir(filepath.Dir(path))
	if module == nil {
		return nil
	}

	if project, isCached := e.projects[module.Root]; isCached {
		return project
	}

	project := &Project{collect: func() []*parser.TemplateFile {
		return e.moduleTemplates(module.Root)
	}}
	e.projects[module.Root] = project

	return project
}

// moduleTemplates parses every templ file of a module. Files that fail to
// parse are left out; linting them reports the failure.
func (e *Engine) moduleTemplates(root string) []*parser.TemplateFile {
	paths, err := collectModuleFiles(root)
	if err != nil {
		e.notices = append(e.notices, fmt.Errorf("index templates of module %s: %w", root, err))
		return nil
	}

	var templates []*parser.TemplateFile
	for _, path := range paths {
		if templateFile, err := e.parse(path); err == nil {
			templates = append(templates, templateFile)
		}
	}

	return templates
}

func isBefore(left, right parser.Position) bool {
	if left.Line != right.Line {
		return left.Line < right.Line
	}

	return left.Col < right.Col
}

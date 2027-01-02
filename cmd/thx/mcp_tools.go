package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/go-thx/thx/internal/codegen"
	"github.com/go-thx/thx/internal/docs"
	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/mcp"
)

// maxDocsMatches limits a docs search to what is worth reading at once.
const maxDocsMatches = 3

type docsArguments struct {
	Query   string `json:"query"`
	Section string `json:"section"`
}

func docsTool() mcp.Tool {
	return mcp.Tool{
		Name:  "docs",
		Title: "thx documentation",
		Description: "Read the documentation of the thx version this project uses, with code examples. " +
			"Pass query to get the best matching sections, or section to read one in full. " +
			"Without arguments it lists all sections.",
		Input: mcp.Schema{
			"query":   mcp.String(`Topic to look up, e.g. "form validation errors"`),
			"section": mcp.String(`ID of a section to read with its subsections, e.g. "protected-routes"`),
		},
		Call: callDocs,
	}
}

func callDocs(raw json.RawMessage) ([]string, error) {
	arguments, err := mcp.DecodeArguments[docsArguments](raw)
	if err != nil {
		return nil, err
	}

	if arguments.Query != "" && arguments.Section != "" {
		return nil, errors.New("pass either query or section, not both")
	}

	document, err := docs.Load(".")
	if err != nil {
		return nil, fmt.Errorf("load thx documentation: %w", err)
	}

	switch {
	case arguments.Section != "":
		return readDocsSection(document, arguments.Section)
	case arguments.Query != "":
		return searchDocs(document, arguments.Query), nil
	default:
		return []string{document.Contents()}, nil
	}
}

func readDocsSection(document *docs.Document, id string) ([]string, error) {
	markdown, isFound := document.Section(strings.TrimPrefix(id, "#"))
	if !isFound {
		return nil, fmt.Errorf("no section %q, available sections:\n%s", id, document.Contents())
	}

	return []string{markdown}, nil
}

func searchDocs(document *docs.Document, query string) []string {
	matches := document.Search(query, maxDocsMatches)
	if len(matches) == 0 {
		return []string{fmt.Sprintf("Nothing matches %q. Available sections:\n%s", query, document.Contents())}
	}

	blocks := make([]string, 0, len(matches))
	for _, match := range matches {
		blocks = append(blocks, fmt.Sprintf("[section %s: %s]\n\n%s", match.ID, match.Path, match.Markdown()))
	}

	return blocks
}

type routesArguments struct {
	Pattern string `json:"pattern"`
}

func routesTool() mcp.Tool {
	return mcp.Tool{
		Name:  "routes",
		Title: "Project routes",
		Description: "List the routes this project registers with thx, as JSON: method, full path, handler name, group, " +
			"path parameters, and the query and form keys each route accepts.",
		Input: mcp.Schema{
			"pattern": mcp.String(`Go package pattern to search, e.g. "./web/..." (default "./...")`),
		},
		Call: callRoutes,
	}
}

func callRoutes(raw json.RawMessage) ([]string, error) {
	arguments, err := mcp.DecodeArguments[routesArguments](raw)
	if err != nil {
		return nil, err
	}

	tree, err := loadRouteTree(".", arguments.Pattern)
	if err != nil {
		return nil, err
	}

	var output strings.Builder
	if err := codegen.Describe(tree).WriteJSON(&output); err != nil {
		return nil, fmt.Errorf("write routes as JSON: %w", err)
	}

	return []string{output.String()}, nil
}

type lintArguments struct {
	Patterns     []string `json:"patterns"`
	Disable      []string `json:"disable"`
	Extensions   []string `json:"ext"`
	DenyElements []string `json:"deny_elements"`
	ClassesFrom  []string `json:"classes_from"`
}

func lintTool() mcp.Tool {
	return mcp.Tool{
		Name:  "lint",
		Title: "Lint templates",
		Description: "Check .templ files for htmx 4 mistakes, requests that do not fit the project's routes, and HTML and " +
			"accessibility errors. Returns a JSON array of findings; an empty array means none.",
		Input: mcp.Schema{
			"patterns":      mcp.StringList(`Files or directories to check, e.g. ["./web/..."] (default ["./..."])`),
			"disable":       mcp.StringList(`Rule names to skip, e.g. ["a11y/button-type"]`),
			"ext":           mcp.StringList("htmx extensions the app loads (default: detected from <script> tags)"),
			"deny_elements": mcp.StringList("Element names to report as denied"),
			"classes_from":  mcp.StringList("Stylesheets that define the allowed CSS classes"),
		},
		Call: callLint,
	}
}

func callLint(raw json.RawMessage) ([]string, error) {
	arguments, err := mcp.DecodeArguments[lintArguments](raw)
	if err != nil {
		return nil, err
	}

	selectedRules, err := selectRules(ruleSettings{
		disabledRules:  arguments.Disable,
		extensions:     arguments.Extensions,
		deniedElements: arguments.DenyElements,
		stylesheets:    arguments.ClassesFrom,
	})
	if err != nil {
		return nil, err
	}

	patterns := arguments.Patterns
	if len(patterns) == 0 {
		patterns = []string{defaultLintPattern}
	}

	files, err := lint.CollectFiles(patterns)
	if err != nil {
		return nil, fmt.Errorf("collect templ files: %w", err)
	}

	engine := lint.New(selectedRules...)
	results, parseFailures := lintFiles(engine, files)

	var output strings.Builder
	if err := lint.Print(&output, lint.FormatJSON, results); err != nil {
		return nil, fmt.Errorf("print diagnostics: %w", err)
	}

	blocks := []string{output.String()}
	for _, failure := range parseFailures {
		blocks = append(blocks, fmt.Sprintf("not checked: %v", failure))
	}

	for _, notice := range engine.Notices() {
		blocks = append(blocks, fmt.Sprintf("notice: %v", notice))
	}

	return blocks, nil
}

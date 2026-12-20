package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/rules"
	"github.com/go-thx/thx/internal/lint/rules/html"
	"github.com/go-thx/thx/internal/lint/rules/htmx"
)

const defaultLintPattern = "./..."

// lintOptions holds the parsed command line of thx lint.
type lintOptions struct {
	format   lint.Format
	rules    []lint.Rule
	patterns []string
}

// runLint reports accessibility and HTML-correctness issues in .templ files.
// Fails when any error-level diagnostic or parse failure is found; warnings
// alone pass.
// Usage: thx lint [-format text|json] [-disable rule,...] [-ext name,...]
// [-deny-elements name,...] [-classes-from file.css,...] [<pattern> ...]
func runLint(args []string) error {
	options, err := parseLintOptions(args)
	if err != nil {
		return setupError{err: err}
	}

	files, err := lint.CollectFiles(options.patterns)
	if err != nil {
		return setupError{err: fmt.Errorf("collect templ files: %w", err)}
	}

	engine := lint.New(options.rules...)
	results, hasParseFailure := lintFiles(engine, files)
	printNotices(engine)

	if err := lint.Print(os.Stdout, options.format, results); err != nil {
		return fmt.Errorf("print diagnostics: %w", err)
	}

	if hasParseFailure || lint.CountErrors(results) > 0 {
		return errFindings
	}

	return nil
}

func parseLintOptions(args []string) (lintOptions, error) {
	flags := flag.NewFlagSet("lint", flag.ExitOnError)
	formatName := flags.String("format", string(lint.FormatText), "output format: text or json")
	disabled := flags.String("disable", "", "comma-separated rule names to skip")
	extensions := flags.String("ext", "", "comma-separated htmx extensions the app loads (default: detected from <script> tags)")
	deniedElements := flags.String("deny-elements", "", "comma-separated element names html/denied-element reports")
	stylesheets := flags.String("classes-from", "", "comma-separated stylesheets whose classes html/unknown-class accepts")

	if err := flags.Parse(args); err != nil {
		return lintOptions{}, fmt.Errorf("parse flags: %w", err)
	}

	format, err := lint.ParseFormat(*formatName)
	if err != nil {
		return lintOptions{}, fmt.Errorf("parse -format: %w", err)
	}

	ruleOptions, err := parseRuleOptions(*extensions, *deniedElements, *stylesheets)
	if err != nil {
		return lintOptions{}, fmt.Errorf("parse rule options: %w", err)
	}

	selectedRules, err := lint.SelectRules(rules.All(ruleOptions), splitList(*disabled))
	if err != nil {
		return lintOptions{}, fmt.Errorf("parse -disable: %w", err)
	}

	patterns := flags.Args()
	if len(patterns) == 0 {
		patterns = []string{defaultLintPattern}
	}

	return lintOptions{format: format, rules: selectedRules, patterns: patterns}, nil
}

// parseRuleOptions validates -ext and loads -classes-from. An empty -ext keeps
// detection; an empty -deny-elements or -classes-from leaves its rule off.
func parseRuleOptions(extensions, deniedElements, stylesheets string) (rules.Options, error) {
	enabledExtensions := splitList(extensions)
	if err := htmx.ValidateExtensions(enabledExtensions); err != nil {
		return rules.Options{}, fmt.Errorf("parse -ext: %w", err)
	}

	classes, err := loadClasses(splitList(stylesheets))
	if err != nil {
		return rules.Options{}, fmt.Errorf("parse -classes-from: %w", err)
	}

	return rules.Options{
		Extensions:     enabledExtensions,
		DeniedElements: splitList(strings.ToLower(deniedElements)),
		Classes:        classes,
	}, nil
}

func loadClasses(stylesheets []string) (html.ClassSet, error) {
	if len(stylesheets) == 0 {
		return html.ClassSet{}, nil
	}

	return html.LoadClassSet(stylesheets)
}

// lintFiles lints each file, printing parse failures to stderr as they occur
// so the remaining files are still checked.
func lintFiles(engine *lint.Engine, files []string) (results []lint.FileDiagnostics, hasParseFailure bool) {
	for _, file := range files {
		result, err := engine.RunFile(file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			hasParseFailure = true

			continue
		}

		results = append(results, result)
	}

	return results, hasParseFailure
}

// printNotices reports to stderr why route checks were skipped. Notices do
// not fail the run: the remaining rules still checked every file.
func printNotices(engine *lint.Engine) {
	for _, notice := range engine.Notices() {
		fmt.Fprintf(os.Stderr, "notice: %v\n", notice)
	}
}

func splitList(value string) []string {
	var items []string
	for item := range strings.SplitSeq(value, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			items = append(items, trimmed)
		}
	}

	return items
}

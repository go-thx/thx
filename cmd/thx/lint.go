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

// ruleSettings holds the user-supplied configuration of the lint rules.
type ruleSettings struct {
	disabledRules  []string
	extensions     []string
	deniedElements []string
	stylesheets    []string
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
	results, parseFailures := lintFiles(engine, files)
	printParseFailures(parseFailures)
	printNotices(engine)

	if err := lint.Print(os.Stdout, options.format, results); err != nil {
		return fmt.Errorf("print diagnostics: %w", err)
	}

	if len(parseFailures) > 0 || lint.CountErrors(results) > 0 {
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

	selectedRules, err := selectRules(ruleSettings{
		disabledRules:  splitList(*disabled),
		extensions:     splitList(*extensions),
		deniedElements: splitList(*deniedElements),
		stylesheets:    splitList(*stylesheets),
	})
	if err != nil {
		return lintOptions{}, err
	}

	patterns := flags.Args()
	if len(patterns) == 0 {
		patterns = []string{defaultLintPattern}
	}

	return lintOptions{format: format, rules: selectedRules, patterns: patterns}, nil
}

// selectRules configures the lint rules and drops the disabled ones.
func selectRules(settings ruleSettings) ([]lint.Rule, error) {
	ruleOptions, err := parseRuleOptions(settings)
	if err != nil {
		return nil, fmt.Errorf("parse rule options: %w", err)
	}

	selectedRules, err := lint.SelectRules(rules.All(ruleOptions), settings.disabledRules)
	if err != nil {
		return nil, fmt.Errorf("parse -disable: %w", err)
	}

	return selectedRules, nil
}

// parseRuleOptions validates -ext and loads -classes-from. An empty -ext keeps
// detection; an empty -deny-elements or -classes-from leaves its rule off.
func parseRuleOptions(settings ruleSettings) (rules.Options, error) {
	if err := htmx.ValidateExtensions(settings.extensions); err != nil {
		return rules.Options{}, fmt.Errorf("parse -ext: %w", err)
	}

	classes, err := loadClasses(settings.stylesheets)
	if err != nil {
		return rules.Options{}, fmt.Errorf("parse -classes-from: %w", err)
	}

	return rules.Options{
		Extensions:     settings.extensions,
		DeniedElements: lowercased(settings.deniedElements),
		Classes:        classes,
	}, nil
}

func loadClasses(stylesheets []string) (html.ClassSet, error) {
	if len(stylesheets) == 0 {
		return html.ClassSet{}, nil
	}

	return html.LoadClassSet(stylesheets)
}

// lintFiles lints each file. A file that fails to parse is returned as a
// failure, and the remaining files are still checked.
func lintFiles(engine *lint.Engine, files []string) (results []lint.FileDiagnostics, parseFailures []error) {
	for _, file := range files {
		result, err := engine.RunFile(file)
		if err != nil {
			parseFailures = append(parseFailures, err)
			continue
		}

		results = append(results, result)
	}

	return results, parseFailures
}

func printParseFailures(parseFailures []error) {
	for _, failure := range parseFailures {
		fmt.Fprintln(os.Stderr, failure)
	}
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

func lowercased(items []string) []string {
	var lowered []string
	for _, item := range items {
		lowered = append(lowered, strings.ToLower(item))
	}

	return lowered
}

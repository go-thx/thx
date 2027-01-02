package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/config"
)

const defaultLintPattern = "./..."

// lintOptions holds the parsed command line of thx lint.
type lintOptions struct {
	format   lint.Format
	settings config.Settings
	patterns []string
}

// runLint reports accessibility and HTML-correctness issues in .templ files.
// Fails when any error-level diagnostic or parse failure is found; warnings
// alone pass.
// Usage: thx lint [-format text|json|claude-hook] [-disable rule,...] [-ext name,...]
// [-deny-elements name,...] [-classes-from file.css,...] [<pattern> ...]
// Each module's config file supplies the options no flag sets.
func runLint(args []string) error {
	options, err := parseLintOptions(args)
	if err != nil {
		return setupError{err: err}
	}

	isHook := options.format == lint.FormatClaudeHook
	if isHook {
		input, err := readHookInputFromStdin()
		if err != nil {
			return err
		}

		if input.StopHookActive {
			return nil
		}
	}

	resolver, err := config.NewResolver(options.settings)
	if err != nil {
		return setupError{err: fmt.Errorf("parse rule options: %w", err)}
	}

	files, err := lint.CollectFiles(options.patterns)
	if err != nil {
		return setupError{err: fmt.Errorf("collect templ files: %w", err)}
	}

	engine := lint.New()

	results, hasParseFailure, err := lintFiles(engine, resolver, files)
	if err != nil {
		return setupError{err: err}
	}

	printNotices(engine)

	if isHook {
		return reportToHook(results, hasParseFailure)
	}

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
	formatName := flags.String("format", string(lint.FormatText), "output format: text, json or claude-hook")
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

	settings := config.Settings{
		Extensions:   splitList(*extensions),
		DenyElements: splitList(*deniedElements),
		ClassesFrom:  splitList(*stylesheets),
		Disable:      splitList(*disabled),
	}

	patterns := flags.Args()
	if len(patterns) == 0 {
		patterns = []string{defaultLintPattern}
	}

	return lintOptions{format: format, settings: settings, patterns: patterns}, nil
}

// lintFiles lints each file, printing parse failures to stderr as they occur
// so the remaining files are still checked. An invalid configuration file fails
// the whole run.
func lintFiles(engine *lint.Engine, resolver *config.Resolver, files []string) (results []lint.FileDiagnostics, hasParseFailure bool, err error) {
	for _, file := range files {
		rules, err := resolver.RulesFor(file)
		if err != nil {
			return nil, false, fmt.Errorf("configure rules: %w", err)
		}

		result, err := engine.RunFile(file, rules)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			hasParseFailure = true

			continue
		}

		results = append(results, result)
	}

	return results, hasParseFailure, nil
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

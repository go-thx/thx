// Package linttest checks lint rules against .templ fixtures, in the spirit of
// golang.org/x/tools/go/analysis/analysistest.
//
// Expected diagnostics are declared with a templ Go comment on the line above
// the offending element. The comment lists the expected rule names, quoted:
//
//	// want "a11y/img-alt"
//	<img src="/logo.png"/>
//
// Every diagnostic must be expected, and every expectation must be met.
package linttest

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

const wantDirective = "want"

var quotedName = regexp.MustCompile(`"([^"]+)"`)

// Run lints every .templ file in dir with the given rules and compares the
// diagnostics against the file's want comments.
func Run(t *testing.T, dir string, rules ...lint.Rule) {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(dir, "*.templ"))
	if err != nil {
		t.Fatalf("glob fixtures in %s: %v", dir, err)
	}

	if len(files) == 0 {
		t.Fatalf("no .templ fixtures in %s", dir)
	}

	engine := lint.New()
	for _, file := range files {
		checkFile(t, engine, file, rules)
	}
}

// lineRules maps a 1-based line number to the rule names reported on it.
type lineRules map[uint32][]string

func checkFile(t *testing.T, engine *lint.Engine, file string, rules []lint.Rule) {
	t.Helper()

	templateFile, err := parser.Parse(file)
	if err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}

	result, err := engine.RunFile(file, rules)
	if err != nil {
		t.Fatalf("lint %s: %v", file, err)
	}

	for _, notice := range engine.Notices() {
		t.Errorf("notice: %v", notice)
	}

	want := expectedRules(templateFile)
	got := reportedRules(result.Diags)

	for _, line := range sortedLines(want, got) {
		slices.Sort(want[line])
		slices.Sort(got[line])

		if !slices.Equal(want[line], got[line]) {
			t.Errorf("%s:%d: got %s, want %s", file, line, formatNames(got[line]), formatNames(want[line]))
		}
	}
}

func expectedRules(templateFile *parser.TemplateFile) lineRules {
	expected := lineRules{}

	lint.Walk(templateFile, func(node parser.Node) {
		comment, isComment := node.(*parser.GoComment)
		if !isComment {
			return
		}

		arguments, isWant := lint.Directive(comment, wantDirective)
		if !isWant {
			return
		}

		targetLine := lint.CommentTargetLine(comment) + 1
		for _, quoted := range quotedName.FindAllStringSubmatch(arguments, -1) {
			expected[targetLine] = append(expected[targetLine], quoted[1])
		}
	})

	return expected
}

func reportedRules(diagnostics []lint.Diagnostic) lineRules {
	reported := lineRules{}

	for _, diagnostic := range diagnostics {
		line := diagnostic.Range.From.Line + 1
		reported[line] = append(reported[line], diagnostic.Rule)
	}

	return reported
}

func sortedLines(sets ...lineRules) []uint32 {
	var lines []uint32
	for _, set := range sets {
		for line := range set {
			lines = append(lines, line)
		}
	}

	slices.Sort(lines)

	return slices.Compact(lines)
}

func formatNames(names []string) string {
	if len(names) == 0 {
		return "nothing"
	}

	return fmt.Sprintf("[%s]", strings.Join(names, ", "))
}

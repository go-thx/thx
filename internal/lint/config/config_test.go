package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-thx/thx/internal/lint"
)

const (
	jsoncFile   = ".thx-lint.jsonc"
	jsonFile    = ".thx-lint.json"
	inlineStyle = "html/inline-style"
	buttonType  = "a11y/button-type"
)

func TestStandardize(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		want    string
		isValid bool
	}{
		{name: "line comment", source: "{} // note", want: "{}        ", isValid: true},
		{name: "block comment keeps lines", source: "{/*a\nb*/}", want: "{   \n   }", isValid: true},
		{name: "comment markers in strings", source: `["//a", "/*b*/", "\"//"]`, want: `["//a", "/*b*/", "\"//"]`, isValid: true},
		{name: "trailing commas", source: `{"a": [1, 2,], }`, want: `{"a": [1, 2 ]  }`, isValid: true},
		{name: "trailing comma before comment", source: "[1, // one\n]", want: "[1        \n]", isValid: true},
		{name: "comma in string", source: `[",]"]`, want: `[",]"]`, isValid: true},
		{name: "lone comma", source: `[,]`, want: `[,]`},
		{name: "double comma", source: `[1,,]`, want: `[1, ]`},
		{name: "unterminated block comment", source: `{} /* note`, want: `{} /* note`},
		{name: "unterminated string", source: `["a\`, want: `["a\`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := standardize([]byte(test.source))
			if string(got) != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}

			if json.Valid(got) != test.isValid {
				t.Errorf("got valid %t, want %t", !test.isValid, test.isValid)
			}
		})
	}
}

func TestMatchesPattern(t *testing.T) {
	tests := []struct {
		pattern string
		path    string
		want    bool
	}{
		{pattern: "web/mail/...", path: "web/mail/a.templ", want: true},
		{pattern: "web/mail/...", path: "web/mail/deep/a.templ", want: true},
		{pattern: "./web/mail/...", path: "web/mail/a.templ", want: true},
		{pattern: "web/mail/...", path: "web/mailbox/a.templ", want: false},
		{pattern: "web/mail", path: "web/mail/a.templ", want: true},
		{pattern: "web/mail/", path: "web/mail/a.templ", want: true},
		{pattern: "web/mail", path: "web/mail/deep/a.templ", want: false},
		{pattern: "web/mail/a.templ", path: "web/mail/a.templ", want: true},
		{pattern: "web/mail/a.templ", path: "web/mail/b.templ", want: false},
		{pattern: "./...", path: "a.templ", want: true},
		{pattern: "...", path: "web/a.templ", want: true},
		{pattern: ".", path: "a.templ", want: true},
		{pattern: ".", path: "web/a.templ", want: false},
	}

	for _, test := range tests {
		t.Run(test.pattern+" "+test.path, func(t *testing.T) {
			if got := matchesPattern(test.pattern, test.path); got != test.want {
				t.Errorf("got %t, want %t", got, test.want)
			}
		})
	}
}

func TestRulesForOverrides(t *testing.T) {
	root := writeModule(t, `{
		// Buttons are wrapped by a component.
		"disable": ["a11y/button-type"],
		"overrides": [
			{"files": ["mail/..."], "disable": ["html/inline-style"]},
		],
	}`)
	resolver := newResolver(t, Settings{})

	page := ruleNames(t, resolver, filepath.Join(root, "page.templ"))
	expectRule(t, page, inlineStyle, true)
	expectRule(t, page, buttonType, false)

	mail := ruleNames(t, resolver, filepath.Join(root, "mail", "welcome.templ"))
	expectRule(t, mail, inlineStyle, false)
	expectRule(t, mail, buttonType, false)
}

func TestFlagsReplaceConfig(t *testing.T) {
	root := writeModule(t, `{
		"disable": ["a11y/button-type"],
		"overrides": [{"files": ["mail/..."], "disable": ["html/inline-style"]}]
	}`)
	resolver := newResolver(t, Settings{Disable: []string{"a11y/img-alt"}})

	mail := ruleNames(t, resolver, filepath.Join(root, "mail", "welcome.templ"))
	expectRule(t, mail, "a11y/img-alt", false)
	expectRule(t, mail, buttonType, true)
	expectRule(t, mail, inlineStyle, false)
}

func TestConfigIsPerModule(t *testing.T) {
	configured := writeModule(t, `{"disable": ["html/inline-style"]}`)
	unconfigured := t.TempDir()
	writeFile(t, filepath.Join(unconfigured, "go.mod"), "module other\n")
	resolver := newResolver(t, Settings{})

	expectRule(t, ruleNames(t, resolver, filepath.Join(configured, "page.templ")), inlineStyle, false)
	expectRule(t, ruleNames(t, resolver, filepath.Join(unconfigured, "page.templ")), inlineStyle, true)
}

func TestJSONFileName(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module fixture\n")
	writeFile(t, filepath.Join(root, jsonFile), `{"disable": ["html/inline-style"]} // note`)

	expectRule(t, ruleNames(t, newResolver(t, Settings{}), filepath.Join(root, "page.templ")), inlineStyle, false)
}

func TestBothFileNamesAreAnError(t *testing.T) {
	root := writeModule(t, `{}`)
	writeFile(t, filepath.Join(root, jsonFile), `{}`)

	_, err := newResolver(t, Settings{}).RulesFor(filepath.Join(root, "page.templ"))
	if err == nil {
		t.Fatal("got no error for two config files")
	}

	for _, path := range []string{filepath.Join(root, jsoncFile), filepath.Join(root, jsonFile)} {
		if !strings.Contains(err.Error(), path) {
			t.Errorf("got error %q, want it to name %s", err, path)
		}
	}
}

func TestStylesheetsAreRelativeToConfig(t *testing.T) {
	root := writeModule(t, `{"classesFrom": ["static/app.css"]}`)
	writeFile(t, filepath.Join(root, "static", "app.css"), ".stack {}")

	ruleNames(t, newResolver(t, Settings{}), filepath.Join(root, "page.templ"))
}

func TestInvalidConfig(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "unknown key", content: `{"disabled": []}`, want: `unknown field "disabled"`},
		{name: "unknown rule", content: `{"disable": ["html/nope"]}`, want: "unknown rules: html/nope"},
		{name: "unknown rule in override", content: `{"overrides": [{"files": ["a"], "disable": ["html/nope"]}]}`, want: "overrides[0]: disable rules: unknown rules: html/nope"},
		{name: "unknown extension", content: `{"extensions": ["nope"]}`, want: `unknown htmx extension "nope"`},
		{name: "missing stylesheet", content: `{"classesFrom": ["nope.css"]}`, want: "read stylesheet"},
		{name: "override without files", content: `{"overrides": [{"disable": []}]}`, want: `"files" is empty`},
		{name: "glob pattern", content: `{"overrides": [{"files": ["mail/**"]}]}`, want: "globs are not supported"},
		{name: "pattern outside module", content: `{"overrides": [{"files": ["../mail/..."]}]}`, want: "must be a path below"},
		{name: "syntax error", content: "{\n// note\n\"disable\": nope\n}", want: "line 3"},
		{name: "wrong type", content: "{\n\"disable\": \"a\"\n}", want: "line 2"},
		{name: "trailing content", content: `{} {}`, want: "unexpected content"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := writeModule(t, test.content)

			_, err := newResolver(t, Settings{}).RulesFor(filepath.Join(root, "page.templ"))
			if err == nil {
				t.Fatal("got no error")
			}

			for _, want := range []string{test.want, jsoncFile} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("got error %q, want it to contain %q", err, want)
				}
			}
		})
	}
}

func TestInvalidFlags(t *testing.T) {
	if _, err := NewResolver(Settings{Disable: []string{"html/nope"}}); err == nil {
		t.Fatal("got no error for an unknown rule")
	}
}

func newResolver(t *testing.T, flags Settings) *Resolver {
	t.Helper()

	resolver, err := NewResolver(flags)
	if err != nil {
		t.Fatalf("create resolver: %v", err)
	}

	return resolver
}

func writeModule(t *testing.T, config string) string {
	t.Helper()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module fixture\n")
	writeFile(t, filepath.Join(root, jsoncFile), config)

	return root
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create directory for %s: %v", path, err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func ruleNames(t *testing.T, resolver *Resolver, path string) map[string]bool {
	t.Helper()

	selected, err := resolver.RulesFor(path)
	if err != nil {
		t.Fatalf("resolve rules for %s: %v", path, err)
	}

	return namesOf(selected)
}

func namesOf(selected []lint.Rule) map[string]bool {
	names := map[string]bool{}
	for _, rule := range selected {
		names[rule.Name()] = true
	}

	return names
}

func expectRule(t *testing.T, names map[string]bool, name string, want bool) {
	t.Helper()

	if names[name] != want {
		t.Errorf("rule %s: got enabled %t, want %t", name, names[name], want)
	}
}

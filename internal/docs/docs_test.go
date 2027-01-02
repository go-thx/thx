package docs

import (
	"strings"
	"testing"
)

const sampleSource = "intro\n\n" +
	"## Setup\n\nInstall it.\n\n" +
	"```bash\n# not a heading\n```\n\n" +
	"### Form & query binding\n\nDecodes values.\n\n" +
	"## Setup\n\nAgain.\n"

func TestParse(t *testing.T) {
	want := "- setup: Setup\n" +
		"  - form--query-binding: Form & query binding\n" +
		"- setup-1: Setup\n"

	if got := Parse(sampleSource).Contents(); got != want {
		t.Errorf("Contents:\n%s\nwant:\n%s", got, want)
	}
}

func TestSectionIncludesSubsections(t *testing.T) {
	markdown, isFound := Parse(sampleSource).Section("setup")
	if !isFound {
		t.Fatal("section not found")
	}

	if !strings.Contains(markdown, "# not a heading") || !strings.Contains(markdown, "Decodes values.") {
		t.Errorf("section is incomplete:\n%s", markdown)
	}

	if strings.Contains(markdown, "Again.") {
		t.Errorf("section runs into the next one:\n%s", markdown)
	}

	if _, isFound := Parse(sampleSource).Section("missing"); isFound {
		t.Error("found a section that does not exist")
	}
}

func TestNextFenceKeepsLongerFenceOpen(t *testing.T) {
	document := Parse("# A\n````md\n```\n# B\n```\n````\n# C\n")

	if got := document.Contents(); got != "- a: A\n- c: C\n" {
		t.Errorf("Contents = %q", got)
	}
}

func TestLoadAndSearch(t *testing.T) {
	document, err := Load(".")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if strings.Contains(document.Contents(), "goldr") {
		t.Error("documentation still lists the references section")
	}

	tests := map[string]string{
		"how to paginate a list":               "pagination",
		"show validation errors on a form":     "form-validation-with-field-level-errors",
		"cache a partial":                      "caching",
		"require login for a route":            "protected-routes",
		"how do I test a handler?":             "handler-and-component-tests",
		"toast notification after redirect":    "full-page-redirects-cookie-based-flash",
		"csrf":                                 "csrf-protection",
		"update several parts of the page oob": "out-of-band-updates",
	}

	for query, want := range tests {
		t.Run(query, func(t *testing.T) {
			var found []string
			for _, section := range document.Search(query, 3) {
				found = append(found, section.ID)
			}

			if !strings.Contains(" "+strings.Join(found, " ")+" ", " "+want+" ") {
				t.Errorf("found %v, want %s among them", found, want)
			}
		})
	}

	if matches := document.Search("how to do the", 3); len(matches) != 0 {
		t.Errorf("stop words matched %d sections", len(matches))
	}
}

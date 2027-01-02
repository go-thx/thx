package templversion

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectOwnModuleIsSupported(t *testing.T) {
	version, err := Detect(".")
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}

	if version == "" {
		t.Fatal("Detect found no templ version in the thx module")
	}

	if warning := Warning(version); warning != "" {
		t.Errorf("thx requires an unsupported templ version: %s", warning)
	}
}

func TestDetectWithoutVersion(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")

	tests := map[string]map[string]string{
		"outside a module": {},
		"no templ dependency": {
			"go.mod": "module app.test\n\ngo 1.26\n",
		},
		"replaced by a local directory": {
			"go.mod": "module app.test\n\ngo 1.26\n\n" +
				"require github.com/a-h/templ v0.3.1\n\n" +
				"replace github.com/a-h/templ => ./templ\n",
			"templ/go.mod": "module github.com/a-h/templ\n\ngo 1.26\n",
		},
	}

	for name, files := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, files)

			version, err := Detect(dir)
			if err != nil {
				t.Fatalf("Detect: %v", err)
			}

			if version != "" {
				t.Errorf("Detect = %q, want no version", version)
			}
		})
	}
}

func TestDetectReportsBrokenModule(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"go.mod": "module app.test\n\nnonsense\n"})

	_, err := Detect(dir)
	if err == nil {
		t.Fatal("Detect succeeded on a malformed go.mod")
	}

	if !strings.Contains(err.Error(), "nonsense") {
		t.Errorf("error omits the go command's output: %v", err)
	}
}

func TestWarning(t *testing.T) {
	tests := map[string]struct {
		version string
		want    string
	}{
		"below minimum":            {version: "v0.3.1001", want: "older"},
		"pre-release of minimum":   {version: "v0.3.1020-0.20260501000000-abcdefabcdef", want: "older"},
		"minimum":                  {version: MinSupported},
		"inside":                   {version: "v0.3.1100"},
		"maximum":                  {version: MaxSupported},
		"pseudo-version after max": {version: "v0.3.1119-0.20261201000000-abcdefabcdef", want: "newer"},
		"next minor":               {version: "v0.4.0", want: "newer"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			warning := Warning(test.version)

			if test.want == "" && warning != "" {
				t.Errorf("Warning(%s) = %q, want none", test.version, warning)
			}

			if !strings.Contains(warning, test.want) {
				t.Errorf("Warning(%s) = %q, want it to contain %q", test.version, warning, test.want)
			}
		})
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		path := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create directory for %s: %v", name, err)
		}

		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

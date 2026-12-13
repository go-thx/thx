package lint

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCollectFiles(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root,
		"top.templ",
		"top.go",
		"pages/page.templ",
		"pages/nested/deep.templ",
		"node_modules/pkg/dep.templ",
		"testdata/fixture.templ",
		"vendor/mod/vendored.templ",
		".git/hidden.templ",
		"_draft/draft.templ",
	)

	tests := []struct {
		name     string
		patterns []string
		want     []string
	}{
		{
			name:     "recursive skips ignored dirs",
			patterns: []string{root + "/..."},
			want:     []string{"pages/nested/deep.templ", "pages/page.templ", "top.templ"},
		},
		{
			name:     "dir is not recursive",
			patterns: []string{filepath.Join(root, "pages")},
			want:     []string{"pages/page.templ"},
		},
		{
			name:     "explicit root may be a skipped dir name",
			patterns: []string{filepath.Join(root, "testdata") + "/..."},
			want:     []string{"testdata/fixture.templ"},
		},
		{
			name:     "file and overlapping pattern are deduplicated",
			patterns: []string{filepath.Join(root, "top.templ"), root + "/..."},
			want:     []string{"pages/nested/deep.templ", "pages/page.templ", "top.templ"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, err := CollectFiles(test.patterns)
			if err != nil {
				t.Fatalf("collect files: %v", err)
			}

			got := relativeSorted(t, root, files)
			if !slices.Equal(got, test.want) {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestCollectModuleFilesStopsAtNestedModules(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root,
		"go.mod",
		"layout.templ",
		"pages/page.templ",
		"tools/go.mod",
		"tools/tool.templ",
		"testdata/fixture.templ",
	)

	files, err := collectModuleFiles(root)
	if err != nil {
		t.Fatalf("collect module files: %v", err)
	}

	got := relativeSorted(t, root, files)
	want := []string{"layout.templ", "pages/page.templ"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCollectFilesDeduplicatesSpellings(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, "top.templ", "pages/page.templ")
	t.Chdir(root)

	files, err := CollectFiles([]string{"./top.templ", "pages/../top.templ", "./..."})
	if err != nil {
		t.Fatalf("collect files: %v", err)
	}

	want := []string{"./top.templ", filepath.Join("pages", "page.templ")}
	if !slices.Equal(files, want) {
		t.Errorf("got %v, want %v", files, want)
	}
}

func TestCollectFilesMissingPath(t *testing.T) {
	_, err := CollectFiles([]string{filepath.Join(t.TempDir(), "missing")})
	if err == nil {
		t.Fatal("expected error for missing path")
	}
}

func writeFiles(t *testing.T, root string, paths ...string) {
	t.Helper()

	for _, path := range paths {
		fullPath := filepath.Join(root, path)

		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("create dir for %s: %v", path, err)
		}

		if err := os.WriteFile(fullPath, nil, 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}

func relativeSorted(t *testing.T, root string, files []string) []string {
	t.Helper()

	relativePaths := make([]string, 0, len(files))
	for _, file := range files {
		relativePath, err := filepath.Rel(root, file)
		if err != nil {
			t.Fatalf("relative path for %s: %v", file, err)
		}

		relativePaths = append(relativePaths, filepath.ToSlash(relativePath))
	}

	slices.Sort(relativePaths)

	return relativePaths
}

package codegen

import (
	"os"
	"slices"
	"testing"
)

func TestExtractRoutesInsideScopeWrappers(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}

	pkgs, err := LoadPackages(dir, "./testdata/app")
	if err != nil {
		t.Fatalf("load fixture app: %v", err)
	}

	tree, err := Extract(pkgs)
	if err != nil {
		t.Fatalf("extract routes: %v", err)
	}

	var paths []string
	for _, route := range Describe(tree).Routes {
		paths = append(paths, route.Method+" "+route.Path)
	}

	want := []string{"GET /", "POST /login", "GET /users", "GET /users/{id}"}
	if !slices.Equal(paths, want) {
		t.Errorf("routes = %v, want %v", paths, want)
	}
}

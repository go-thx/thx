package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const pathJoinProbe = `package main

import "fmt"

func main() {
	fmt.Println(pathJoin("", "/"))
	fmt.Println(pathJoin("", "/admin"))
	fmt.Println(pathJoin("/admin", "/"))
	fmt.Println(pathJoin("/admin/", "/questions"))
	fmt.Println(pathJoin("/admin", "/questions/"))
}
`

func TestGeneratedPathJoinDropsTrailingSlash(t *testing.T) {
	routeFile, err := GenerateRouteFile("main")
	if err != nil {
		t.Fatalf("generate route file: %v", err)
	}

	got := runProbe(t, map[string]string{
		"route.go": string(routeFile),
		"main.go":  pathJoinProbe,
	})

	want := []string{"/", "/admin", "/admin", "/admin/questions", "/admin/questions"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got %v, want %v", got, want)
	}
}

func route(name, path string) RouteEntry {
	return RouteEntry{Name: name, Method: "GET", Path: path, PathParams: extractPathParams(path)}
}

const generatedURLProbe = `package main

import "fmt"

func main() {
	fmt.Println(GetIndex().Path())
	fmt.Println(GetList().Path())
	fmt.Println(GetUser("a/b?x=1#y").Path())
	fmt.Println(GetFile("docs/a b.pdf").Path())
	fmt.Println(Root().GetItem("42").Path())
	fmt.Println(Root().Admin().GetReport("2026").Path())
	fmt.Println(Root().Admin().GetIndex().Path())
}
`

func TestGeneratedURLs(t *testing.T) {
	tree := &RouteTree{
		Routes: []RouteEntry{
			route("GetIndex", "/{$}"),
			route("GetList", "/list/{$}"),
			route("GetUser", "/users/{id}"),
			route("GetFile", "/files/{path...}"),
		},
		Groups: []RouteGroup{{
			Name:   "Root",
			Prefix: "/",
			Routes: []RouteEntry{route("GetItem", "/items/{id}/edit")},
			Groups: []RouteGroup{{
				Name:   "Admin",
				Prefix: "/admin/",
				Routes: []RouteEntry{route("GetIndex", "/"), route("GetReport", "/reports/{year}")},
			}},
		}},
	}

	source, err := Generate(tree, "main")
	if err != nil {
		t.Fatalf("generate routes: %v", err)
	}

	routeFile, err := GenerateRouteFile("main")
	if err != nil {
		t.Fatalf("generate route file: %v", err)
	}

	got := runProbe(t, map[string]string{
		"gen.go":   string(source),
		"route.go": string(routeFile),
		"main.go":  generatedURLProbe,
	})

	want := []string{
		"/",
		"/list/",
		"/users/a%2Fb%3Fx=1%23y",
		"/files/docs/a%20b.pdf",
		"/items/42/edit",
		"/admin/reports/2026",
		"/admin",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRouteMethodNameIgnoresWildcardsAndExactMatch(t *testing.T) {
	tests := map[string]string{
		"/{$}":             "GetIndex",
		"/users/{$}":       "GetUsers",
		"/files/{path...}": "GetFiles",
	}

	for path, want := range tests {
		if got := routeMethodName("GET", path); got != want {
			t.Errorf("routeMethodName(%q) = %q, want %q", path, got, want)
		}
	}
}

// runProbe writes the files into a fresh module, runs it and returns its
// output lines.
func runProbe(t *testing.T, files map[string]string) []string {
	t.Helper()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module probe\n\ngo 1.24\n")
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}

	command := exec.Command("go", "run", ".")
	command.Dir = dir

	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("run probe: %v\n%s", err, output)
	}

	return strings.Split(strings.TrimSpace(string(output)), "\n")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

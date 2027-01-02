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

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module probe\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "route.go"), string(routeFile))
	writeFile(t, filepath.Join(dir, "main.go"), pathJoinProbe)

	command := exec.Command("go", "run", ".")
	command.Dir = dir

	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("run probe: %v\n%s", err, output)
	}

	got := strings.Fields(string(output))
	want := []string{"/", "/admin", "/admin", "/admin/questions", "/admin/questions"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got %v, want %v", got, want)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

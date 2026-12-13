package codegen

import (
	"os"
	"slices"
	"testing"
)

func TestListFixtureApp(t *testing.T) {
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

	want := []RouteInfo{
		{Method: "GET", Path: "/", Query: "app.SearchQuery", Helper: "Index()"},
		{Method: "POST", Path: "/login", Query: "struct{}", Input: "app.LoginInput", Helper: "PostLogin()"},
		{Method: "GET", Path: "/users", Query: "struct{}", Helper: "Users().ListUsers()"},
		{Method: "GET", Path: "/users/{id}", Query: "struct{}", Helper: "Users().GetUser(id)"},
	}

	if got := List(tree); !slices.Equal(got, want) {
		t.Errorf("List() =\n%+v\nwant\n%+v", got, want)
	}
}

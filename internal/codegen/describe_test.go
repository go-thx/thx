package codegen

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func testTree() *RouteTree {
	return &RouteTree{
		Routes: []RouteEntry{
			{Name: "GetIndex", Method: "GET", Path: "/"},
		},
		Groups: []RouteGroup{
			{
				Name:   "Private",
				Prefix: "/private",
				Routes: []RouteEntry{
					{Name: "GetIndex", Method: "GET", Path: "/"},
					{
						Name:       "GetUser",
						Method:     "GET",
						Path:       "/users/{id}",
						PathParams: []PathParam{{Name: "id"}},
						Query:      &KeySchema{Patterns: []string{"page", "Search"}},
					},
				},
				Groups: []RouteGroup{
					{
						Name:   "Admin",
						Prefix: "/admin",
						Routes: []RouteEntry{
							{
								Name:   "PostReset",
								Method: "POST",
								Path:   "/reset",
								Form:   &KeySchema{Patterns: []string{"confirm"}},
							},
						},
					},
				},
			},
		},
		Assets: []AssetGroup{
			{Name: "Assets", Prefix: "/assets", Entries: []AssetEntry{{}, {}}},
		},
	}
}

func TestDescribeFlattensPaths(t *testing.T) {
	d := Describe(testTree())

	want := []struct {
		method string
		path   string
		group  string
	}{
		{"GET", "/", ""},
		{"GET", "/private", "Private"},
		{"GET", "/private/users/{id}", "Private"},
		{"POST", "/private/admin/reset", "Private.Admin"},
	}

	if len(d.Routes) != len(want) {
		t.Fatalf("got %d routes, want %d: %+v", len(d.Routes), len(want), d.Routes)
	}

	for i, w := range want {
		got := d.Routes[i]
		if got.Method != w.method || got.Path != w.path || got.Group != w.group {
			t.Errorf("route %d: got %s %s (group %q), want %s %s (group %q)",
				i, got.Method, got.Path, got.Group, w.method, w.path, w.group)
		}
	}
}

func TestDescribeParamsAndQuery(t *testing.T) {
	d := Describe(testTree())

	user := d.Routes[2]
	if len(user.Params) != 1 || user.Params[0] != "id" {
		t.Errorf("params: got %v, want [id]", user.Params)
	}

	wantQuery := []string{"page", "Search"}
	if !slices.Equal(user.Query, wantQuery) {
		t.Errorf("query: got %v, want %v", user.Query, wantQuery)
	}

	reset := d.Routes[3]
	if !slices.Equal(reset.Form, []string{"confirm"}) {
		t.Errorf("form: got %v, want [confirm]", reset.Form)
	}
}

func TestDescribeAssets(t *testing.T) {
	d := Describe(testTree())

	if len(d.Assets) != 1 {
		t.Fatalf("got %d asset groups, want 1", len(d.Assets))
	}
	if d.Assets[0].Prefix != "/assets" || d.Assets[0].Files != 2 {
		t.Errorf("got %+v, want prefix /assets with 2 files", d.Assets[0])
	}
}

func TestWriteTable(t *testing.T) {
	var buf bytes.Buffer
	if err := Describe(testTree()).WriteTable(&buf); err != nil {
		t.Fatalf("WriteTable: %v", err)
	}

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")

	if !strings.HasPrefix(lines[0], "METHOD  PATH") {
		t.Errorf("header: got %q", lines[0])
	}

	// Column starts must align between header and every row.
	pathCol := strings.Index(lines[0], "PATH")
	for _, line := range lines[1:5] {
		if got := strings.Index(line, "/"); got != pathCol {
			t.Errorf("path column at %d, want %d: %q", got, pathCol, line)
		}
	}

	if !strings.Contains(buf.String(), "page,Search") {
		t.Error("query column missing keys")
	}
	if !strings.Contains(buf.String(), "confirm") {
		t.Error("form column missing keys")
	}
	if !strings.Contains(buf.String(), "assets Assets → /assets (2 files)") {
		t.Error("assets line missing")
	}
}

func TestWriteJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := Describe(testTree()).WriteJSON(&buf); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}

	var out Description
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(out.Routes) != 4 || out.Routes[3].Path != "/private/admin/reset" {
		t.Errorf("round trip mismatch: %+v", out.Routes)
	}
}

func TestDescribeEmptyTree(t *testing.T) {
	var buf bytes.Buffer
	d := Describe(&RouteTree{})

	if len(d.Routes) != 0 {
		t.Errorf("got %d routes, want 0", len(d.Routes))
	}
	if err := d.WriteTable(&buf); err != nil {
		t.Fatalf("WriteTable: %v", err)
	}
	if strings.TrimSpace(buf.String()) != "METHOD  PATH  NAME  QUERY  FORM" {
		t.Errorf("got %q", buf.String())
	}
}

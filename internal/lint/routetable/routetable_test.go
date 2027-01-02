package routetable

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-thx/thx/internal/codegen"
)

// generatedTree mirrors the shapes the generator emits: top-level routes,
// groups, nested groups, path parameters, SSE/WS routes and assets.
var generatedTree = codegen.RouteTree{
	Routes: []codegen.RouteEntry{
		{Name: "GetIndex", Method: "GET", Path: "/"},
	},
	Groups: []codegen.RouteGroup{
		{
			Name:   "Public",
			Prefix: "/public",
			Routes: []codegen.RouteEntry{
				{Name: "GetLogin", Method: "GET", Path: "/login"},
				{
					Name:   "PostLogin",
					Method: "POST",
					Path:   "/login",
					Query:  &codegen.KeySchema{},
					Form:   &codegen.KeySchema{Patterns: []string{"email", "password", "items.{n}.qty"}},
				},
			},
		},
		{
			Name:   "Private",
			Prefix: "/private",
			Routes: []codegen.RouteEntry{
				{Name: "GetIndex", Method: "GET", Path: "/"},
				{Name: "GetUser", Method: "GET", Path: "/users/{id}", PathParams: []codegen.PathParam{{Name: "id"}}},
				{Name: "Events", Method: "SSE", Path: "/events"},
			},
			Groups: []codegen.RouteGroup{
				{
					Name:   "Admin",
					Prefix: "/admin",
					Routes: []codegen.RouteEntry{
						{Name: "DeleteUser", Method: "DELETE", Path: "/users/{id}", PathParams: []codegen.PathParam{{Name: "id"}}},
						{Name: "Ws", Method: "WS", Path: "/ws"},
					},
				},
			},
		},
	},
	Assets: []codegen.AssetGroup{
		{
			Name:    "Assets",
			Entries: []codegen.AssetEntry{{FilePath: "/assets/app.js", FuncName: "AppJs", Hash: "abc123"}},
		},
	},
}

func TestParseGeneratorOutput(t *testing.T) {
	table := generateTable(t, generatedTree)

	want := map[string]Route{
		"GetIndex":                 {Method: "GET", Pattern: "/"},
		"Public.GetLogin":          {Method: "GET", Pattern: "/public/login"},
		"Public.PostLogin":         {Method: "POST", Pattern: "/public/login"},
		"Private.GetIndex":         {Method: "GET", Pattern: "/private/"},
		"Private.GetUser":          {Method: "GET", Pattern: "/private/users/{id}", Params: []string{"id"}},
		"Private.Events":           {Method: "SSE", Pattern: "/private/events"},
		"Private.Admin.DeleteUser": {Method: "DELETE", Pattern: "/private/admin/users/{id}", Params: []string{"id"}},
		"Private.Admin.Ws":         {Method: "WS", Pattern: "/private/admin/ws"},
	}

	if len(table.routes) != len(want) {
		t.Errorf("got %d routes, want %d", len(table.routes), len(want))
	}

	for key, wantRoute := range want {
		got, found := table.routes[key]
		if !found {
			t.Errorf("route %s missing", key)
			continue
		}

		if got.Method != wantRoute.Method || got.Pattern != wantRoute.Pattern || !slices.Equal(got.Params, wantRoute.Params) {
			t.Errorf("route %s = %+v, want method %s pattern %s params %v", key, got, wantRoute.Method, wantRoute.Pattern, wantRoute.Params)
		}
	}

	if !table.IsAsset("/assets/app.js?v=1") || table.IsAsset("/app.js") {
		t.Errorf("asset prefixes = %v, want [/assets/]", table.assetPrefixes)
	}
}

func TestMatch(t *testing.T) {
	table := generateTable(t, generatedTree)

	tests := []struct {
		url  string
		want []string
	}{
		{url: "/", want: []string{"GetIndex"}},
		{url: "/public/login", want: []string{"Public.GetLogin", "Public.PostLogin"}},
		{url: "/public/login/", want: []string{"Public.GetLogin", "Public.PostLogin"}},
		{url: "/private", want: []string{"Private.GetIndex"}},
		{url: "/private/users/7?tab=a#x", want: []string{"Private.GetUser"}},
		{url: "/private/users", want: nil},
		{url: "/private/users/7/edit", want: nil},
		{url: "/nope", want: nil},
	}

	for _, test := range tests {
		t.Run(test.url, func(t *testing.T) {
			var got []string
			for _, route := range table.Match(test.url) {
				got = append(got, chainKey(route.Chain))
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}

// rootGroupTree covers the URL shapes whose generated path expressions are
// not plain concatenations: a group mounted at "/", wildcards and {$}.
var rootGroupTree = codegen.RouteTree{
	Routes: []codegen.RouteEntry{
		{Name: "GetList", Method: "GET", Path: "/list/{$}"},
	},
	Groups: []codegen.RouteGroup{
		{
			Name:   "Root",
			Prefix: "/",
			Routes: []codegen.RouteEntry{
				{Name: "GetUser", Method: "GET", Path: "/users/{id}", PathParams: []codegen.PathParam{{Name: "id"}}},
				{Name: "GetFile", Method: "GET", Path: "/files/{path...}", PathParams: []codegen.PathParam{{Name: "path", IsWildcard: true}}},
			},
		},
	},
}

func TestMatchRootGroupWildcardAndExact(t *testing.T) {
	table := generateTable(t, rootGroupTree)

	tests := []struct {
		url  string
		want []string
	}{
		{url: "/users/42", want: []string{"Root.GetUser"}},
		{url: "/files/a/b.pdf", want: []string{"Root.GetFile"}},
		{url: "/list/", want: []string{"GetList"}},
		{url: "//users/42", want: nil},
	}

	for _, test := range tests {
		t.Run(test.url, func(t *testing.T) {
			var got []string
			for _, route := range table.Match(test.url) {
				got = append(got, chainKey(route.Chain))
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestPatternMatchesRestWildcard(t *testing.T) {
	if !patternMatches("/files/{path...}", "/files/a/b/c") {
		t.Error("rest wildcard should match nested segments")
	}

	if patternMatches("/files/{path...}", "/other/a") {
		t.Error("rest wildcard must still match the literal prefix")
	}
}

func TestResolve(t *testing.T) {
	routes := &FileRoutes{ImportName: "routes", Table: generateTable(t, generatedTree)}

	tests := []struct {
		expression string
		want       string
	}{
		{expression: `routes.Public().PostLogin().Path()`, want: "Public.PostLogin"},
		{expression: `routes.Private().GetUser(user.ID).Query("tab", "a").String()`, want: "Private.GetUser"},
		{expression: `templ.URL(routes.Private().Admin().Ws().Path())`, want: "Private.Admin.Ws"},
		{expression: `templ.SafeURL(templ.URL(routes.GetIndex().Path()))`, want: "GetIndex"},
		{expression: `routes.Public().PostLogin()`, want: ""},
		{expression: `other.Public().PostLogin().Path()`, want: ""},
		{expression: `link`, want: ""},
		{expression: `helpers.Link(routes.GetIndex()).Path()`, want: ""},
		{expression: `routes.Public().Missing().Path()`, want: ""},
		{expression: `not valid go (`, want: ""},
	}

	for _, test := range tests {
		t.Run(test.expression, func(t *testing.T) {
			route, isResolved := routes.Resolve(test.expression)

			got := ""
			if isResolved {
				got = chainKey(route.Chain)
			}

			if got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestHelper(t *testing.T) {
	route := Route{Chain: []string{"Private", "Admin", "DeleteUser"}, Params: []string{"id"}}

	if got := route.Helper("r"); got != "r.Private().Admin().DeleteUser(id)" {
		t.Errorf("got %q", got)
	}
}

// generateTable runs the real generator and parses its output, so a change in
// the generated shape breaks this test rather than silently disabling the
// route rules.
func generateTable(t *testing.T, tree codegen.RouteTree) *Table {
	t.Helper()

	tree.Groups = slices.Clone(tree.Groups)

	source, err := codegen.Generate(&tree, "routes")
	if err != nil {
		t.Fatalf("generate routes: %v", err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gen.go"), source, 0o644); err != nil {
		t.Fatalf("write generated routes: %v", err)
	}

	if !isGeneratedDir(dir) {
		t.Fatal("generated output lacks the generated marker")
	}

	table, err := parseTable(dir)
	if err != nil {
		t.Fatalf("parse generated routes: %v", err)
	}

	return table
}

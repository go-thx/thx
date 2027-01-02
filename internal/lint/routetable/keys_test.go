package routetable

import (
	"go/types"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/go-thx/thx/internal/codegen"
	"github.com/go-thx/thx/internal/formkeys"
)

const formKeysPackage = "github.com/go-thx/thx/internal/formkeys"

// TestKeysMatchDecoder runs the decoder's shared key cases through the
// generator's key schema and the lint matcher.
func TestKeysMatchDecoder(t *testing.T) {
	keys := &Keys{patterns: inputSchema(t).Patterns}

	for _, keyCase := range formkeys.Cases {
		if got := keys.Accepts(keyCase.Key); got != keyCase.IsAccepted {
			t.Errorf("Accepts(%q) = %v, want %v; patterns %v", keyCase.Key, got, keyCase.IsAccepted, keys.patterns)
		}
	}
}

func TestKeysRecursiveTail(t *testing.T) {
	keys := &Keys{patterns: []string{"tree.children.{n}.**"}}

	if !keys.Accepts("tree.children.0.children.1.label") {
		t.Error("tail should accept nested keys")
	}

	if keys.Accepts("tree.children.0") {
		t.Error("tail needs at least one further segment")
	}
}

func TestDirectiveKeys(t *testing.T) {
	table := generateTable(t, generatedTree)

	login := table.routes["Public.PostLogin"]
	if login.Form == nil || !login.Form.Accepts("email") || login.Form.Accepts("emial") {
		t.Errorf("PostLogin form keys = %+v", login.Form)
	}

	if login.Query == nil || len(login.Query.Patterns()) != 0 {
		t.Errorf("PostLogin query keys = %+v, want known and empty", login.Query)
	}

	index := table.routes["GetIndex"]
	if index.Form != nil || index.Query != nil {
		t.Errorf("GetIndex keys = %+v / %+v, want unknown", index.Query, index.Form)
	}
}

func inputSchema(t *testing.T) *codegen.KeySchema {
	t.Helper()

	// Type-checked from source like codegen.LoadPackages: export data may be
	// newer than golang.org/x/tools can read.
	mode := packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedImports | packages.NeedDeps
	loaded, err := packages.Load(&packages.Config{Mode: mode}, formKeysPackage)
	if err != nil || len(loaded) != 1 || len(loaded[0].Errors) > 0 {
		t.Fatalf("load %s: %v %v", formKeysPackage, err, packageErrors(loaded))
	}

	input := loaded[0].Types.Scope().Lookup("Input")
	if input == nil {
		t.Fatal("formkeys.Input not found")
	}

	schema := codegen.KeySchemaOf(input.(*types.TypeName).Type())
	if schema == nil {
		t.Fatal("formkeys.Input has no key schema")
	}

	return schema
}

func packageErrors(loaded []*packages.Package) []packages.Error {
	var errors []packages.Error
	for _, loadedPackage := range loaded {
		errors = append(errors, loadedPackage.Errors...)
	}

	return errors
}

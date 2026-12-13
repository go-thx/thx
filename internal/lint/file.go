package lint

import (
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	templparser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint/routetable"
)

// File is a parsed templ file plus the project context rules may need.
type File struct {
	Path     string
	Template *templparser.TemplateFile
	// Routes resolves generated route helpers. It is nil when the file imports
	// no package written by `thx generate routes`; route rules then stay
	// silent.
	Routes *routetable.FileRoutes
	// Project covers every templ file of the file's Go module. It is nil
	// outside a module; project rules then stay silent.
	Project *Project
}

// fileImports reads the Go imports of a templ file. templ keeps the Go code
// between the package clause and the first template as raw expressions.
func fileImports(templateFile *templparser.TemplateFile) []routetable.Import {
	var goCode strings.Builder
	goCode.WriteString("package imports\n")

	for _, node := range templateFile.Nodes {
		if expression, isGoCode := node.(*templparser.TemplateFileGoExpression); isGoCode {
			goCode.WriteString(expression.Expression.Value)
			goCode.WriteString("\n")
		}
	}

	syntax, err := parser.ParseFile(token.NewFileSet(), "", goCode.String(), parser.ImportsOnly)
	if err != nil {
		return nil
	}

	imports := make([]routetable.Import, 0, len(syntax.Imports))
	for _, spec := range syntax.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}

		imported := routetable.Import{Path: path}
		if spec.Name != nil {
			imported.Name = spec.Name.Name
		}

		imports = append(imports, imported)
	}

	return imports
}

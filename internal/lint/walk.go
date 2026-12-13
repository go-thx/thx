package lint

import parser "github.com/a-h/templ/parser/v2"

// Walk calls visit for every node inside the file's templates, parents before
// children. HTMLTemplate is not a CompositeNode, so its children are walked
// explicitly (matching how templ's own diagnostics walker handles it).
func Walk(templateFile *parser.TemplateFile, visit func(parser.Node)) {
	for _, node := range templateFile.Nodes {
		if template, ok := node.(*parser.HTMLTemplate); ok {
			walkNodes(template.Children, visit)
		}
	}
}

func walkNodes(nodes []parser.Node, visit func(parser.Node)) {
	for _, node := range nodes {
		visit(node)

		if composite, ok := node.(parser.CompositeNode); ok {
			walkNodes(composite.ChildNodes(), visit)
		}
	}
}

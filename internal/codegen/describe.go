package codegen

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
)

// DescribedRoute is a single flattened route with its fully joined URL path.
type DescribedRoute struct {
	Method string   `json:"method"`
	Path   string   `json:"path"`
	Name   string   `json:"name"`
	Group  string   `json:"group,omitempty"`
	Params []string `json:"params,omitempty"`
	Query  []string `json:"query,omitempty"`
	Form   []string `json:"form,omitempty"`
}

// DescribedAssets is a static asset mount with its file count.
type DescribedAssets struct {
	Name   string `json:"name"`
	Prefix string `json:"prefix"`
	Files  int    `json:"files"`
}

// Description is the flattened, printable form of a RouteTree.
type Description struct {
	Routes []DescribedRoute  `json:"routes"`
	Assets []DescribedAssets `json:"assets,omitempty"`
}

// Describe flattens a RouteTree into routes with absolute paths,
// in declaration order.
func Describe(tree *RouteTree) *Description {
	d := &Description{Routes: []DescribedRoute{}}

	for _, r := range tree.Routes {
		d.Routes = append(d.Routes, describeRoute("", "", r))
	}
	for _, g := range tree.Groups {
		describeGroup(d, "", "", g)
	}

	for _, ag := range tree.Assets {
		d.Assets = append(d.Assets, DescribedAssets{
			Name:   ag.Name,
			Prefix: ag.Prefix,
			Files:  len(ag.Entries),
		})
	}

	return d
}

// describeGroup appends a group's routes and nested groups to the description.
func describeGroup(d *Description, prefix, groupName string, g RouteGroup) {
	full := joinPath(prefix, g.Prefix)

	name := g.Name
	if groupName != "" {
		name = groupName + "." + g.Name
	}

	for _, r := range g.Routes {
		d.Routes = append(d.Routes, describeRoute(full, name, r))
	}
	for _, sg := range g.Groups {
		describeGroup(d, full, name, sg)
	}
}

// describeRoute builds a DescribedRoute from an entry and its group context.
func describeRoute(prefix, group string, r RouteEntry) DescribedRoute {
	out := DescribedRoute{
		Method: r.Method,
		Path:   joinPath(prefix, r.Path),
		Name:   r.Name,
		Group:  group,
		Query:  keyPatterns(r.Query),
		Form:   keyPatterns(r.Form),
	}

	for _, p := range r.PathParams {
		out.Params = append(out.Params, p.Name)
	}

	return out
}

// keyPatterns returns the patterns of schema, or nil when there is none.
func keyPatterns(schema *KeySchema) []string {
	if schema == nil {
		return nil
	}

	return schema.Patterns
}

// joinPath joins a group prefix and a route path, keeping the root as "/".
func joinPath(prefix, p string) string {
	return path.Join("/", prefix, p)
}

// WriteJSON writes the description as indented JSON.
func (d *Description) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(d)
}

const tableColumns = 5

// tableRow holds the cells of one line of the route table.
type tableRow [tableColumns]string

// WriteTable writes the description as an aligned text table.
func (d *Description) WriteTable(w io.Writer) error {
	rows := make([]tableRow, 0, len(d.Routes))
	for _, r := range d.Routes {
		rows = append(rows, tableRow{r.Method, r.Path, r.Name, formatKeys(r.Query), formatKeys(r.Form)})
	}

	header := tableRow{"METHOD", "PATH", "NAME", "QUERY", "FORM"}

	widths := [tableColumns]int{}
	for i, h := range header {
		widths[i] = len(h)
	}
	for _, row := range rows {
		for i, cell := range row {
			if len(cell) > widths[i] {
				widths[i] = len(cell)
			}
		}
	}

	if err := writeRow(w, header, widths); err != nil {
		return err
	}
	for _, row := range rows {
		if err := writeRow(w, row, widths); err != nil {
			return err
		}
	}

	if len(d.Assets) == 0 {
		return nil
	}

	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	for _, a := range d.Assets {
		if _, err := fmt.Fprintf(w, "assets %s → %s (%d files)\n", a.Name, a.Prefix, a.Files); err != nil {
			return err
		}
	}

	return nil
}

// writeRow writes one table row padded to the given column widths.
func writeRow(w io.Writer, cells tableRow, widths [tableColumns]int) error {
	var b strings.Builder
	for i, cell := range cells {
		b.WriteString(cell)
		if i < len(cells)-1 {
			b.WriteString(strings.Repeat(" ", widths[i]-len(cell)+2))
		}
	}
	_, err := fmt.Fprintln(w, strings.TrimRight(b.String(), " "))
	return err
}

// formatKeys renders key patterns as a comma-separated list.
func formatKeys(patterns []string) string {
	if len(patterns) == 0 {
		return "-"
	}

	return strings.Join(patterns, ",")
}

package codegen

import (
	urlpath "path"
	"strings"
)

// RouteInfo describes one route as `thx routes` lists it.
type RouteInfo struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Query  string `json:"query"`
	Input  string `json:"input,omitempty"`
	// Helper is the generated route helper call, e.g. "Admin().GetUser(id)".
	Helper string `json:"helper"`
}

// List flattens the tree into its routes in declaration order, with full
// paths and the helper names Generate produces for them.
func List(tree *RouteTree) []RouteInfo {
	flattenGroups(tree)

	return listRoutes("/", "", tree.Routes, tree.Groups)
}

func listRoutes(prefix, helperPrefix string, routes []RouteEntry, groups []RouteGroup) []RouteInfo {
	var infos []RouteInfo

	for _, route := range routes {
		infos = append(infos, RouteInfo{
			Method: route.Method,
			Path:   urlpath.Join(prefix, route.Path),
			Query:  route.QueryType,
			Input:  route.InputType,
			Helper: helperPrefix + helperCall(route),
		})
	}

	for _, group := range groups {
		groupPrefix := urlpath.Join(prefix, group.Prefix)
		groupHelper := helperPrefix + group.Name + "()."

		infos = append(infos, listRoutes(groupPrefix, groupHelper, group.Routes, group.Groups)...)
	}

	return infos
}

// helperCall renders a route helper call with its path parameters as
// arguments.
func helperCall(route RouteEntry) string {
	params := make([]string, len(route.PathParams))
	for index, param := range route.PathParams {
		params[index] = param.Name
	}

	return route.Name + "(" + strings.Join(params, ", ") + ")"
}

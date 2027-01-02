package codegen

import (
	"regexp"
	"strings"
	"unicode"
)

// pathParamRe matches a {name} parameter or a {name...} wildcard.
var pathParamRe = regexp.MustCompile(`\{(\w+)(\.\.\.)?\}`)

// exactMatchSuffix ends a pattern that matches only the path as written, such
// as /users/{$}, which matches /users/ but not /users/42.
const exactMatchSuffix = "{$}"

// extractPathParams finds all {param} and {param...} placeholders in a route
// path.
func extractPathParams(path string) []PathParam {
	matches := pathParamRe.FindAllStringSubmatch(path, -1)
	params := make([]PathParam, 0, len(matches))
	for _, m := range matches {
		params = append(params, PathParam{Name: m[1], IsWildcard: m[2] != ""})
	}
	return params
}

// parsePathParam reports whether a whole path segment is a parameter.
func parsePathParam(segment string) (PathParam, bool) {
	match := pathParamRe.FindStringSubmatch(segment)
	if match == nil || match[0] != segment {
		return PathParam{}, false
	}

	return PathParam{Name: match[1], IsWildcard: match[2] != ""}, true
}

// groupNameFromPath derives a PascalCase group name from a URL prefix.
func groupNameFromPath(prefix string) string {
	prefix = strings.TrimPrefix(prefix, "/")
	prefix = strings.TrimSuffix(prefix, "/")

	parts := strings.Split(prefix, "/")
	var result string
	for _, p := range parts {
		if p == "" || strings.HasPrefix(p, "{") {
			continue
		}
		result += titleCase(p)
	}
	if result == "" {
		return "Root"
	}
	return result
}

// routeMethodName generates a Go method name from the HTTP method and path.
func routeMethodName(method, path string) string {
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, "/")

	path = strings.ReplaceAll(path, exactMatchSuffix, "")
	path = pathParamRe.ReplaceAllString(path, "")
	path = strings.TrimSuffix(path, "/")

	segments := strings.Split(path, "/")
	var namePart string
	for _, s := range segments {
		if s == "" {
			continue
		}
		namePart += titleCase(s)
	}

	if namePart == "" {
		namePart = "Index"
	}

	switch strings.ToUpper(method) {
	case "GET":
		return "Get" + namePart
	case "POST":
		return "Post" + namePart
	case "PUT":
		return "Put" + namePart
	case "PATCH":
		return "Patch" + namePart
	case "DELETE":
		return "Delete" + namePart
	default:
		return namePart
	}
}

// titleCase uppercases the first rune of the string.
func titleCase(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

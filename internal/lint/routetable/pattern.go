package routetable

import "strings"

const (
	pathSeparator     = "/"
	wildcardSuffix    = "...}"
	wildcardOpening   = "{"
	wildcardClosing   = "}"
	querySeparator    = "?"
	fragmentSeparator = "#"
)

// patternMatches reports whether a ServeMux-style pattern matches the path.
// {name} matches one segment, {name...} the rest of the path. Both sides are
// expected to be normalized.
func patternMatches(pattern, path string) bool {
	patternSegments := strings.Split(pattern, pathSeparator)
	pathSegments := strings.Split(path, pathSeparator)

	for index, patternSegment := range patternSegments {
		if strings.HasSuffix(patternSegment, wildcardSuffix) {
			return len(pathSegments) > index
		}

		if index >= len(pathSegments) {
			return false
		}

		if !segmentMatches(patternSegment, pathSegments[index]) {
			return false
		}
	}

	return len(patternSegments) == len(pathSegments)
}

func segmentMatches(patternSegment, pathSegment string) bool {
	isWildcard := strings.HasPrefix(patternSegment, wildcardOpening) && strings.HasSuffix(patternSegment, wildcardClosing)
	if isWildcard {
		return pathSegment != ""
	}

	return patternSegment == pathSegment
}

// normalizePath drops a trailing slash: thx redirects /group/ to /group, so
// both spellings reach the same route.
func normalizePath(path string) string {
	if path == pathSeparator {
		return path
	}

	return strings.TrimSuffix(path, pathSeparator)
}

func stripQueryAndFragment(url string) string {
	path, _, _ := strings.Cut(url, querySeparator)
	path, _, _ = strings.Cut(path, fragmentSeparator)

	return path
}

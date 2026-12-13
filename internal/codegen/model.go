package codegen

// RouteTree is the top-level structure holding all extracted route information.
type RouteTree struct {
	Routes []RouteEntry
	Groups []RouteGroup
	Assets []AssetGroup
}

// AssetGroup represents a set of static assets served from one directory.
type AssetGroup struct {
	Name    string // derived from the FS variable name (e.g. "publicFS" → "PublicFS")
	Prefix  string
	Dir     string // absolute path to the directory on disk
	Entries []AssetEntry
}

// RouteGroup represents a group of routes under a common URL prefix.
type RouteGroup struct {
	Name   string
	Prefix string
	Routes []RouteEntry
	Groups []RouteGroup
}

// RouteEntry represents a single route with its HTTP method and path.
type RouteEntry struct {
	Name       string
	Method     string
	Path       string
	PathParams []PathParam
	// Query lists the keys the query decoder accepts; nil when the query type
	// is not a struct.
	Query *KeySchema
	// Form lists the keys the form decoder accepts. It is only set for
	// methods that decode a request body, and nil when the input type is not
	// a struct.
	Form *KeySchema
	// QueryType and InputType name the handler's decoded types, qualified by
	// package name. InputType is empty for routes without a decoded body.
	QueryType string
	InputType string
}

// PathParam represents a named path parameter extracted from a route pattern.
type PathParam struct {
	Name string
}

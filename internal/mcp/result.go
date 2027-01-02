package mcp

const (
	resultTypeComplete = "complete"
	cacheScopePublic   = "public"
	// cacheTTLMillis is how long a client may reuse the tool list. It is short
	// because upgrading thx can change the list.
	cacheTTLMillis = 60_000
)

const metaServerInfo = "io.modelcontextprotocol/serverInfo"

// Info identifies the server to the client.
type Info struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// envelope holds the fields every result carries since revision 2026-07-28.
// It stays empty for clients that use the initialize handshake.
type envelope struct {
	ResultType string         `json:"resultType,omitempty"`
	Meta       map[string]any `json:"_meta,omitempty"`
}

// cacheHint tells the client how long it may reuse a result.
type cacheHint struct {
	TTLMillis  int    `json:"ttlMs,omitempty"`
	CacheScope string `json:"cacheScope,omitempty"`
}

type capabilities struct {
	Tools struct{} `json:"tools"`
}

type initializeResult struct {
	ProtocolVersion string       `json:"protocolVersion"`
	Capabilities    capabilities `json:"capabilities"`
	ServerInfo      Info         `json:"serverInfo"`
	Instructions    string       `json:"instructions,omitempty"`
}

type discoverResult struct {
	envelope
	cacheHint
	SupportedVersions []string     `json:"supportedVersions"`
	Capabilities      capabilities `json:"capabilities"`
	Instructions      string       `json:"instructions,omitempty"`
}

type listToolsResult struct {
	envelope
	cacheHint
	Tools []toolDescription `json:"tools"`
}

type toolDescription struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	InputSchema inputSchema     `json:"inputSchema"`
	Annotations toolAnnotations `json:"annotations"`
}

type inputSchema struct {
	Type                 string `json:"type"`
	Properties           Schema `json:"properties,omitempty"`
	AdditionalProperties bool   `json:"additionalProperties"`
}

type toolAnnotations struct {
	ReadOnlyHint  bool `json:"readOnlyHint"`
	OpenWorldHint bool `json:"openWorldHint"`
}

type callToolResult struct {
	envelope
	Content []textContent `json:"content"`
	IsError bool          `json:"isError"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func describeTool(tool Tool) toolDescription {
	return toolDescription{
		Name:        tool.Name,
		Title:       tool.Title,
		Description: tool.Description,
		InputSchema: inputSchema{Type: "object", Properties: tool.Input},
		Annotations: toolAnnotations{ReadOnlyHint: true},
	}
}

func newTextContent(blocks ...string) []textContent {
	content := make([]textContent, 0, len(blocks))
	for _, block := range blocks {
		content = append(content, textContent{Type: "text", Text: block})
	}

	return content
}

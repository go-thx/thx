package mcp

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const statelessMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

type echoArguments struct {
	Text string `json:"text"`
}

func newTestServer() *Server {
	echo := Tool{
		Name:  "echo",
		Input: Schema{"text": String("Text to return")},
		Call: func(raw json.RawMessage) ([]string, error) {
			arguments, err := DecodeArguments[echoArguments](raw)
			if err != nil {
				return nil, err
			}

			if arguments.Text == "" {
				return nil, errors.New("text is empty")
			}

			return []string{arguments.Text}, nil
		},
	}

	return NewServer(Info{Name: "test", Version: "v1"}, "instructions", echo)
}

// exchange sends the lines to a new server and returns its output lines.
func exchange(t *testing.T, lines ...string) []string {
	t.Helper()

	var output strings.Builder
	if err := newTestServer().Serve(strings.NewReader(strings.Join(lines, "\n")), &output); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	return strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
}

func TestServeStateless(t *testing.T) {
	tests := map[string]struct {
		request string
		want    string
	}{
		"discover": {
			request: `{"jsonrpc":"2.0","id":"a","method":"server/discover","params":{` + statelessMeta + `}}`,
			want: `{"jsonrpc":"2.0","id":"a","result":{"resultType":"complete","_meta":{"io.modelcontextprotocol/serverInfo":{"name":"test","version":"v1"}},` +
				`"ttlMs":60000,"cacheScope":"public","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}},"instructions":"instructions"}}`,
		},
		"call tool": {
			request: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"<a>\n"},` + statelessMeta + `}}`,
			want: `{"jsonrpc":"2.0","id":1,"result":{"resultType":"complete","_meta":{"io.modelcontextprotocol/serverInfo":{"name":"test","version":"v1"}},` +
				`"content":[{"type":"text","text":"<a>\n"}],"isError":false}}`,
		},
		"unsupported version": {
			request: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}`,
			want:    `{"jsonrpc":"2.0","id":1,"error":{"code":-32022,"message":"Unsupported protocol version","data":{"supported":["2026-07-28"],"requested":"1900-01-01"}}}`,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := exchange(t, test.request); got[0] != test.want {
				t.Errorf("got  %s\nwant %s", got[0], test.want)
			}
		})
	}
}

func TestServeHandshake(t *testing.T) {
	got := exchange(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
	)

	want := []string{
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"test","version":"v1"},"instructions":"instructions"}}`,
		`{"jsonrpc":"2.0","id":2,"result":{}}`,
		`{"jsonrpc":"2.0","id":3,"result":{"tools":[{"name":"echo","title":"","description":"",` +
			`"inputSchema":{"type":"object","properties":{"text":{"type":"string","description":"Text to return"}},"additionalProperties":false},` +
			`"annotations":{"readOnlyHint":true,"openWorldHint":false}}]}}`,
	}

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestInitializeOffersNewestVersion(t *testing.T) {
	got := exchange(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`)

	if !strings.Contains(got[0], `"protocolVersion":"2025-11-25"`) {
		t.Errorf("got %s, want the newest handshake version", got[0])
	}
}

func TestServeErrors(t *testing.T) {
	tests := map[string]struct {
		request string
		want    string
	}{
		"malformed JSON":       {request: `{"jsonrpc"`, want: `{"jsonrpc":"2.0","error":{"code":-32700`},
		"batch":                {request: `[]`, want: `{"jsonrpc":"2.0","error":{"code":-32600`},
		"null id":              {request: `{"jsonrpc":"2.0","id":null,"method":"ping"}`, want: `"code":-32600`},
		"no method":            {request: `{"jsonrpc":"2.0","id":1}`, want: `"id":1,"error":{"code":-32600`},
		"no version":           {request: `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, want: `"code":-32602`},
		"no capabilities":      {request: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`, want: `"code":-32602`},
		"ping when stateless":  {request: `{"jsonrpc":"2.0","id":1,"method":"ping","params":{` + statelessMeta + `}}`, want: `"code":-32601`},
		"unknown tool":         {request: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope",` + statelessMeta + `}}`, want: `"code":-32602,"message":"Unknown tool: nope"`},
		"tool failure":         {request: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo",` + statelessMeta + `}}`, want: `"text":"text is empty"}],"isError":true`},
		"misspelled arguments": {request: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"txt":"a"},` + statelessMeta + `}}`, want: `unknown field \"txt\""}],"isError":true`},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := exchange(t, test.request); !strings.Contains(got[0], test.want) {
				t.Errorf("got %s, want it to contain %s", got[0], test.want)
			}
		})
	}
}

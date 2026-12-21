// Package mcp is the MCP server the person's own AI app connects to at
// POST /v1/mcp: streamable HTTP, stateless, JSON answers, on the official Go
// SDK. The app signs in by OAuth (package oauth) and its token is checked by
// agents.Scope like on any route. A thin wrapper over the API: every tool is
// a request to one of our own /v1 routes, sent through the app itself with
// the caller's own Authorization (never cookies), so it meets the same
// sign-in, agent scope, plan, limits, validation and per-person scoping as
// any client. All plans connect with consent.
//
// Nothing here reads the database or calls a domain package. Add a tool:
// add (or reuse) a route, put it on agents' allow-list, add its definition to
// tools.json and its request to `requests`.
package mcp

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"app/agents"
	"app/services"
)

// tools.json holds each tool's name, title, description, the four hints and
// the input schema: what the AI reads. Each input schema matches the route
// the tool calls (its query or body fields, names and limits), so a change to
// a route's input is made here too; descriptions state facts, never orders to
// the model (app-directory rules).
//
//go:embed tools.json
var toolsJSON []byte

var tools = func() []*sdk.Tool {
	var list []*sdk.Tool
	if err := json.Unmarshal(toolsJSON, &list); err != nil {
		panic("mcp: tools.json: " + err.Error())
	}
	for _, t := range list {
		if _, ok := requests[t.Name]; !ok {
			panic("mcp: tool " + t.Name + " has no request")
		}
		if t.Title == "" || t.Annotations == nil || t.Annotations.DestructiveHint == nil || t.Annotations.OpenWorldHint == nil {
			panic("mcp: tool " + t.Name + " needs a title and all four hints")
		}
	}
	return list
}()

// InputSchema lets a route enforce the same closed set of fields that it
// advertises, including when an OAuth client calls the route directly.
func InputSchema(name string) *jsonschema.Resolved {
	for _, tool := range tools {
		if tool.Name != name {
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			panic(err)
		}
		var schema jsonschema.Schema
		if err := json.Unmarshal(raw, &schema); err != nil {
			panic(err)
		}
		resolved, err := schema.Resolve(nil)
		if err != nil {
			panic(err)
		}
		return resolved
	}
	panic("mcp: unknown tool " + name)
}

// MaxRequestBytes leaves room for a 10 MiB PDF in base64 plus the JSON-RPC
// envelope. Other tools still meet their own API route's smaller limit.
const MaxRequestBytes = 14 << 20

// Handler serves /v1/mcp. Only an AI app's token gets in (a session or the
// extension's token is refused): anyone else gets 401 with the address of
// the protected resource metadata, which starts the app's sign-in.
func Handler() http.Handler {
	stateless := sdk.NewStreamableHTTPHandler(server, &sdk.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: MaxRequestBytes,
		// The bearer token is the protection; behind the proxy every request
		// arrives from 127.0.0.1 with the public host name.
		DisableLocalhostProtection: true,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if agents.From(req.Context()) == nil {
			challenge := `Bearer resource_metadata="` + services.From(req.Context()).OAuth.ResourceMetadataURL() + `"`
			if req.Header.Get("Authorization") != "" {
				challenge = `Bearer error="invalid_token", ` + challenge[len("Bearer "):]
			}
			w.Header().Set("WWW-Authenticate", challenge)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"UNAUTHENTICATED","message":"Sign in to LazyHundred through your MCP client"}}`))
			return
		}
		stateless.ServeHTTP(w, req)
	})
}

var serverInfo = &sdk.Implementation{
	Name: "lazyhundred", Title: "LazyHundred", Version: "1.1.0",
	WebsiteURL: "https://lazyhundred.com",
	Icons:      []sdk.Icon{{Source: "https://lazyhundred.com/icon-192.png", MIMEType: "image/png", Sizes: []string{"192x192"}}},
}

// server builds the MCP server for one request: its tools call the API as the caller.
func server(req *http.Request) *sdk.Server {
	s := sdk.NewServer(serverInfo, &sdk.ServerOptions{Instructions: instructions})
	caller := &caller{outer: req}
	hasApp := addApp(s)
	for _, tool := range tools {
		build := requests[tool.Name]
		if hasApp {
			tool = withView(tool)
		}
		s.AddTool(tool, func(ctx context.Context, call *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			args := map[string]any{}
			if len(call.Params.Arguments) > 0 {
				if err := json.Unmarshal(call.Params.Arguments, &args); err != nil || args == nil {
					return failure("VALIDATION_FAILED: arguments must be an object"), nil
				}
			}
			result, err := caller.do(ctx, build(args))
			if hasApp && views[tool.Name] && result != nil {
				// Some hosts omit toolInfo, or namespace the tool name.
				result.Meta = sdk.Meta{"lazyhundred/tool": tool.Name}
			}
			return result, err
		})
	}
	return s
}

// request is one call to the API a tool makes.
type request struct {
	method string
	path   string
	query  map[string]any
	body   any
	// present shapes the data for the AI: presentation only, it can't widen what the route returns.
	present func(data any) any
}

// caller sends a tool's request through the app as the person who called the MCP.
type caller struct{ outer *http.Request }

func (c *caller) do(ctx context.Context, r request) (*sdk.CallToolResult, error) {
	target := &url.URL{Path: r.path, RawQuery: queryString(r.query)}
	var body *bytes.Reader
	if r.body != nil {
		raw, err := json.Marshal(r.body)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	var req *http.Request
	var err error
	if body != nil {
		req, err = http.NewRequestWithContext(ctx, r.method, target.String(), body)
	} else {
		req, err = http.NewRequestWithContext(ctx, r.method, target.String(), nil)
	}
	if err != nil {
		return nil, err
	}
	req.Host, req.RemoteAddr = c.outer.Host, c.outer.RemoteAddr
	req.Header.Set("Accept", "application/json")
	// The app's own token (never cookies) goes on every request a tool makes.
	req.Header.Set("Authorization", c.outer.Header.Get("Authorization"))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if fwd := c.outer.Header.Get("X-Forwarded-For"); fwd != "" {
		req.Header.Set("X-Forwarded-For", fwd)
	}
	res := httptest.NewRecorder()
	services.From(c.outer.Context()).App.ServeHTTP(res, req)
	if res.Code == http.StatusTooManyRequests {
		if wait := res.Header().Get("Retry-After"); wait != "" {
			return failure("RATE_LIMITED: Retry after " + wait + " seconds."), nil
		}
	}
	return toolResult(res.Code, res.Body.Bytes(), r.present), nil
}

// queryString writes a tool's query: lists comma-joined, the way the routes read them.
func queryString(query map[string]any) string {
	q := url.Values{}
	for key, value := range query {
		switch v := value.(type) {
		case nil:
		case []any:
			parts := make([]string, len(v))
			for i, item := range v {
				parts[i] = scalar(item)
			}
			q.Set(key, strings.Join(parts, ","))
		case []string:
			q.Set(key, strings.Join(v, ","))
		default:
			q.Set(key, scalar(v))
		}
	}
	return q.Encode()
}

func scalar(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return fmt.Sprint(v)
}

// envelope is the API's answer.
type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields"`
	} `json:"error"`
	NextCursor     json.RawMessage `json:"nextCursor"`
	ProfileMatches *int            `json:"profileMatches"`
	MoreMatches    bool            `json:"moreMatches"`
	EarlyAccess    map[string]any  `json:"earlyAccess"`
}

// toolResult turns the API's envelope into a tool result: data as structured
// content (lists under `items`, with nextCursor when the route pages) plus a
// JSON copy; a failure as "CODE: message" with a line per field.
func toolResult(status int, raw []byte, present func(any) any) *sdk.CallToolResult {
	var body envelope
	if err := json.Unmarshal(raw, &body); err != nil {
		return failure(fmt.Sprintf("INTERNAL: unexpected answer (%d)", status))
	}
	if !body.OK || body.Error != nil {
		if body.Error == nil {
			return failure(fmt.Sprintf("INTERNAL: unexpected answer (%d)", status))
		}
		text := body.Error.Code + ": " + body.Error.Message
		for field, message := range body.Error.Fields {
			text += "\n- " + field + ": " + message
		}
		return failure(text)
	}
	var data any
	if len(body.Data) > 0 {
		_ = json.Unmarshal(body.Data, &data)
	}
	if present != nil {
		data = present(data)
	}
	structured := map[string]any{}
	switch d := data.(type) {
	case []any:
		structured["items"] = d
	case map[string]any:
		structured = d
	default:
		structured["ok"] = true
	}
	if body.EarlyAccess != nil {
		structured["earlyAccess"] = body.EarlyAccess
	}
	if body.ProfileMatches != nil {
		structured["profileMatches"] = *body.ProfileMatches
	}
	if body.MoreMatches {
		structured["moreMatches"] = true
	}
	if body.NextCursor != nil {
		var next any
		_ = json.Unmarshal(body.NextCursor, &next)
		structured["nextCursor"] = next
	}
	text, _ := json.Marshal(structured)
	return &sdk.CallToolResult{StructuredContent: structured, Content: []sdk.Content{&sdk.TextContent{Text: string(text)}}}
}

func failure(text string) *sdk.CallToolResult {
	return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: text}}}
}

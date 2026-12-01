package gads

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const instructions = "Typed MCP tools for the Google Ads API (REST). Use list_accessible_customers " +
	"and get_customer first to confirm the credentials work and to learn the account currency and " +
	"time zone, then read performance before changing spend. Amounts you pass and read are in " +
	"account currency units; the server converts to and from micros. Use `search` with GAQL for " +
	"anything the typed tools do not cover, and get_fields to look up GAQL fields.\n\n" +
	"Safety model:\n" +
	"  1. Create tools default to paused and accept validate_only=true to check a request without applying it.\n" +
	"  2. Budget-setting tools enforce GOOGLE_ADS_BUDGET_CEILING_USD (default 100, in account currency units) unless confirm_budget=true.\n" +
	"  3. Set GOOGLE_ADS_MCP_READONLY=1 for first connection: write tools are hidden.\n" +
	"  4. Conversion uploads never log user data."

// toolSchemas holds names, descriptions and input schemas of every tool,
// one JSON file per tool group.
//
//go:embed schemas/*.json
var toolSchemas embed.FS

type schemaEntry struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// Handler runs a tool. A returned error becomes {"error":true,...} with isError.
type Handler func(ctx context.Context, s *Server, a Args) (string, error)

// Tool describes the safety properties of one tool.
type Tool struct {
	Name        string
	Writes      bool
	Destructive bool
	Handler     Handler
}

// Server binds the tool set to a configuration.
type Server struct {
	Config Config
	// NewClient builds the upstream client; tests override it.
	NewClient func() (API, error)

	mu  sync.Mutex
	api API
}

func NewServer(cfg Config) *Server {
	s := &Server{Config: cfg}
	s.NewClient = func() (API, error) {
		c, err := NewClient(s.Config)
		if err != nil {
			return nil, err
		}
		return c, nil
	}
	return s
}

// client returns the shared upstream client, building it on first use so the
// server starts without credentials and OAuth tokens are cached across calls.
func (s *Server) client() (API, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.api == nil {
		c, err := s.NewClient()
		if err != nil {
			return nil, errorf("Google Ads MCP client is not initialized. %s", err.Error())
		}
		s.api = c
	}
	return s.api, nil
}

// customerID resolves the target account: the customer_id argument or
// GOOGLE_ADS_CUSTOMER_ID, dashes allowed.
func (s *Server) customerID(a Args) (string, error) {
	id := normalizeCustomerID(a.Str("customer_id"))
	if id == "" {
		id = normalizeCustomerID(s.Config.CustomerID)
	}
	if id == "" {
		return "", UserError("customer_id is required. Pass it or set GOOGLE_ADS_CUSTOMER_ID.")
	}
	if !customerIDRE.MatchString(id) {
		return "", UserError("customer_id must be a 10-digit customer id.")
	}
	return id, nil
}

func (s *Server) registered(t Tool) bool {
	return !(t.Writes && s.Config.Readonly)
}

func (s *Server) annotations(t Tool) *mcp.ToolAnnotations {
	openWorld := true
	return &mcp.ToolAnnotations{
		ReadOnlyHint:    !t.Writes,
		DestructiveHint: &t.Destructive,
		IdempotentHint:  !t.Writes,
		OpenWorldHint:   &openWorld,
	}
}

func loadSchemas() map[string]schemaEntry {
	schemas := map[string]schemaEntry{}
	files, _ := toolSchemas.ReadDir("schemas")
	for _, f := range files {
		raw, err := toolSchemas.ReadFile("schemas/" + f.Name())
		if err != nil {
			panic(err)
		}
		var entries []schemaEntry
		if err := json.Unmarshal(raw, &entries); err != nil {
			panic(f.Name() + ": " + err.Error())
		}
		for _, e := range entries {
			schemas[e.Name] = e
		}
	}
	return schemas
}

// MCP builds an MCP server with every tool allowed by the configuration.
func (s *Server) MCP() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "Google Ads", Version: Version}, &mcp.ServerOptions{Instructions: instructions})
	schemas := loadSchemas()
	for _, t := range AllTools() {
		if !s.registered(t) {
			continue
		}
		schema, ok := schemas[t.Name]
		if !ok {
			panic("missing schema for tool " + t.Name)
		}
		server.AddTool(&mcp.Tool{
			Name:        t.Name,
			Description: schema.Description,
			InputSchema: schema.InputSchema,
			Annotations: s.annotations(t),
		}, s.wrap(t))
	}
	server.AddReceivingMiddleware(toolOrder(AllTools()))
	return server
}

// toolOrder restores the declared registration order in tools/list; the SDK
// sorts tools by name.
func toolOrder(tools []Tool) mcp.Middleware {
	rank := map[string]int{}
	for i, t := range tools {
		rank[t.Name] = i
	}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			if lr, ok := res.(*mcp.ListToolsResult); ok && err == nil {
				sort.SliceStable(lr.Tools, func(i, j int) bool { return rank[lr.Tools[i].Name] < rank[lr.Tools[j].Name] })
			}
			return res, err
		}
	}
}

func (s *Server) wrap(t Tool) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := Args{}
		if len(req.Params.Arguments) > 0 {
			if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
				return textResult(badRequest("Tool arguments must be a JSON object."), true), nil
			}
		}
		text, err := s.call(ctx, t, args)
		if err != nil {
			return textResult(ErrorText(err), true), nil
		}
		return textResult(text, isErrorText(text)), nil
	}
}

func (s *Server) call(ctx context.Context, t Tool, args Args) (text string, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("Tool call failed: %v", p)
		}
	}()
	return t.Handler(ctx, s, args)
}

func textResult(text string, isError bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}, IsError: isError}
}

func isErrorText(text string) bool {
	var parsed struct {
		Error any `json:"error"`
	}
	return json.Unmarshal([]byte(text), &parsed) == nil && parsed.Error == true
}

// AllTools lists every tool in registration order.
func AllTools() []Tool {
	var out []Tool
	for _, group := range [][]Tool{accountTools, queryTools, listTools, reportTools, budgetTools, campaignTools, adGroupTools, adTools, keywordTools, conversionTools} {
		out = append(out, group...)
	}
	return out
}

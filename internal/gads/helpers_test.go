package gads

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// call is one recorded upstream request; Body is the JSON the client would send.
type call struct {
	Method, Path string
	Body         string
}

// fakeAPI records calls and replays canned responses (map[string]any or error)
// in order; once exhausted it returns {}.
type fakeAPI struct {
	calls     []call
	responses []any
}

func (f *fakeAPI) Do(_ context.Context, method, path string, body any) (map[string]any, error) {
	raw := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		raw = string(b)
	}
	f.calls = append(f.calls, call{method, path, raw})
	if len(f.responses) == 0 {
		return map[string]any{}, nil
	}
	r := f.responses[0]
	f.responses = f.responses[1:]
	if err, isErr := r.(error); isErr {
		return nil, err
	}
	return r.(map[string]any), nil
}

func (f *fakeAPI) last(t *testing.T) call {
	t.Helper()
	if len(f.calls) == 0 {
		t.Fatal("no upstream calls recorded")
	}
	return f.calls[len(f.calls)-1]
}

func newTestServer(cfg Config, responses ...any) (*Server, *fakeAPI) {
	if cfg.BudgetCeiling == 0 {
		cfg.BudgetCeiling = 100
	}
	if cfg.CustomerID == "" {
		cfg.CustomerID = "123-456-7890"
	}
	f := &fakeAPI{responses: responses}
	s := NewServer(cfg)
	s.NewClient = func() (API, error) { return f, nil }
	return s, f
}

func toolByName(t *testing.T, name string) Tool {
	t.Helper()
	for _, tool := range AllTools() {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("unknown tool %s", name)
	return Tool{}
}

// run invokes a tool through the real MCP wrapper and returns the decoded
// JSON payload plus the isError flag.
func run(t *testing.T, s *Server, name string, args map[string]any) (map[string]any, bool) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: name, Arguments: raw}}
	res, err := s.wrap(toolByName(t, name))(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &out); err != nil {
		t.Fatalf("tool output is not JSON: %v", err)
	}
	return out, res.IsError
}

// wantError asserts the tool failed with the given message.
func wantError(t *testing.T, s *Server, name string, args map[string]any, message string) {
	t.Helper()
	out, isErr := run(t, s, name, args)
	if !isErr || out["error"] != true || out["message"] != message {
		t.Fatalf("%s(%v): got isError=%v %v, want message %q", name, args, isErr, out, message)
	}
}

// sameJSON compares two JSON documents structurally.
func sameJSON(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("got is not JSON: %v: %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("want is not JSON: %v: %s", err, want)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("JSON differs\n got: %s\nwant: %s", got, want)
	}
}

func mustJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("not JSON: %v: %.200s", err, s)
	}
	return out
}

func connect(t *testing.T, s *Server) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := s.MCP().Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

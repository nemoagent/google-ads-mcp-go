package gads

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// wantToolCount is the total number of tools; update it when adding a tool.
const wantToolCount = 23

func toolNames(t *testing.T, cfg Config) []string {
	t.Helper()
	s, _ := newTestServer(cfg)
	res, err := connect(t, s).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tool := range res.Tools {
		got = append(got, tool.Name)
	}
	return got
}

func TestToolsListOrderAndCount(t *testing.T) {
	var want, readOnly []string
	for _, tool := range AllTools() {
		want = append(want, tool.Name)
		if !tool.Writes {
			readOnly = append(readOnly, tool.Name)
		}
	}
	if len(want) != wantToolCount {
		t.Fatalf("AllTools has %d tools, want %d", len(want), wantToolCount)
	}
	if got := toolNames(t, Config{}); !reflect.DeepEqual(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
	// Readonly mode hides every write tool and keeps the declared order.
	if got := toolNames(t, Config{Readonly: true}); !reflect.DeepEqual(got, readOnly) {
		t.Fatalf("readonly tools = %v, want %v", got, readOnly)
	}
}

func TestReadonlyHidesWriteTools(t *testing.T) {
	s, _ := newTestServer(Config{Readonly: true})
	if s.registered(Tool{Name: "w", Writes: true}) {
		t.Error("write tool must be hidden in readonly mode")
	}
	if !s.registered(Tool{Name: "r"}) {
		t.Error("read tool must stay registered")
	}
	s, _ = newTestServer(Config{})
	if !s.registered(Tool{Name: "w", Writes: true}) {
		t.Error("write tool must be registered without readonly")
	}
}

func TestAnnotations(t *testing.T) {
	s, _ := newTestServer(Config{})
	r := s.annotations(Tool{Name: "r"})
	if !r.ReadOnlyHint || !r.IdempotentHint || *r.DestructiveHint || !*r.OpenWorldHint {
		t.Errorf("read tool: %+v", r)
	}
	w := s.annotations(Tool{Name: "w", Writes: true})
	if w.ReadOnlyHint || w.IdempotentHint || *w.DestructiveHint {
		t.Errorf("write tool: %+v", w)
	}
	d := s.annotations(Tool{Name: "d", Writes: true, Destructive: true})
	if d.ReadOnlyHint || !*d.DestructiveHint {
		t.Errorf("destructive tool: %+v", d)
	}
	for _, tool := range AllTools() {
		ann := s.annotations(tool)
		if ann.ReadOnlyHint == tool.Writes || *ann.DestructiveHint != tool.Destructive {
			t.Errorf("%s: annotations %+v do not match Writes=%v Destructive=%v", tool.Name, ann, tool.Writes, tool.Destructive)
		}
	}
}

func TestClientInitFailure(t *testing.T) {
	s := NewServer(Config{CustomerID: "1234567890"})
	out, isErr := run(t, s, "list_accessible_customers", nil)
	msg, _ := out["message"].(string)
	if !isErr || !strings.Contains(msg, "client is not initialized") || !strings.Contains(msg, "No credentials") {
		t.Fatalf("got %v", out)
	}
}

func TestClientIsBuiltOnceAndFailureIsNotCached(t *testing.T) {
	s, f := newTestServer(Config{})
	builds := 0
	s.NewClient = func() (API, error) {
		builds++
		if builds == 1 {
			return nil, errors.New("boom")
		}
		return f, nil
	}
	for range 3 {
		run(t, s, "list_accessible_customers", nil)
	}
	if builds != 2 {
		t.Fatalf("builds = %d, want 2 (one failure, one success cached)", builds)
	}
}

func TestCustomerIDResolution(t *testing.T) {
	s, _ := newTestServer(Config{CustomerID: "111-111-1111"})
	if id, err := s.customerID(Args{}); err != nil || id != "1111111111" {
		t.Fatalf("default: %q %v", id, err)
	}
	if id, err := s.customerID(Args{"customer_id": "222-222-2222"}); err != nil || id != "2222222222" {
		t.Fatalf("arg: %q %v", id, err)
	}
	if _, err := s.customerID(Args{"customer_id": "12"}); err == nil {
		t.Fatal("short id accepted")
	}
	s.Config.CustomerID = ""
	if _, err := s.customerID(Args{}); err == nil {
		t.Fatal("missing id accepted")
	}
}

func TestAPIErrorRendering(t *testing.T) {
	s, _ := newTestServer(Config{}, &APIError{StatusCode: 400, Detail: "Google Ads API error (HTTP 400): bad"})
	wantError(t, s, "get_customer", nil, "Google Ads API error (HTTP 400): bad")
}

func TestSchemasMatchTools(t *testing.T) {
	files, err := toolSchemas.ReadDir("schemas")
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]schemaEntry{}
	for _, f := range files {
		raw, err := toolSchemas.ReadFile("schemas/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		var entries []schemaEntry
		if err := json.Unmarshal(raw, &entries); err != nil {
			t.Fatalf("%s: %v", f.Name(), err)
		}
		for _, e := range entries {
			if _, dup := schemas[e.Name]; dup {
				t.Errorf("duplicate schema for %s", e.Name)
			}
			schemas[e.Name] = e
		}
	}
	for _, tool := range AllTools() {
		e, ok := schemas[tool.Name]
		if !ok {
			t.Errorf("tool %s has no schema", tool.Name)
			continue
		}
		delete(schemas, tool.Name)
		var sch struct {
			Type string `json:"type"`
		}
		if strings.TrimSpace(e.Description) == "" || json.Unmarshal(e.InputSchema, &sch) != nil || sch.Type != "object" {
			t.Errorf("tool %s: empty description or non-object input schema", tool.Name)
		}
	}
	for name := range schemas {
		t.Errorf("schema %s has no tool", name)
	}
}

// Every property a handler reads must be declared in its schema: a typo in
// either place would silently ignore the argument.
func TestSchemaPropertiesAreDeclared(t *testing.T) {
	schemas := loadSchemas()
	want := map[string][]string{
		"search":           {"customer_id", "query", "max_rows", "page_token", "include_summary_row"},
		"get_fields":       {"resource", "query", "page_size", "page_token"},
		"list_keywords":    {"customer_id", "status", "campaign_id", "ad_group_id", "negative", "limit"},
		"get_performance":  {"customer_id", "level", "date_range", "start_date", "end_date", "segment_by_date", "campaign_id", "ad_group_id", "limit"},
		"get_search_terms": {"customer_id", "date_range", "start_date", "end_date", "campaign_id", "ad_group_id", "limit"},
	}
	for tool, props := range want {
		var sch struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(schemas[tool].InputSchema, &sch); err != nil {
			t.Fatal(err)
		}
		if len(sch.Properties) != len(props) {
			t.Errorf("%s declares %d properties, want %d", tool, len(sch.Properties), len(props))
		}
		for _, p := range props {
			if _, ok := sch.Properties[p]; !ok {
				t.Errorf("%s: property %s missing from schema", tool, p)
			}
		}
	}
}

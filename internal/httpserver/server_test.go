package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nemoagent/google-ads-mcp-go/internal/gads"
)

func newTestServer(t *testing.T, cfg gads.Config, opts Options) *httptest.Server {
	t.Helper()
	if opts.Path == "" {
		opts.Path = "/mcp"
	}
	if opts.HealthPath == "" {
		opts.HealthPath = "/healthz"
	}
	if opts.BodyMaxBytes == 0 {
		opts.BodyMaxBytes = 1024
	}
	h, err := New(cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts
}

func do(t *testing.T, method, url, body string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(b))
}

func TestNew_WritesRequireToken(t *testing.T) {
	if _, err := New(gads.Config{}, Options{AllowWrites: true}); err == nil {
		t.Fatal("expected error")
	}
}

func TestHTTPErrors(t *testing.T) {
	ts := newTestServer(t, gads.Config{}, Options{Token: "secret", AllowedOrigins: []string{"https://ok.example"}})
	auth := map[string]string{"Authorization": "Bearer secret"}
	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		headers map[string]string
		status  int
		want    string
	}{
		{"health", "GET", "/healthz", "", nil, 200, `{"disabled":false,"hosted_public":false,"name":"google-ads-mcp","ok":true,"readonly":true,"transport":"streamable-http"}`},
		{"ready", "GET", "/ready", "", nil, 200, `"ok":true`},
		{"options", "OPTIONS", "/anything", "", nil, 204, ""},
		{"not found", "GET", "/nope", "", nil, 404, `{"error":"not_found"}`},
		{"method", "PUT", "/mcp", "", auth, 405, `{"error":"method_not_allowed"}`},
		{"unauthorized", "POST", "/mcp", "{}", nil, 401, `{"error":"unauthorized"}`},
		{"wrong token", "POST", "/mcp", "{}", map[string]string{"Authorization": "Bearer nope"}, 401, `{"error":"unauthorized"}`},
		{"origin", "POST", "/mcp", "{}", map[string]string{"Authorization": "Bearer secret", "Origin": "https://evil.example"}, 403, `{"error":"forbidden_origin"}`},
		{"too large", "POST", "/mcp", strings.Repeat("x", 2000), auth, 413, `{"error":"request_too_large","max_bytes":1024}`},
		{"invalid json", "POST", "/mcp", "nope", auth, 400, `{"error":"invalid_json"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := do(t, tt.method, ts.URL+tt.path, tt.body, tt.headers)
			if status != tt.status || !strings.Contains(body, tt.want) {
				t.Fatalf("got %d %q, want %d %q", status, body, tt.status, tt.want)
			}
		})
	}
}

func TestHealthReadonlyFlag(t *testing.T) {
	ts := newTestServer(t, gads.Config{}, Options{Token: "t", AllowWrites: true})
	_, body := do(t, "GET", ts.URL+"/healthz", "", nil)
	if !strings.Contains(body, `"readonly":false`) {
		t.Fatalf("body = %s", body)
	}
}

func TestCORSHeaders(t *testing.T) {
	ts := newTestServer(t, gads.Config{}, Options{CORSOrigin: "https://app.example"})
	req, _ := http.NewRequest("OPTIONS", ts.URL+"/mcp", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.Header.Get("Access-Control-Allow-Origin") != "https://app.example" ||
		strings.Contains(resp.Header.Get("Access-Control-Allow-Headers"), "Google") {
		t.Errorf("headers = %v", resp.Header)
	}
}

func TestOptionsFromEnv(t *testing.T) {
	for k, v := range map[string]string{
		"PORT": "", "HOST": "", "GOOGLE_ADS_MCP_HTTP_PORT": "9100", "GOOGLE_ADS_MCP_HTTP_PATH": "gads/", "GOOGLE_ADS_MCP_HTTP_TOKEN": " tok ",
		"GOOGLE_ADS_MCP_HTTP_ALLOW_WRITES": "1", "GOOGLE_ADS_MCP_HTTP_ALLOWED_ORIGINS": "https://a.example, https://b.example",
		"GOOGLE_ADS_MCP_HTTP_BODY_MAX_BYTES": "2048",
	} {
		t.Setenv(k, v)
	}
	o := OptionsFromEnv()
	if o.Addr != "127.0.0.1:9100" || o.Path != "/gads" || o.Token != "tok" || !o.AllowWrites || o.BodyMaxBytes != 2048 ||
		!slices.Equal(o.AllowedOrigins, []string{"https://a.example", "https://b.example"}) {
		t.Errorf("options = %+v", o)
	}
	t.Setenv("PORT", "8081")
	if o := OptionsFromEnv(); o.Addr != "0.0.0.0:8081" {
		t.Errorf("PORT must bind all interfaces: %s", o.Addr)
	}
}

func connect(t *testing.T, url string, headers map[string]string) *mcp.ClientSession {
	t.Helper()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   url + "/mcp",
		HTTPClient: &http.Client{Transport: headerTransport(headers)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

type headerTransport map[string]string

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range h {
		r.Header.Set(k, v)
	}
	return http.DefaultTransport.RoundTrip(r)
}

// Credentials come from the server environment only: without them the tool
// answers with a clear error instead of reading anything from the request.
func TestMCPToolsOverHTTP(t *testing.T) {
	ts := newTestServer(t, gads.Config{}, Options{Token: "secret"})
	cs := connect(t, ts.URL, map[string]string{"Authorization": "Bearer secret", "X-Google-Ads-Refresh-Token": "ignored"})
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	if !slices.Contains(names, "search") || !slices.Contains(names, "get_performance") {
		t.Fatalf("tools = %v", names)
	}
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_accessible_customers"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res.Content)
	if !res.IsError || !strings.Contains(string(b), "No credentials") {
		t.Fatalf("result = %s", b)
	}
}

// Local file uploads must be refused over HTTP: the handler context has to
// carry the HTTP marker through the stateless streamable transport.
func TestUploadImageAssetRejectedOverHTTP(t *testing.T) {
	ts := newTestServer(t, gads.Config{CustomerID: "1234567890"}, Options{Token: "secret", AllowWrites: true})
	cs := connect(t, ts.URL, map[string]string{"Authorization": "Bearer secret"})
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "upload_image_asset",
		Arguments: map[string]any{"file_path": "/etc/hostname"},
	})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res.Content)
	if !res.IsError || !strings.Contains(string(b), "disabled over HTTP") {
		t.Fatalf("result = %s", b)
	}
}

package gads

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func init() { retryBase = time.Millisecond }

func testClient(srv *httptest.Server) *Client {
	return &Client{
		endpoint:        srv.URL + "/v26",
		developerToken:  "dev-token",
		loginCustomerID: "9998887777",
		tokens:          oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "access", TokenType: "Bearer"}),
		http:            srv.Client(),
	}
}

const failureBody = `{"error":{"code":400,"message":"Request contains an invalid argument.","status":"INVALID_ARGUMENT","details":[
 {"@type":"type.googleapis.com/google.ads.googleads.v26.errors.GoogleAdsFailure","errors":[
  {"errorCode":{"requestError":"REQUIRED_FIELD_MISSING"},"message":"Required field is missing",
   "location":{"fieldPathElements":[{"fieldName":"operations","index":0},{"fieldName":"create"},{"fieldName":"name"}]}},
  {"errorCode":{"mutateError":"RESOURCE_NOT_FOUND"},"message":"Resource was not found."}],"requestId":"abc"}]}}`

func TestClientRequest(t *testing.T) {
	var got *http.Request
	var body string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = w.Write([]byte(`{"totalResultsCount":12345678901234567890}`))
	}))
	defer srv.Close()
	c := testClient(srv)

	out, err := c.Do(t.Context(), "POST", "customers/1234567890/googleAds:search", map[string]any{"query": "q"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Method != "POST" || got.URL.Path != "/v26/customers/1234567890/googleAds:search" || body != `{"query":"q"}` {
		t.Errorf("request = %s %s %s", got.Method, got.URL.Path, body)
	}
	for k, want := range map[string]string{
		"Authorization": "Bearer access", "Developer-Token": "dev-token", "Login-Customer-Id": "9998887777",
		"User-Agent": "google-ads-mcp-go/" + Version, "Content-Type": "application/json", "Accept": "application/json",
	} {
		if got.Header.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, got.Header.Get(k), want)
		}
	}
	if s := serialise(out); s != `{"totalResultsCount":12345678901234567890}` {
		t.Errorf("large numbers must survive decoding, got %s", s)
	}

	c.developerToken, c.loginCustomerID = "", ""
	if _, err := c.Do(t.Context(), "GET", "/customers:listAccessibleCustomers", nil); err != nil {
		t.Fatal(err)
	}
	if got.Method != "GET" || got.URL.Path != "/v26/customers:listAccessibleCustomers" || got.Header.Get("Content-Type") != "" ||
		got.Header.Get("developer-token") != "" || got.Header.Get("login-customer-id") != "" {
		t.Errorf("GET request = %s %s %v", got.Method, got.URL.Path, got.Header)
	}
}

func TestClientErrorRendering(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("request-id", "req-1")
		w.WriteHeader(400)
		_, _ = w.Write([]byte(failureBody))
	}))
	defer srv.Close()
	_, err := testClient(srv).Do(t.Context(), "POST", "x", map[string]any{})
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != 400 {
		t.Fatalf("err = %#v", err)
	}
	want := "Google Ads API error (HTTP 400 INVALID_ARGUMENT): Request contains an invalid argument. " +
		"[requestError.REQUIRED_FIELD_MISSING: Required field is missing (operations[0].create.name); mutateError.RESOURCE_NOT_FOUND: Resource was not found.]. Request ID: req-1"
	if apiErr.Detail != want {
		t.Errorf("detail =\n%s\nwant\n%s", apiErr.Detail, want)
	}
}

func TestClientErrorVariants(t *testing.T) {
	tests := []struct {
		status int
		body   string
		want   string
	}{
		{401, `{"error":{"code":401,"message":"Request had invalid authentication credentials.","status":"UNAUTHENTICATED"}}`, "google-ads-mcp login"},
		{403, `{"error":{"status":"PERMISSION_DENIED","message":"nope"}}`, "GOOGLE_ADS_LOGIN_CUSTOMER_ID"},
		{404, `<html>not here</html>`, "Google Ads API error (HTTP 404): <html>not here</html>."},
		{500, ``, "Google Ads API error (HTTP 500)."},
	}
	for _, tc := range tests {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		_, err := testClient(srv).Do(t.Context(), "GET", "x", nil)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("status %d: %v, want substring %q", tc.status, err, tc.want)
		}
	}
}

func TestClientRetries(t *testing.T) {
	exhausted := `{"error":{"code":400,"status":"RESOURCE_EXHAUSTED","message":"Too many requests","details":[{"@type":"type.googleapis.com/google.ads.googleads.v26.errors.GoogleAdsFailure","errors":[{"errorCode":{"quotaError":"RESOURCE_TEMPORARILY_EXHAUSTED"},"message":"slow down"}]}]}}`
	tests := []struct {
		name      string
		statuses  []int
		body      string
		wantCalls int32
		wantOK    bool
	}{
		{"429 then ok", []int{429, 200}, "", 2, true},
		{"503 twice then ok", []int{503, 503, 200}, "", 3, true},
		{"temporarily exhausted on 400", []int{400, 200}, exhausted, 2, true},
		{"gives up after 3 attempts", []int{503, 503, 503, 200}, "", 3, false},
		{"400 is final", []int{400, 200}, `{"error":{"message":"bad"}}`, 1, false},
		{"500 is final", []int{500, 200}, "", 1, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var n atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				status := tc.statuses[n.Add(1)-1]
				w.WriteHeader(status)
				if status == 200 {
					_, _ = w.Write([]byte(`{}`))
				} else {
					_, _ = w.Write([]byte(tc.body))
				}
			}))
			defer srv.Close()
			_, err := testClient(srv).Do(t.Context(), "POST", "x", map[string]any{})
			if (err == nil) != tc.wantOK || n.Load() != tc.wantCalls {
				t.Fatalf("err=%v calls=%d, want ok=%v calls=%d", err, n.Load(), tc.wantOK, tc.wantCalls)
			}
		})
	}
}

func TestClientRetryHonoursContext(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	old := retryBase
	retryBase = time.Hour
	defer func() { retryBase = old }()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := testClient(srv).Do(ctx, "GET", "x", nil)
	if err == nil || !strings.Contains(err.Error(), "AbortError") || time.Since(start) > 5*time.Second {
		t.Fatalf("err = %v after %v", err, time.Since(start))
	}
}

func TestClientPartialFailureIsReturned(t *testing.T) {
	body := `{"results":[{"resourceName":"customers/1/campaigns/2"},{}],"partialFailureError":{"code":3,"message":"Multiple errors in 'details'. First error: x, at operations[1].create","details":[
	 {"@type":"type.googleapis.com/google.ads.googleads.v26.errors.GoogleAdsFailure","errors":[{"errorCode":{"campaignError":"DUPLICATE_CAMPAIGN_NAME"},"message":"dup","location":{"fieldPathElements":[{"fieldName":"operations","index":1},{"fieldName":"create"},{"fieldName":"name"}]}}]}]}}`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer srv.Close()
	out, err := testClient(srv).Do(t.Context(), "POST", "x", map[string]any{})
	if err != nil {
		t.Fatalf("partial failure is not an HTTP error: %v", err)
	}
	got := withPartialFailure(out)
	lines, _ := got["partial_failure_summary"].([]string)
	if len(lines) != 1 || lines[0] != "campaignError.DUPLICATE_CAMPAIGN_NAME: dup (operations[1].create.name)" {
		t.Errorf("summary = %v", lines)
	}
	if got["partialFailureError"] == nil || got["results"] == nil {
		t.Error("raw partialFailureError and results must be kept")
	}
}

func TestClientNetworkErrorAndSizeLimit(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pad":"` + strings.Repeat("x", 200) + `"}`))
	}))
	c := testClient(srv)
	c.maxBody = 50
	_, err := c.Do(t.Context(), "GET", "x", nil)
	if err == nil || !strings.Contains(err.Error(), "ResponseTooLarge") {
		t.Errorf("size limit: %v", err)
	}
	srv.Close()
	c.maxBody = 0
	if _, err := c.Do(t.Context(), "GET", "x", nil); err == nil || !strings.Contains(err.Error(), "Network error") {
		t.Errorf("closed server: %v", err)
	}
}

func TestClientNoRedirects(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/", http.StatusFound)
	}))
	defer srv.Close()
	c, err := NewClient(Config{APIBaseURL: srv.URL, RefreshToken: "r", ClientID: "i", ClientSecret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = srv.Client().Transport
	c.tokens = oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "a"})
	if _, err := c.Do(t.Context(), "GET", "x", nil); err == nil || !strings.Contains(err.Error(), "HTTP 302") {
		t.Fatalf("redirect must not be followed: %v", err)
	}
}

func TestTokenFailureIsReported(t *testing.T) {
	c := &Client{tokens: failingTokens{}}
	_, err := c.Do(t.Context(), "GET", "x", nil)
	if err == nil || !strings.Contains(err.Error(), "Could not get a Google access token: oauth2: \"invalid_grant\"") {
		t.Fatalf("err = %v", err)
	}
}

type failingTokens struct{}

func (failingTokens) Token() (*oauth2.Token, error) { return nil, errInvalidGrant }

var errInvalidGrant = &oauth2.RetrieveError{ErrorCode: "invalid_grant"}

func TestNewClientValidation(t *testing.T) {
	creds := Config{ClientID: "i", ClientSecret: "s", RefreshToken: "r"}
	with := func(f func(*Config)) Config { c := creds; f(&c); return c }
	tests := []struct {
		name string
		cfg  Config
		want string // "" = ok
	}{
		{"defaults", creds, ""},
		{"http base", with(func(c *Config) { c.APIBaseURL = "http://x.example" }), "GOOGLE_ADS_API_BASE_URL must use https."},
		{"base credentials", with(func(c *Config) { c.APIBaseURL = "https://u:p@x.example" }), "must not include credentials"},
		{"base query", with(func(c *Config) { c.APIBaseURL = "https://x.example?a=1" }), "must not include query or fragment"},
		{"bad version", with(func(c *Config) { c.APIVersion = "26" }), "GOOGLE_ADS_API_VERSION must look like v26."},
		{"version override", with(func(c *Config) { c.APIVersion = "v25" }), ""},
		{"bad login id", with(func(c *Config) { c.LoginCustomerID = "12" }), "GOOGLE_ADS_LOGIN_CUSTOMER_ID must be a 10-digit customer id."},
		{"login id with dashes", with(func(c *Config) { c.LoginCustomerID = "123-456-7890" }), ""},
		{"no credentials", Config{}, "No credentials."},
	}
	for _, tc := range tests {
		c, err := NewClient(tc.cfg)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		case err == nil && tc.name == "defaults" && c.endpoint != "https://googleads.googleapis.com/v26":
			t.Errorf("endpoint = %s", c.endpoint)
		case err == nil && tc.name == "login id with dashes" && c.loginCustomerID != "1234567890":
			t.Errorf("login id = %s", c.loginCustomerID)
		}
	}
}

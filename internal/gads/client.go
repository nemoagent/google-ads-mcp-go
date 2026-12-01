package gads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

const (
	DefaultBaseURL    = "https://googleads.googleapis.com"
	DefaultAPIVersion = "v26"
	userAgent         = "google-ads-mcp-go/" + Version
	maxAttempts       = 3
)

// retryBase is the first backoff delay; tests shorten it.
var retryBase = 2 * time.Second

var (
	versionRE    = regexp.MustCompile(`^v\d+$`)
	customerIDRE = regexp.MustCompile(`^\d{10}$`)
)

// APIError is an upstream failure. StatusCode 0 means a network error.
type APIError struct {
	StatusCode int
	Detail     string
}

func (e *APIError) Error() string { return e.Detail }

// API is the subset of the client used by tools; tests replace it with a fake.
// path is relative to the versioned base, e.g. "customers/1234567890/googleAds:search".
type API interface {
	Do(ctx context.Context, method, path string, body any) (map[string]any, error)
}

type Client struct {
	endpoint        string // base URL + "/" + version
	developerToken  string
	loginCustomerID string
	tokens          oauth2.TokenSource
	http            *http.Client
	maxBody         int64
}

func NewClient(cfg Config) (*Client, error) {
	base := cfg.APIBaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	base, err := validateBaseURL(base, "GOOGLE_ADS_API_BASE_URL")
	if err != nil {
		return nil, err
	}
	version := cfg.APIVersion
	if version == "" {
		version = DefaultAPIVersion
	}
	if !versionRE.MatchString(version) {
		return nil, errors.New("GOOGLE_ADS_API_VERSION must look like v26.")
	}
	login := normalizeCustomerID(cfg.LoginCustomerID)
	if login != "" && !customerIDRE.MatchString(login) {
		return nil, errors.New("GOOGLE_ADS_LOGIN_CUSTOMER_ID must be a 10-digit customer id.")
	}
	tokens, err := cfg.tokenSource()
	if err != nil {
		return nil, err
	}
	return &Client{
		endpoint:        base + "/" + version,
		developerToken:  cfg.DeveloperToken,
		loginCustomerID: login,
		tokens:          tokens,
		http: &http.Client{
			Timeout:       cfg.UpstreamTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		maxBody: cfg.UpstreamMaxBytes,
	}, nil
}

// Do sends one request, retrying throttled calls (HTTP 429/503 and
// RESOURCE_TEMPORARILY_EXHAUSTED) with exponential backoff.
func (c *Client) Do(ctx context.Context, method, path string, body any) (map[string]any, error) {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	for attempt := 1; ; attempt++ {
		out, retry, err := c.once(ctx, method, path, raw)
		if err == nil || !retry || attempt == maxAttempts {
			return out, err
		}
		delay := retryBase << (attempt - 1)
		delay += rand.N(delay / 2)
		select {
		case <-ctx.Done():
			return nil, &APIError{0, "Network error contacting Google Ads API: AbortError"}
		case <-time.After(delay):
		}
	}
}

func (c *Client) once(ctx context.Context, method, path string, body []byte) (map[string]any, bool, error) {
	tok, err := c.tokens.Token()
	if err != nil {
		return nil, false, &APIError{401, "Could not get a Google access token: " + err.Error()}
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+"/"+strings.TrimLeft(path, "/"), reader)
	if err != nil {
		return nil, false, err
	}
	tok.SetAuthHeader(req)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.developerToken != "" {
		req.Header.Set("developer-token", c.developerToken)
	}
	if c.loginCustomerID != "" {
		req.Header.Set("login-customer-id", c.loginCustomerID)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, false, &APIError{0, "Network error contacting Google Ads API: " + errorName(err)}
	}
	defer resp.Body.Close()
	text, err := c.readLimited(resp.Body)
	if err != nil {
		return nil, false, &APIError{0, "Network error contacting Google Ads API: " + errorName(err)}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr, retry := toAPIError(resp, text)
		return nil, retry, apiErr
	}
	if len(text) == 0 {
		return map[string]any{}, false, nil
	}
	var out map[string]any
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, false, &APIError{0, "Google Ads API returned a response that is not a JSON object."}
	}
	return out, false, nil
}

func (c *Client) readLimited(r io.Reader) ([]byte, error) {
	if c.maxBody <= 0 {
		return io.ReadAll(r)
	}
	data, err := io.ReadAll(io.LimitReader(r, c.maxBody+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > c.maxBody {
		return nil, errors.New("ResponseTooLarge")
	}
	return data, nil
}

var statusHints = map[int]string{
	401: " Check the OAuth credentials; with a refresh token run `google-ads-mcp login` again.",
	403: " Check that the account is accessible to these credentials, GOOGLE_ADS_LOGIN_CUSTOMER_ID for manager access, and the API access level of the Cloud project.",
}

// toAPIError renders the Google error envelope and reports whether the call
// is worth retrying.
func toAPIError(resp *http.Response, text []byte) (*APIError, bool) {
	var parsed struct {
		Error map[string]any `json:"error"`
	}
	detail := fmt.Sprintf("Google Ads API error (HTTP %d)", resp.StatusCode)
	retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable
	if json.Unmarshal(text, &parsed) == nil && parsed.Error != nil {
		if status, _ := parsed.Error["status"].(string); status != "" {
			detail = fmt.Sprintf("Google Ads API error (HTTP %d %s)", resp.StatusCode, status)
		}
		if msg, _ := parsed.Error["message"].(string); msg != "" {
			detail += ": " + msg
		}
		if lines := failureMessages(parsed.Error); len(lines) > 0 {
			detail += " [" + strings.Join(lines, "; ") + "]"
		}
		retry = retry || hasCode(parsed.Error, "RESOURCE_TEMPORARILY_EXHAUSTED")
	} else if s := strings.TrimSpace(string(text)); s != "" {
		detail += ": " + truncate(s, 500)
	}
	detail += "." + statusHints[resp.StatusCode]
	if id := resp.Header.Get("request-id"); id != "" {
		detail += " Request ID: " + id
	}
	return &APIError{resp.StatusCode, detail}, retry
}

func errorName(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Timeout() {
		return "TimeoutError"
	}
	if errors.Is(err, context.Canceled) {
		return "AbortError"
	}
	if err.Error() == "ResponseTooLarge" {
		return "ResponseTooLarge"
	}
	return "Error"
}

func validateBaseURL(raw, env string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%s is not a valid URL.", env)
	}
	switch {
	case u.Scheme != "https":
		return "", fmt.Errorf("%s must use https.", env)
	case u.Hostname() == "":
		return "", fmt.Errorf("%s must include a hostname.", env)
	case u.User != nil:
		return "", fmt.Errorf("%s must not include credentials.", env)
	case u.RawQuery != "" || u.Fragment != "":
		return "", fmt.Errorf("%s must not include query or fragment.", env)
	}
	return strings.TrimRight(raw, "/"), nil
}

// normalizeCustomerID drops dashes and spaces: "123-456-7890" -> "1234567890".
func normalizeCustomerID(id string) string {
	return strings.NewReplacer("-", "", " ", "").Replace(id)
}

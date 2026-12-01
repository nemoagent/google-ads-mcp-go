package gads

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds process-wide settings read from the environment.
type Config struct {
	APIVersion         string
	APIBaseURL         string
	DeveloperToken     string
	LoginCustomerID    string
	CustomerID         string
	ClientID           string
	ClientSecret       string
	RefreshToken       string
	ServiceAccountFile string // path to a service account JSON key
	ServiceAccountJSON string // service account JSON key content
	ImpersonateEmail   string
	Readonly           bool
	BudgetCeiling      float64
	UpstreamTimeout    time.Duration
	UpstreamMaxBytes   int64
}

const defaultUpstreamTimeout = 120 * time.Second

func ConfigFromEnv() Config {
	ceiling, err := strconv.ParseFloat(os.Getenv("GOOGLE_ADS_BUDGET_CEILING_USD"), 64)
	if err != nil || ceiling <= 0 {
		ceiling = 100
	}
	cfg := Config{
		APIVersion:         os.Getenv("GOOGLE_ADS_API_VERSION"),
		APIBaseURL:         os.Getenv("GOOGLE_ADS_API_BASE_URL"),
		DeveloperToken:     strings.TrimSpace(os.Getenv("GOOGLE_ADS_DEVELOPER_TOKEN")),
		LoginCustomerID:    os.Getenv("GOOGLE_ADS_LOGIN_CUSTOMER_ID"),
		CustomerID:         os.Getenv("GOOGLE_ADS_CUSTOMER_ID"),
		ClientID:           strings.TrimSpace(os.Getenv("GOOGLE_ADS_CLIENT_ID")),
		ClientSecret:       strings.TrimSpace(os.Getenv("GOOGLE_ADS_CLIENT_SECRET")),
		RefreshToken:       strings.TrimSpace(os.Getenv("GOOGLE_ADS_REFRESH_TOKEN")),
		ServiceAccountFile: strings.TrimSpace(os.Getenv("GOOGLE_ADS_SERVICE_ACCOUNT_FILE")),
		ServiceAccountJSON: strings.TrimSpace(os.Getenv("GOOGLE_ADS_SERVICE_ACCOUNT_JSON")),
		ImpersonateEmail:   strings.TrimSpace(os.Getenv("GOOGLE_ADS_IMPERSONATE_EMAIL")),
		Readonly:           Truthy(os.Getenv("GOOGLE_ADS_MCP_READONLY")),
		BudgetCeiling:      ceiling,
		UpstreamTimeout:    defaultUpstreamTimeout,
	}
	if ms := PositiveInt(os.Getenv("GOOGLE_ADS_MCP_UPSTREAM_TIMEOUT_MS"), 0); ms > 0 {
		cfg.UpstreamTimeout = time.Duration(ms) * time.Millisecond
	}
	cfg.UpstreamMaxBytes = int64(PositiveInt(os.Getenv("GOOGLE_ADS_MCP_UPSTREAM_RESPONSE_MAX_BYTES"), 0))
	return cfg
}

func Truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func PositiveInt(v string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return def
	}
	return n
}

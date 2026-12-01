package gads

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/oauth2"
)

// tokenServer replaces the OAuth endpoint and records the token requests.
func tokenServer(t *testing.T) (calls *atomic.Int32, forms chan map[string]string) {
	t.Helper()
	calls = &atomic.Int32{}
	forms = make(chan map[string]string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = r.ParseForm()
		form := map[string]string{}
		for k := range r.Form {
			form[k] = r.Form.Get(k)
		}
		forms <- form
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at-1","token_type":"Bearer","expires_in":3600}`))
	}))
	old := tokenEndpoint
	tokenEndpoint = oauth2.Endpoint{TokenURL: srv.URL, AuthStyle: oauth2.AuthStyleInParams}
	t.Cleanup(func() { srv.Close(); tokenEndpoint = old })
	return calls, forms
}

func TestRefreshTokenAuth(t *testing.T) {
	calls, forms := tokenServer(t)
	ts, err := Config{ClientID: "cid", ClientSecret: "sec", RefreshToken: "rt"}.tokenSource()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tok, err := ts.Token()
		if err != nil || tok.AccessToken != "at-1" {
			t.Fatalf("token = %v, %v", tok, err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("token endpoint called %d times, want 1 (cached)", calls.Load())
	}
	f := <-forms
	if f["grant_type"] != "refresh_token" || f["refresh_token"] != "rt" || f["client_id"] != "cid" || f["client_secret"] != "sec" {
		t.Errorf("form = %v", f)
	}
}

func serviceAccountJSON(t *testing.T, tokenURI string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	raw, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "p", "private_key_id": "k1", "client_email": "sa@p.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": tokenURI,
	})
	return string(raw)
}

func jwtClaims(t *testing.T, assertion string) map[string]any {
	t.Helper()
	parts := strings.Split(assertion, ".")
	if len(parts) != 3 {
		t.Fatalf("not a JWT: %q", assertion)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func TestServiceAccountAuth(t *testing.T) {
	_, forms := tokenServer(t)
	srvURL := tokenEndpoint.TokenURL
	js := serviceAccountJSON(t, srvURL)
	file := filepath.Join(t.TempDir(), "key.json")
	if err := os.WriteFile(file, []byte(js), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		cfg     Config
		wantSub string
	}{
		{"json", Config{ServiceAccountJSON: js}, ""},
		{"file", Config{ServiceAccountFile: file}, ""},
		{"impersonation", Config{ServiceAccountJSON: js, ImpersonateEmail: "boss@example.com"}, "boss@example.com"},
	}
	for _, tc := range tests {
		ts, err := tc.cfg.tokenSource()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		tok, err := ts.Token()
		if err != nil || tok.AccessToken != "at-1" {
			t.Fatalf("%s: token = %v, %v", tc.name, tok, err)
		}
		f := <-forms
		claims := jwtClaims(t, f["assertion"])
		sub, _ := claims["sub"].(string)
		if !strings.Contains(f["grant_type"], "jwt-bearer") || claims["iss"] != "sa@p.iam.gserviceaccount.com" || claims["scope"] != Scope || sub != tc.wantSub {
			t.Errorf("%s: form=%v claims=%v", tc.name, f, claims)
		}
	}
}

func TestTokenSourceConfigErrors(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{"nothing", Config{}, "No credentials."},
		{"partial oauth", Config{ClientID: "i", RefreshToken: "r"}, "must all be set"},
		{"both modes", Config{ClientID: "i", ClientSecret: "s", RefreshToken: "r", ServiceAccountJSON: "{}"}, "not both"},
		{"missing file", Config{ServiceAccountFile: "/nonexistent/key.json"}, "Could not read GOOGLE_ADS_SERVICE_ACCOUNT_FILE"},
		{"bad json", Config{ServiceAccountJSON: "{nope"}, "Invalid service account key"},
	}
	for _, tc := range tests {
		_, err := tc.cfg.tokenSource()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestConfigFromEnv(t *testing.T) {
	for k, v := range map[string]string{
		"GOOGLE_ADS_API_VERSION": "v25", "GOOGLE_ADS_DEVELOPER_TOKEN": " dev ", "GOOGLE_ADS_LOGIN_CUSTOMER_ID": "111-222-3333",
		"GOOGLE_ADS_CUSTOMER_ID": "4445556666", "GOOGLE_ADS_CLIENT_ID": "cid", "GOOGLE_ADS_REFRESH_TOKEN": "rt",
		"GOOGLE_ADS_MCP_READONLY": "1", "GOOGLE_ADS_BUDGET_CEILING_USD": "250.5", "GOOGLE_ADS_MCP_UPSTREAM_TIMEOUT_MS": "1500",
		"GOOGLE_ADS_IMPERSONATE_EMAIL": "a@b.c", "GOOGLE_ADS_SERVICE_ACCOUNT_FILE": "/k.json",
	} {
		t.Setenv(k, v)
	}
	cfg := ConfigFromEnv()
	if cfg.APIVersion != "v25" || cfg.DeveloperToken != "dev" || cfg.LoginCustomerID != "111-222-3333" || cfg.CustomerID != "4445556666" ||
		cfg.ClientID != "cid" || cfg.RefreshToken != "rt" || !cfg.Readonly || cfg.BudgetCeiling != 250.5 ||
		cfg.UpstreamTimeout.Milliseconds() != 1500 || cfg.ImpersonateEmail != "a@b.c" || cfg.ServiceAccountFile != "/k.json" {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestConfigDefaults(t *testing.T) {
	for _, k := range []string{"GOOGLE_ADS_BUDGET_CEILING_USD", "GOOGLE_ADS_MCP_UPSTREAM_TIMEOUT_MS", "GOOGLE_ADS_MCP_READONLY"} {
		t.Setenv(k, "")
	}
	cfg := ConfigFromEnv()
	if cfg.BudgetCeiling != 100 || cfg.UpstreamTimeout != defaultUpstreamTimeout || cfg.Readonly {
		t.Errorf("cfg = %+v", cfg)
	}
	t.Setenv("GOOGLE_ADS_BUDGET_CEILING_USD", "-5")
	if ConfigFromEnv().BudgetCeiling != 100 {
		t.Error("non-positive ceiling must fall back to 100")
	}
}

package gads

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// Scope is the only OAuth scope the Google Ads API needs.
const Scope = "https://www.googleapis.com/auth/adwords"

// tokenEndpoint is the OAuth endpoint for the refresh token grant; tests replace it.
var tokenEndpoint = google.Endpoint

// tokenSource builds the access token source for exactly one auth mode:
// a user refresh token or a service account key.
func (c Config) tokenSource() (oauth2.TokenSource, error) {
	oauthSet := c.ClientID != "" || c.ClientSecret != "" || c.RefreshToken != ""
	saSet := c.ServiceAccountFile != "" || c.ServiceAccountJSON != ""
	switch {
	case oauthSet && saSet:
		return nil, errors.New("Set either GOOGLE_ADS_CLIENT_ID/GOOGLE_ADS_CLIENT_SECRET/GOOGLE_ADS_REFRESH_TOKEN or a service account, not both.")
	case oauthSet:
		if c.ClientID == "" || c.ClientSecret == "" || c.RefreshToken == "" {
			return nil, errors.New("GOOGLE_ADS_CLIENT_ID, GOOGLE_ADS_CLIENT_SECRET and GOOGLE_ADS_REFRESH_TOKEN must all be set.")
		}
		conf := &oauth2.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, Endpoint: tokenEndpoint, Scopes: []string{Scope}}
		return conf.TokenSource(authContext(), &oauth2.Token{RefreshToken: c.RefreshToken}), nil
	case saSet:
		key := []byte(c.ServiceAccountJSON)
		if c.ServiceAccountJSON == "" {
			var err error
			if key, err = os.ReadFile(c.ServiceAccountFile); err != nil {
				return nil, errors.New("Could not read GOOGLE_ADS_SERVICE_ACCOUNT_FILE: " + err.Error())
			}
		}
		creds, err := google.CredentialsFromJSONWithParams(authContext(), key, google.CredentialsParams{Scopes: []string{Scope}, Subject: c.ImpersonateEmail})
		if err != nil {
			return nil, errors.New("Invalid service account key: " + err.Error())
		}
		return creds.TokenSource, nil
	}
	return nil, errors.New("No credentials. Set GOOGLE_ADS_CLIENT_ID, GOOGLE_ADS_CLIENT_SECRET and GOOGLE_ADS_REFRESH_TOKEN (run `google-ads-mcp login` to get a refresh token), or GOOGLE_ADS_SERVICE_ACCOUNT_FILE.")
}

// authContext outlives any single request: the token source keeps it for refreshes.
func authContext() context.Context {
	return context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Timeout: 30 * time.Second})
}

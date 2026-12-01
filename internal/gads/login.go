package gads

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"

	"golang.org/x/oauth2"
)

const loginTimeout = 5 * time.Minute

// loginFlow is the loopback side of the installed-app OAuth flow.
type loginFlow struct {
	conf     *oauth2.Config
	state    string
	verifier string
	done     chan loginResult
}

type loginResult struct {
	token *oauth2.Token
	err   error
}

func newLoginFlow(clientID, clientSecret, redirectURL string) *loginFlow {
	return &loginFlow{
		conf: &oauth2.Config{
			ClientID: clientID, ClientSecret: clientSecret, Endpoint: tokenEndpoint,
			RedirectURL: redirectURL, Scopes: []string{Scope},
		},
		state:    oauth2.GenerateVerifier(),
		verifier: oauth2.GenerateVerifier(),
		done:     make(chan loginResult, 1),
	}
}

// authURL asks for an offline grant (refresh token), forces the consent
// screen so Google returns one, and uses PKCE.
func (f *loginFlow) authURL() string {
	return f.conf.AuthCodeURL(f.state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"), oauth2.S256ChallengeOption(f.verifier))
}

func (f *loginFlow) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if r.URL.Path != "/" || (q.Get("code") == "" && q.Get("error") == "") {
		http.NotFound(w, r)
		return
	}
	var res loginResult
	switch {
	case q.Get("state") != f.state:
		res.err = errors.New("OAuth state mismatch; the response did not come from this login attempt.")
	case q.Get("error") != "":
		res.err = fmt.Errorf("Google returned an error: %s", q.Get("error"))
	default:
		res.token, res.err = f.conf.Exchange(r.Context(), q.Get("code"), oauth2.VerifierOption(f.verifier))
	}
	msg := "Login complete. You can close this tab and return to the terminal."
	if res.err != nil {
		msg = "Login failed: " + res.err.Error()
		w.WriteHeader(http.StatusBadRequest)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, "<!doctype html><title>google-ads-mcp login</title><p>%s</p>", html.EscapeString(msg))
	select {
	case f.done <- res:
	default:
	}
}

// Login runs the installed-app OAuth flow on a loopback port and writes the
// refresh token as env lines to stdout; instructions go to stderr. It opens
// the browser best-effort when open is true.
func Login(ctx context.Context, clientID, clientSecret string, openBrowser bool, stdout, stderr io.Writer) error {
	if clientID == "" || clientSecret == "" {
		return errors.New("Set GOOGLE_ADS_CLIENT_ID and GOOGLE_ADS_CLIENT_SECRET (an OAuth client of type Desktop app) first.")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	flow := newLoginFlow(clientID, clientSecret, "http://"+ln.Addr().String())
	srv := &http.Server{Handler: flow, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	defer srv.Close()

	url := flow.authURL()
	fmt.Fprintf(stderr, "Open this URL in a browser and approve access to Google Ads:\n\n%s\n\nWaiting for the redirect on http://%s ...\n", url, ln.Addr())
	if openBrowser {
		openURL(url)
	}
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	select {
	case res := <-flow.done:
		if res.err != nil {
			return res.err
		}
		if res.token.RefreshToken == "" {
			return errors.New("Google returned no refresh token. Remove this app at https://myaccount.google.com/permissions and run login again.")
		}
		fmt.Fprintln(stderr, "\nSuccess. Put these in the MCP server environment (keep the refresh token secret):")
		fmt.Fprintf(stdout, "GOOGLE_ADS_CLIENT_ID=%s\nGOOGLE_ADS_CLIENT_SECRET=%s\nGOOGLE_ADS_REFRESH_TOKEN=%s\n", clientID, clientSecret, res.token.RefreshToken)
		return nil
	case <-ctx.Done():
		return errors.New("Timed out waiting for the browser redirect.")
	}
}

// openURL tries the platform's opener and ignores failures; the URL is also printed.
func openURL(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

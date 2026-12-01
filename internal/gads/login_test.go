package gads

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestLoginAuthURL(t *testing.T) {
	f := newLoginFlow("cid.apps.googleusercontent.com", "sec", "http://127.0.0.1:5555")
	u, err := url.Parse(f.authURL())
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "accounts.google.com" || u.Path != "/o/oauth2/auth" {
		t.Errorf("endpoint = %s%s", u.Host, u.Path)
	}
	want := map[string]string{
		"client_id": "cid.apps.googleusercontent.com", "redirect_uri": "http://127.0.0.1:5555", "response_type": "code",
		"scope": Scope, "access_type": "offline", "prompt": "consent", "state": f.state, "code_challenge_method": "S256",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if q.Get("code_challenge") == "" || q.Get("code_challenge") == f.verifier || f.state == f.verifier || f.state == "" {
		t.Errorf("state/PKCE not set up: %v", q)
	}
	if q.Get("client_secret") != "" {
		t.Error("client secret must not appear in the browser URL")
	}
}

func callback(f *loginFlow, query string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.ServeHTTP(w, httptest.NewRequest("GET", "/?"+query, nil))
	return w
}

func TestLoginCallback(t *testing.T) {
	_, forms := tokenServer(t)
	f := newLoginFlow("cid", "sec", "http://127.0.0.1:1")

	if w := callback(f, "code=c&state=wrong"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "state mismatch") {
		t.Errorf("state mismatch: %d %s", w.Code, w.Body)
	}
	if res := <-f.done; res.err == nil {
		t.Error("state mismatch must fail the flow")
	}
	if w := callback(f, "error=access_denied&state="+f.state); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "access_denied") {
		t.Errorf("error: %d %s", w.Code, w.Body)
	}
	<-f.done
	other := httptest.NewRecorder()
	f.ServeHTTP(other, httptest.NewRequest("GET", "/favicon.ico", nil))
	if other.Code != 404 || len(f.done) != 0 {
		t.Errorf("unrelated request: %d", other.Code)
	}
	if len(forms) != 0 {
		t.Fatal("failed callbacks must not reach the token endpoint")
	}

	if w := callback(f, "code=the-code&state="+f.state); w.Code != 200 || !strings.Contains(w.Body.String(), "Login complete") {
		t.Errorf("success: %d %s", w.Code, w.Body)
	}
	res := <-f.done
	if res.err != nil || res.token.AccessToken != "at-1" {
		t.Fatalf("result = %+v", res)
	}
	form := <-forms
	if form["grant_type"] != "authorization_code" || form["code"] != "the-code" || form["code_verifier"] != f.verifier || form["redirect_uri"] != "http://127.0.0.1:1" {
		t.Errorf("exchange form = %v", form)
	}
}

func TestLoginRequiresClientCredentials(t *testing.T) {
	var out, errOut bytes.Buffer
	err := Login(t.Context(), "", "", false, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "GOOGLE_ADS_CLIENT_ID") || out.Len() != 0 {
		t.Fatalf("err = %v out = %q", err, out.String())
	}
}

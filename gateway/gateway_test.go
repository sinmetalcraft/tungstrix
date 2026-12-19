package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newTestGateway(t *testing.T, upstream http.Handler) *httptest.Server {
	t.Helper()
	up := httptest.NewServer(upstream)
	t.Cleanup(up.Close)
	u, err := url.Parse(up.URL)
	if err != nil {
		t.Fatalf("parse upstream url: %v", err)
	}
	gw, err := New(Config{
		Upstream: u,
		Authenticator: NewStaticTokenAuthenticator(map[string]AuthenticatedUser{
			"good-token": {UserID: "alice", Email: "alice@example.com"},
		}),
		PublicPaths: []string{"/healthz"},
	})
	if err != nil {
		t.Fatalf("new gateway: %v", err)
	}
	srv := httptest.NewServer(gw)
	t.Cleanup(srv.Close)
	return srv
}

func TestGateway_RejectsMissingToken(t *testing.T) {
	srv := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("upstream must not be reached")
	}))
	resp, err := http.Post(srv.URL+"/run", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
	if got := resp.Header.Get("WWW-Authenticate"); got == "" {
		t.Errorf("missing WWW-Authenticate challenge")
	}
}

func TestGateway_PublicPathBypassesAuth(t *testing.T) {
	called := false
	srv := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if !called {
		t.Fatal("upstream was not called for public path")
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestGateway_InjectsUserIDIntoRunBody(t *testing.T) {
	var got map[string]any
	srv := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("decode upstream body: %v", err)
		}
		if got := r.Header.Get(HeaderUserID); got != "alice" {
			t.Errorf("upstream X-Adk-User-Id = %q, want %q", got, "alice")
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("Authorization header should be stripped, got %q", got)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/run",
		strings.NewReader(`{"appName":"tungstrix","sessionId":"s1","newMessage":{}}`))
	req.Header.Set("Authorization", "Bearer good-token")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got["userId"] != "alice" {
		t.Errorf("upstream userId = %v, want alice", got["userId"])
	}
}

func TestGateway_RejectsBodyUserIDMismatch(t *testing.T) {
	srv := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("upstream must not be reached on user-id mismatch")
	}))
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/run",
		strings.NewReader(`{"appName":"tungstrix","userId":"mallory","sessionId":"s1","newMessage":{}}`))
	req.Header.Set("Authorization", "Bearer good-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestGateway_RejectsSessionsPathUserMismatch(t *testing.T) {
	srv := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("upstream must not be reached")
	}))
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/apps/tungstrix/users/mallory/sessions", nil)
	req.Header.Set("Authorization", "Bearer good-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestGateway_AllowsSessionsPathUserMatch(t *testing.T) {
	called := false
	srv := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/apps/tungstrix/users/alice/sessions", nil)
	req.Header.Set("Authorization", "Bearer good-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if !called {
		t.Fatal("upstream not called")
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestGateway_MeReturnsAuthenticatedIdentity(t *testing.T) {
	srv := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("/me must not be proxied upstream")
	}))
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/me", nil)
	req.Header.Set("Authorization", "Bearer good-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		UserID string `json:"userId"`
		Email  string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.UserID != "alice" || body.Email != "alice@example.com" {
		t.Errorf("body = %+v, want {alice alice@example.com}", body)
	}
}

func TestHeaderAuthenticator_StripsIAPPrefix(t *testing.T) {
	a := NewHeaderAuthenticator("", "")
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Goog-Authenticated-User-Id", "accounts.google.com:1234567890")
	r.Header.Set("X-Goog-Authenticated-User-Email", "accounts.google.com:alice@example.com")
	user, err := a.Authenticate(r)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if user.UserID != "1234567890" {
		t.Errorf("UserID = %q, want %q", user.UserID, "1234567890")
	}
	if user.Email != "alice@example.com" {
		t.Errorf("Email = %q, want %q", user.Email, "alice@example.com")
	}
}

func TestGateway_UpstreamPathPrefix(t *testing.T) {
	var gotPath string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer up.Close()

	u, err := url.Parse(up.URL + "/api")
	if err != nil {
		t.Fatalf("parse upstream url: %v", err)
	}
	gw, err := New(Config{
		Upstream: u,
		Authenticator: NewStaticTokenAuthenticator(map[string]AuthenticatedUser{
			"good-token": {UserID: "alice"},
		}),
	})
	if err != nil {
		t.Fatalf("new gateway: %v", err)
	}
	srv := httptest.NewServer(gw)
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/apps/tungstrix/users/alice/sessions", nil)
	req.Header.Set("Authorization", "Bearer good-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if gotPath != "/api/apps/tungstrix/users/alice/sessions" {
		t.Errorf("upstream path = %q, want /api/apps/tungstrix/users/alice/sessions", gotPath)
	}
}

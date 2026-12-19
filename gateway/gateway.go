package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// MePath is the gateway-local endpoint that returns the authenticated caller's
// identity. It is handled by the gateway and never proxied upstream.
const MePath = "/me"

// Headers used to forward the verified caller identity to the upstream ADK
// server. The ADK runtime itself does not consume these (it reads userId from
// the request body), but tools or middleware that wrap the runtime can read
// them via *http.Request when needed.
const (
	HeaderUserID = "X-Adk-User-Id"
	HeaderEmail  = "X-Adk-User-Email"
)

// Config configures a Gateway.
type Config struct {
	// Upstream is the address of the ADK REST server (e.g. http://127.0.0.1:8000).
	Upstream *url.URL

	// Authenticator verifies each incoming request.
	Authenticator Authenticator

	// PublicPaths bypass authentication. Matched as exact paths or as prefixes
	// when the entry ends with "/". Useful for health checks.
	PublicPaths []string

	// ErrorLog receives proxy-level errors. Optional.
	ErrorLog func(format string, args ...any)
}

// Gateway is an HTTP handler that authenticates incoming requests and forwards
// them to an ADK REST server, injecting the verified user identity into the
// request so the upstream can attribute the call to the right user.
type Gateway struct {
	cfg   Config
	proxy *httputil.ReverseProxy
}

// New constructs a Gateway. The returned handler is safe for concurrent use.
func New(cfg Config) (*Gateway, error) {
	if cfg.Upstream == nil {
		return nil, errors.New("gateway: Upstream is required")
	}
	if cfg.Authenticator == nil {
		return nil, errors.New("gateway: Authenticator is required")
	}
	proxy := httputil.NewSingleHostReverseProxy(cfg.Upstream)
	if cfg.ErrorLog != nil {
		proxy.ErrorHandler = func(rw http.ResponseWriter, _ *http.Request, err error) {
			cfg.ErrorLog("upstream error: %v", err)
			http.Error(rw, "upstream error", http.StatusBadGateway)
		}
	}
	return &Gateway{cfg: cfg, proxy: proxy}, nil
}

// Handler returns the http.Handler implementation.
func (g *Gateway) Handler() http.Handler { return g }

// ServeHTTP implements http.Handler.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if g.isPublic(r.URL.Path) {
		g.proxy.ServeHTTP(w, r)
		return
	}
	user, err := g.cfg.Authenticator.Authenticate(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if user == nil || user.UserID == "" {
		writeAuthError(w, fmt.Errorf("%w: authenticator returned empty UserID", ErrUnauthenticated))
		return
	}
	if path.Clean(r.URL.Path) == MePath {
		writeMe(w, user)
		return
	}
	if err := enforceUserID(r, user.UserID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	r.Header.Set(HeaderUserID, user.UserID)
	if user.Email != "" {
		r.Header.Set(HeaderEmail, user.Email)
	}
	// Strip the inbound credential before forwarding upstream.
	r.Header.Del("Authorization")
	g.proxy.ServeHTTP(w, r)
}

func (g *Gateway) isPublic(path string) bool {
	for _, p := range g.cfg.PublicPaths {
		if strings.HasSuffix(p, "/") {
			if strings.HasPrefix(path, p) {
				return true
			}
			continue
		}
		if path == p {
			return true
		}
	}
	return false
}

// sessionUserPathRE matches /apps/{app}/users/{user_id}/...
// (Sessions, Artifacts, Eval routes all share this prefix in ADK's REST API.)
var sessionUserPathRE = regexp.MustCompile(`^/apps/[^/]+/users/([^/]+)`)

// enforceUserID rewrites or validates the user-id carrier on each request so
// the upstream sees only the authenticated identity.
func enforceUserID(r *http.Request, userID string) error {
	if m := sessionUserPathRE.FindStringSubmatch(r.URL.Path); m != nil {
		if m[1] != userID {
			return fmt.Errorf("path user %q does not match authenticated user %q", m[1], userID)
		}
		return nil
	}
	switch r.URL.Path {
	case "/run", "/run_sse":
		return rewriteRunAgentUserID(r, userID)
	}
	return nil
}

func rewriteRunAgentUserID(r *http.Request, userID string) error {
	if r.Body == nil {
		return fmt.Errorf("missing request body")
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	_ = r.Body.Close()

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("decode body: %w", err)
	}
	if existing, ok := payload["userId"].(string); ok && existing != "" && existing != userID {
		return fmt.Errorf("body userId %q does not match authenticated user %q", existing, userID)
	}
	payload["userId"] = userID

	rewritten, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode body: %w", err)
	}
	r.Body = io.NopCloser(bytes.NewReader(rewritten))
	r.ContentLength = int64(len(rewritten))
	r.Header.Set("Content-Length", strconv.Itoa(len(rewritten)))
	return nil
}

// writeMe serves GET /me by returning the authenticated identity as JSON. The
// web UI calls this on load to learn its own userId so it can address the
// Sessions API at /apps/{app}/users/{user_id}/...
func writeMe(w http.ResponseWriter, user *AuthenticatedUser) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	resp := struct {
		UserID string `json:"userId"`
		Email  string `json:"email,omitempty"`
	}{UserID: user.UserID, Email: user.Email}
	_ = json.NewEncoder(w).Encode(resp)
}

func writeAuthError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrUnauthenticated) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="adk-gateway"`)
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

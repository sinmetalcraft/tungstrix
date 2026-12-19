// Package web serves the tungstrix chat UI (built React SPA) and
// reverse-proxies API calls to the adk-gateway. The whole service is intended
// to run behind Google Cloud Identity-Aware Proxy (IAP); the UI itself does no
// authentication.
package web

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/sinmetalcraft/tungstrix/web/ui"
)

// Config configures the Web service.
type Config struct {
	// Gateway is the URL of the adk-gateway instance that fronts ADK.
	// All non-static requests are reverse-proxied here.
	Gateway *url.URL

	// LogoutURL is the location the browser is redirected to when the user
	// clicks "Logout". For an IAP-protected deployment, set this to
	// "/?gcp-iap-mode=CLEAR_LOGIN_COOKIE" (relative to the IAP-fronted host).
	// Empty disables the logout button in the UI.
	LogoutURL string

	// ExtraHeaders are added to every request proxied to the Gateway.
	// Intended for local development only (e.g. injecting a bearer token or
	// synthetic identity headers when running without IAP). Leave nil/empty in
	// production.
	ExtraHeaders http.Header
}

// New returns an http.Handler that serves the chat UI and proxies API calls
// to the gateway.
func New(cfg Config) (http.Handler, error) {
	if cfg.Gateway == nil {
		return nil, errors.New("web: Gateway is required")
	}
	dist, err := ui.Dist()
	if err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(cfg.Gateway)
	if len(cfg.ExtraHeaders) > 0 {
		extra := cfg.ExtraHeaders.Clone()
		origDirector := proxy.Director
		proxy.Director = func(req *http.Request) {
			origDirector(req)
			for k, vals := range extra {
				if len(vals) > 0 {
					req.Header[k] = append([]string(nil), vals...)
				}
			}
		}
	}
	staticFiles := http.FileServer(http.FS(dist))

	mux := http.NewServeMux()

	// /config exposes deployment-time settings the UI needs at runtime.
	mux.HandleFunc("/config", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(`{"logoutURL":` + jsonString(cfg.LogoutURL) + `}`))
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if isUIRequest(r, dist) {
			staticFiles.ServeHTTP(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})

	return mux, nil
}

// isUIRequest decides whether a request should be served from the embedded
// SPA bundle or proxied to the gateway. Requests for "/" or for a path that
// resolves to a real file in dist (e.g. /assets/index-abc.js) are UI requests;
// everything else (/run, /me, /apps/..., /list-apps, ...) goes upstream.
func isUIRequest(r *http.Request, dist fs.FS) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "" {
		return true
	}
	if _, err := fs.Stat(dist, p); err == nil {
		return true
	}
	return false
}

// jsonString quotes s as a JSON string literal. Avoids pulling in encoding/json
// for the trivial /config payload.
func jsonString(s string) string {
	out := []byte{'"'}
	for _, r := range s {
		switch r {
		case '"', '\\':
			out = append(out, '\\', byte(r))
		case '\n':
			out = append(out, '\\', 'n')
		case '\r':
			out = append(out, '\\', 'r')
		case '\t':
			out = append(out, '\\', 't')
		default:
			if r < 0x20 {
				out = append(out, '\\', 'u', '0', '0', hex(byte(r)>>4), hex(byte(r)&0xf))
				continue
			}
			out = append(out, []byte(string(r))...)
		}
	}
	out = append(out, '"')
	return string(out)
}

func hex(n byte) byte {
	if n < 10 {
		return '0' + n
	}
	return 'a' + n - 10
}

// Command web serves the tungstrix chat UI behind IAP. It reverse-proxies API
// calls to the adk-gateway specified by GATEWAY_URL.
//
// Configuration (environment variables):
//
//	GATEWAY_URL  URL of the adk-gateway service (required)
//	LISTEN_ADDR  address to listen on (default ":8080")
//	LOGOUT_URL   redirect target for the logout button
//	             (default "/?gcp-iap-mode=CLEAR_LOGIN_COOKIE"; set to "" to hide)
//
//	# Local development only (do NOT set in production behind IAP):
//	DEV_BEARER_TOKEN  injects "Authorization: Bearer <token>" to gateway requests
//	DEV_USER_ID       injects X-Goog-Authenticated-User-Id (for AUTH_MODE=header)
//	DEV_USER_EMAIL    injects X-Goog-Authenticated-User-Email (for AUTH_MODE=header)
package main

import (
	"log"
	"net/http"
	"net/url"
	"os"

	"github.com/sinmetalcraft/tungstrix/web"
)

func main() {
	gatewayRaw := mustEnv("GATEWAY_URL")
	listen := envOrDefault("LISTEN_ADDR", ":8080")
	logout, hasLogout := os.LookupEnv("LOGOUT_URL")
	if !hasLogout {
		logout = "/?gcp-iap-mode=CLEAR_LOGIN_COOKIE"
	}

	gateway, err := url.Parse(gatewayRaw)
	if err != nil {
		log.Fatalf("parse GATEWAY_URL: %v", err)
	}

	extraHeaders := buildDevHeaders()

	handler, err := web.New(web.Config{
		Gateway:      gateway,
		LogoutURL:    logout,
		ExtraHeaders: extraHeaders,
	})
	if err != nil {
		log.Fatalf("create web: %v", err)
	}

	log.Printf("tungstrix web listening on %s -> gateway %s", listen, gateway)
	if err := http.ListenAndServe(listen, handler); err != nil {
		log.Fatal(err)
	}
}

func buildDevHeaders() http.Header {
	headers := make(http.Header)
	if token := os.Getenv("DEV_BEARER_TOKEN"); token != "" {
		headers.Set("Authorization", "Bearer "+token)
		log.Printf("WARNING: DEV_BEARER_TOKEN is set; injecting Authorization header into all proxied requests (local dev only)")
	}
	if userID := os.Getenv("DEV_USER_ID"); userID != "" {
		headers.Set("X-Goog-Authenticated-User-Id", userID)
		log.Printf("WARNING: DEV_USER_ID=%q is set; injecting IAP identity header into all proxied requests (local dev only)", userID)
	}
	if email := os.Getenv("DEV_USER_EMAIL"); email != "" {
		headers.Set("X-Goog-Authenticated-User-Email", email)
	}
	if len(headers) == 0 {
		return nil
	}
	return headers
}

func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("environment variable %s is required", k)
	}
	return v
}

func envOrDefault(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

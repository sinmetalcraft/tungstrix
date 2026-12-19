// Command gateway is an authenticating reverse proxy that fronts an ADK for Go
// REST server. It verifies the caller via the configured authenticator and
// rewrites the upstream request so the ADK runtime receives the verified
// userId, available to tools through ctx.Session().UserID().
//
// Configuration (environment variables):
//
//	ADK_UPSTREAM_URL  upstream ADK server, e.g. http://127.0.0.1:8000 (required)
//	LISTEN_ADDR       address to listen on (default ":8080")
//	AUTH_MODE         one of: static, header, google_idtoken (default "static")
//
//	# AUTH_MODE=static (development)
//	DEV_BEARER_TOKEN  static bearer token clients must present (required)
//	DEV_USER_ID       userId injected for that token (default "dev-user")
//	DEV_USER_EMAIL    optional email surfaced via X-Adk-User-Email
//
//	# AUTH_MODE=google_idtoken
//	OIDC_AUDIENCE     audience the gateway validates ID tokens against (required)
//
//	# AUTH_MODE=header (e.g. behind GCP IAP)
//	USER_ID_HEADER    header carrying the user id (default X-Goog-Authenticated-User-Id)
//	USER_EMAIL_HEADER header carrying the email   (default X-Goog-Authenticated-User-Email)
package main

import (
	"log"
	"net/http"
	"net/url"
	"os"

	"github.com/sinmetalcraft/tungstrix/gateway"
)

func main() {
	upstreamRaw := mustEnv("ADK_UPSTREAM_URL")
	listen := envOrDefault("LISTEN_ADDR", ":8080")

	upstream, err := url.Parse(upstreamRaw)
	if err != nil {
		log.Fatalf("parse ADK_UPSTREAM_URL: %v", err)
	}

	auth := buildAuthenticator(envOrDefault("AUTH_MODE", "static"))

	gw, err := gateway.New(gateway.Config{
		Upstream:      upstream,
		Authenticator: auth,
		PublicPaths:   []string{"/healthz"},
		ErrorLog:      log.Printf,
	})
	if err != nil {
		log.Fatalf("create gateway: %v", err)
	}

	log.Printf("adk-gateway listening on %s -> %s", listen, upstream)
	if err := http.ListenAndServe(listen, gw.Handler()); err != nil {
		log.Fatal(err)
	}
}

func buildAuthenticator(mode string) gateway.Authenticator {
	switch mode {
	case "static":
		token := mustEnv("DEV_BEARER_TOKEN")
		userID := envOrDefault("DEV_USER_ID", "dev-user")
		email := os.Getenv("DEV_USER_EMAIL")
		return gateway.NewStaticTokenAuthenticator(map[string]gateway.AuthenticatedUser{
			token: {UserID: userID, Email: email},
		})
	case "google_idtoken":
		return gateway.NewGoogleIDTokenAuthenticator(mustEnv("OIDC_AUDIENCE"))
	case "header":
		return gateway.NewHeaderAuthenticator(os.Getenv("USER_ID_HEADER"), os.Getenv("USER_EMAIL_HEADER"))
	default:
		log.Fatalf("unknown AUTH_MODE %q (want static, header, or google_idtoken)", mode)
		return nil
	}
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

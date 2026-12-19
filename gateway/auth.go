// Package gateway provides an authenticating reverse-proxy in front of an ADK for Go REST server.
package gateway

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ErrUnauthenticated is returned when an Authenticator rejects a request.
// Wrap it with fmt.Errorf("%w: ...") so the gateway responds with HTTP 401.
var ErrUnauthenticated = errors.New("unauthenticated")

// AuthenticatedUser represents a verified caller. UserID becomes the
// RunAgentRequest.UserId injected into the upstream ADK request body and is
// matched against the {user_id} path segment of the Sessions API. It is
// surfaced inside ADK tools through ctx.Session().UserID().
type AuthenticatedUser struct {
	UserID string
	Email  string
	Claims map[string]any
}

// Authenticator validates an incoming HTTP request and returns the caller's
// identity. Returning an error wrapping ErrUnauthenticated yields HTTP 401;
// any other error yields HTTP 500.
type Authenticator interface {
	Authenticate(r *http.Request) (*AuthenticatedUser, error)
}

// AuthenticatorFunc adapts a plain function into an Authenticator.
type AuthenticatorFunc func(r *http.Request) (*AuthenticatedUser, error)

// Authenticate implements Authenticator.
func (f AuthenticatorFunc) Authenticate(r *http.Request) (*AuthenticatedUser, error) {
	return f(r)
}

// StaticTokenAuthenticator validates a Bearer token against an in-memory map
// of token -> user. Intended for development, integration tests, and demos.
type StaticTokenAuthenticator struct {
	tokens map[string]AuthenticatedUser
}

// NewStaticTokenAuthenticator creates a StaticTokenAuthenticator from a copy
// of the supplied tokens map.
func NewStaticTokenAuthenticator(tokens map[string]AuthenticatedUser) *StaticTokenAuthenticator {
	cp := make(map[string]AuthenticatedUser, len(tokens))
	for k, v := range tokens {
		cp[k] = v
	}
	return &StaticTokenAuthenticator{tokens: cp}
}

// Authenticate implements Authenticator.
func (a *StaticTokenAuthenticator) Authenticate(r *http.Request) (*AuthenticatedUser, error) {
	token, err := bearerToken(r)
	if err != nil {
		return nil, err
	}
	user, ok := a.tokens[token]
	if !ok {
		return nil, fmt.Errorf("%w: unknown token", ErrUnauthenticated)
	}
	u := user
	return &u, nil
}

// HeaderAuthenticator trusts identity headers set by an upstream proxy such as
// Google Cloud IAP (X-Goog-Authenticated-User-Email) or a custom edge gateway.
// Use only behind a trusted proxy that strips client-provided headers.
type HeaderAuthenticator struct {
	UserIDHeader string
	EmailHeader  string
}

// NewHeaderAuthenticator returns a HeaderAuthenticator. Empty header names
// fall back to "X-Goog-Authenticated-User-Id" / "X-Goog-Authenticated-User-Email".
func NewHeaderAuthenticator(userIDHeader, emailHeader string) *HeaderAuthenticator {
	if userIDHeader == "" {
		userIDHeader = "X-Goog-Authenticated-User-Id"
	}
	if emailHeader == "" {
		emailHeader = "X-Goog-Authenticated-User-Email"
	}
	return &HeaderAuthenticator{UserIDHeader: userIDHeader, EmailHeader: emailHeader}
}

// Authenticate implements Authenticator.
func (a *HeaderAuthenticator) Authenticate(r *http.Request) (*AuthenticatedUser, error) {
	id := stripIdentityPrefix(r.Header.Get(a.UserIDHeader))
	email := stripIdentityPrefix(r.Header.Get(a.EmailHeader))
	if id == "" {
		id = email
	}
	if id == "" {
		return nil, fmt.Errorf("%w: identity headers missing", ErrUnauthenticated)
	}
	return &AuthenticatedUser{UserID: id, Email: email}, nil
}

// IAP prefixes header values with "accounts.google.com:" — strip it.
func stripIdentityPrefix(v string) string {
	if i := strings.LastIndex(v, ":"); i >= 0 {
		return v[i+1:]
	}
	return v
}

func bearerToken(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", fmt.Errorf("%w: missing Authorization header", ErrUnauthenticated)
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return "", fmt.Errorf("%w: Authorization header must use the Bearer scheme", ErrUnauthenticated)
	}
	token := strings.TrimSpace(strings.TrimPrefix(h, prefix))
	if token == "" {
		return "", fmt.Errorf("%w: empty bearer token", ErrUnauthenticated)
	}
	return token, nil
}

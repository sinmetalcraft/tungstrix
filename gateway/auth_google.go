package gateway

import (
	"fmt"
	"net/http"

	"google.golang.org/api/idtoken"
)

// GoogleIDTokenAuthenticator validates Google-issued OIDC ID tokens. Use this
// when the gateway is invoked via signed Cloud Run service-to-service calls,
// gcloud-issued identity tokens, or any caller that mints Google ID tokens for
// a fixed audience.
type GoogleIDTokenAuthenticator struct {
	audience string
}

// NewGoogleIDTokenAuthenticator validates ID tokens against the given audience
// (typically the gateway's own URL when fronting Cloud Run).
func NewGoogleIDTokenAuthenticator(audience string) *GoogleIDTokenAuthenticator {
	return &GoogleIDTokenAuthenticator{audience: audience}
}

// Authenticate implements Authenticator.
func (a *GoogleIDTokenAuthenticator) Authenticate(r *http.Request) (*AuthenticatedUser, error) {
	raw, err := bearerToken(r)
	if err != nil {
		return nil, err
	}
	payload, err := idtoken.Validate(r.Context(), raw, a.audience)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnauthenticated, err)
	}
	user := &AuthenticatedUser{
		UserID: payload.Subject,
		Claims: payload.Claims,
	}
	if email, ok := payload.Claims["email"].(string); ok {
		user.Email = email
		if user.UserID == "" {
			user.UserID = email
		}
	}
	return user, nil
}

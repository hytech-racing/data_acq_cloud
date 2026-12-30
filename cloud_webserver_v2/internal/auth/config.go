package auth

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultFrontendURL = "http://localhost:5173"
	DefaultSessionCookieName = "hytech_session"
	DefaultSessionTTL = 12 * time.Hour
	DefaultOIDCScopes = "openid profile email"
)

type AuthConfig struct {
	OIDCIssuerURL string
	OIDCClientID string
	OIDCClientSecret string
	OIDCRedirectURL string
	OIDCScopes []string
	FrontendURL string
	CookieName string
	CookieSecure bool
	SessionTTL time.Duration
}

func AuthConfigFromEnv() (AuthConfig, error) {
	issuerURL := strings.TrimSpace(os.Getenv("GT_OIDC_ISSUER_URL"))
	if issuerURL == "" {
		return AuthConfig{}, errors.New("could not get GT_OIDC_ISSUER_URL environment variable")
	}

	clientID := strings.TrimSpace(os.Getenv("GT_OIDC_CLIENT_ID"))
	if clientID == "" {
		return AuthConfig{}, errors.New("could not get GT_OIDC_CLIENT_ID environment variable")
	}

	redirectURL := strings.TrimSpace(os.Getenv("GT_OIDC_REDIRECT_URL"))
	if redirectURL == "" {
		return AuthConfig{}, errors.New("could not get GT_OIDC_REDIRECT_URL environment variable")
	}

	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = DefaultFrontendURL
	}

	cookieName := os.Getenv("SESSION_COOKIE_NAME")
	if cookieName == "" {
		cookieName = DefaultSessionCookieName
	}

	cookieSecure := !strings.EqualFold(os.Getenv("ENV"), "dev")

	sessionTTL := DefaultSessionTTL
	if raw := os.Getenv("SESSION_TTL_HOURS"); raw != "" {
		hours, err := strconv.Atoi(raw)
		if err != nil || hours <= 0 {
			return AuthConfig{}, errors.New("SESSION_TTL_HOURS environment variable must be a positive integer")
		}
		sessionTTL = time.Duration(hours) * time.Hour
	}

	return AuthConfig{
		OIDCIssuerURL:    issuerURL,
		OIDCClientID:     clientID,
		OIDCClientSecret: strings.TrimSpace(os.Getenv("GT_OIDC_CLIENT_SECRET")),
		OIDCRedirectURL:  redirectURL,
		OIDCScopes:       parseScopes(os.Getenv("GT_OIDC_SCOPES")),
		FrontendURL:      frontendURL,
		CookieName:       cookieName,
		CookieSecure:     cookieSecure,
		SessionTTL:       sessionTTL,
	}, nil
}

// parseScopes accepts space or comma separated scopes and guarantees that "openid" is
// requested, since without it the provider does not issue an id token.
func parseScopes(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		raw = DefaultOIDCScopes
	}
	scopes := strings.Fields(raw)
	if !slices.Contains(scopes, "openid") {
		scopes = append([]string{"openid"}, scopes...)
	}
	return scopes
}

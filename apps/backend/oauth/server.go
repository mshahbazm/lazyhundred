// Package oauth is the OAuth 2.1 authorization server AI apps (Claude,
// ChatGPT, Codex, Cursor…) connect to the MCP through. What it does, in the
// order an app meets it:
//
//   - discovery: the well-known documents (Metadata, ResourceMetadata, JWKS);
//   - registration: anyone may register an app (Register), paced per address;
//   - authorize: code flow with PKCE S256 only, the person signs in and
//     presses Allow (ParseAuthorize, Allow) on the dashboard's host;
//   - token: the code for an access token (a JWT for the MCP only) and, with
//     offline_access, a refresh token (ExchangeCode, Refresh, Revoke);
//   - use: Agent checks a token and that its app is still allowed.
//
// The issuer is the API's address (API_URL): its token, registration,
// revocation and key endpoints are there, under /v1/oauth, beside the MCP.
// The authorize and consent pages are the dashboard's (APP_URL), where the
// person is signed in. Unused apps are swept hourly (SweepUnusedClients);
// Disconnect ends an app's access at once.
package oauth

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

const (
	// AccessTokenLifetime is how long an access token works.
	AccessTokenLifetime = time.Hour
	// RefreshTokenLifetime is how long a refresh token works (each refresh makes a new one).
	RefreshTokenLifetime = 30 * 24 * time.Hour
	// CodeLifetime is how long an authorization code waits to be exchanged.
	CodeLifetime = 10 * time.Minute
	// RegistrationsPerHour is how many apps one address may register an hour.
	// High: Claude and ChatGPT register from shared addresses.
	RegistrationsPerHour = 200
)

// Scopes are what an app may ask for. Access is the same for all of them:
// the MCP and the routes its tools call (AgentScope).
var Scopes = []string{"openid", "profile", "email", "offline_access"}

// Server holds the addresses the server names itself by and its keys. One per
// process, built in services.New.
type Server struct {
	// Issuer is the API's public address (API_URL), with no trailing slash:
	// the tokens' iss, and where the token endpoints and the MCP are.
	Issuer string
	// AppURL is the dashboard's address (APP_URL), where the person signs in
	// and answers the consent page.
	AppURL string
	// Resource is the MCP's address: every access token is for it alone.
	Resource string

	keys *keyRing
}

// New builds the server for the API at apiURL, with its pages at appURL.
func New(apiURL, appURL string) *Server {
	issuer := strings.TrimRight(apiURL, "/")
	return &Server{
		Issuer:   issuer,
		AppURL:   strings.TrimRight(appURL, "/"),
		Resource: issuer + "/v1/mcp",
		keys:     &keyRing{},
	}
}

// AuthorizePath is the authorize endpoint's path on the dashboard's host.
const AuthorizePath = "/oauth/authorize"

// ResourceMetadataURL is where the MCP's protected resource metadata is
// (RFC 9728), named in the MCP's 401 so an app can start signing in.
func (s *Server) ResourceMetadataURL() string {
	return s.Issuer + "/.well-known/oauth-protected-resource/v1/mcp"
}

// Metadata is the authorization server metadata (RFC 8414), served at every
// well-known path apps look in. Every callback carries `iss`, but this
// doesn't say so: Codex CLI 0.143 to 0.146 loses it and then refuses to
// connect. No DPoP (refused at the token endpoint).
func (s *Server) Metadata() map[string]any {
	return map[string]any{
		"issuer":                                     s.Issuer,
		"authorization_endpoint":                     s.AppURL + AuthorizePath,
		"token_endpoint":                             s.Issuer + "/v1/oauth/token",
		"jwks_uri":                                   s.Issuer + "/v1/oauth/jwks",
		"registration_endpoint":                      s.Issuer + "/v1/oauth/register",
		"revocation_endpoint":                        s.Issuer + "/v1/oauth/revoke",
		"scopes_supported":                           Scopes,
		"response_types_supported":                   []string{"code"},
		"response_modes_supported":                   []string{"query"},
		"grant_types_supported":                      []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":      []string{"none", "client_secret_basic", "client_secret_post"},
		"revocation_endpoint_auth_methods_supported": []string{"none", "client_secret_basic", "client_secret_post"},
		"code_challenge_methods_supported":           []string{"S256"},
		"subject_types_supported":                    []string{"public"},
		"id_token_signing_alg_values_supported":      []string{"EdDSA"},
		"claims_supported":                           []string{"sub", "iss", "aud", "exp", "iat", "email", "email_verified", "name", "picture"},
	}
}

// ResourceMetadata is the MCP's protected resource metadata (RFC 9728).
func (s *Server) ResourceMetadata() map[string]any {
	return map[string]any{
		"resource":                 s.Resource,
		"authorization_servers":    []string{s.Issuer},
		"bearer_methods_supported": []string{"header"},
	}
}

// JWKS is the public key set apps verify our tokens with.
func (s *Server) JWKS(ctx context.Context) ([]json.RawMessage, error) {
	return s.keys.jwks(ctx)
}

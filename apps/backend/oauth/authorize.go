package oauth

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"uuid"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/pg"
)

// AuthorizeRequest is an app's authorize request, checked. Its query is
// carried to the consent page and back unchanged; each step checks it again,
// so nothing there needs to be signed.
type AuthorizeRequest struct {
	Client      *Client
	RedirectURI string
	// RedirectGiven says the app named its redirect (else its only one was
	// used): then the token request must name the same (RFC 6749 §4.1.3).
	RedirectGiven bool
	State         string
	Scopes        []string
	CodeChallenge string
	// Prompt is "none", "consent", "login" or "" (OIDC).
	Prompt string
	// Nonce is the app's OIDC nonce, put in the ID token unchanged.
	Nonce string
	// Query is the request as it came, for the consent page's links.
	Query url.Values
}

// ParseAuthorize checks an authorize request. A problem with the app or its
// redirect address can't be sent back to it (the address isn't trusted):
// those come back as *Error with redirect false and are shown to the person.
// Every other problem is sent to the app's redirect address (redirect true).
func (s *Server) ParseAuthorize(ctx context.Context, q url.Values) (req *AuthorizeRequest, redirect bool, err error) {
	client, err := FindClient(ctx, q.Get("client_id"))
	if err != nil {
		return nil, false, err
	}
	if client == nil {
		return nil, false, oauthError("invalid_client", "unknown client_id")
	}
	redirectURI := q.Get("redirect_uri")
	redirectGiven := redirectURI != ""
	if !redirectGiven && len(client.RedirectURIs) == 1 {
		redirectURI = client.RedirectURIs[0]
	}
	if !slices.Contains(client.RedirectURIs, redirectURI) {
		return nil, false, oauthError("invalid_redirect_uri", "redirect_uri is not one the app registered")
	}
	req = &AuthorizeRequest{Client: client, RedirectURI: redirectURI, RedirectGiven: redirectGiven, State: q.Get("state"), Prompt: q.Get("prompt"), Query: q}
	if q.Get("response_type") != "code" {
		return req, true, oauthError("unsupported_response_type", "response_type must be code")
	}
	if q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256" {
		return req, true, oauthError("invalid_request", "PKCE is required: code_challenge with code_challenge_method S256")
	}
	req.CodeChallenge = q.Get("code_challenge")
	req.Nonce = q.Get("nonce")
	// The MCP is the only resource; an app that leaves it out gets it anyway,
	// so no app ends up with a token the MCP can't read.
	for _, resource := range q["resource"] {
		if resource != "" && !sameResource(resource, s.Resource) {
			return req, true, oauthError("invalid_target", "the only resource is "+s.Resource)
		}
	}
	allowed := client.scopes()
	req.Scopes = allowed
	if scope := q.Get("scope"); scope != "" {
		req.Scopes = nil
		for _, sc := range strings.Fields(scope) {
			if !slices.Contains(allowed, sc) {
				return req, true, oauthError("invalid_scope", "scope "+sc+" is not available")
			}
			if !slices.Contains(req.Scopes, sc) {
				req.Scopes = append(req.Scopes, sc)
			}
		}
	}
	return req, false, nil
}

// sameResource compares resource addresses, ignoring a trailing slash.
func sameResource(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

// Answer is where to send the person back to the app: the redirect address
// with code or error, state and iss (RFC 9207).
func (s *Server) Answer(req *AuthorizeRequest, values url.Values) string {
	u, _ := url.Parse(req.RedirectURI)
	q := u.Query()
	for k, v := range values {
		q[k] = v
	}
	if req.State != "" {
		q.Set("state", req.State)
	}
	q.Set("iss", s.Issuer)
	u.RawQuery = q.Encode()
	return u.String()
}

// Refusal is the redirect for an error, to be sent to the app.
func (s *Server) Refusal(req *AuthorizeRequest, err *Error) string {
	return s.Answer(req, url.Values{"error": {err.Code}, "error_description": {err.Description}})
}

// These mark permissions disclosed on the consent page. They belong to
// this app's consent only, never to the OIDC scopes in a request or token.
const (
	profileWrite  = "applying_profile:write"
	resumeUpload  = "resumes:upload"
	resumePreview = "resumes:preview"
)

// HasConsent reports whether the person already allowed this app every scope
// the request asks for (then the consent page is skipped, unless the app asks
// for it with prompt=consent).
func HasConsent(ctx context.Context, userID uuid.UUID, client *Client, scopes []string) (bool, error) {
	consent, err := model.Query[models.OAuthConsent]().
		Where("user_id", "=", userID).Where("client_id", "=", client.ID).First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if !slices.Contains(consent.Scopes, profileWrite) || !slices.Contains(consent.Scopes, resumeUpload) || !slices.Contains(consent.Scopes, resumePreview) {
		return false, nil
	}
	for _, sc := range scopes {
		if !slices.Contains(consent.Scopes, sc) {
			return false, nil
		}
	}
	return true, nil
}

// Allow records the person's Allow for the app (once per person and app; a
// second Allow widens the scopes and leaves the row's created_at, which old
// tokens are measured against, alone) and marks the app as allowed, so the
// sweep keeps it.
func Allow(ctx context.Context, userID uuid.UUID, req *AuthorizeRequest) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, `
			insert into app.oauth_consents (user_id, client_id, scopes)
			values (?, ?, ?)
			on conflict (user_id, client_id) do update set
				scopes = (select array(select distinct unnest(app.oauth_consents.scopes || excluded.scopes))),
				updated_at = now()`,
			userID, req.Client.ID, pg.Strings(append(slices.Clone(req.Scopes), profileWrite, resumeUpload, resumePreview))); err != nil {
			return err
		}
		_, err := db.Exec(ctx, `update app.oauth_clients set allowed_at = now() where id = ? and allowed_at is null`, req.Client.ID)
		return err
	})
}

// pendingCode is what an authorization code stands for, kept in the cache
// under the code's hash until it is exchanged (once) or expires.
type pendingCode struct {
	ClientID      string    `json:"clientId"`
	UserID        string    `json:"userId"`
	RedirectURI   string    `json:"redirectUri"`
	RedirectGiven bool      `json:"redirectGiven"`
	CodeChallenge string    `json:"codeChallenge"`
	Scopes        []string  `json:"scopes"`
	AuthTime      time.Time `json:"authTime"`
	Nonce         string    `json:"nonce,omitempty"`
}

func codeKey(code string) string { return "oauth.code:" + HashToken(code) }

// IssueCode makes the authorization code the app exchanges for tokens.
func IssueCode(ctx context.Context, user *models.User, req *AuthorizeRequest) (string, error) {
	code := randomLetters(32)
	err := cache.Put(ctx, codeKey(code), pendingCode{
		ClientID:      req.Client.ClientID,
		UserID:        user.ID.String(),
		RedirectURI:   req.RedirectURI,
		RedirectGiven: req.RedirectGiven,
		CodeChallenge: req.CodeChallenge,
		Scopes:        req.Scopes,
		AuthTime:      time.Now(),
		Nonce:         req.Nonce,
	}, CodeLifetime)
	return code, err
}

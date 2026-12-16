package oauth

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// Agent is an AI app acting for a person through a valid access token.
type Agent struct {
	User             *models.User
	ClientID         string
	CanUpdateProfile bool
	CanUploadResume  bool
	CanPreviewResume bool
}

// lastUsedEvery is how often a consent's last_used_at is written, at most.
const lastUsedEvery = time.Hour

// Agent checks an access token and that its app is still allowed: the
// person's consent for the app must exist and be no newer than the token
// (iat), so Disconnect stops the app at once and connecting again never
// revives an old token. Nil (and no error) for any token that doesn't pass.
func (s *Server) Agent(ctx context.Context, token string) (*Agent, error) {
	now := time.Now()
	claims, err := s.VerifyAccessToken(ctx, token, now)
	if errors.Is(err, errBadToken) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return nil, nil
	}
	clientID, err := uuid.Parse(claims.ClientID)
	if err != nil {
		return nil, nil
	}
	c, err := model.Query[models.OAuthConsent]().Where("user_id", "=", userID).Where("client_id", "=", clientID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if !underConsent(c.CreatedAt, claims.IssuedAt) {
		return nil, nil
	}
	user, err := model.Find[models.User](ctx, userID)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if c.LastUsedAt == nil || now.Sub(*c.LastUsedAt) > lastUsedEvery {
		if _, err := db.Exec(ctx, `update app.oauth_consents set last_used_at = now() where id = ?`, c.ID); err != nil {
			return nil, err
		}
	}
	return &Agent{
		User: &user, ClientID: claims.ClientID,
		CanUpdateProfile: slices.Contains(c.Scopes, profileWrite),
		CanUploadResume:  slices.Contains(c.Scopes, resumeUpload),
		CanPreviewResume: slices.Contains(c.Scopes, resumePreview),
	}, nil
}

// underConsent reports whether something issued at `issued` (a token, a
// code) came under the consent made at createdAt, not under an earlier one
// that Disconnect deleted. Times in whole seconds (iat) are allowed the
// second they were rounded down from.
func underConsent(createdAt time.Time, issued time.Time) bool {
	return !issued.Add(time.Second).Before(createdAt)
}

// allowedSince reports whether the person allows the app now, under a
// consent no newer than `issued`.
func allowedSince(ctx context.Context, userID, clientID uuid.UUID, issued time.Time) (bool, error) {
	type consent struct {
		CreatedAt time.Time `db:"created_at"`
	}
	rows, err := db.Select[consent](ctx, `select created_at from app.oauth_consents where user_id = ? and client_id = ?`, userID, clientID)
	if err != nil || len(rows) == 0 {
		return false, err
	}
	return underConsent(rows[0].CreatedAt, issued), nil
}

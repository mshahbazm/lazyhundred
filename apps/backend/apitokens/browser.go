package apitokens

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
)

// Group the extensions paired with this dashboard session. The session ID
// itself is a secret. A different Chrome profile has its own session.
func browserPrefix(r *web.Request) string {
	return "extension:" + hash(r.Session().ID()) + ":"
}

// SignInExtension completes a provider sign-in on the dashboard host.
// Switching accounts invalidates the old browser session before pairing.
func SignInExtension(r *web.Request, user *models.User, id string) (string, error) {
	if models.CurrentUser(r) != nil {
		if err := Logout(r); err != nil {
			return "", err
		}
	}
	if err := auth.Login(r, user, false); err != nil {
		return "", err
	}
	return Issue(r, user, browserPrefix(r)+id)
}

// Logout ends both sides, including when the extension is asleep or disabled.
// A valid token must never recreate a session the person explicitly ended.
func Logout(r *web.Request) error {
	if user := models.CurrentUser(r); user != nil {
		if _, err := db.Exec(r, "delete from app.api_tokens where user_id = ? and name like ?", user.ID, browserPrefix(r)+"%"); err != nil {
			return err
		}
	}
	return auth.Logout(r)
}

// BrowserSession reconciles the two credentials sent by our extension.
// A signed-in dashboard wins a conflict. Only a live extension token can
// start a missing dashboard session, never an AI app's access token.
func BrowserSession(r *web.Request, id string, signOut bool) (*models.User, string, error) {
	webUser := models.CurrentUser(r)
	token := r.BearerToken()
	var row *models.APIToken
	if strings.HasPrefix(token, prefix) {
		var err error
		row, err = liveToken(r, token)
		if err != nil {
			return nil, "", err
		}
		if row != nil && row.Name != "extension" && !strings.HasPrefix(row.Name, "extension:") {
			row = nil
		}
	}
	if signOut {
		// A delayed sign-out must not close a different account.
		if row != nil && webUser != nil && row.UserID == webUser.ID {
			if err := Logout(r); err != nil {
				return nil, "", err
			}
		}
		return nil, "", Revoke(r)
	}
	if webUser == nil {
		if row == nil {
			return nil, "", nil
		}
		if err := auth.Login(r, row.User, false); err != nil {
			return nil, "", err
		}
		webUser = row.User
	}
	name := browserPrefix(r) + id
	if row != nil && row.UserID == webUser.ID {
		// Pair older installs too, and rebind after a cookie expires.
		if row.Name != name {
			if _, err := db.Exec(r, "update app.api_tokens set name = ? where id = ?", name, row.ID); err != nil {
				return nil, "", err
			}
		}
		return webUser, token, nil
	}
	if row != nil {
		if err := Revoke(r); err != nil {
			return nil, "", err
		}
	}
	// Reinstalling the extension loses its token. Retire that copy first.
	if _, err := db.Exec(r, "delete from app.api_tokens where user_id = ? and name = ?", webUser.ID, name); err != nil {
		return nil, "", err
	}
	token, err := Issue(r, webUser, name)
	return webUser, token, err
}

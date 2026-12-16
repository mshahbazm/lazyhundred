package signin

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/users"
)

// The ways to sign in: Google and LinkedIn, nothing else.
const (
	Google   social.Provider = social.Google
	LinkedIn social.Provider = "linkedin"
)

// Providers lists them, in the order the sign-in form shows them.
var Providers = []social.Provider{Google, LinkedIn}

// CallbackPath is where a provider sends the person back, on the dashboard's
// address (APP_URL): the one redirect URI each provider's console allows.
// Every sign-in begins and ends on that host.
func CallbackPath(provider social.Provider) string {
	return "/app/auth/" + string(provider) + "/callback"
}

// SocialUser is the account a sign-in with a provider belongs to: the one
// linked to that provider's account, else the one with its verified address
// (linked now, made on first sign-in). Nil when the provider vouches for no
// address, or when the account with that address is linked to a different
// account at the same provider: an address can change hands there (a
// recycled Workspace address), the provider's account id can't, so the new
// owner doesn't get the old account. An account first made through the other
// provider is the same person by their verified address: it signs in as is.
func SocialUser(ctx context.Context, profile *social.Profile) (*models.User, error) {
	if linked, err := linkedUser(ctx, profile); linked != nil || err != nil {
		return linked, err
	}

	email := profile.VerifiedEmail()
	if email == "" {
		return nil, nil
	}
	user, err := users.FindOrCreate(ctx, email, profile.Name, profile.Avatar)
	if err != nil {
		return nil, err
	}
	if user.Provider != nil {
		if *user.Provider != profile.Provider {
			return user, nil // first linked through the other provider; same verified address
		}
		return nil, nil // linked to another account at this provider (the lookup above missed it)
	}
	res, err := db.Exec(ctx, `
		update app.users set provider = ?, provider_id = ?, updated_at = now()
		where id = ? and provider is null`, string(profile.Provider), profile.ID, user.ID)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return nil, err
	} else if n == 0 {
		// Another sign-in linked it first (a double click): ours only if that
		// was this same provider account.
		return linkedUser(ctx, profile)
	}
	return user, nil
}

var extensionHost = regexp.MustCompile(`^([a-p]{32})\.chromiumapp\.org$`)

// FirefoxRedirect matches only the exact identity.getRedirectURL() for a
// configured add-on. SHA-1 here reproduces Gecko's public hostname, not a secret.
func FirefoxRedirect(raw string, extensionIDs []string) string {
	for _, id := range extensionIDs {
		if strings.Contains(id, "@") && raw == fmt.Sprintf("https://%x.extensions.allizom.org/", sha1.Sum([]byte(id))) {
			return id
		}
	}
	return ""
}

// ExtensionRedirect returns the validated identity callback and the extension
// ID to pair with this dashboard session. Keep existing Chrome redirect paths.
func ExtensionRedirect(raw string, extensionIDs []string) (*url.URL, string) {
	if raw == "" || len(raw) > 200 {
		return nil, ""
	}
	target, err := url.Parse(raw)
	if err != nil || target.Scheme != "https" || target.User != nil || target.Port() != "" {
		return nil, ""
	}
	if id := FirefoxRedirect(raw, extensionIDs); id != "" {
		return target, id
	}
	match := extensionHost.FindStringSubmatch(target.Hostname())
	if match == nil || !slices.Contains(extensionIDs, match[1]) {
		return nil, ""
	}
	return target, match[1]
}

// linkedUser is the account linked to this provider account; nil when none is.
func linkedUser(ctx context.Context, profile *social.Profile) (*models.User, error) {
	linked, err := model.Query[models.User]().
		Where("provider", "=", string(profile.Provider)).
		Where("provider_id", "=", profile.ID).
		First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &linked, nil
}

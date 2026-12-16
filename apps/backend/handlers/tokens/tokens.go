// Package tokens signs the extension out (DELETE /v1/auth/token). It signs
// in through Google or LinkedIn (handlers/providers), which ends with a
// bearer token the extension sends as `Authorization: Bearer`.
package tokens

import (
	"go.laravel.com/web"

	"app/api"
	"app/apitokens"
)

// Destroy signs this token out.
func Destroy(r *web.Request) *web.Response {
	if err := apitokens.Revoke(r); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}

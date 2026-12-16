// Package consents is /v1/consents: the person's opt-ins (today only the talent pool).
package consents

import (
	"net/http"
	"slices"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/consents"
	"app/models"
)

// Index lists every grant, withdrawn ones too.
func Index(r *web.Request) *web.Response {
	list, err := consents.List(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(list)
}

// Grant is POST /v1/consents.
type Grant struct {
	Scope          string `json:"scope"`
	WordingVersion string `json:"wordingVersion"`
}

func (f *Grant) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Scope, rule.Required, rule.In(consents.Scopes...)),
		rule.Field(&f.WordingVersion, rule.Required, rule.Max(40)),
	)
}

// Store grants a scope: 201 for a new grant, 200 when that wording was in force already.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Grant]()
	if err != nil {
		return web.Fail(err)
	}
	consent, created, err := consents.Grant(r, models.CurrentUser(r).ID, form.Scope, form.WordingVersion)
	if err != nil {
		return web.Fail(err)
	}
	if created {
		return api.OK(consent).WithStatus(http.StatusCreated)
	}
	return api.OK(consent)
}

// Destroy withdraws the grant in force for {scope}.
func Destroy(r *web.Request) *web.Response {
	scope := r.PathValue("scope")
	if !slices.Contains(consents.Scopes, scope) {
		return web.Fail(api.Invalid("scope", "Unknown scope"))
	}
	consent, err := consents.Withdraw(r, models.CurrentUser(r).ID, scope)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(consent)
}

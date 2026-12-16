// Package adminroles makes a person an admin or takes it away: PUT
// /app/admin/users/{id}/role. Logged in the admin log.
package adminroles

import (
	"errors"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/admin"
	"app/api"
	"app/models"
)

// Form is the role to give.
type Form struct {
	Role models.Role `json:"role"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Role, rule.Required, rule.In(models.RoleUser, models.RoleAdmin)))
}

// Update sets the person's role.
func Update(r *web.Request) *web.Response {
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	actor := models.CurrentUser(r).ID
	err = admin.SetRole(r, &actor, id, form.Role)
	if errors.Is(err, admin.ErrOwnRole) {
		return web.Invalid("role", "VALIDATION_FAILED")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

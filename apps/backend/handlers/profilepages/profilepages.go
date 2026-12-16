// Package profilepages is /v1/profile/page: the owner's settings for their
// public profile page.
package profilepages

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/profilepages"
)

// Show answers the page settings; NOT_FOUND before there is a page.
func Show(r *web.Request) *web.Response {
	page, err := profilepages.Get(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(page)
}

// Settings is PUT /v1/profile/page. Fields left out keep their value; show
// replaces the whole map when sent.
type Settings struct {
	Handle    string                        `json:"handle"`
	Published validation.Sometimes[*bool]   `json:"published"`
	Show      map[string]bool               `json:"show"`
	Template  validation.Sometimes[*string] `json:"template"`
}

func (f *Settings) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Handle, rule.Required, rule.Between(3, 40),
			rule.Func(func(_ context.Context, field validation.Field) error {
				handle := strings.ToLower(field.String())
				if !profilepages.HandleShape.MatchString(handle) {
					return field.Fail("Use letters, numbers and single hyphens only.")
				}
				if profilepages.IsReserved(handle) {
					return field.Fail("That address is reserved.")
				}
				return nil
			})),
		rule.Field(&f.Show, rule.Func(func(_ context.Context, field validation.Field) error {
			for section := range f.Show {
				if !slices.Contains(profilepages.Sections, section) {
					return field.Fail("Unknown section: " + section)
				}
			}
			return nil
		})),
		rule.Field(&f.Template, rule.Between(1, 40)),
	)
}

// Update creates or updates the page.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Settings]()
	if err != nil {
		return web.Fail(err)
	}
	s := profilepages.Settings{Handle: strings.ToLower(form.Handle), Show: form.Show}
	if v, ok := form.Published.Get(); ok {
		s.Published = v
	}
	if v, ok := form.Template.Get(); ok {
		s.Template, s.SetTemplate = v, true
	}
	page, err := profilepages.Save(r, models.CurrentUser(r).ID, s)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(page)
}

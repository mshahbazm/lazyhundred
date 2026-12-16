// Package about explains the two things LazyHundred helps with, inside the dashboard.
package about

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	return inertia.Render("About", inertia.Props{})
}

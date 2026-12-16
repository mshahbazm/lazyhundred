package api

import (
	"net/http"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// ID reads a UUID route parameter ({id}, {jobId}…). Ids in URLs are UUIDs;
// anything else fails as VALIDATION_FAILED naming the parameter, as a bad
// body field does. Routes read ids here rather than constrain them with
// routing.UUID: a constraint makes a bad id NOT_FOUND (no route), and clients
// are told it was malformed.
func ID(r *web.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.UUID{}, &web.InputError{Fields: validation.Errors{{Field: name, Messages: []string{"must be a UUID"}}}}
	}
	return id, nil
}

// Invalid is a VALIDATION_FAILED naming the field at fault, as a failed
// r.Validate is: clients show the problem next to that field.
func Invalid(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}

// PageID reads a UUID route parameter of a dashboard page or action: anything
// else is a 404, drawn as the dashboard's Error page like any unknown path.
// Dashboard routes read ids here rather than constrain them with
// routing.UUID: a route that doesn't match answers the framework's bare 404.
func PageID(r *web.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.UUID{}, &web.Error{Status: http.StatusNotFound}
	}
	return id, nil
}

package api

import (
	"errors"

	"go.laravel.com/rate"
	"go.laravel.com/web"
)

// FormFailure answers a dashboard form whose action failed with one of our
// codes: the code goes back under field (the page says it in the person's
// language, errorText); so does a daily cap's refusal (limits.Daily.Spend),
// as RATE_LIMITED. Anything else fails the request as usual.
func FormFailure(err error, field string) *web.Response {
	if coded, ok := errors.AsType[*Error](err); ok && coded.Code != Internal {
		return web.Invalid(field, string(coded.Code))
	}
	if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return web.Invalid(field, string(RateLimited))
	}
	return web.Fail(err)
}

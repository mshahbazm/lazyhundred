// Package api is the one response shape of the JSON API under /v1 (the
// extension, the MCP, the data API): `{ ok: true, data }`, a page
// `{ ok: true, data, nextCursor }`, or `{ ok: false, error: { code, message,
// fields? } }`. Clients translate the stable code; message is for developers.
// The same shape as packages/shared/src/api.ts.
package api

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/ai/generate"
)

// Prefix is where the JSON API lives (laravel.Routes.APIPrefix).
const Prefix = "/v1"

// MaxDocumentFields is how many object members and array items a JSON body
// may hold on routes that take whole documents (the profile, a captured form,
// a submission). The body size limit still applies.
const MaxDocumentFields = 100_000

// Code is a stable error code clients translate.
type Code string

// Every error code the API answers with. Add a specific one (here, with its
// status, and in packages/shared/src/api.ts) rather than reuse a vague one.
const (
	Unauthenticated    Code = "UNAUTHENTICATED"   // no valid session: sign in
	Forbidden          Code = "FORBIDDEN"         // signed in, but not allowed
	NotFound           Code = "NOT_FOUND"         // also someone else's row
	ValidationFailed   Code = "VALIDATION_FAILED" // see fields
	VersionConflict    Code = "VERSION_CONFLICT"
	HandleTaken        Code = "HANDLE_TAKEN"
	FileTooLarge       Code = "FILE_TOO_LARGE"
	FileTypeNotAllowed Code = "FILE_TYPE_NOT_ALLOWED"
	StorageUnavailable Code = "STORAGE_UNAVAILABLE"
	PlanLimit          Code = "PLAN_LIMIT"
	RateLimited        Code = "RATE_LIMITED"
	AIUnavailable      Code = "AI_UNAVAILABLE"
	AIFailed           Code = "AI_FAILED"
	NoWorkHistory      Code = "NO_WORK_HISTORY" // the profile has no work experience to judge a job fit by
	Internal           Code = "INTERNAL"        // our bug: logged
)

var statuses = map[Code]int{
	Unauthenticated:    http.StatusUnauthorized,
	Forbidden:          http.StatusForbidden,
	NotFound:           http.StatusNotFound,
	ValidationFailed:   http.StatusBadRequest,
	VersionConflict:    http.StatusConflict,
	HandleTaken:        http.StatusConflict,
	FileTooLarge:       http.StatusRequestEntityTooLarge,
	FileTypeNotAllowed: http.StatusUnsupportedMediaType,
	StorageUnavailable: http.StatusServiceUnavailable,
	PlanLimit:          http.StatusPaymentRequired,
	RateLimited:        http.StatusTooManyRequests,
	AIUnavailable:      http.StatusServiceUnavailable,
	AIFailed:           http.StatusBadGateway,
	NoWorkHistory:      http.StatusUnprocessableEntity,
	Internal:           http.StatusInternalServerError,
}

// Error is a failure with a code. Return it from a service or a handler
// (web.Fail(api.Fail(...))); the error handler renders the envelope.
type Error struct {
	Code    Code
	Message string
}

// Fail makes an *Error.
func Fail(code Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

func (e *Error) Error() string   { return e.Message }
func (e *Error) StatusCode() int { return statuses[e.Code] }

type envelope struct {
	OK    bool  `json:"ok"`
	Error *body `json:"error"`
}

type body struct {
	Code    Code              `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitzero"`
}

// OK answers `{ ok: true, data }`. Map rows to the response type first
// (never return a model: it leaks columns).
func OK(data any) *web.Response {
	return web.JSON(okEnvelope{OK: true, Data: data})
}

type okEnvelope struct {
	OK   bool `json:"ok"`
	Data any  `json:"data"`
}

// Page answers a page of a list that can grow: `{ ok: true, data, nextCursor }`,
// nextCursor nil on the last page. Pages use cursors, never offsets.
func Page[T any](items []T, nextCursor *string) *web.Response {
	return web.JSON(page(items, nextCursor))
}

type pageEnvelope[T any] struct {
	OK         bool    `json:"ok"`
	Data       []T     `json:"data"`
	NextCursor *string `json:"nextCursor"`
}

func page[T any](items []T, nextCursor *string) pageEnvelope[T] {
	if items == nil {
		items = []T{}
	}
	return pageEnvelope[T]{OK: true, Data: items, NextCursor: nextCursor}
}

// JobPage adds optional search metadata outside the list of accessible jobs.
// moreMatches: the person's profile matches shown ended on this page and
// more open on Pro.
func JobPage[T, P any](items []T, nextCursor *string, matches *int, moreMatches bool, early *P) *web.Response {
	return web.JSON(struct {
		pageEnvelope[T]
		ProfileMatches *int `json:"profileMatches,omitzero"`
		MoreMatches    bool `json:"moreMatches,omitzero"`
		EarlyAccess    *P   `json:"earlyAccess,omitzero"`
	}{page(items, nextCursor), matches, moreMatches, early})
}

// Render renders every error on a /v1 request as the envelope; nil for any
// other request (the dashboard's own error pages). Wired as web.Errors.Render.
func Render(r *web.Request, err error) *web.Response {
	if r.URL.Path != Prefix && !strings.HasPrefix(r.URL.Path, Prefix+"/") {
		return nil
	}
	out := body{Code: codeOf(r, err), Message: web.PublicMessage(r, err)}
	if input, ok := errors.AsType[*web.InputError](err); ok {
		out.Fields = map[string]string{}
		for field, messages := range input.Fields.All() {
			if len(messages) > 0 {
				out.Fields[field] = messages[0]
			}
		}
	}
	res := web.JSON(envelope{OK: false, Error: &out}).WithStatus(statuses[out.Code])
	if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		for name, values := range tooMany.Header() {
			res.WithHeader(name, values[0])
		}
	}
	return res
}

func codeOf(r *web.Request, err error) Code {
	if coded, ok := errors.AsType[*Error](err); ok {
		return coded.Code
	}
	if _, ok := errors.AsType[*web.InputError](err); ok {
		return ValidationFailed
	}
	// Our AI: not configured on this server, or no acceptable answer came back.
	switch {
	case errors.Is(err, generate.ErrUnavailable):
		return AIUnavailable
	case errors.Is(err, generate.ErrFailed):
		return AIFailed
	}
	// A plain error that names one of these codes as its message, with its
	// status (kept plain so a state that isn't a fault isn't reported).
	if plain, ok := errors.AsType[*web.Error](err); ok {
		if code := Code(plain.Message); statuses[code] == plain.Status && plain.Status != 0 {
			return code
		}
	}
	switch web.StatusOf(err) {
	case http.StatusUnauthorized:
		return Unauthenticated
	case http.StatusForbidden:
		return Forbidden
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return NotFound
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return ValidationFailed
	case http.StatusTooManyRequests:
		return RateLimited
	case http.StatusRequestEntityTooLarge:
		// Over the body limits: an upload is a file too large; anything
		// else is input the API doesn't take.
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			return FileTooLarge
		}
		return ValidationFailed
	}
	return Internal
}

package errs

import (
	"errors"
)

var (
	// ErrNilRequest is an internal sentinel returned when a nil request pointer is passed to BindValidate.
	// BindValidate attaches it as a cause on HTTP 500 ({"messages":["Internal Server Error"]}), logged at ERROR.
	ErrNilRequest = errors.New("nil request")

	// ErrUnauthorized maps via httpx.HTTPError to HTTP 401 with {"messages":["Unauthorized"]}.
	// Logged at INFO with no error field unless attached as a cause via WithCause.
	ErrUnauthorized = errors.New("unauthorized")

	// ErrForbidden maps via httpx.HTTPError to HTTP 403 with {"messages":["Forbidden"]}.
	// Logged at INFO with no error field unless attached as a cause via WithCause.
	ErrForbidden = errors.New("forbidden")

	// ErrNotFound maps via httpx.HTTPError to HTTP 404 with {"messages":["Not Found"]}.
	// Logged at INFO with no error field unless attached as a cause via WithCause.
	ErrNotFound = errors.New("not found")

	// ErrConflict maps via httpx.HTTPError to HTTP 409 with {"messages":["Conflict"]}.
	// Logged at INFO with no error field unless attached as a cause via WithCause.
	ErrConflict = errors.New("conflict")
)

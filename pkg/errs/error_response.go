package errs

import (
	"maps"
	"net/http"
	"slices"
	"strings"
)

// ErrorResponse represents both an HTTP JSON error payload and a Go error.
//
// Messages and Fields are serialized to the client response body.
// The optional underlying cause (set via WithCause) is never sent to clients;
// if specified, the request will be logged at ERROR level with the cause as the
// logged error, whereas leaving it nil logs the request at INFO level with no
// error field regardless of the HTTP status code.
type ErrorResponse struct {
	Messages []string            `json:"messages,omitempty"`
	Fields   map[string][]string `json:"fields,omitempty"`
	code     int
	// cause holds the optional underlying error. If specified, the request is
	// logged as an error with this cause; if nil, no error is logged.
	cause error
}

// NewError creates an ErrorResponse with the given HTTP status code and optional
// client-facing messages. When no messages are provided, it defaults to
// http.StatusText(code) if non-empty.
func NewError(code int, messages ...string) *ErrorResponse {
	return &ErrorResponse{
		Messages: defaultMessages(code, messages),
		code:     code,
	}
}

// NewValidationErrors creates an empty HTTP 400 ErrorResponse builder for
// accumulating validation errors via AddMessage and AddField.
func NewValidationErrors() *ErrorResponse {
	return &ErrorResponse{
		code: http.StatusBadRequest,
	}
}

// NewBadRequest creates an HTTP 400 ErrorResponse. Defaults to "Bad Request"
// when no messages are provided.
func NewBadRequest(messages ...string) *ErrorResponse {
	return NewError(http.StatusBadRequest, messages...)
}

// NewUnauthorized creates an HTTP 401 ErrorResponse. Defaults to "Unauthorized"
// when no messages are provided.
func NewUnauthorized(messages ...string) *ErrorResponse {
	return NewError(http.StatusUnauthorized, messages...)
}

// NewForbidden creates an HTTP 403 ErrorResponse. Defaults to "Forbidden" when
// no messages are provided.
func NewForbidden(messages ...string) *ErrorResponse {
	return NewError(http.StatusForbidden, messages...)
}

// NewNotFound creates an HTTP 404 ErrorResponse. Defaults to "Not Found" when
// no messages are provided.
func NewNotFound(messages ...string) *ErrorResponse {
	return NewError(http.StatusNotFound, messages...)
}

// NewConflict creates an HTTP 409 ErrorResponse. Defaults to "Conflict" when no
// messages are provided.
func NewConflict(messages ...string) *ErrorResponse {
	return NewError(http.StatusConflict, messages...)
}

// NewInternalServerError creates an HTTP 500 ErrorResponse with the default
// "Internal Server Error" client message.
func NewInternalServerError() *ErrorResponse {
	return NewError(http.StatusInternalServerError)
}

// WithCause attaches an underlying error to the response and returns e for
// chaining. If err is non-nil, the request will be logged as an error with this
// cause; if nil, no error is logged. The cause is never exposed in the HTTP
// response body.
func (e *ErrorResponse) WithCause(err error) *ErrorResponse {
	e.cause = err

	return e
}

// Cause returns the underlying error attached via WithCause, or nil if none was
// specified.
func (e *ErrorResponse) Cause() error {
	return e.cause
}

// AddMessage appends a general client-facing error message.
func (e *ErrorResponse) AddMessage(message string) {
	e.Messages = append(e.Messages, message)
}

// AddField appends a field-specific client-facing error message.
func (e *ErrorResponse) AddField(field, message string) {
	if e.Fields == nil {
		e.Fields = make(map[string][]string)
	}

	e.Fields[field] = append(e.Fields[field], message)
}

// Error implements the error interface by formatting client-facing messages and
// fields.
func (e *ErrorResponse) Error() string {
	parts := make([]string, 0, len(e.Messages)+len(e.Fields))
	parts = append(parts, e.Messages...)

	for _, field := range slices.Sorted(maps.Keys(e.Fields)) {
		parts = append(parts, field+":"+strings.Join(e.Fields[field], ","))
	}

	return strings.Join(parts, "; ")
}

// StatusCode returns the HTTP status code associated with this error response.
func (e *ErrorResponse) StatusCode() int {
	return e.code
}

// Unwrap returns the underlying cause so errors.Is, errors.As, and
// errors.AsType can inspect it.
func (e *ErrorResponse) Unwrap() error {
	return e.cause
}

// HasErrors reports whether any messages or field errors have been added.
func (e *ErrorResponse) HasErrors() bool {
	return len(e.Messages) > 0 || len(e.Fields) > 0
}

func defaultMessages(code int, messages []string) []string {
	if len(messages) > 0 {
		return messages
	}

	if text := http.StatusText(code); text != "" {
		return []string{text}
	}

	return nil
}

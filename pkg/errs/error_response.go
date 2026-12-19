package errs

import (
	"errors"
	"net/http"
)

type (
	ErrorResponse struct {
		Message string       `json:"message" example:"validation errors"`
		Errors  []FieldError `json:"errors,omitempty"`
		code    int
		err     error
	}

	FieldError struct {
		Field   string `json:"field" example:"title"`
		Message string `json:"message" example:"title is a required field"`
	}
)

func NewValidationErrors(causes ...error) *ErrorResponse {
	return &ErrorResponse{
		code:    http.StatusBadRequest,
		Message: "validation errors",
		err:     errors.Join(causes...),
	}
}

func (e *ErrorResponse) Add(field, message string) {
	e.Errors = append(e.Errors, FieldError{Field: field, Message: message})
}

func (e *ErrorResponse) Error() string {
	return e.Message
}

func (e *ErrorResponse) StatusCode() int {
	return e.code
}

func (e *ErrorResponse) Unwrap() error {
	return e.err
}

func (e *ErrorResponse) HasErrors() bool {
	return len(e.Errors) > 0
}

package models

// ErrorResponse represents a JSON error response body.
type ErrorResponse struct {
	Message string `json:"message" example:"validation error: title cannot be empty"`
}

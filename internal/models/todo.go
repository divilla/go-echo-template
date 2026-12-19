package models

import "time"

type (
	// Record for a row in the todo table.
	Todo struct {
		ID          int64     `json:"id" format:"int64" example:"1"`
		Title       string    `json:"title" example:"Buy milk"`
		Description string    `json:"description" example:"2 liters of oat milk"`
		Completed   bool      `json:"completed" example:"false"`
		CreatedAt   time.Time `json:"created_at" format:"date-time" example:"2026-01-15T10:30:00Z"`
		UpdatedAt   time.Time `json:"updated_at" format:"date-time" example:"2026-01-15T10:30:00Z"`
	}

	// TodoIDRequest identifies a todo by ID.
	TodoIDRequest struct {
		ID int64 `json:"id" validate:"required,gte=1" format:"int64" example:"1"`
	}

	// TodoCreateRequest holds payload fields for creating a todo.
	TodoCreateRequest struct {
		Title       string `json:"title" validate:"required" minLength:"1" example:"Buy milk"`
		Description string `json:"description" example:"2 liters of oat milk"`
		Completed   bool   `json:"completed" example:"false"`
	}

	// TodoUpdateRequest holds payload fields for updating a todo.
	TodoUpdateRequest struct {
		ID          int64  `json:"id" validate:"required,gte=1" format:"int64" example:"1"`
		Title       string `json:"title" validate:"required" minLength:"1" example:"Buy oat milk"`
		Description string `json:"description" example:"Unsweetened"`
		Completed   bool   `json:"completed" example:"true"`
	}
)

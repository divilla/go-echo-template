package models

import "time"

type (
	// Todo represents a row in the todo table.
	Todo struct {
		ID          int64     `json:"id"`
		Title       string    `json:"title"`
		Description string    `json:"description"`
		Completed   bool      `json:"completed"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
	}

	// TodoIDRequest identifies a todo by ID.
	TodoIDRequest struct {
		ID int64 `json:"id" validate:"gt=0"`
	}

	// TodoCreateRequest holds payload fields for creating a todo.
	TodoCreateRequest struct {
		Title       string `json:"title" validate:"required"`
		Description string `json:"description"`
		Completed   bool   `json:"completed"`
	}

	// TodoUpdateRequest holds payload fields for updating a todo.
	TodoUpdateRequest struct {
		ID          int64  `json:"id" validate:"gt=0"`
		Title       string `json:"title" validate:"required"`
		Description string `json:"description"`
		Completed   bool   `json:"completed"`
	}
)

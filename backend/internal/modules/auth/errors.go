package auth

import (
	"errors"
	"fmt"
)

var (
	// ErrValidation indicates invalid caller input.
	ErrValidation = errors.New("validation failed")
	// ErrEmailTaken indicates an existing account already uses the normalized email.
	ErrEmailTaken = errors.New("email already registered")
	// ErrInvalidCredentials indicates wrong email or password.
	ErrInvalidCredentials = errors.New("invalid email or password")
	// ErrUnauthorized indicates missing, expired, or invalid session credentials.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrNotFound indicates the target user or session does not exist.
	ErrNotFound = errors.New("not found")
)

// ValidationError describes a field-level validation failure.
type ValidationError struct {
	Field   string
	Message string
}

// ValidationErrors collects multiple field-level validation failures.
type ValidationErrors struct {
	Fields []ValidationError
}

func (e *ValidationErrors) Error() string {
	return fmt.Sprintf("%s (%d field error(s))", ErrValidation.Error(), len(e.Fields))
}

func (e *ValidationErrors) Unwrap() error {
	return ErrValidation
}

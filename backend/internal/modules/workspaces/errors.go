package workspaces

import (
	"errors"
	"fmt"
)

var (
	// ErrValidation indicates invalid workspace input.
	ErrValidation = errors.New("validation failed")
	// ErrSlugTaken indicates an existing workspace already uses the normalized slug.
	ErrSlugTaken = errors.New("workspace slug already taken")
	// ErrForbidden indicates the caller lacks membership or required role for the tenant.
	ErrForbidden = errors.New("forbidden")
	// ErrNotFound indicates the target workspace or membership does not exist.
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

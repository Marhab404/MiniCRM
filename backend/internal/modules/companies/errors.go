package companies

import (
	"errors"
	"fmt"
)

var (
	// ErrValidation indicates invalid company input or filter parameters.
	ErrValidation = errors.New("validation failed")
	// ErrNotFound indicates the target company does not exist in the active tenant.
	ErrNotFound = errors.New("company not found")
	// ErrForbidden indicates the actor lacks permission for the company operation.
	ErrForbidden = errors.New("forbidden")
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

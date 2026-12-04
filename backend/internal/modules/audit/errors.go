package audit

import (
	"errors"
	"fmt"
)

var (
	// ErrValidation indicates invalid filter or pagination parameters.
	ErrValidation = errors.New("validation failed")
	// ErrForbidden indicates the caller lacks permission to view tenant audit logs.
	ErrForbidden = errors.New("forbidden")
)

// ValidationError describes a field-level validation failure.
type ValidationError struct {
	Field   string
	Message string
}

// ValidationErrors collects one or more validation errors.
type ValidationErrors struct {
	Fields []ValidationError
}

func (e *ValidationErrors) Error() string {
	return fmt.Sprintf("%s (%d field error(s))", ErrValidation.Error(), len(e.Fields))
}

func (e *ValidationErrors) Unwrap() error {
	return ErrValidation
}

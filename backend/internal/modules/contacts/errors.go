package contacts

import (
	"errors"
	"fmt"
)

var (
	// ErrValidation indicates invalid contact input or filter parameters.
	ErrValidation = errors.New("validation failed")
	// ErrNotFound indicates the target contact does not exist in the active tenant.
	ErrNotFound = errors.New("contact not found")
	// ErrInvalidCompany indicates the selected companyId does not belong to the active tenant.
	ErrInvalidCompany = errors.New("invalid company for active workspace")
	// ErrForbidden indicates the actor lacks permission for the contact operation.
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

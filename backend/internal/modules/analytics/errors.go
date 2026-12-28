package analytics

import (
	"errors"
	"fmt"
	"strings"
)

// ErrForbidden is returned when a principal lacks permission to view analytics.
var ErrForbidden = errors.New("analytics access forbidden")

// ErrDemoTenantNotFound is returned when a requested synthetic demo tenant does not exist.
var ErrDemoTenantNotFound = errors.New("synthetic demo tenant not found")

// ValidationError represents a single field-level query validation failure.
type ValidationError struct {
	Field   string
	Message string
}

// ValidationErrors aggregates query validation failures.
type ValidationErrors struct {
	Fields []ValidationError
}

func (e *ValidationErrors) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, fmt.Sprintf("%s: %s", f.Field, f.Message))
	}
	return strings.Join(parts, "; ")
}

package memberships

import (
	"errors"
	"fmt"
)

var (
	// ErrValidation indicates invalid membership input.
	ErrValidation = errors.New("validation failed")
	// ErrNotFound indicates the target membership does not exist in the workspace.
	ErrNotFound = errors.New("membership not found")
	// ErrUserNotFound indicates no registered user matches the supplied email.
	ErrUserNotFound = errors.New("user not found")
	// ErrAlreadyMember indicates the target user is already a member of the workspace.
	ErrAlreadyMember = errors.New("user is already a workspace member")
	// ErrLastAdmin indicates the operation would leave the workspace with zero ADMIN members.
	ErrLastAdmin = errors.New("cannot remove or demote the last workspace admin")
	// ErrForbidden indicates the actor lacks permission for the membership operation.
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

package deals

import "errors"

var (
	ErrForbidden              = errors.New("forbidden")
	ErrNotFound               = errors.New("deal not found")
	ErrInvalidCompany         = errors.New("invalid company reference")
	ErrInvalidContact         = errors.New("invalid contact reference")
	ErrInvalidAssignee        = errors.New("invalid assignee reference")
	ErrDealClosed             = errors.New("deal is already closed")
	ErrInvalidStageTransition = errors.New("invalid stage transition")
)

// ValidationError describes a single invalid request field.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationErrors collects field-level validation failures.
type ValidationErrors struct {
	Fields []ValidationError
}

func (e *ValidationErrors) Error() string {
	return "validation failed"
}

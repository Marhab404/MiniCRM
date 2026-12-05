package contacts

import (
	"context"
	"net/mail"
	"strings"
)

const (
	maxFirstNameLength = 80
	maxLastNameLength  = 80
	maxEmailLength     = 254
	maxPhoneLength     = 40
	maxJobTitleLength  = 100
)

// Commands encapsulates tenant-scoped contact mutations.
type Commands struct {
	writes WritePort
}

// NewCommands constructs a Commands handler.
func NewCommands(writes WritePort) *Commands {
	return &Commands{writes: writes}
}

// CreateContact validates input and creates a contact scoped to tenantID.
func (c *Commands) CreateContact(ctx context.Context, tenantID, actorRole string, input ContactFields) (Contact, error) {
	if !canMutateContacts(actorRole) {
		return Contact{}, ErrForbidden
	}
	normalized, fields := validateAndNormalize(input)
	if len(fields) > 0 {
		return Contact{}, &ValidationErrors{Fields: fields}
	}
	return c.writes.CreateContact(ctx, tenantID, normalized)
}

// UpdateContact validates input and updates contactID strictly within tenantID.
func (c *Commands) UpdateContact(ctx context.Context, tenantID, contactID, actorRole string, input ContactFields) (Contact, error) {
	if !canMutateContacts(actorRole) {
		return Contact{}, ErrForbidden
	}
	if strings.TrimSpace(contactID) == "" {
		return Contact{}, ErrNotFound
	}
	normalized, fields := validateAndNormalize(input)
	if len(fields) > 0 {
		return Contact{}, &ValidationErrors{Fields: fields}
	}
	return c.writes.UpdateContact(ctx, tenantID, strings.TrimSpace(contactID), normalized)
}

// DeleteContact removes contactID strictly within tenantID.
func (c *Commands) DeleteContact(ctx context.Context, tenantID, contactID, actorRole string) error {
	if !canMutateContacts(actorRole) {
		return ErrForbidden
	}
	if strings.TrimSpace(contactID) == "" {
		return ErrNotFound
	}
	return c.writes.DeleteContact(ctx, tenantID, strings.TrimSpace(contactID))
}

func canMutateContacts(actorRole string) bool {
	return actorRole == "ADMIN" || actorRole == "MANAGER"
}

func validateAndNormalize(raw ContactFields) (ContactFields, []ValidationError) {
	out := ContactFields{
		CompanyID: strings.ToLower(strings.TrimSpace(raw.CompanyID)),
		FirstName: strings.TrimSpace(raw.FirstName),
		LastName:  strings.TrimSpace(raw.LastName),
		Email:     strings.ToLower(strings.TrimSpace(raw.Email)),
		Phone:     strings.TrimSpace(raw.Phone),
		JobTitle:  strings.TrimSpace(raw.JobTitle),
	}

	var errs []ValidationError
	if out.FirstName == "" {
		errs = append(errs, ValidationError{Field: "firstName", Message: "First name is required"})
	} else if len(out.FirstName) > maxFirstNameLength {
		errs = append(errs, ValidationError{Field: "firstName", Message: "First name must be at most 80 characters"})
	}

	if out.LastName == "" {
		errs = append(errs, ValidationError{Field: "lastName", Message: "Last name is required"})
	} else if len(out.LastName) > maxLastNameLength {
		errs = append(errs, ValidationError{Field: "lastName", Message: "Last name must be at most 80 characters"})
	}

	if out.Email != "" && (len(out.Email) > maxEmailLength || !isValidEmail(out.Email)) {
		errs = append(errs, ValidationError{Field: "email", Message: "Enter a valid email address"})
	}

	if len(out.Phone) > maxPhoneLength {
		errs = append(errs, ValidationError{Field: "phone", Message: "Phone must be at most 40 characters"})
	}

	if len(out.JobTitle) > maxJobTitleLength {
		errs = append(errs, ValidationError{Field: "jobTitle", Message: "Job title must be at most 100 characters"})
	}

	if out.CompanyID != "" && !isCanonicalUUID(out.CompanyID) {
		errs = append(errs, ValidationError{Field: "companyId", Message: "Company ID must be a valid UUID"})
	}

	return out, errs
}

func isValidEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	at := strings.IndexByte(email, '@')
	return at > 0 && strings.Contains(email[at+1:], ".")
}

func isCanonicalUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return false
			}
		}
	}
	return true
}

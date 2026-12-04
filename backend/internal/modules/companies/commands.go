package companies

import (
	"context"
	"net/mail"
	"net/url"
	"strings"
)

const (
	maxNameLength     = 120
	maxIndustryLength = 80
	maxWebsiteLength  = 255
	maxEmailLength    = 254
	maxPhoneLength    = 40
	maxAddressLength  = 300
)

// Commands encapsulates tenant-scoped company mutations.
type Commands struct {
	writes WritePort
}

// NewCommands constructs a Commands handler.
func NewCommands(writes WritePort) *Commands {
	return &Commands{writes: writes}
}

// CreateCompany validates input and creates a company scoped to tenantID.
func (c *Commands) CreateCompany(ctx context.Context, tenantID, actorRole string, input CompanyFields) (Company, error) {
	if !canMutateCompanies(actorRole) {
		return Company{}, ErrForbidden
	}
	normalized, fields := validateAndNormalize(input)
	if len(fields) > 0 {
		return Company{}, &ValidationErrors{Fields: fields}
	}
	return c.writes.CreateCompany(ctx, tenantID, normalized)
}

// UpdateCompany validates input and updates companyID strictly within tenantID.
func (c *Commands) UpdateCompany(ctx context.Context, tenantID, companyID, actorRole string, input CompanyFields) (Company, error) {
	if !canMutateCompanies(actorRole) {
		return Company{}, ErrForbidden
	}
	if strings.TrimSpace(companyID) == "" {
		return Company{}, ErrNotFound
	}
	normalized, fields := validateAndNormalize(input)
	if len(fields) > 0 {
		return Company{}, &ValidationErrors{Fields: fields}
	}
	return c.writes.UpdateCompany(ctx, tenantID, strings.TrimSpace(companyID), normalized)
}

// DeleteCompany removes companyID strictly within tenantID.
func (c *Commands) DeleteCompany(ctx context.Context, tenantID, companyID, actorRole string) error {
	if !canMutateCompanies(actorRole) {
		return ErrForbidden
	}
	if strings.TrimSpace(companyID) == "" {
		return ErrNotFound
	}
	return c.writes.DeleteCompany(ctx, tenantID, strings.TrimSpace(companyID))
}

func canMutateCompanies(actorRole string) bool {
	return actorRole == "ADMIN" || actorRole == "MANAGER"
}

func validateAndNormalize(raw CompanyFields) (CompanyFields, []ValidationError) {
	out := CompanyFields{
		Name:     strings.TrimSpace(raw.Name),
		Industry: strings.TrimSpace(raw.Industry),
		Website:  strings.TrimSpace(raw.Website),
		Email:    strings.ToLower(strings.TrimSpace(raw.Email)),
		Phone:    strings.TrimSpace(raw.Phone),
		Address:  strings.TrimSpace(raw.Address),
	}

	var errs []ValidationError
	if out.Name == "" {
		errs = append(errs, ValidationError{Field: "name", Message: "Company name is required"})
	} else if len(out.Name) > maxNameLength {
		errs = append(errs, ValidationError{Field: "name", Message: "Company name must be at most 120 characters"})
	}

	if len(out.Industry) > maxIndustryLength {
		errs = append(errs, ValidationError{Field: "industry", Message: "Industry must be at most 80 characters"})
	}

	if out.Website != "" {
		if len(out.Website) > maxWebsiteLength || !isValidHTTPURL(out.Website) {
			errs = append(errs, ValidationError{Field: "website", Message: "Website must be a valid http:// or https:// URL"})
		}
	}

	if out.Email != "" {
		if len(out.Email) > maxEmailLength || !isValidEmail(out.Email) {
			errs = append(errs, ValidationError{Field: "email", Message: "Enter a valid email address"})
		}
	}

	if len(out.Phone) > maxPhoneLength {
		errs = append(errs, ValidationError{Field: "phone", Message: "Phone must be at most 40 characters"})
	}

	if len(out.Address) > maxAddressLength {
		errs = append(errs, ValidationError{Field: "address", Message: "Address must be at most 300 characters"})
	}

	return out, errs
}

func isValidHTTPURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

func isValidEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	at := strings.IndexByte(email, '@')
	return at > 0 && strings.Contains(email[at+1:], ".")
}

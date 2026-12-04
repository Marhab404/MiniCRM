package memberships

import (
	"context"
	"net/mail"
	"strings"
)

const maxEmailLength = 254

// Commands encapsulates workspace membership mutations.
type Commands struct {
	writes WritePort
}

// NewCommands constructs a Commands handler.
func NewCommands(writes WritePort) *Commands {
	return &Commands{writes: writes}
}

// AddMember adds an existing registered user to tenantID with the specified role.
func (c *Commands) AddMember(ctx context.Context, tenantID string, actorRole Role, input AddMemberInput) (Member, error) {
	if actorRole != RoleAdmin {
		return Member{}, ErrForbidden
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))
	role := Role(strings.TrimSpace(string(input.Role)))

	var fields []ValidationError
	if !isValidEmail(email) {
		fields = append(fields, ValidationError{Field: "email", Message: "Enter a valid email address"})
	}
	if !IsValidRole(role) {
		fields = append(fields, ValidationError{Field: "role", Message: "Role must be ADMIN, MANAGER, or MEMBER"})
	}
	if len(fields) > 0 {
		return Member{}, &ValidationErrors{Fields: fields}
	}

	return c.writes.AddMemberByEmail(ctx, tenantID, email, role)
}

// UpdateMemberRole modifies targetUserID's role in tenantID, preserving at least one ADMIN.
func (c *Commands) UpdateMemberRole(
	ctx context.Context,
	tenantID string,
	targetUserID string,
	actorRole Role,
	input UpdateMemberRoleInput,
) (Member, error) {
	if actorRole != RoleAdmin {
		return Member{}, ErrForbidden
	}

	userID := strings.TrimSpace(targetUserID)
	if userID == "" {
		return Member{}, &ValidationErrors{
			Fields: []ValidationError{{Field: "userId", Message: "Member user ID is required"}},
		}
	}

	role := Role(strings.TrimSpace(string(input.Role)))
	if !IsValidRole(role) {
		return Member{}, &ValidationErrors{
			Fields: []ValidationError{{Field: "role", Message: "Role must be ADMIN, MANAGER, or MEMBER"}},
		}
	}

	return c.writes.UpdateMemberRole(ctx, tenantID, userID, role)
}

// RemoveMember removes targetUserID from tenantID, preserving at least one ADMIN.
func (c *Commands) RemoveMember(ctx context.Context, tenantID, targetUserID string, actorRole Role) error {
	if actorRole != RoleAdmin {
		return ErrForbidden
	}

	userID := strings.TrimSpace(targetUserID)
	if userID == "" {
		return &ValidationErrors{
			Fields: []ValidationError{{Field: "userId", Message: "Member user ID is required"}},
		}
	}

	return c.writes.RemoveMember(ctx, tenantID, userID)
}

func isValidEmail(email string) bool {
	if email == "" || len(email) > maxEmailLength {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	at := strings.IndexByte(email, '@')
	return at > 0 && strings.Contains(email[at+1:], ".")
}

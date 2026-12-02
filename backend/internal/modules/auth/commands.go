package auth

import (
	"context"
	"net/mail"
	"strings"
	"time"
)

const (
	minPasswordLength = 8
	maxPasswordLength = 128
	maxNameLength     = 100
)

// Commands encapsulates authentication and account state mutations.
type Commands struct {
	reads      ReadPort
	writes     WritePort
	hasher     PasswordHasher
	tokens     TokenGenerator
	sessionTTL time.Duration
}

// NewCommands constructs a Commands handler.
func NewCommands(
	reads ReadPort,
	writes WritePort,
	hasher PasswordHasher,
	tokens TokenGenerator,
	sessionTTL time.Duration,
) *Commands {
	return &Commands{
		reads:      reads,
		writes:     writes,
		hasher:     hasher,
		tokens:     tokens,
		sessionTTL: sessionTTL,
	}
}

// Register creates a new user account and issues a fresh session.
func (c *Commands) Register(ctx context.Context, input RegisterInput, now time.Time) (AuthResult, error) {
	name := strings.TrimSpace(input.Name)
	email := normalizeEmail(input.Email)

	var fields []ValidationError
	if name == "" {
		fields = append(fields, ValidationError{Field: "name", Message: "Name is required"})
	} else if len(name) > maxNameLength {
		fields = append(fields, ValidationError{Field: "name", Message: "Name must be at most 100 characters"})
	}
	if !isValidEmail(email) {
		fields = append(fields, ValidationError{Field: "email", Message: "A valid email address is required"})
	}
	if err := validatePassword("password", input.Password); err != nil {
		fields = append(fields, *err)
	}
	if len(fields) > 0 {
		return AuthResult{}, &ValidationErrors{Fields: fields}
	}

	passwordHash, err := c.hasher.Hash(input.Password)
	if err != nil {
		return AuthResult{}, err
	}
	rawToken, sessionID, err := c.tokens.Issue()
	if err != nil {
		return AuthResult{}, err
	}

	expiresAt := now.UTC().Add(c.sessionTTL)
	user, err := c.writes.CreateUserWithSession(ctx, name, email, passwordHash, sessionID, expiresAt)
	if err != nil {
		return AuthResult{}, err
	}

	return AuthResult{
		User:         user,
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// Login verifies credentials and issues a new session token to prevent session fixation.
func (c *Commands) Login(ctx context.Context, input LoginInput, currentSessionID string, now time.Time) (AuthResult, error) {
	email := normalizeEmail(input.Email)

	var fields []ValidationError
	if !isValidEmail(email) {
		fields = append(fields, ValidationError{Field: "email", Message: "A valid email address is required"})
	}
	if input.Password == "" {
		fields = append(fields, ValidationError{Field: "password", Message: "Password is required"})
	}
	if len(fields) > 0 {
		return AuthResult{}, &ValidationErrors{Fields: fields}
	}

	record, err := c.reads.GetUserByEmail(ctx, email)
	if err != nil {
		if err == ErrNotFound {
			return AuthResult{}, ErrInvalidCredentials
		}
		return AuthResult{}, err
	}

	if !c.hasher.Verify(input.Password, record.PasswordHash) {
		return AuthResult{}, ErrInvalidCredentials
	}

	if currentSessionID != "" {
		_ = c.writes.DeleteSession(ctx, currentSessionID)
	}

	rawToken, sessionID, err := c.tokens.Issue()
	if err != nil {
		return AuthResult{}, err
	}

	expiresAt := now.UTC().Add(c.sessionTTL)
	if err := c.writes.CreateSession(ctx, record.ID, sessionID, expiresAt); err != nil {
		return AuthResult{}, err
	}

	return AuthResult{
		User:         record.User,
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// Logout invalidates the given session ID.
func (c *Commands) Logout(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	return c.writes.DeleteSession(ctx, sessionID)
}

// UpdateProfile updates the authenticated user's profile fields.
func (c *Commands) UpdateProfile(ctx context.Context, userID string, input UpdateProfileInput) (User, error) {
	name := strings.TrimSpace(input.Name)
	var fields []ValidationError
	if name == "" {
		fields = append(fields, ValidationError{Field: "name", Message: "Name is required"})
	} else if len(name) > maxNameLength {
		fields = append(fields, ValidationError{Field: "name", Message: "Name must be at most 100 characters"})
	}
	if len(fields) > 0 {
		return User{}, &ValidationErrors{Fields: fields}
	}
	return c.writes.UpdateUserName(ctx, userID, name)
}

// ChangePassword verifies the current password, updates the hash, and rotates the session.
func (c *Commands) ChangePassword(
	ctx context.Context,
	userID string,
	currentSessionID string,
	input ChangePasswordInput,
	now time.Time,
) (AuthResult, error) {
	var fields []ValidationError
	if input.CurrentPassword == "" {
		fields = append(fields, ValidationError{Field: "currentPassword", Message: "Current password is required"})
	}
	if err := validatePassword("newPassword", input.NewPassword); err != nil {
		fields = append(fields, *err)
	}
	if input.CurrentPassword != "" && input.CurrentPassword == input.NewPassword {
		fields = append(fields, ValidationError{Field: "newPassword", Message: "New password must differ from current password"})
	}
	if len(fields) > 0 {
		return AuthResult{}, &ValidationErrors{Fields: fields}
	}

	record, err := c.reads.GetUserByID(ctx, userID)
	if err != nil {
		return AuthResult{}, err
	}

	if !c.hasher.Verify(input.CurrentPassword, record.PasswordHash) {
		return AuthResult{}, ErrInvalidCredentials
	}

	newHash, err := c.hasher.Hash(input.NewPassword)
	if err != nil {
		return AuthResult{}, err
	}

	rawToken, newSessionID, err := c.tokens.Issue()
	if err != nil {
		return AuthResult{}, err
	}

	expiresAt := now.UTC().Add(c.sessionTTL)
	if err := c.writes.UpdateUserPassword(ctx, userID, newHash, currentSessionID, newSessionID, expiresAt); err != nil {
		return AuthResult{}, err
	}
	_ = c.writes.DeleteOtherSessions(ctx, userID, newSessionID)

	return AuthResult{
		User:         record.User,
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

func normalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func isValidEmail(email string) bool {
	if email == "" || len(email) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(email, "@")
}

func validatePassword(field, password string) *ValidationError {
	if len(password) < minPasswordLength {
		return &ValidationError{
			Field:   field,
			Message: "Password must be at least 8 characters",
		}
	}
	if len(password) > maxPasswordLength {
		return &ValidationError{
			Field:   field,
			Message: "Password must be at most 128 characters",
		}
	}
	return nil
}

package auth

import "time"

// User is the public account read model.
type User struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// UserRecord holds user persistence data including password hash.
type UserRecord struct {
	User
	PasswordHash string
}

// Session represents an authenticated user session.
type Session struct {
	ID        string
	UserID    string
	ExpiresAt time.Time
}

// RegisterInput is the command input for user registration.
type RegisterInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginInput is the command input for user login.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// UpdateProfileInput is the command input for updating account profile fields.
type UpdateProfileInput struct {
	Name string `json:"name"`
}

// ChangePasswordInput is the command input for rotating a user's password.
type ChangePasswordInput struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// AuthResult carries the authenticated user and newly issued raw session token.
type AuthResult struct {
	User         User
	SessionToken string
	ExpiresAt    time.Time
}

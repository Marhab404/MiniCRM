package workspaces

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

const (
	maxNameLength = 100
	minSlugLength = 2
	maxSlugLength = 63
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Commands encapsulates multi-tenant workspace state mutations.
type Commands struct {
	reads  ReadPort
	writes WritePort
}

// NewCommands constructs a Commands handler.
func NewCommands(reads ReadPort, writes WritePort) *Commands {
	return &Commands{reads: reads, writes: writes}
}

// CreateWorkspace creates a tenant and assigns the creator RoleAdmin in one transaction.
func (c *Commands) CreateWorkspace(ctx context.Context, userID string, input CreateWorkspaceInput) (Workspace, error) {
	name, slug, fields := validateWorkspaceFields(input.Name, input.Slug)
	if len(fields) > 0 {
		return Workspace{}, &ValidationErrors{Fields: fields}
	}
	return c.writes.CreateWorkspaceWithAdmin(ctx, userID, name, slug)
}

// SwitchWorkspace validates that userID belongs to input.TenantID and returns the workspace.
func (c *Commands) SwitchWorkspace(ctx context.Context, userID string, input SwitchWorkspaceInput) (Workspace, error) {
	tenantID := strings.TrimSpace(input.TenantID)
	if tenantID == "" {
		return Workspace{}, &ValidationErrors{
			Fields: []ValidationError{{Field: "tenantId", Message: "Workspace ID is required"}},
		}
	}

	ws, err := c.reads.GetUserWorkspace(ctx, userID, tenantID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Workspace{}, ErrForbidden
		}
		return Workspace{}, err
	}
	return ws, nil
}

// UpdateWorkspace updates tenant settings strictly when the caller holds RoleAdmin.
func (c *Commands) UpdateWorkspace(
	ctx context.Context,
	userID string,
	tenantID string,
	role Role,
	input UpdateWorkspaceInput,
) (Workspace, error) {
	if role != RoleAdmin {
		return Workspace{}, ErrForbidden
	}

	name, slug, fields := validateWorkspaceFields(input.Name, input.Slug)
	if len(fields) > 0 {
		return Workspace{}, &ValidationErrors{Fields: fields}
	}

	return c.writes.UpdateWorkspace(ctx, tenantID, userID, name, slug)
}

func validateWorkspaceFields(rawName, rawSlug string) (string, string, []ValidationError) {
	name := strings.TrimSpace(rawName)
	slug := strings.ToLower(strings.TrimSpace(rawSlug))

	var fields []ValidationError
	if name == "" {
		fields = append(fields, ValidationError{Field: "name", Message: "Workspace name is required"})
	} else if len(name) > maxNameLength {
		fields = append(fields, ValidationError{Field: "name", Message: "Workspace name must be at most 100 characters"})
	}

	if len(slug) < minSlugLength || len(slug) > maxSlugLength || !slugPattern.MatchString(slug) {
		fields = append(fields, ValidationError{
			Field:   "slug",
			Message: "Slug must be 2-63 lowercase letters, numbers, or hyphens",
		})
	}

	return name, slug, fields
}

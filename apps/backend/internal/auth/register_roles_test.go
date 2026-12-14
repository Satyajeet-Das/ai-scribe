package auth_test

import (
	"context"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"

	"github.com/Satyajeet-Das/ai-scribe/internal/auth"
	platformauth "github.com/Satyajeet-Das/ai-scribe/internal/platform/auth"
	jwtadapter "github.com/Satyajeet-Das/ai-scribe/internal/platform/auth/adapters/jwt"
)

func TestRegister_RefusesPrivilegedRoles(t *testing.T) {
	logger := zerolog.Nop()
	// No repositories: the refusal must come before anything is stored.
	svc := auth.NewService(nil, nil, nil, jwtadapter.Config{}, &logger)

	for _, role := range []platformauth.Role{platformauth.RoleAdmin, platformauth.RoleProctor} {
		_, err := svc.Register(context.Background(), auth.RegisterRequest{
			Email: "x@example.com", Password: "password123", FirstName: "A", LastName: "B", Role: role,
		})
		assert.ErrorIs(t, err, auth.ErrRoleNotSelfAssignable, role)
	}
}

package application

import (
	"context"
	"strings"
	"unicode/utf8"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type UserRepository interface {
	EnsureProjectUser(context.Context, string, domain.UserIdentity, string) (domain.ProjectUser, error)
	FindProjectUser(context.Context, string, domain.UserIdentity) (domain.ProjectUser, error)
	GetProjectUser(context.Context, string, string) (domain.ProjectUser, error)
	ListProjectUsers(context.Context, string) ([]domain.ProjectUser, error)
	SetProjectUserEnabled(context.Context, string, string, bool) (domain.ProjectUser, error)
}

type UserService struct {
	Repository UserRepository
}

// Observe is called only after the entry point verifies the external identity.
func (s *UserService) Observe(ctx context.Context, p domain.Principal, source, issuer, displayName string) (domain.Principal, error) {
	if s == nil || p.User == "" {
		return p, nil
	}
	if issuer == "" || p.App == "" || source != "api" && source != "feishu" {
		return p, domain.ErrInvalid
	}
	displayName = strings.TrimSpace(displayName)
	if len(displayName) > 160 {
		end := 160
		for !utf8.RuneStart(displayName[end]) {
			end--
		}
		displayName = displayName[:end]
	}
	identity := domain.UserIdentity{Source: source, Issuer: issuer, Subject: p.User, Application: p.App}
	user, err := s.Repository.EnsureProjectUser(ctx, p.Tenant, identity, displayName)
	if err != nil {
		return p, err
	}
	if !user.Enabled {
		return p, domain.ErrUserDisabled
	}
	p.ProjectUserID, p.UserIssuer = user.ID, issuer
	return p, nil
}

func (s *UserService) RequireEnabled(ctx context.Context, tenant, id string) error {
	if s == nil || id == "" {
		return nil
	}
	user, err := s.Repository.GetProjectUser(ctx, tenant, id)
	if err != nil {
		return err
	}
	if !user.Enabled {
		return domain.ErrUserDisabled
	}
	return nil
}

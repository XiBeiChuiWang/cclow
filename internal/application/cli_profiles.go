package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type CLIProfileLock interface {
	Ciphertext() []byte
	Replace(context.Context, []byte) error
	Close() error
}

type CLIProfileRepository interface {
	CLIProfileVersion(ctx context.Context, tenant, account string) (int64, error)
	PublishCLIProfile(context.Context, domain.Resource, string, []byte) error
	LockCLIProfile(ctx context.Context, tenant, account, profile string) (CLIProfileLock, error)
}

type ManagedCLICredentials interface {
	ProfileVersion(ctx context.Context, tenant, account string) (int64, error)
	Publish(context.Context, domain.Resource, string, []byte) error
	Open(context.Context, domain.Resource, string) (data []byte, closeCredential func([]byte) error, err error)
}

// EncryptedCLICredentials keeps provider credential material in the repository.
// A checkout holds the per-account database lock until a rotating token is saved.
type EncryptedCLICredentials struct {
	Repository CLIProfileRepository
	Secrets    *Secrets
}

func cliProfileAAD(resource domain.Resource, profile string) (string, error) {
	var account domain.Account
	if json.Unmarshal(resource.Data, &account) != nil || !account.Managed || account.Profile != profile ||
		account.Owner == "" || account.Provider == "" {
		return "", domain.ErrInvalid
	}
	identity, err := json.Marshal([]string{resource.ID, account.Owner, account.Provider, profile})
	return "cli-profile:" + string(identity), err
}

func (v EncryptedCLICredentials) ProfileVersion(ctx context.Context, tenant, account string) (int64, error) {
	return v.Repository.CLIProfileVersion(ctx, tenant, account)
}

func (v EncryptedCLICredentials) Publish(ctx context.Context, account domain.Resource, profile string, data []byte) error {
	aad, err := cliProfileAAD(account, profile)
	if err != nil {
		return err
	}
	ciphertext, err := v.Secrets.sealBytes(account.Tenant, aad, data)
	if err != nil {
		return err
	}
	return v.Repository.PublishCLIProfile(ctx, account, profile, ciphertext)
}

func (v EncryptedCLICredentials) Open(ctx context.Context, account domain.Resource, profile string) ([]byte, func([]byte) error, error) {
	aad, err := cliProfileAAD(account, profile)
	if err != nil {
		return nil, nil, err
	}
	locked, err := v.Repository.LockCLIProfile(ctx, account.Tenant, account.ID, profile)
	if err != nil {
		return nil, nil, err
	}
	plain, err := v.Secrets.openBytes(account.Tenant, aad, locked.Ciphertext())
	if err != nil {
		_ = locked.Close()
		return nil, nil, err
	}
	finish := func(next []byte) (err error) {
		defer clear(plain)
		defer clear(next)
		defer func() { err = errors.Join(err, locked.Close()) }()
		if len(next) == 0 || bytes.Equal(next, plain) {
			return nil
		}
		ciphertext, err := v.Secrets.sealBytes(account.Tenant, aad, next)
		if err != nil {
			return err
		}
		commit, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
		defer cancel()
		for i := 0; i < 3; i++ {
			err = locked.Replace(commit, ciphertext)
			if err == nil || errors.Is(err, domain.ErrConflict) || commit.Err() != nil {
				break
			}
		}
		if err != nil {
			return fmt.Errorf("save refreshed CLI credentials: %w", err)
		}
		return nil
	}
	return plain, finish, nil
}

func (v EncryptedCLICredentials) ReadCLIProfile(ctx context.Context, account domain.Resource, profile string) ([]byte, error) {
	repo, ok := v.Repository.(interface {
		CLIProfileCiphertext(context.Context, string, string, string) ([]byte, error)
	})
	if !ok {
		return nil, domain.ErrNotFound
	}
	aad, err := cliProfileAAD(account, profile)
	if err != nil {
		return nil, err
	}
	data, err := repo.CLIProfileCiphertext(ctx, account.Tenant, account.ID, profile)
	if err != nil {
		return nil, err
	}
	return v.Secrets.openBytes(account.Tenant, aad, data)
}

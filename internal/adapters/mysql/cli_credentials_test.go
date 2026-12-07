package mysql

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestManagedCLIProfileEncryptsCredentialsAndPersistsRefresh(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	secrets, err := application.NewSecrets(store, strings.Repeat("42", 32))
	check(t, err)
	vault := application.EncryptedCLICredentials{Repository: store, Secrets: secrets}
	profile := "cli-fixture"
	row := domain.Resource{Tenant: p.Tenant, Kind: "account", ID: "managed", Enabled: true,
		Data: storeJSON(t, domain.Account{Provider: "platform:gh", Owner: p.App + "/" + p.User, Managed: true, Profile: profile}),
	}
	const original, refreshed = "fixture-initial-token", "fixture-rotated-token"
	check(t, vault.Publish(ctx, row, profile, []byte(original)))
	row, err = store.GetResource(ctx, p.Tenant, "account", row.ID, 0)
	check(t, err)
	raw, err := store.LockCLIProfile(ctx, p.Tenant, row.ID, profile)
	check(t, err)
	if bytes.Contains(raw.Ciphertext(), []byte(original)) {
		t.Fatal("credential repository contained plaintext")
	}
	check(t, raw.Close())

	reassigned := row
	reassigned.Data = storeJSON(t, domain.Account{Provider: "platform:gh", Owner: p.App + "/other-user", Managed: true, Profile: profile})
	if _, finish, err := vault.Open(ctx, reassigned, profile); err == nil {
		_ = finish(nil)
		t.Fatal("a different account owner decrypted the credentials")
	}
	data, finish, err := vault.Open(ctx, row, profile)
	check(t, err)
	if string(data) != original {
		t.Fatal("credential restoration returned stale or corrupt data")
	}
	check(t, finish([]byte(refreshed)))
	data, finish, err = vault.Open(ctx, row, profile)
	check(t, err)
	if string(data) != refreshed {
		t.Fatal("checkout reopened the old credential")
	}
	check(t, finish(nil))
}

func TestCLICredentialLockExcludesConcurrentRefreshAndFencesReplacement(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	row := domain.Resource{Tenant: p.Tenant, Kind: "account", ID: "managed", Enabled: true}
	setProfile := func(id string) {
		row.Data = storeJSON(t, domain.Account{Provider: "platform:gh", Owner: p.App + "/" + p.User, Profile: id, Managed: true})
	}
	setProfile("old")
	check(t, store.PublishCLIProfile(ctx, row, "old", []byte("test-ciphertext")))
	first, err := store.LockCLIProfile(ctx, p.Tenant, row.ID, "old")
	check(t, err)
	defer first.Close()

	blocked, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	other, err := store.LockCLIProfile(blocked, p.Tenant, row.ID, "old")
	if other != nil || err == nil {
		t.Fatal("two callers acquired the same credential lock")
	}

	row.Version = 1
	setProfile("new")
	check(t, store.PublishCLIProfile(ctx, row, "new", []byte("new-ciphertext")))
	if err := first.Replace(ctx, []byte("stale-ciphertext")); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("old checkout wrote through a reauthorization: %v", err)
	}
	check(t, first.Close())
	second, err := store.LockCLIProfile(ctx, p.Tenant, row.ID, "new")
	check(t, err)
	if string(second.Ciphertext()) != "new-ciphertext" {
		t.Fatal("reauthorization was overwritten by an old checkout")
	}
	check(t, store.RetireResource(ctx, row.Tenant, row.Kind, row.ID, 2, "test-admin"))
	expect(t, second.Replace(ctx, []byte("retired-ciphertext")), domain.ErrConflict)
	check(t, second.Close())
	_, err = store.LockCLIProfile(ctx, p.Tenant, row.ID, "new")
	expect(t, err, domain.ErrNotFound)
	row.Version, err = store.CLIProfileVersion(ctx, p.Tenant, row.ID)
	check(t, err)
	setProfile("reauthorized")
	check(t, store.PublishCLIProfile(ctx, row, "reauthorized", []byte("reauthorized-ciphertext")))
	restored, err := store.GetResource(ctx, p.Tenant, row.Kind, row.ID, 0)
	check(t, err)
	if restored.Version != 4 || !restored.Enabled {
		t.Fatalf("retired account was not restored with a new revision: version=%d enabled=%t", restored.Version, restored.Enabled)
	}
}

func TestFailedCLICredentialPublicationRollsBackAccount(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	// The account JSON accepts this value, but the credential INSERT fails at
	// the profile_id column. The catalog revision must roll back with it.
	profile := strings.Repeat("x", 257)
	row := domain.Resource{Tenant: p.Tenant, Kind: "account", ID: "managed", Enabled: true,
		Data: storeJSON(t, domain.Account{Provider: "platform:gh", Owner: p.App + "/" + p.User, Profile: profile, Managed: true})}
	err := store.PublishCLIProfile(ctx, row, profile, []byte("ciphertext"))
	if err == nil || errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected the database to reject the credential insert, got %v", err)
	}
	_, err = store.GetResource(ctx, p.Tenant, "account", row.ID, 0)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("account appeared without credentials: %v", err)
	}
}

func TestRetiredCLIAccountRejectsConsentStartedBeforeRetirement(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	credential := func(profile, owner string) json.RawMessage {
		return storeJSON(t, domain.Account{Managed: true, Provider: "platform:gh", Profile: profile, Owner: owner})
	}
	owner := p.App + "/" + p.User
	row := domain.Resource{Tenant: p.Tenant, Kind: "account", ID: "managed", Enabled: true, Data: credential("old", owner)}
	absent, err := store.CLIProfileVersion(ctx, row.Tenant, row.ID)
	check(t, err)
	if absent != 0 {
		t.Fatalf("absent account had version %d", absent)
	}
	check(t, store.PublishCLIProfile(ctx, row, "old", []byte("initial")))
	row.Version, err = store.CLIProfileVersion(ctx, row.Tenant, row.ID)
	check(t, err)

	wrongOwner := row
	wrongOwner.Data = credential("wrong-owner", p.App+"/other-user")
	expect(t, store.PublishCLIProfile(ctx, wrongOwner, "wrong-owner", []byte("wrong")), domain.ErrConflict)

	check(t, store.RetireResource(ctx, row.Tenant, row.Kind, row.ID, row.Version, "admin"))
	row.Data = credential("during-retirement", owner)
	expect(t, store.PublishCLIProfile(ctx, row, "during-retirement", []byte("stale")), domain.ErrConflict)
	row.Version = absent
	expect(t, store.PublishCLIProfile(ctx, row, "during-retirement", []byte("stale-missing")), domain.ErrConflict)
	_, err = store.GetResource(ctx, row.Tenant, row.Kind, row.ID, 0)
	expect(t, err, domain.ErrNotFound)
	_, err = store.LockCLIProfile(ctx, row.Tenant, row.ID, "during-retirement")
	expect(t, err, domain.ErrNotFound)

	row.Version, err = store.CLIProfileVersion(ctx, row.Tenant, row.ID)
	check(t, err)
	if row.Version != 2 {
		t.Fatalf("retired revision missing: %d", row.Version)
	}
	row.Data = credential("new-consent", owner)
	check(t, store.PublishCLIProfile(ctx, row, "new-consent", []byte("fresh")))
}

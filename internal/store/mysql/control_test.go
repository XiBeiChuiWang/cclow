package mysql_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"testing"
)

func TestControlResourceCASReplayAndRestart(t *testing.T) {
	s, dsn := setup(t)
	p := principal("a")
	one, dup, e := s.MutateResource(ctx, p, core.ResourceMutation{Kind: "models", ID: "m", Body: json.RawMessage(`{"model":"one"}`), Key: "create"})
	if e != nil || dup || one.Version != 1 {
		t.Fatal(one, dup, e)
	}
	two, _, e := s.MutateResource(ctx, p, core.ResourceMutation{Kind: "models", ID: "m", Body: json.RawMessage(`{"model":"two"}`), ExpectedVersion: 1, Key: "update"})
	if e != nil || two.Version != 2 {
		t.Fatal(two, e)
	}
	replay, dup, e := s.MutateResource(ctx, p, core.ResourceMutation{Kind: "models", ID: "m", Body: json.RawMessage(`{"model":"two"}`), ExpectedVersion: 1, Key: "update"})
	if e != nil || !dup || replay.RevisionID != two.RevisionID {
		t.Fatal(replay, dup, e)
	}
	if _, _, e = s.MutateResource(ctx, p, core.ResourceMutation{Kind: "models", ID: "m", Body: json.RawMessage(`{}`), ExpectedVersion: 1, Key: "stale"}); core.AsError(e).HTTPStatus != 412 {
		t.Fatal(e)
	}
	other, e := s.GetResource(ctx, "b", "models", "m")
	if core.AsError(e).HTTPStatus != 404 {
		t.Fatal(other, e)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	got, e := reopened.GetResource(ctx, "a", "models", "m")
	if e != nil || got.RevisionID != two.RevisionID {
		t.Fatal(got, e)
	}
	history, e := reopened.ListResourceRevisions(ctx, "a", "models", "m")
	if e != nil || len(history) != 2 {
		t.Fatal(history, e)
	}
}

func TestPersistentCredentialRotationRevocationAndTenantStatus(t *testing.T) {
	s, _ := setup(t)
	p := principal("a")
	hash := sha256.Sum256([]byte("first"))
	k := core.AccessCredential{ID: "key-one", TenantID: "a", SubjectID: "stable-app", Purpose: core.PurposeAppRuntime, Digest: hash[:], Cipher: []byte("encrypted")}
	saved, _, e := s.IssueCredential(ctx, p, k, "issue", []byte("body-fingerprint"), "", 0)
	if e != nil {
		t.Fatal(e)
	}
	found, e := s.ResolveCredentialDigest(ctx, hash[:])
	if e != nil || found.SubjectID != "stable-app" {
		t.Fatal(found, e)
	}
	nextHash := sha256.Sum256([]byte("second"))
	k.ID = "key-two"
	k.Digest = nextHash[:]
	next, _, e := s.IssueCredential(ctx, p, k, "rotate", []byte("rotate-fingerprint"), saved.ID, 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ResolveCredentialDigest(ctx, hash[:]); e == nil {
		t.Fatal("old key still valid")
	}
	found, e = s.ResolveCredentialDigest(ctx, nextHash[:])
	if e != nil || found.SubjectID != saved.SubjectID {
		t.Fatal(found, e)
	}
	if _, e = s.RevokeCredential(ctx, "a", next.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ResolveCredentialDigest(ctx, nextHash[:]); e == nil {
		t.Fatal("revoked key accepted")
	}
	_, _, e = s.MutateResource(ctx, p, core.ResourceMutation{Kind: "tenant", ID: "a", Body: json.RawMessage(`{"enabled":false}`), Key: "disable"})
	if e != nil {
		t.Fatal(e)
	}
	if enabled, e := s.TenantEnabled(ctx, "a"); e != nil || enabled {
		t.Fatal(enabled, e)
	}
}

func TestManagedSecretRejectsCrossTenantPurposeAndRevocation(t *testing.T) {
	s, _ := setup(t)
	v, _ := secret.New(bytes.Repeat([]byte{42}, 32))
	cipher, e := v.Seal("a", "token", 1, "model", []byte("value-one"))
	if e != nil {
		t.Fatal(e)
	}
	_, _, e = s.MutateResource(ctx, principal("a"), core.ResourceMutation{Kind: "secrets", ID: "token", Body: json.RawMessage(`{"purpose":"model"}`), Private: cipher, Key: "secret"})
	if e != nil {
		t.Fatal(e)
	}
	r := secret.NewResolver(s, v, nil)
	value, e := r.ResolveSecret(ctx, "a", "model", "secret:token")
	if e != nil || value.Value != "value-one" {
		t.Fatal(value, e)
	}
	for _, scope := range [][2]string{{"b", "model"}, {"a", "cli"}} {
		if _, e = r.ResolveSecret(ctx, scope[0], scope[1], "secret:token"); e == nil {
			t.Fatal("scope accepted")
		}
	}
	_, _, e = s.MutateResource(ctx, principal("a"), core.ResourceMutation{Kind: "secrets", ID: "token", Body: json.RawMessage(`{"purpose":"model","disabled":true}`), ExpectedVersion: 1, Key: "revoke-secret"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.ResolveSecret(ctx, "a", "model", "secret:token"); e == nil {
		t.Fatal("revoked secret accepted")
	}
}

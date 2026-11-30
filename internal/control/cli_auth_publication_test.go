package control

import (
	"bytes"
	"encoding/base64"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIAuthPublicationRejectsCanceledOrExpiredJob(t *testing.T) {
	for _, kind := range []string{"canceled", "expired"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			s, e := storemysql.Open(ctx, testutil.MySQLDSN(t))
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			if e = s.Migrate(ctx); e != nil {
				t.Fatal(e)
			}
			t.Setenv("AUTH_PUBLICATION_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{32}, 32)))
			m, e := New(ctx, s, &config.Config{Database: config.Database{DSNEnv: "DB"}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}, MasterKeyEnv: "AUTH_PUBLICATION_MASTER", Environment: config.Environment{DataRoot: t.TempDir(), EnabledDrivers: []string{"local"}}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "base", Endpoint: "https://example.test", ModelID: "base", APIKeyEnv: "MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "base"}}}}})
			if e != nil {
				t.Fatal(e)
			}
			p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "admin"}
			_, e = m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "p", Kind: "cli_profile", LoginCommand: []string{"/bin/sh", "-c", "true"}, StatusCommand: []string{"/bin/sh", "-c", "true"}, LogoutCommand: []string{"/bin/sh", "-c", "true"}})
			if e != nil {
				t.Fatal(e)
			}
			c, e := m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: "p", Mode: "project"})
			if e != nil {
				t.Fatal(e)
			}
			job, _, e := m.CreateCLIAuthJob(ctx, p, c.ID, "login", "publication")
			if e != nil {
				t.Fatal(e)
			}
			ttl := time.Minute
			if kind == "expired" {
				ttl = time.Millisecond
			}
			claimed, e := s.ClaimManagementJob(ctx, "fixture", ttl)
			if e != nil || claimed == nil {
				t.Fatal(e)
			}
			if kind == "canceled" {
				if _, _, e = s.CancelManagementJob(ctx, p, job.ID, "cancel"); e != nil {
					t.Fatal(e)
				}
			} else {
				time.Sleep(10 * time.Millisecond)
			}
			_, e = m.runCLIAuthJob(ctx, *claimed, func(string) {})
			t.Logf("handler outcome: %v", e)
			got, _, readErr := s.GetCLIConnection(ctx, "a", c.ID)
			if e == nil || readErr != nil || got.Status == "active" {
				t.Fatalf("invalid job published active credentials: status=%s handler=%v read=%v", got.Status, e, readErr)
			}
		})
	}
}

func TestCLIAuthStructuredInstructionsAreLiveButArbitraryOutputWaits(t *testing.T) {
	profile := t.TempDir()
	var logs string
	input := &cliInput{profile: profile, log: func(s string) { logs += s }}
	_, _ = input.Write([]byte("early-private-token\nCCLOW_AUTH_INSTRUCTION {\"url\":\"https://example.test/authorize\",\"code\":\"SAFE\"}\n"))
	if strings.Contains(logs, "early-private-token") || !strings.Contains(logs, "https://example.test/authorize") {
		t.Fatal("unsafe live log or missing structured login instructions")
	}
	if e := os.WriteFile(filepath.Join(profile, "credentials.json"), []byte(`{"access_token":"early-private-token"}`), 0600); e != nil {
		t.Fatal(e)
	}
	input.close()
	if strings.Contains(logs, "early-private-token") || !strings.Contains(logs, "[REDACTED]") {
		t.Fatal("final output leaked before-write credential")
	}
}

func TestCLIAuthOversizedOutputDoesNotPersistPartialCredential(t *testing.T) {
	profile := t.TempDir()
	var logs string
	token := strings.Repeat("private-", 3000)
	input := &cliInput{profile: profile, log: func(s string) { logs += s }}
	_, _ = input.Write([]byte(token + "\n"))
	if e := os.WriteFile(filepath.Join(profile, "credentials.json"), []byte(`{"access_token":"`+token+`"}`), 0600); e != nil {
		t.Fatal(e)
	}
	input.close()
	if strings.Contains(logs, "private-") {
		t.Fatal("partial oversized credential persisted")
	}
}

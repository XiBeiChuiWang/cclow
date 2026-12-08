package feishu

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestContactNamesUseOnlyObservedFeishuIdentitiesForCurrentApp(t *testing.T) {
	ctx := context.Background()
	m := New(fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_current")}}, fixtureCredentials{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"fixture","expire":7200}`)
		case "/open-apis/contact/v3/users/batch":
			if r.Header.Get("Authorization") != "Bearer fixture" || r.URL.Query().Get("user_id_type") != "open_id" ||
				!slices.Equal(r.URL.Query()["user_ids"], []string{"ou_visible", "ou_private"}) {
				t.Errorf("unexpected contacts query: %s", r.URL.Query().Encode())
			}
			fmt.Fprint(w, `{"code":0,"data":{"items":[{"open_id":"ou_visible","name":"林乔","enterprise_email":"unused@example.com"},{"open_id":"ou_unrequested","name":"其他人"}]}}`)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	m.apiBase = server.URL
	user := func(source, issuer, subject, name string) domain.ProjectUser {
		return domain.ProjectUser{ID: subject, Tenant: "project", DisplayName: name,
			Identities: []domain.UserIdentity{{Source: source, Issuer: issuer, Subject: subject, Application: "feishu:bot"}}}
	}
	users := []domain.ProjectUser{
		user("feishu", "cli_current", "ou_visible", ""),
		user("feishu", "cli_current", "ou_private", ""),
		user("feishu", "cli_old", "ou_old", ""),
		user("api", "cli_current", "ou_app_user", ""),
		user("feishu", "cli_current", "ou_known", "授权姓名"),
	}
	namer, ok := any(m).(interface {
		EnrichProjectUserNames(context.Context, string, []domain.ProjectUser)
	})
	if !ok {
		t.Fatal("Feishu contact name enrichment is unavailable")
	}
	namer.EnrichProjectUserNames(ctx, "project", users)
	for i, want := range []string{"林乔", "", "", "", "授权姓名"} {
		if users[i].DisplayName != want {
			t.Fatalf("user %d name = %q, want %q", i, users[i].DisplayName, want)
		}
	}
}

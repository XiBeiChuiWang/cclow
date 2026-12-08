package mysql

import (
	"context"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func projectUserTenant(t *testing.T, store *Store) string {
	t.Helper()
	tenant := newID("user_test")
	_, err := store.PutResource(context.Background(), domain.Resource{Kind: "tenant", ID: tenant, Enabled: true}, 0)
	check(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, table := range []string{"project_user_identities", "project_users"} {
			if _, err := store.db.ExecContext(ctx, "DELETE FROM "+table+" WHERE tenant_id=?", tenant); err != nil {
				t.Error(err)
			}
		}
		for _, table := range []string{"resource_revisions", "resources"} {
			_, err := store.db.ExecContext(ctx, "DELETE FROM "+table+" WHERE tenant_id='' AND kind='tenant' AND id=?", tenant)
			check(t, err)
		}
	})
	return tenant
}

func TestProjectUserConcurrentRegistrationKeepsOneAccount(t *testing.T) {
	store, ctx := openTestStore(t)
	tenant := projectUserTenant(t, store)
	identity := domain.UserIdentity{Source: "feishu", Issuer: "cli_app", Subject: "ou_alice", Application: "bot-alias"}
	const registrations = 12
	type result struct {
		user domain.ProjectUser
		err  error
	}
	results := make(chan result, registrations)
	start := make(chan struct{})
	for range registrations {
		go func() {
			<-start
			user, err := store.EnsureProjectUser(ctx, tenant, identity, "Alice")
			results <- result{user, err}
		}()
	}
	close(start)
	var id string
	for range registrations {
		r := <-results
		check(t, r.err)
		if id == "" {
			id = r.user.ID
		}
		if id == "" || r.user.ID != id || !r.user.Enabled || r.user.Tenant != tenant ||
			r.user.DisplayName != "Alice" || r.user.CreatedAt.IsZero() || r.user.LastSeenAt.Before(r.user.CreatedAt) ||
			len(r.user.Identities) != 1 || r.user.Identities[0] != identity {
			t.Fatalf("wrong account for concurrent registration: %+v", r.user)
		}
	}
	users, err := store.ListProjectUsers(ctx, tenant)
	check(t, err)
	if len(users) != 1 || users[0].ID != id || len(users[0].Identities) != 1 || users[0].Identities[0] != identity {
		t.Fatalf("concurrent registration left duplicate accounts or links: %+v", users)
	}
}

func TestProjectUserIdentityUsesTenantSourceIssuerAndSubject(t *testing.T) {
	store, ctx := openTestStore(t)
	tenant := projectUserTenant(t, store)
	otherTenant := projectUserTenant(t, store)
	identity := domain.UserIdentity{Source: "feishu", Issuer: "cli_app", Subject: "ou_alice", Application: "bot-alias"}
	user, err := store.EnsureProjectUser(ctx, tenant, identity, "Alice")
	check(t, err)

	_, err = store.FindProjectUser(ctx, otherTenant, identity)
	expect(t, err, domain.ErrNotFound)
	_, err = store.GetProjectUser(ctx, otherTenant, user.ID)
	expect(t, err, domain.ErrNotFound)
	_, err = store.SetProjectUserEnabled(ctx, otherTenant, user.ID, false)
	expect(t, err, domain.ErrNotFound)
	otherUser, err := store.EnsureProjectUser(ctx, otherTenant, identity, "Alice")
	check(t, err)
	if otherUser.ID == user.ID {
		t.Fatal("projects shared an account ID")
	}

	for _, otherIdentity := range []domain.UserIdentity{
		{Source: "api", Issuer: "cli_app", Subject: "ou_alice", Application: "bot-alias"},
		{Source: "feishu", Issuer: "cli_other", Subject: "ou_alice", Application: "bot-alias"},
		{Source: "feishu", Issuer: "cli_app", Subject: "ou_Alice", Application: "bot-alias"},
	} {
		_, err = store.FindProjectUser(ctx, tenant, otherIdentity)
		expect(t, err, domain.ErrNotFound)
		other, err := store.EnsureProjectUser(ctx, tenant, otherIdentity, "Alice")
		check(t, err)
		if other.ID == user.ID {
			t.Fatalf("distinct identities shared an account: %+v", otherIdentity)
		}
	}

	identity.Application = "verified-new-bot-alias"
	repeat, err := store.EnsureProjectUser(ctx, tenant, identity, "Alice Renamed")
	check(t, err)
	if repeat.ID != user.ID || repeat.DisplayName != "Alice Renamed" ||
		len(repeat.Identities) != 1 || repeat.Identities[0] != identity || !repeat.CreatedAt.Equal(user.CreatedAt) {
		t.Fatalf("verified sign-in changed the account or lost the updated metadata: %+v", repeat)
	}
	identity.Application = ""
	got, err := store.FindProjectUser(ctx, tenant, identity)
	check(t, err)
	if got.ID != user.ID || len(got.Identities) != 1 || got.Identities[0].Application != "verified-new-bot-alias" {
		t.Fatalf("lookup used unverified application metadata: %+v", got)
	}

	_, err = store.SetProjectUserEnabled(ctx, tenant, user.ID, false)
	check(t, err)
	got, err = store.FindProjectUser(ctx, otherTenant, identity)
	check(t, err)
	if got.ID != otherUser.ID || !got.Enabled {
		t.Fatalf("disabling the account changed another project's user: %+v", got)
	}
}

func TestProjectUserDisabledRegistrationPreservesAccount(t *testing.T) {
	store, ctx := openTestStore(t)
	tenant := projectUserTenant(t, store)
	identity := domain.UserIdentity{Source: "feishu", Issuer: "cli_app", Subject: "ou_alice", Application: "bot-alias"}
	user, err := store.EnsureProjectUser(ctx, tenant, identity, "Alice")
	check(t, err)

	epochBefore, err := store.ConfigurationVersion(ctx)
	check(t, err)
	disabled, err := store.SetProjectUserEnabled(ctx, tenant, user.ID, false)
	check(t, err)
	if disabled.Enabled || disabled.ID != user.ID {
		t.Fatalf("account state did not change: %+v", disabled)
	}
	epochAfter, err := store.ConfigurationVersion(ctx)
	check(t, err)
	if epochAfter <= epochBefore {
		t.Fatal("disabling the account did not invalidate prior configuration")
	}

	identity.Application = "new-bot-alias"
	repeat, err := store.EnsureProjectUser(ctx, tenant, identity, "Changed")
	check(t, err)
	if repeat.ID != user.ID || repeat.Enabled || repeat.DisplayName != user.DisplayName ||
		len(repeat.Identities) != 1 || repeat.Identities[0].Application != "bot-alias" ||
		!repeat.LastSeenAt.Equal(user.LastSeenAt) {
		t.Fatalf("disabled registration modified the account: %+v", repeat)
	}
	enabled, err := store.SetProjectUserEnabled(ctx, tenant, user.ID, true)
	check(t, err)
	if !enabled.Enabled || enabled.ID != user.ID {
		t.Fatalf("account could not be re-enabled: %+v", enabled)
	}
	got, err := store.GetProjectUser(ctx, tenant, user.ID)
	check(t, err)
	if !got.Enabled || got.ID != user.ID {
		t.Fatalf("account state did not persist: %+v", got)
	}
}

func TestProjectUserDisablePausesOnlyTheirPersonalPlans(t *testing.T) {
	store, ctx := openTestStore(t)
	draft := scheduleFixture(t, store, ctx)
	draft.Cron = "0 0 * * *"
	tenant := draft.Tenant

	var personalPlans []domain.Schedule
	for _, subject := range []string{"ou_alice", "ou_bob"} {
		identity := domain.UserIdentity{Source: "feishu", Issuer: "cli_original", Subject: subject, Application: "feishu:bot"}
		user, err := store.EnsureProjectUser(ctx, tenant, identity, "")
		check(t, err)
		personal := draft
		personal.CreatedBy = "feishu:" + subject
		personal.CreatorUserID = user.ID
		personal.Personal = &domain.PersonalScheduleIdentity{
			UserID: user.ID, BindingID: "bot", AppID: identity.Issuer, OpenID: subject,
		}
		personal.Delivery = &domain.DeliveryTarget{
			BindingID: "bot", AppID: identity.Issuer, RecipientType: "open_id", RecipientID: subject,
		}
		plan, err := store.SaveSchedule(ctx, personal, "private-"+subject)
		check(t, err)
		personalPlans = append(personalPlans, plan)
	}
	owned, other := personalPlans[0], personalPlans[1]
	draft.CreatorUserID = owned.CreatorUserID
	shared, err := store.SaveSchedule(ctx, draft, "shared-by-alice")
	check(t, err)

	_, err = store.SetProjectUserEnabled(ctx, tenant, owned.CreatorUserID, false)
	check(t, err)
	_, err = store.SetProjectUserEnabled(ctx, tenant, owned.CreatorUserID, true)
	check(t, err)

	plans, err := store.ListSchedules(ctx, tenant)
	check(t, err)
	if len(plans) != 3 {
		t.Fatalf("expected three plans, got %+v", plans)
	}
	for _, plan := range plans {
		switch plan.ID {
		case owned.ID:
			if plan.Enabled || plan.NextFireAt != nil || plan.PauseReason != "user_disabled" || plan.Version != owned.Version+1 {
				t.Fatalf("owner's personal plan was not kept paused: %+v", plan)
			}
		case other.ID, shared.ID:
			if !plan.Enabled || plan.NextFireAt == nil || plan.PauseReason != "" {
				t.Fatalf("disabling the user changed a plan outside their personal scope: %+v", plan)
			}
		default:
			t.Fatalf("unexpected plan: %+v", plan)
		}
	}
}

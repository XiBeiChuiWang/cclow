package mysql

import (
	"encoding/json"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestFeishuBindingRegistersProjectCLIServiceAccount(t *testing.T) {
	store, ctx := openTestStore(t)
	plan := scheduleFixture(t, store, ctx)
	accounts, err := store.ListResources(ctx, plan.Tenant, "account")
	check(t, err)
	if len(accounts) != 1 {
		t.Fatalf("want one service account for the saved robot, got %d", len(accounts))
	}
	account := accounts[0]
	var fields map[string]any
	check(t, json.Unmarshal(account.Data, &fields))
	if !account.Enabled || fields["feishu_binding_id"] != "bot" || fields["provider"] != "platform:lark-cli" ||
		fields["secret_env"] != nil || fields["profile"] != nil {
		t.Fatalf("robot CLI account has incorrect metadata: %+v", fields)
	}
	_, err = store.GetResource(ctx, "another-project", "account", account.ID, 0)
	expect(t, err, domain.ErrNotFound)
	_, err = store.PutResource(ctx, account, account.Version)
	expect(t, err, domain.ErrConflict)
	expect(t, store.RetireResource(ctx, plan.Tenant, "account", account.ID, account.Version, "admin"), domain.ErrConflict)

	agent := configuredAgent(t, ctx, store, plan.Tenant, domain.Policy{})
	var agentConfig map[string]any
	check(t, json.Unmarshal(agent.Data, &agentConfig))
	agentConfig["cli"] = []any{map[string]any{"ref": map[string]string{"scope": "platform", "id": "lark-cli"},
		"mode": "personal", "background_account": account.ID}}
	agent.Data = storeJSON(t, agentConfig)
	agent, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	bot, err := store.GetResource(ctx, plan.Tenant, "feishu", "bot", 0)
	check(t, err)
	expect(t, store.RetireResource(ctx, plan.Tenant, bot.Kind, bot.ID, bot.Version, "admin"), domain.ErrConflict)
	bot.Enabled, bot.Name = false, "renamed"
	bot, err = store.PutResource(ctx, bot, bot.Version)
	check(t, err)
	updated, err := store.GetResource(ctx, plan.Tenant, "account", account.ID, 0)
	check(t, err)
	if updated.Enabled || updated.Version != bot.Version || updated.Name == account.Name {
		t.Fatalf("the account did not follow changes to the robot: %+v", updated)
	}
	delete(agentConfig, "cli")
	agent.Data = storeJSON(t, agentConfig)
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	check(t, store.RetireResource(ctx, plan.Tenant, bot.Kind, bot.ID, bot.Version, "admin"))
	_, err = store.GetResource(ctx, plan.Tenant, "account", account.ID, 0)
	expect(t, err, domain.ErrNotFound)
}

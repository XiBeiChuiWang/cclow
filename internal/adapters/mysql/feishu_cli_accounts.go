package mysql

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const feishuCLIAccountPrefix = "feishu-service-"

func feishuCLIAccountID(binding string) string {
	sum := sha256.Sum256([]byte(binding))
	return feishuCLIAccountPrefix + hex.EncodeToString(sum[:16])
}

func isFeishuCLIAccountID(tenant, kind, id string) bool {
	suffix, ok := strings.CutPrefix(id, feishuCLIAccountPrefix)
	if !ok || len(suffix) != 32 || tenant == "" || kind != "account" {
		return false
	}
	_, err := hex.DecodeString(suffix)
	return err == nil
}

// The account takes its lifecycle from the robot's current revision. Its view
// carries the binding ID and leaves all credential storage on that binding.
func feishuCLIAccount(bot domain.Resource) (domain.Resource, bool) {
	var cfg struct {
		AppID  string `json:"app_id"`
		Secret string `json:"secret_ref"`
	}
	if json.Unmarshal(bot.Data, &cfg) != nil || cfg.AppID == "" || cfg.Secret == "" {
		return domain.Resource{}, false
	}
	data, _ := json.Marshal(domain.Account{Provider: "platform:lark-cli", FeishuBindingID: bot.ID})
	name := bot.Name
	if name == "" {
		name = bot.ID
	}
	return domain.Resource{Tenant: bot.Tenant, Kind: "account", ID: feishuCLIAccountID(bot.ID),
		Name: name + " · 飞书应用账号", Version: bot.Version, Enabled: bot.Enabled, Data: data}, true
}

package config

import (
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"slices"
	"strings"
)

func (c *Config) validateChannels() error {
	reserved := c.deploymentReferences()
	for _, k := range c.AccessKeys {
		reserved[k.KeyEnv] = true
	}
	for _, t := range c.Tenants {
		for _, m := range t.Models {
			if !strings.HasPrefix(m.APIKeyEnv, "secret:") {
				reserved[m.APIKeyEnv] = true
			}
		}
	}
	validRef := func(v string) bool { return validSecretRef(v) && !reserved[v] }
	ingress := map[string]bool{}
	feishuTenants := map[string]string{}
	feishuModes := map[string]string{}
	for ti := range c.Tenants {
		t := &c.Tenants[ti]
		endpoints := map[string]bool{}
		for i := range t.WebhookEndpoints {
			e := &t.WebhookEndpoints[i]
			if !validID(e.ID) || endpoints[e.ID] || !extensionEndpoint(e.URL) || !validID(e.SigningKeyID) || !validRef(e.SigningKeyEnv) {
				return fmt.Errorf("invalid Webhook endpoint or signing reference")
			}
			endpoints[e.ID] = true
			if e.MaxAttempts == 0 {
				e.MaxAttempts = 6
			}
			if e.MaxAttempts < 1 || e.MaxAttempts > 20 {
				return fmt.Errorf("invalid delivery retry budget")
			}
		}
		for bi := range t.Bindings {
			b := &t.Bindings[bi]
			if b.Kind != "api" {
				if ingress[b.ID] {
					return fmt.Errorf("public ingress binding IDs must be globally unique")
				}
				ingress[b.ID] = true
			}
			for _, id := range b.AllowedOutputIDs {
				if !endpoints[id] {
					return fmt.Errorf("binding references unknown output endpoint")
				}
			}
			if b.DefaultOutputID != "" && !slices.Contains(b.AllowedOutputIDs, b.DefaultOutputID) {
				return fmt.Errorf("default output must be in the binding's allowed output set")
			}
			switch b.Kind {
			case "api":
				if b.Webhook != nil || b.Feishu != nil {
					return fmt.Errorf("API binding cannot contain channel credentials")
				}
			case "webhook":
				if b.Webhook == nil || len(b.Webhook.Keys) == 0 || len(b.Webhook.Keys) > 8 || b.Feishu != nil {
					return fmt.Errorf("Webhook ingress needs one to eight signing keys")
				}
				for id, ref := range b.Webhook.Keys {
					if !validID(id) || !validRef(ref) {
						return fmt.Errorf("invalid ingress signing key")
					}
				}
			case "feishu":
				f := b.Feishu
				if f == nil || b.Webhook != nil || f.AppID == "" || !validRef(f.AppSecretEnv) || (f.Mode != "websocket" && !validRef(f.VerificationTokenEnv)) || (f.Mode != "" && f.Mode != "webhook" && f.Mode != "websocket") || (f.VerificationTokenEnv != "" && !validRef(f.VerificationTokenEnv)) || (f.EncryptKeyEnv != "" && !validRef(f.EncryptKeyEnv)) || b.DefaultOutputID != "" {
					return fmt.Errorf("invalid Feishu binding credentials or default output")
				}
				if prior := feishuTenants[f.AppID]; prior != "" && prior != t.ID {
					return fmt.Errorf("Feishu app ID must belong to one AI tenant")
				}
				if previous, ok := feishuModes[f.AppID]; ok && (previous == "websocket" || f.Mode == "websocket") {
					return fmt.Errorf("WebSocket Feishu app must have one binding")
				}
				feishuModes[f.AppID] = f.Mode
				feishuTenants[f.AppID] = t.ID
				if f.APIBase == "" {
					f.APIBase = "https://open.feishu.cn"
				}
				f.APIBase = strings.TrimRight(f.APIBase, "/")
				if !extensionEndpoint(f.APIBase) {
					return fmt.Errorf("invalid Feishu API base")
				}
				if f.GroupPolicy == "" {
					f.GroupPolicy = "mentions"
				}
				if f.GroupPolicy != "mentions" && f.GroupPolicy != "all" {
					return fmt.Errorf("Feishu group policy must be mentions or all")
				}
				if f.GroupPolicy == "mentions" && f.BotOpenID == "" && f.Mode != "websocket" {
					return fmt.Errorf("mention-only group replies require bot_open_id")
				}
			default:
				return fmt.Errorf("unsupported binding kind")
			}
		}
	}
	return nil
}
func selectedOutputs(t Tenant, b Binding) []core.WebhookEndpoint {
	out := []core.WebhookEndpoint{}
	for _, e := range t.WebhookEndpoints {
		if slices.Contains(b.AllowedOutputIDs, e.ID) {
			out = append(out, e)
		}
	}
	return out
}

// LookupIngress does not infer scope from the request body.
func (c *Config) LookupIngress(id, kind string) (Tenant, Binding, error) {
	if c.Source != nil {
		live, e := c.Source()
		if e != nil {
			return Tenant{}, Binding{}, e
		}
		return live.LookupIngress(id, kind)
	}
	for _, t := range c.Tenants {
		if t.Enabled != nil && !*t.Enabled {
			continue
		}
		for _, b := range t.Bindings {
			if b.ID == id && b.Kind == kind && !b.Disabled {
				return t, b, nil
			}
		}
	}
	return Tenant{}, Binding{}, core.NotFound()
}
func (c *Config) DeliveryEnabled(tenant, binding, kind, endpoint string) bool {
	if c.Source != nil {
		live, e := c.Source()
		return e == nil && live.DeliveryEnabled(tenant, binding, kind, endpoint)
	}
	for _, t := range c.Tenants {
		if t.ID != tenant || t.Enabled != nil && !*t.Enabled {
			continue
		}
		for _, b := range t.Bindings {
			if b.ID != binding || b.Disabled {
				continue
			}
			if kind == "feishu" {
				return b.Kind == "feishu" && b.Feishu != nil
			}
			for _, e := range t.WebhookEndpoints {
				if e.ID == endpoint && !e.Disabled && slices.Contains(b.AllowedOutputIDs, endpoint) {
					return true
				}
			}
		}
	}
	return false
}

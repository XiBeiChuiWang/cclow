package feishu

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type contactBinding struct{ id, appID string }
type contactLookup struct {
	openID string
	index  int
}

// EnrichProjectUserNames fills missing display names for this response. Contact
// permissions and availability never affect registration or run authorization.
func (m *Manager) EnrichProjectUserNames(ctx context.Context, tenant string, users []domain.ProjectUser) {
	lookups := make(map[contactBinding][]contactLookup)
	for index, user := range users {
		if user.Tenant != tenant || user.DisplayName != "" {
			continue
		}
		for _, identity := range user.Identities {
			binding, ok := strings.CutPrefix(identity.Application, "feishu:")
			if identity.Source == "feishu" && ok && binding != "" && identity.Issuer != "" && strings.HasPrefix(identity.Subject, "ou_") &&
				validOpaque(identity.Subject, 180) {
				key := contactBinding{binding, identity.Issuer}
				lookups[key] = append(lookups[key], contactLookup{identity.Subject, index})
			}
		}
	}
	probe, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	for binding, candidates := range lookups {
		if probe.Err() != nil {
			return
		}
		bot, err := m.store.GetResource(probe, tenant, "feishu", binding.id, 0)
		if err != nil || !bot.Enabled {
			continue
		}
		cfg, err := decodeConfig(bot)
		if err != nil || cfg.AppID != binding.appID {
			continue
		}
		secret, err := m.secret(probe, tenant, cfg.Secret)
		if err != nil {
			continue
		}
		token, err := m.tenantToken(probe, cfg, secret)
		if err != nil {
			continue
		}
		for batch := range slices.Chunk(candidates, 50) {
			names, ok := m.contactNames(probe, token, batch)
			if !ok {
				break
			}
			for _, candidate := range batch {
				if users[candidate.index].DisplayName == "" {
					users[candidate.index].DisplayName = names[candidate.openID]
				}
			}
		}
	}
}

func (m *Manager) contactNames(ctx context.Context, token string, candidates []contactLookup) (map[string]string, bool) {
	query := url.Values{"user_id_type": {"open_id"}}
	for _, candidate := range candidates {
		query.Add("user_ids", candidate.openID)
	}
	resp, err := m.request(ctx, http.MethodGet, "/open-apis/contact/v3/users/batch?"+query.Encode(), token, nil)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	var result struct {
		Code *int `json:"code"`
		Data struct {
			Items []struct {
				OpenID string `json:"open_id"`
				Name   string `json:"name"`
			} `json:"items"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || result.Code == nil || *result.Code != 0 {
		return nil, false
	}
	names := make(map[string]string, len(result.Data.Items))
	for _, item := range result.Data.Items {
		name := strings.TrimSpace(item.Name)
		if name != "" && name != item.OpenID && len(name) <= 160 {
			names[item.OpenID] = name
		}
	}
	return names, true
}

package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"sort"
)

// Inventory is a read-only migration preflight. It deliberately excludes raw
// configuration, prompts, message text, identity owners, hashes and ciphertext.
type Inventory struct {
	Projects        []string                `json:"projects"`
	Credentials     []CredentialInventory   `json:"credentials"`
	Conversations   []ConversationInventory `json:"conversations"`
	Runs            []StateInventory        `json:"runs"`
	Deliveries      []StateInventory        `json:"deliveries"`
	Schedules       []ScheduleInventory     `json:"schedules"`
	UnfinishedTools []StateInventory        `json:"unfinished_authorized_tools"`
}
type CredentialInventory struct {
	TenantID          string `json:"tenant_id"`
	ID                string `json:"id"`
	Purpose           string `json:"purpose"`
	RequiresMigration bool   `json:"requires_migration"`
}
type ConversationInventory struct {
	TenantID   string `json:"tenant_id"`
	ID         string `json:"id"`
	AccessMode string `json:"access_mode"`
	Purpose    string `json:"purpose"`
}
type StateInventory struct {
	TenantID string `json:"tenant_id"`
	ID       string `json:"id"`
	Status   string `json:"status"`
}
type ScheduleInventory struct {
	TenantID          string `json:"tenant_id"`
	ID                string `json:"id"`
	Enabled           bool   `json:"enabled"`
	LegacyScope       bool   `json:"legacy_scope"`
	RequiresMigration bool   `json:"requires_migration"`
}

func (s *Store) MigrationInventory(ctx context.Context) (Inventory, error) {
	out := Inventory{Projects: []string{}, Credentials: []CredentialInventory{}, Conversations: []ConversationInventory{}, Runs: []StateInventory{}, Deliveries: []StateInventory{}, Schedules: []ScheduleInventory{}, UnfinishedTools: []StateInventory{}}
	projects := map[string]bool{}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	read := func(query string, visit func([]byte) error) error {
		rows, e := tx.QueryContext(ctx, query)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if e = rows.Scan(&raw); e != nil {
				return e
			}
			if e = visit(raw); e != nil {
				return e
			}
		}
		return rows.Err()
	}
	if e = read("SELECT data FROM control_resources WHERE kind='tenant' ORDER BY tenant_id", func(raw []byte) error {
		var r core.ControlResource
		if e := json.Unmarshal(raw, &r); e != nil {
			return e
		}
		projects[r.TenantID] = true
		return nil
	}); e != nil {
		return out, e
	}
	if e = read("SELECT data FROM access_credentials ORDER BY tenant_id,id", func(raw []byte) error {
		var k core.AccessCredential
		if e := json.Unmarshal(raw, &k); e != nil {
			return e
		}
		projects[k.TenantID] = true
		out.Credentials = append(out.Credentials, CredentialInventory{k.TenantID, k.ID, k.Purpose, k.Purpose != core.PurposeAppRuntime || k.AllowedBindingIDs != nil})
		return nil
	}); e != nil {
		return out, e
	}
	if e = read("SELECT data FROM conversations ORDER BY tenant_id,id", func(raw []byte) error {
		var c core.Conversation
		if e := json.Unmarshal(raw, &c); e != nil {
			return e
		}
		mode, purpose := c.Access.Mode, c.Purpose
		if mode == "" {
			mode = "legacy_unclassified"
		}
		if purpose == "" {
			purpose = "business"
		}
		projects[c.TenantID] = true
		out.Conversations = append(out.Conversations, ConversationInventory{c.TenantID, c.ID, mode, purpose})
		return nil
	}); e != nil {
		return out, e
	}
	for _, collection := range []struct {
		query  string
		target *[]StateInventory
	}{{"SELECT data FROM runs ORDER BY tenant_id,id", &out.Runs}, {"SELECT data FROM deliveries ORDER BY tenant_id,id", &out.Deliveries}} {
		if e = read(collection.query, func(raw []byte) error {
			var state StateInventory
			if e := json.Unmarshal(raw, &state); e != nil {
				return e
			}
			*collection.target = append(*collection.target, state)
			return nil
		}); e != nil {
			return out, e
		}
	}
	if e = read("SELECT data FROM schedules ORDER BY tenant_id,id", func(raw []byte) error {
		var v core.Schedule
		if e := json.Unmarshal(raw, &v); e != nil {
			return e
		}
		var legacy map[string]json.RawMessage
		json.Unmarshal(raw, &legacy)
		scope, hasScope := legacy["_scope"]
		out.Schedules = append(out.Schedules, ScheduleInventory{v.TenantID, v.ID, v.Enabled, hasScope && string(scope) != "null", v.MigrationRequired})
		return nil
	}); e != nil {
		return out, e
	}
	if e = read("SELECT data FROM tool_invocations ORDER BY tenant_id,id", func(raw []byte) error {
		var v core.ToolInvocation
		if e := json.Unmarshal(raw, &v); e != nil {
			return e
		}
		if v.StartAuthorized && v.State != "completed" {
			out.UnfinishedTools = append(out.UnfinishedTools, StateInventory{v.TenantID, v.ID, v.State})
		}
		return nil
	}); e != nil {
		return out, e
	}
	for id := range projects {
		out.Projects = append(out.Projects, id)
	}
	sort.Strings(out.Projects)
	return out, tx.Commit()
}

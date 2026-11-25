package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) PatchConversation(ctx context.Context, p core.Principal, id, expected, key string, patch core.ConversationPatch) (core.Conversation, bool, error) {
	var out core.Conversation
	replay := false
	hash, e := fingerprint(struct {
		Expected string
		Patch    core.ConversationPatch
	}{expected, patch})
	if e != nil {
		return out, false, e
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "patch-conversation:"+id, key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &out)
		}
		c, e := s.lockConversation(ctx, tx, p.TenantID, id)
		if e != nil {
			return e
		}
		if !p.Allows(c.value.AgentID, c.value.BindingID) {
			return core.NotFound()
		}
		if expected == "" {
			return core.Precondition(true)
		}
		digest := sha256.Sum256(jsonData(c.value))
		if expected != fmt.Sprintf("\"%x\"", digest) {
			return core.Precondition(false)
		}
		if patch.Title != nil {
			if len(*patch.Title) > 512 {
				return core.Invalid("INVALID_TITLE", "title exceeds 512 bytes")
			}
			c.value.Title = *patch.Title
		}
		if patch.Metadata != nil {
			if len(jsonData(*patch.Metadata)) > 16<<10 {
				return core.Invalid("METADATA_TOO_LARGE", "metadata exceeds 16 KiB")
			}
			c.value.Metadata = *patch.Metadata
		}
		if patch.Status != nil {
			if *patch.Status != "active" && *patch.Status != "archived" {
				return core.Invalid("INVALID_STATUS", "conversation status must be active or archived")
			}
			c.value.Status = *patch.Status
		}
		if e = s.appendEvent(ctx, tx, &c, "", "conversation.updated", map[string]any{"status": c.value.Status}); e != nil {
			return e
		}
		out = c.value
		return saveKey(ctx, tx, p, "patch-conversation:"+id, key, out)
	})
	return out, replay, e
}

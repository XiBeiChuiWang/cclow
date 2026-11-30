package mysql

import (
	"context"
	"database/sql"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

// ReserveAssistantTurn commits admission before any model or management call.
// A transport retry cannot start a second model loop with a different plan.
func (s *Store) ReserveAssistantTurn(ctx context.Context, p core.Principal, key string, hash []byte) error {
	if !p.IsAdmin() || p.TenantID != "" {
		return core.Forbidden()
	}
	const operation = "admin-assistant-turn"
	return s.transaction(ctx, func(tx *sql.Tx) error {
		previous, err := reserveScopedKey(ctx, tx, p, operation, key, hash)
		if err != nil {
			return err
		}
		if len(previous) != 0 {
			return core.Conflict("ASSISTANT_TURN_ALREADY_SUBMITTED", "这轮请求已经受理，请在后台查看已提交的任务或配置。")
		}
		return saveKey(ctx, tx, p, operation, key, struct{}{})
	})
}

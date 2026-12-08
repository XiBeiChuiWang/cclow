package mysql

import (
	"context"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/application"
)

func (s *Store) ListRunConversations(ctx context.Context, tenant string, filter application.RunConversationFilter) ([]application.RunConversation, error) {
	// The sequence counters identify the latest submission and the queue head
	// without grouping every run or parsing every saved tool result.
	query := `SELECT c.id,c.agent_id,c.application_id,c.queue_depth,
		COALESCE(head.id,latest.id),COALESCE(head.status,latest.status),
		CASE WHEN head.id IS NOT NULL THEN head.cancel_requested_at IS NOT NULL ELSE latest.cancel_requested_at IS NOT NULL END,
		latest.id,latest.kind,latest.status,latest.cancel_requested_at IS NOT NULL,latest.created_at,
		COALESCE(LEFT(JSON_UNQUOTE(JSON_EXTRACT(latest.payload,'$.Input.text')),180),''),
		COALESCE(JSON_UNQUOTE(JSON_EXTRACT(latest.payload,'$.Origin.chat_id')),'')
	FROM conversations c
	JOIN runs latest ON latest.tenant_id=c.tenant_id AND latest.conversation_id=c.id AND latest.queue_seq=c.last_run_seq
	LEFT JOIN runs head ON head.tenant_id=c.tenant_id AND head.id=c.head_run_id
	WHERE c.tenant_id=?`
	args := []any{tenant}
	if filter.ID != "" {
		query += " AND c.id=?"
		args = append(args, filter.ID)
	}
	if filter.Status != "" {
		query += " AND COALESCE(head.status,latest.status)=?"
		args = append(args, filter.Status)
	}
	query += " ORDER BY latest.created_at DESC, c.id DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize(filter.Limit), filter.Offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]application.RunConversation, 0)
	for rows.Next() {
		var row application.RunConversation
		var app, chat string
		err := rows.Scan(&row.ID, &row.AgentID, &app, &row.QueueDepth, &row.CurrentRunID, &row.Status, &row.CancelRequested,
			&row.Latest.ID, &row.Latest.Kind, &row.Latest.Status, &row.Latest.CancelRequested, &row.Latest.CreatedAt, &row.Latest.Preview, &chat)
		if err != nil {
			return nil, err
		}
		row.Type = runConversationType(app, chat, row.Latest.Kind)
		items = append(items, row)
	}
	return items, rows.Err()
}

func runConversationType(app, chat, kind string) string {
	switch {
	case strings.HasPrefix(app, "schedule:") || kind == "scheduled":
		return "scheduled"
	case strings.HasPrefix(app, "debug:"):
		return "debug"
	case strings.HasPrefix(app, "feishu:"):
		switch {
		case strings.HasPrefix(chat, "p2p:"):
			return "feishu_private"
		case strings.HasPrefix(chat, "group:") && strings.Contains(chat, ":thread:"):
			return "feishu_topic"
		case strings.HasPrefix(chat, "group:"):
			return "feishu_group"
		default:
			return "feishu"
		}
	default:
		return "api"
	}
}

func (s *Store) ListConversationRuns(ctx context.Context, tenant, conversation string, limit int, offset int64) ([]application.RunRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,status,cancel_requested_at IS NOT NULL,created_at,
		COALESCE(LEFT(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Input.text')),180),'')
	FROM runs WHERE tenant_id=? AND conversation_id=? ORDER BY queue_seq DESC LIMIT ? OFFSET ?`,
		tenant, conversation, pageSize(limit), offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]application.RunRecord, 0)
	for rows.Next() {
		var item application.RunRecord
		if err := rows.Scan(&item.ID, &item.Kind, &item.Status, &item.CancelRequested, &item.CreatedAt, &item.Preview); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

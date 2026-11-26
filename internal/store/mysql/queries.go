package mysql

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) GetConversation(ctx context.Context, tenant, id string) (core.Conversation, error) {
	c, e := scanConv(s.db.QueryRowContext(ctx, "SELECT data,next_seq FROM conversations WHERE tenant_id=? AND id=?", tenant, id))
	return c.value, e
}
func (s *Store) GetRun(ctx context.Context, tenant, id string) (core.Run, error) {
	r, e := scanRun(s.db.QueryRowContext(ctx, "SELECT data,config,admitted FROM runs WHERE tenant_id=? AND id=?", tenant, id))
	return r.value, e
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readMessages(ctx context.Context, q querier, tenant, conversation string, after int64, limit int, recent bool) ([]core.Message, error) {
	order := "ASC"
	if recent {
		order = "DESC"
	}
	rows, e := q.QueryContext(ctx, "SELECT data,reasoning_content FROM messages WHERE tenant_id=? AND conversation_id=? AND seq>? ORDER BY seq "+order+" LIMIT ?", tenant, conversation, after, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.Message{}
	for rows.Next() {
		var raw []byte
		var reason string
		if e = rows.Scan(&raw, &reason); e != nil {
			return nil, e
		}
		m, e := decodeMessage(raw, reason)
		if e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	if recent {
		slices.Reverse(out)
	}
	return out, rows.Err()
}
func (s *Store) Messages(ctx context.Context, tenant, conversation string, after int64, limit int) ([]core.Message, error) {
	if _, e := s.GetConversation(ctx, tenant, conversation); e != nil {
		return nil, e
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	return readMessages(ctx, s.db, tenant, conversation, after, limit, false)
}
func (s *Store) Events(ctx context.Context, tenant, conversation string, after int64, limit int) (core.EventPage, error) {
	out := core.EventPage{Items: []core.Event{}, NextAfterEventID: core.EventID(conversation, after)}
	c, e := s.GetConversation(ctx, tenant, conversation)
	if e != nil {
		return out, e
	}
	head, _ := strconv.ParseInt(c.Seq, 10, 64)
	if after < 0 || after > head {
		return out, core.Invalid("INVALID_EVENT_CURSOR", "event cursor is beyond conversation history")
	}
	if limit < 1 || limit > 1000 {
		limit = 100
	}
	rows, e := s.db.QueryContext(ctx, "SELECT seq,COALESCE(run_id,''),event_type,occurred_at,data FROM session_events WHERE tenant_id=? AND conversation_id=? AND seq>? ORDER BY seq LIMIT ?", tenant, conversation, after, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		v := core.Event{SchemaVersion: 1, TenantID: tenant, ConversationID: conversation}
		if e = rows.Scan(&seq, &v.RunID, &v.Type, &v.OccurredAt, &v.Data); e != nil {
			return out, e
		}
		v.Seq = fmt.Sprint(seq)
		v.ID = core.EventID(conversation, seq)
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.HasMore = true
		out.Items = out.Items[:limit]
	}
	if len(out.Items) > 0 {
		out.NextAfterEventID = out.Items[len(out.Items)-1].ID
	}
	return out, nil
}
func (s *Store) Snapshot(ctx context.Context, tenant, id string, limit int) (core.Snapshot, error) {
	out := core.Snapshot{Messages: []core.Message{}, PendingRuns: []core.Run{}}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	c, e := scanConv(tx.QueryRowContext(ctx, "SELECT data,next_seq FROM conversations WHERE tenant_id=? AND id=?", tenant, id))
	if e != nil {
		return out, e
	}
	out.Conversation = c.value
	out.UpToSeq = fmt.Sprint(c.seq)
	out.LastEventID = core.EventID(id, c.seq)
	out.Messages, e = readMessages(ctx, tx, tenant, id, 0, limit, true)
	if e != nil {
		return out, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT data FROM runs WHERE tenant_id=? AND conversation_id=? AND status IN ('queued','running','waiting_tool','canceling','needs_attention') ORDER BY order_id LIMIT 100", tenant, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return out, e
		}
		var r core.Run
		if e = json.Unmarshal(raw, &r); e != nil {
			rows.Close()
			return out, e
		}
		out.PendingRuns = append(out.PendingRuns, r)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}

type cursor struct {
	Tenant string    `json:"tenant"`
	Kind   string    `json:"kind"`
	Filter string    `json:"filter"`
	At     time.Time `json:"at"`
	ID     string    `json:"id"`
}

func listCursor(tenant, kind string, o core.ListOptions) (cursor, error) {
	identity := ""
	var access core.ResourceAccess
	if o.Principal != nil {
		identity = o.Principal.SubjectKey()
		access = o.Principal.Scope()
	}
	filter := string(jsonData(struct {
		Conversation, Status, Binding, Agent, External, Run, MediaType, Kind, Endpoint, Target, Purpose, Identity string
		Agents, Bindings                                                                                          []string
		Access                                                                                                    core.ResourceAccess
	}{o.ConversationID, o.Status, o.BindingID, o.AgentID, o.ExternalContextKey, o.RunID, o.MediaType, o.Kind, o.EndpointID, o.TargetRef, o.Purpose, identity, o.AllowedAgentIDs, o.AllowedBindingIDs, access}))
	expected := cursor{Tenant: tenant, Kind: kind, Filter: base64.RawURLEncoding.EncodeToString(digest(filter))}
	if o.Cursor == "" {
		return expected, nil
	}
	raw, e := base64.RawURLEncoding.DecodeString(o.Cursor)
	if e != nil {
		return cursor{}, core.Invalid("INVALID_CURSOR", "invalid list cursor")
	}
	var c cursor
	if e = json.Unmarshal(raw, &c); e != nil || c.Tenant != tenant || c.Kind != kind || c.Filter != expected.Filter || c.ID == "" || c.At.IsZero() {
		return cursor{}, core.Invalid("INVALID_CURSOR", "cursor does not match this list and its filters")
	}
	return c, nil
}
func nextCursor(c cursor, at time.Time, id string) string {
	c.At = at
	c.ID = id
	return base64.RawURLEncoding.EncodeToString(jsonData(c))
}
func (s *Store) ListConversations(ctx context.Context, tenant string, o core.ListOptions) (core.Page[core.Conversation], error) {
	out := core.Page[core.Conversation]{Items: []core.Conversation{}}
	cur, e := listCursor(tenant, "conversations", o)
	if e != nil {
		return out, e
	}
	limit := o.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query := "SELECT data,next_seq FROM conversations WHERE tenant_id=?"
	args := []any{tenant}
	if o.Status != "" {
		query += " AND status=?"
		args = append(args, o.Status)
	}
	if o.BindingID != "" {
		query += " AND binding_id=?"
		args = append(args, o.BindingID)
	}
	query, args = constrainList(query, args, o)
	query, args = constrainResourceAccess(query, args, o, "conversations")
	if cur.ID != "" {
		query += " AND (created_at<? OR (created_at=? AND id<?))"
		args = append(args, cur.At, cur.At, cur.ID)
	}
	query += " ORDER BY created_at DESC,id DESC LIMIT ?"
	args = append(args, limit+1)
	rows, e := s.db.QueryContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		v, e := scanConv(rows)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, v.value)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.HasMore = true
		out.Items = out.Items[:limit]
		v := out.Items[len(out.Items)-1]
		out.NextCursor = nextCursor(cur, v.CreatedAt, v.ID)
	}
	return out, nil
}
func (s *Store) ListRuns(ctx context.Context, tenant string, o core.ListOptions) (core.Page[core.Run], error) {
	out := core.Page[core.Run]{Items: []core.Run{}}
	cur, e := listCursor(tenant, "runs", o)
	if e != nil {
		return out, e
	}
	limit := o.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query := "SELECT data,config,admitted FROM runs WHERE tenant_id=?"
	args := []any{tenant}
	if o.Status != "" {
		query += " AND status=?"
		args = append(args, o.Status)
	}
	if o.ConversationID != "" {
		query += " AND conversation_id=?"
		args = append(args, o.ConversationID)
	}
	query, args = constrainList(query, args, o)
	query, args = constrainResourceAccess(query, args, o, "runs")
	if cur.ID != "" {
		query += " AND (created_at<? OR (created_at=? AND id<?))"
		args = append(args, cur.At, cur.At, cur.ID)
	}
	query += " ORDER BY created_at DESC,id DESC LIMIT ?"
	args = append(args, limit+1)
	rows, e := s.db.QueryContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		v, e := scanRun(rows)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, v.value)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.HasMore = true
		out.Items = out.Items[:limit]
		v := out.Items[len(out.Items)-1]
		out.NextCursor = nextCursor(cur, v.CreatedAt, v.ID)
	}
	return out, nil
}

func constrainList(query string, args []any, o core.ListOptions) (string, []any) {
	if o.Principal != nil {
		o.AllowedAgentIDs = o.Principal.AllowedAgentIDs
	}
	for _, f := range []struct {
		path   string
		values []string
	}{{"$.agent_id", o.AllowedAgentIDs}, {"$.binding_id", o.AllowedBindingIDs}} {
		if f.values == nil {
			continue
		}
		if len(f.values) == 0 {
			query += " AND 1=0"
			continue
		}
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data, '" + f.path + "')) IN (" + strings.TrimSuffix(strings.Repeat("?,", len(f.values)), ",") + ")"
		for _, v := range f.values {
			args = append(args, v)
		}
	}
	for _, f := range []struct{ path, value string }{{"$.binding_id", o.BindingID}, {"$.agent_id", o.AgentID}, {"$.external_context_key", o.ExternalContextKey}} {
		if f.value != "" {
			query += " AND JSON_UNQUOTE(JSON_EXTRACT(data, '" + f.path + "'))=?"
			args = append(args, f.value)
		}
	}
	return query, args
}

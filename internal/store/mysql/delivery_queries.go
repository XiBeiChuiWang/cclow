package mysql

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) GetDelivery(ctx context.Context, tenant, id string) (core.Delivery, error) {
	var v core.Delivery
	var raw []byte
	e := s.db.QueryRowContext(ctx, "SELECT data FROM deliveries WHERE tenant_id=? AND id=?", tenant, id).Scan(&raw)
	if e != nil {
		return v, noRows(e)
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}
func (s *Store) ListDeliveries(ctx context.Context, tenant string, o core.ListOptions) (core.Page[core.Delivery], error) {
	out := core.Page[core.Delivery]{Items: []core.Delivery{}}
	cur, e := listCursor(tenant, "deliveries", o)
	if e != nil {
		return out, e
	}
	limit := o.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query := "SELECT data FROM deliveries WHERE tenant_id=?"
	args := []any{tenant}
	query, args = constrainList(query, args, o)
	for _, f := range []struct{ field, value string }{{"run_id", o.RunID}, {"binding_id", o.BindingID}, {"endpoint_id", o.EndpointID}, {"status", o.Status}, {"conversation_id", o.ConversationID}} {
		if f.value != "" {
			query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$." + f.field + "'))=?"
			args = append(args, f.value)
		}
	}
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
		var raw []byte
		var v core.Delivery
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		out.HasMore = true
		last := out.Items[len(out.Items)-1]
		out.NextCursor = nextCursor(cur, last.CreatedAt, last.ID)
	}
	return out, nil
}
func (s *Store) ListDeliveryAttempts(ctx context.Context, tenant, id string, o core.ListOptions) (core.Page[core.DeliveryAttempt], error) {
	out := core.Page[core.DeliveryAttempt]{Items: []core.DeliveryAttempt{}}
	if _, e := s.GetDelivery(ctx, tenant, id); e != nil {
		return out, e
	}
	o.TargetRef = id
	cur, e := listCursor(tenant, "delivery_attempts", o)
	if e != nil {
		return out, e
	}
	limit := o.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query := "SELECT data FROM delivery_attempts WHERE tenant_id=? AND delivery_id=?"
	args := []any{tenant, id}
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
		var raw []byte
		var v core.DeliveryAttempt
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		out.HasMore = true
		last := out.Items[len(out.Items)-1]
		out.NextCursor = nextCursor(cur, last.CreatedAt, last.ID)
	}
	return out, nil
}

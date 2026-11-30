package mysql

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type diagnosticCursor struct {
	Tenant, Run, Kind string
	Offset            int
}

func diagnosticOffset(tenant, run, kind, encoded string) (diagnosticCursor, error) {
	c := diagnosticCursor{Tenant: tenant, Run: run, Kind: kind}
	if encoded == "" {
		return c, nil
	}
	b, e := base64.RawURLEncoding.DecodeString(encoded)
	if e != nil || json.Unmarshal(b, &c) != nil || c.Tenant != tenant || c.Run != run || c.Kind != kind || c.Offset < 0 || c.Offset > 100000 {
		return c, core.Invalid("INVALID_CURSOR", "cursor does not match diagnostic query")
	}
	return c, nil
}
func diagnosticNext(c diagnosticCursor, n int) string {
	c.Offset += n
	return base64.RawURLEncoding.EncodeToString(jsonData(c))
}
func (s *Store) GetRawToolInvocation(ctx context.Context, tenant, id string) (core.ToolInvocation, error) {
	var v core.ToolInvocation
	var raw []byte
	e := s.db.QueryRowContext(ctx, "SELECT data FROM tool_invocations WHERE tenant_id=? AND id=?", tenant, id).Scan(&raw)
	if e != nil {
		return v, noRows(e)
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}
func (s *Store) ToolInvocationViews(ctx context.Context, tenant, run, status string, o core.ListOptions) (core.Page[core.ToolInvocationView], error) {
	return s.toolInvocationViews(ctx, tenant, run, status, o, core.ProjectTool)
}

func (s *Store) AdminToolInvocationViews(ctx context.Context, tenant, run, status string, o core.ListOptions) (core.Page[core.ToolInvocationView], error) {
	return s.toolInvocationViews(ctx, tenant, run, status, o, core.AdminTool)
}

func (s *Store) toolInvocationViews(ctx context.Context, tenant, run, status string, o core.ListOptions, project func(core.ToolInvocation, string) core.ToolInvocationView) (core.Page[core.ToolInvocationView], error) {
	out := core.Page[core.ToolInvocationView]{Items: []core.ToolInvocationView{}}
	c, e := diagnosticOffset(tenant, run, "tools", o.Cursor)
	if e != nil {
		return out, e
	}
	n := o.Limit
	if n < 1 || n > 100 {
		n = 20
	}
	rows, e := s.db.QueryContext(ctx, "SELECT t.data FROM tool_invocations t JOIN model_attempts a ON a.tenant_id=t.tenant_id AND a.id=t.attempt_id WHERE t.tenant_id=? AND t.run_id=? ORDER BY a.attempt_number,t.position LIMIT ? OFFSET ?", tenant, run, n+1, c.Offset)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v core.ToolInvocation
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Items = append(out.Items, project(v, status))
	}
	if len(out.Items) > n {
		out.Items = out.Items[:n]
		out.HasMore = true
		out.NextCursor = diagnosticNext(c, n)
	}
	return out, rows.Err()
}
func (s *Store) ModelAttemptViews(ctx context.Context, tenant, run string, o core.ListOptions) (core.Page[core.ModelAttemptView], error) {
	out := core.Page[core.ModelAttemptView]{Items: []core.ModelAttemptView{}}
	c, e := diagnosticOffset(tenant, run, "models", o.Cursor)
	if e != nil {
		return out, e
	}
	n := o.Limit
	if n < 1 || n > 100 {
		n = 20
	}
	rows, e := s.db.QueryContext(ctx, "SELECT id,message_id,attempt_number,status,started_at,finished_at,request_json,response_json,error_json FROM model_attempts WHERE tenant_id=? AND run_id=? ORDER BY attempt_number LIMIT ? OFFSET ?", tenant, run, n+1, c.Offset)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v := core.ModelAttemptView{RunID: run, SecretVersionIDs: []string{}}
		var request, response, problem []byte
		var finish sql.NullTime
		if e = rows.Scan(&v.ID, &v.MessageID, &v.Number, &v.Status, &v.StartedAt, &finish, &request, &response, &problem); e != nil {
			rows.Close()
			return out, e
		}
		if finish.Valid {
			v.FinishedAt = &finish.Time
		}
		var q core.ModelRequest
		if e = json.Unmarshal(request, &q); e != nil {
			rows.Close()
			return out, e
		}
		v.ContextBoundary = q.ContextBoundary
		if q.Config.Protocol == "openai_responses" {
			var reasoning struct {
				Effort          string `json:"effort"`
				Summary         string `json:"summary"`
				GenerateSummary string `json:"generate_summary"`
			}
			_ = json.Unmarshal(q.Config.Parameters["reasoning"], &reasoning)
			v.ReasoningEffort = reasoning.Effort
			if q.Debug {
				mode := reasoning.Summary
				if mode == "" {
					mode = reasoning.GenerateSummary
				}
				v.ReasoningSummaryStatus = "disabled"
				if mode != "" && mode != "none" {
					v.ReasoningSummaryStatus = "requested"
				}
			}
		} else {
			_ = json.Unmarshal(q.Config.Parameters["reasoning_effort"], &v.ReasoningEffort)
			if q.Debug {
				v.ReasoningSummaryStatus = "unsupported"
			}
		}
		v.ModelProfileID = q.Config.ID
		v.ModelID = q.Config.ModelID
		v.Purpose = q.Purpose
		v.MessageCount = len(q.Messages)
		v.ToolCount = len(q.Tools)
		if len(response) > 0 {
			var r core.ModelResponse
			if e = json.Unmarshal(response, &r); e != nil {
				rows.Close()
				return out, e
			}
			v.Usage = r.Usage
			if q.Debug {
				v.ReasoningSummary, v.ReasoningTokens = r.ReasoningSummary, r.ReasoningTokens
			}
		}
		if len(problem) > 0 {
			var p core.Error
			if json.Unmarshal(problem, &p) == nil {
				v.ErrorCode = p.Code
			}
		}
		out.Items = append(out.Items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Items) > n {
		out.Items = out.Items[:n]
		out.HasMore = true
		out.NextCursor = diagnosticNext(c, n)
	}
	for i := range out.Items {
		rows, e := s.db.QueryContext(ctx, "SELECT DISTINCT JSON_UNQUOTE(JSON_EXTRACT(data,'$.secret_version_id')) FROM secret_uses WHERE tenant_id=? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.scope.attempt_id'))=? LIMIT 32", tenant, out.Items[i].ID)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var version string
			if e = rows.Scan(&version); e != nil {
				rows.Close()
				return out, e
			}
			out.Items[i].SecretVersionIDs = append(out.Items[i].SecretVersionIDs, version)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
func (s *Store) ToolLogs(ctx context.Context, v core.ToolInvocation, after int64, n int) (core.ToolLogPage, error) {
	out := core.ToolLogPage{Items: []core.ToolLog{}, NextOffset: after}
	if after < 0 || n < 1 || n > 100 {
		return out, core.Invalid("INVALID_OFFSET", "invalid log offset or limit")
	}
	rows, e := s.db.QueryContext(ctx, "SELECT seq,occurred_at,event_type,data FROM session_events WHERE tenant_id=? AND conversation_id=? AND seq>? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.invocation_id'))=? ORDER BY seq LIMIT ?", v.TenantID, v.ConversationID, after, v.ID, n+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var log core.ToolLog
		var raw []byte
		if e = rows.Scan(&log.Offset, &log.Timestamp, &log.Type, &raw); e != nil {
			return out, e
		}
		var payload struct {
			ExecutionAttemptID string           `json:"execution_attempt_id"`
			Result             *core.ToolResult `json:"result"`
		}
		if e = json.Unmarshal(raw, &payload); e != nil {
			return out, e
		}
		log.ExecutionAttemptID = payload.ExecutionAttemptID
		if payload.Result != nil {
			log.Result = core.ProjectTool(core.ToolInvocation{Result: payload.Result}, "").Result
		}
		out.Items = append(out.Items, log)
	}
	if len(out.Items) > n {
		out.Items = out.Items[:n]
		out.HasMore = true
	}
	if len(out.Items) > 0 {
		out.NextOffset = out.Items[len(out.Items)-1].Offset
	}
	return out, rows.Err()
}

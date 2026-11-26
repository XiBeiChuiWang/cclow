package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"slices"
	"strings"
)

// migrateOwnership changes only resource classification and lookup identity. It
// never touches Run state, input receipts, task leases, tool results or Delivery.
func migrateOwnership(ctx context.Context, conn *sql.Conn) error {
	for {
		rows, err := conn.QueryContext(ctx, "SELECT data FROM conversations WHERE COALESCE(JSON_UNQUOTE(JSON_EXTRACT(data,'$.access.mode')),'')='' LIMIT 500")
		if err != nil {
			return err
		}
		var items []core.Conversation
		for rows.Next() {
			var raw []byte
			var v core.Conversation
			if err = rows.Scan(&raw); err != nil {
				rows.Close()
				return err
			}
			if err = json.Unmarshal(raw, &v); err != nil {
				rows.Close()
				return err
			}
			items = append(items, v)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(items) == 0 {
			break
		}
		for _, v := range items {
			access := core.ResourceAccess{Mode: "admin", Owner: "unresolved:" + v.ID, Purpose: "business"}
			if v.CreatedBy.SubjectType == "application" && v.CreatedBy.SubjectID != "" && !strings.HasPrefix(v.CreatedBy.SubjectID, "channel:") {
				// The historical service identity was assigned by the server. Do not infer
				// a user from arbitrary metadata or business external-context strings.
				actor := v.CreatedBy
				actor.UserID = nil
				actor.Access = core.ResourceAccess{}
				access = actor.Scope()
			} else if v.CreatedBy.SubjectID == "channel:"+v.BindingID && v.ExternalContextKey != "" {
				var raw []byte
				err = conn.QueryRowContext(ctx, "SELECT config FROM runs WHERE tenant_id=? AND conversation_id=? ORDER BY order_id LIMIT 1", v.TenantID, v.ID).Scan(&raw)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				if err == nil {
					var cfg core.AgentConfig
					if err = json.Unmarshal(raw, &cfg); err != nil {
						return err
					}
					if cfg.TenantID == v.TenantID && cfg.BindingID == v.BindingID && (cfg.BindingKind == "feishu" || cfg.BindingKind == "webhook") {
						access = core.ChannelAccess(v.BindingID, v.ExternalContextKey)
					}
				}
			}
			v.Access = access
			v.Purpose = access.Purpose
			var external any
			if v.ExternalContextKey != "" {
				external = externalIdentity(access, v.ExternalContextKey)
			}
			if _, err = conn.ExecContext(ctx, "UPDATE conversations SET data=?,external_hash=? WHERE tenant_id=? AND id=?", jsonData(v), external, v.TenantID, v.ID); err != nil {
				return err
			}
		}
	}
	for {
		rows, err := conn.QueryContext(ctx, "SELECT data,content_id FROM input_files WHERE COALESCE(JSON_UNQUOTE(JSON_EXTRACT(data,'$.access.mode')),'')='' LIMIT 500")
		if err != nil {
			return err
		}
		var files []core.InputFile
		for rows.Next() {
			var raw []byte
			var f core.InputFile
			if err = rows.Scan(&raw, &f.ContentID); err != nil {
				rows.Close()
				return err
			}
			if err = json.Unmarshal(raw, &f); err != nil {
				rows.Close()
				return err
			}
			files = append(files, f)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return nil
		}
		for _, f := range files {
			f.Access = core.ResourceAccess{Mode: "admin", Owner: "unresolved:" + f.ID, Purpose: "business"}
			if f.UploadedBy.SubjectType == "application" && f.UploadedBy.SubjectID != "" {
				actor := f.UploadedBy
				actor.UserID = nil
				actor.Access = core.ResourceAccess{}
				f.Access = actor.Scope()
			}
			if _, err = conn.ExecContext(ctx, "UPDATE input_files SET data=? WHERE tenant_id=? AND id=?", jsonData(f), f.TenantID, f.ID); err != nil {
				return err
			}
		}
	}
}

// Legacy scope is checked once against the immutable target, then removed. A
// denied target stays paused until an administrator explicitly corrects it.
func migrateScheduleScopes(ctx context.Context, conn *sql.Conn) error {
	for {
		rows, err := conn.QueryContext(ctx, "SELECT data FROM schedules WHERE JSON_CONTAINS_PATH(data,'one','$._scope') LIMIT 500")
		if err != nil {
			return err
		}
		var items []core.Schedule
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				rows.Close()
				return err
			}
			v, e := decodeSchedule(raw)
			if e != nil {
				rows.Close()
				return e
			}
			items = append(items, v)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		for _, v := range items {
			scope := v.Scope
			if (scope.AllowedAgentIDs != nil && !slices.Contains(scope.AllowedAgentIDs, v.AgentID)) || (scope.AllowedBindingIDs != nil && !slices.Contains(scope.AllowedBindingIDs, v.BindingID)) {
				v.Enabled = false
				v.MigrationRequired = true
			}
			v.Scope = core.ScheduleScope{}
			if _, err = conn.ExecContext(ctx, "UPDATE schedules SET enabled=?,data=? WHERE tenant_id=? AND id=?", v.Enabled, scheduleData(v), v.TenantID, v.ID); err != nil {
				return err
			}
		}
	}
}

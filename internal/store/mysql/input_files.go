package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
)

func fileAccess(f core.InputFile) core.ResourceAccess {
	if f.Access.Mode != "" {
		return f.Access
	}
	return f.UploadedBy.Scope()
}
func inputFileVisible(f core.InputFile, p core.Principal, manage bool) bool {
	if f.TenantID != p.TenantID || (f.AgentID != "" && !p.Allows(f.AgentID, f.BindingID)) {
		return false
	}
	if manage && (p.IsAdmin() || p.SubjectType == "schedule") {
		return true
	}
	access, own := fileAccess(f), p.Scope()
	return access.Mode == own.Mode && access.Owner == own.Owner && access.Purpose == own.Purpose
}
func readInputFile(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, tenant, id string, lock bool) (core.InputFile, error) {
	var f core.InputFile
	var raw []byte
	query := "SELECT data,content_id FROM input_files WHERE tenant_id=? AND id=?"
	if lock {
		query += " FOR UPDATE"
	}
	e := q.QueryRowContext(ctx, query, tenant, id).Scan(&raw, &f.ContentID)
	if e != nil {
		return f, noRows(e)
	}
	e = json.Unmarshal(raw, &f)
	return f, e
}
func (s *Store) GetInputFile(ctx context.Context, p core.Principal, id string, manage bool) (core.InputFile, error) {
	f, e := readInputFile(ctx, s.db, p.TenantID, id, false)
	if e == nil && (f.State == "deleted" || !inputFileVisible(f, p, manage)) {
		return core.InputFile{}, core.NotFound()
	}
	return f, e
}
func (s *Store) RegisterInputFile(ctx context.Context, p core.Principal, f core.InputFile, key string) (core.InputFile, bool, error) {
	return s.registerInputFile(ctx, p, f, key, false)
}

// ReserveInputFile commits capacity and request identity before any durable blob write.
func (s *Store) ReserveInputFile(ctx context.Context, p core.Principal, f core.InputFile, key string) (core.InputFile, bool, error) {
	return s.registerInputFile(ctx, p, f, key, true)
}
func (s *Store) registerInputFile(ctx context.Context, p core.Principal, f core.InputFile, key string, pending bool) (core.InputFile, bool, error) {
	var out core.InputFile
	replay := false
	hash, e := fingerprint(struct {
		ID, Name, SHA, Binding, Agent, Conversation string
		Size                                        int64
	}{f.ID, f.Filename, f.SHA256, f.BindingID, f.AgentID, f.ConversationID, f.Size})
	if e != nil {
		return out, false, e
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "upload-file", key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			if e = json.Unmarshal(cached, &out); e != nil {
				return e
			}
			stored, e := readInputFile(ctx, tx, p.TenantID, out.ID, false)
			out.ContentID = stored.ContentID
			if e == nil && !inputFileVisible(stored, p, false) {
				return core.NotFound()
			}
			return e
		}
		if e = lockAdmission(ctx, tx); e != nil {
			return e
		}
		limits, e := s.tenantLimitsTx(ctx, tx, p.TenantID)
		if e != nil {
			return e
		}
		var total, local int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(tenant_id=?),0) FROM input_files WHERE state IN ('ready','uploading')", p.TenantID).Scan(&total, &local); e != nil {
			return e
		}
		if total >= s.RuntimeLimits().MaxReadyFiles || local >= limits.MaxReadyFiles {
			return core.Capacity("INPUT_FILE_LIMIT")
		}
		if f.ID == "" || !pending && f.ContentID == "" || f.Size < 0 || f.Size > 20<<20 {
			return core.Invalid("INVALID_FILE", "invalid file metadata")
		}
		f.TenantID = p.TenantID
		f.UploadedBy = p
		f.Access = p.Scope()
		f.CreatedAt = now()
		f.State = "ready"
		if pending {
			f.State = "uploading"
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO input_files(tenant_id,id,content_id,state,data) VALUES(?,?,?,?,?)", p.TenantID, f.ID, f.ContentID, f.State, jsonData(f))
		if e != nil {
			return retryConcurrentInsert(e)
		}
		out = f
		return saveKey(ctx, tx, p, "upload-file", key, out)
	})
	return out, replay, e
}
func (s *Store) DeleteInputFile(ctx context.Context, p core.Principal, id, key string, manage bool) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "delete-file:"+id, key, digest(id))
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			return nil
		}
		f, e := readInputFile(ctx, tx, p.TenantID, id, true)
		if e != nil {
			return e
		}
		if !inputFileVisible(f, p, manage) {
			return core.NotFound()
		}
		var refs int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM input_file_refs WHERE tenant_id=? AND file_id=?", p.TenantID, id).Scan(&refs); e != nil {
			return e
		}
		var scheduled int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM schedule_file_refs WHERE tenant_id=? AND file_id=?", p.TenantID, id).Scan(&scheduled); e != nil {
			return e
		}
		if refs > 0 || scheduled > 0 {
			return core.Conflict("FILE_IN_USE", "input file is referenced by retained tasks or a schedule")
		}
		f.State = "deleted"
		_, e = tx.ExecContext(ctx, "UPDATE input_files SET state='deleted',data=? WHERE tenant_id=? AND id=?", jsonData(f), p.TenantID, id)
		if e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "delete-file:"+id, key, map[string]bool{"deleted": true})
	})
}
func (s *Store) ListInputFiles(ctx context.Context, p core.Principal, o core.ListOptions, manage bool) (core.Page[core.InputFile], error) {
	out := core.Page[core.InputFile]{Items: []core.InputFile{}}
	o.Principal = &p
	cur, e := listCursor(p.TenantID, "input-files", o)
	if e != nil {
		return out, e
	}
	n := o.Limit
	if n < 1 || n > 100 {
		n = 20
	}
	query := "SELECT data FROM input_files WHERE tenant_id=? AND state<>'deleted'"
	args := []any{p.TenantID}
	// Administrators have broad read access only on the management observation path.
	if !(manage && p.IsAdmin()) {
		scope := p.Scope()
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.access.mode'))=? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.access.owner'))=? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.access.purpose'))=?"
		args = append(args, scope.Mode, scope.Owner, scope.Purpose)
	}
	filters := o
	filters.Principal = nil
	filters.AllowedAgentIDs = nil
	filters.AllowedBindingIDs = nil
	query, args = constrainList(query, args, filters)
	if p.AllowedAgentIDs != nil {
		query += " AND (COALESCE(JSON_UNQUOTE(JSON_EXTRACT(data,'$.agent_id')),'')=''"
		if len(p.AllowedAgentIDs) > 0 {
			query += " OR JSON_UNQUOTE(JSON_EXTRACT(data,'$.agent_id')) IN (" + strings.TrimSuffix(strings.Repeat("?,", len(p.AllowedAgentIDs)), ",") + ")"
			for _, id := range p.AllowedAgentIDs {
				args = append(args, id)
			}
		}
		query += ")"
	}
	if o.Purpose != "" {
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.access.purpose'))=?"
		args = append(args, o.Purpose)
	}
	if cur.ID != "" {
		query += " AND id>?"
		args = append(args, cur.ID)
	}
	query += " ORDER BY id LIMIT ?"
	args = append(args, n+1)
	rows, e := s.db.QueryContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var f core.InputFile
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &f); e != nil {
			return out, e
		}
		out.Items = append(out.Items, f)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > n {
		out.HasMore = true
		out.Items = out.Items[:n]
		last := out.Items[n-1]
		out.NextCursor = nextCursor(cur, last.CreatedAt, last.ID)
	}
	return out, nil
}
func attachInputFiles(ctx context.Context, tx *sql.Tx, p core.Principal, conversation, run string, cmd core.CreateRun, cfg *core.AgentConfig) error {
	seen := map[string]bool{}
	for _, block := range cmd.Input.Content {
		if block.Type != "file_ref" || seen[block.FileID] {
			continue
		}
		seen[block.FileID] = true
		file, e := readInputFile(ctx, tx, p.TenantID, block.FileID, true)
		if e != nil {
			return e
		}
		if (cfg.BindingID == "_debug" && file.Access.Purpose != "debug") || (file.Access.Purpose == "debug" && (cfg.BindingID != "_debug" || file.ConversationID != conversation)) {
			return core.NotFound()
		}
		if file.State != "ready" || !inputFileVisible(file, p, cmd.AllowTenantFiles) || file.BindingID != "" && (file.BindingID != cfg.BindingID || file.AgentID != cfg.AgentID) {
			return core.NotFound()
		}
		if file.ExpiresAt != nil && !file.ExpiresAt.After(now()) {
			return core.Conflict("FILE_EXPIRED", "input file expired")
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO input_file_refs(tenant_id,file_id,run_id,conversation_id) VALUES(?,?,?,?)", p.TenantID, file.ID, run, conversation); e != nil {
			return e
		}
	}

	var total int
	if e := tx.QueryRowContext(ctx, "SELECT COUNT(DISTINCT refs.file_id) FROM input_file_refs refs WHERE refs.tenant_id=? AND refs.conversation_id=? AND (refs.run_id=? OR EXISTS(SELECT 1 FROM runs accepted WHERE accepted.tenant_id=refs.tenant_id AND accepted.id=refs.run_id AND (accepted.admitted=TRUE OR accepted.status NOT IN ('succeeded','failed','canceled'))))", p.TenantID, conversation, run).Scan(&total); e != nil {
		return e
	}
	if total > 128 {
		return core.Conflict("FILE_REFERENCE_LIMIT", "conversation supports at most 128 accepted input files")
	}

	refs, e := readConversationInputs(ctx, tx, p.TenantID, conversation, run)
	if e != nil {
		return e
	}
	cfg.InputFiles = refs
	return nil
}
func readConversationInputs(ctx context.Context, q queryer, tenant, conversation, run string) ([]core.InputFileRef, error) {
	rows, e := q.QueryContext(ctx, "SELECT f.data,f.content_id FROM input_files f WHERE f.tenant_id=? AND EXISTS (SELECT 1 FROM input_file_refs r WHERE r.tenant_id=f.tenant_id AND r.file_id=f.id AND r.conversation_id=? AND (r.run_id=? OR EXISTS (SELECT 1 FROM runs accepted WHERE accepted.tenant_id=r.tenant_id AND accepted.id=r.run_id AND accepted.admitted=TRUE))) ORDER BY f.id LIMIT 129", tenant, conversation, run)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.InputFileRef{}
	for rows.Next() {
		var raw []byte
		var f core.InputFile
		if e = rows.Scan(&raw, &f.ContentID); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &f); e != nil {
			return nil, e
		}
		out = append(out, core.InputFileRef{TenantID: f.TenantID, ID: f.ID, Filename: f.Filename, Size: f.Size, SHA256: f.SHA256, ContentID: f.ContentID})
	}
	if len(out) > 128 {
		return nil, core.Conflict("FILE_REFERENCE_LIMIT", "conversation supports at most 128 admitted input files")
	}
	return out, rows.Err()
}
func (s *Store) InputFilesForRun(ctx context.Context, l core.Lease) ([]core.InputFileRef, error) {
	var out []core.InputFileRef
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		if _, _, e := s.checkLease(ctx, tx, l); e != nil {
			return e
		}
		var e error
		out, e = readConversationInputs(ctx, tx, l.TenantID, l.ConversationID, l.RunID)
		return e
	})
	return out, e
}

// FinishInputUpload serializes publication with deletion. A failed/ambiguous commit
// leaves a durable uploading reservation, so bytes remain accounted for and retryable.
func (s *Store) FinishInputUpload(ctx context.Context, p core.Principal, id, key string, publish func(context.Context) (core.Artifact, error)) (core.InputFile, error) {
	var out core.InputFile
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		f, e := readInputFile(ctx, tx, p.TenantID, id, true)
		if e != nil {
			return e
		}
		if f.UploadedBy.SubjectKey() != p.SubjectKey() || !inputFileVisible(f, p, false) {
			return core.NotFound()
		}
		if f.State == "deleted" {
			return core.Conflict("UPLOAD_CANCELED", "upload reservation was deleted")
		}
		if f.State == "ready" {
			out = f
			return nil
		}
		stored, e := publish(ctx)
		if e != nil {
			return e
		}
		if stored.Size != f.Size || stored.SHA256 != f.SHA256 || stored.Filename != f.Filename {
			return core.Conflict("UPLOAD_CONTENT_MISMATCH", "published bytes do not match upload reservation")
		}
		f.ContentID = stored.ID
		f.MediaType = stored.MediaType
		f.State = "ready"
		if _, e = tx.ExecContext(ctx, "UPDATE input_files SET content_id=?,state='ready',data=? WHERE tenant_id=? AND id=?", f.ContentID, jsonData(f), p.TenantID, id); e != nil {
			return e
		}
		out = f
		return saveKey(ctx, tx, p, "upload-file", key, f)
	})
	return out, e
}

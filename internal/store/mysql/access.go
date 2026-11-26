package mysql

import (
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

// External context lookup is namespaced by server-derived ownership. Access is
// checked separately; knowing this business key is never an authorization grant.
func externalIdentity(owner core.ResourceAccess, key string) []byte {
	raw, _ := json.Marshal([]string{"owner-v1", owner.Mode, owner.Owner, owner.Source, owner.Purpose, key})
	return digest(string(raw))
}

// constrainResourceAccess applies visibility inside SQL, before ordering/limits.
// table is a literal supplied by repository code, never a client identifier.
func constrainResourceAccess(query string, args []any, o core.ListOptions, table string) (string, []any) {
	if o.Principal == nil && o.Purpose == "" {
		return query, args
	}
	column := table + ".data"
	joined := table != "conversations" && table != "input_files"
	if joined {
		column = "access_scope.data"
	}
	conditions := ""
	var values []any
	if o.Principal != nil && !o.Principal.IsAdmin() {
		scope := o.Principal.Scope()
		conditions += " AND JSON_UNQUOTE(JSON_EXTRACT(" + column + ",'$.access.mode'))=? AND JSON_UNQUOTE(JSON_EXTRACT(" + column + ",'$.access.owner'))=? AND JSON_UNQUOTE(JSON_EXTRACT(" + column + ",'$.access.purpose'))=?"
		values = append(values, scope.Mode, scope.Owner, scope.Purpose)
		if scope.Mode == "channel" {
			conditions += " AND JSON_UNQUOTE(JSON_EXTRACT(" + column + ",'$.access.source'))=?"
			values = append(values, scope.Source)
		}
	}
	if o.Purpose != "" {
		conditions += " AND JSON_UNQUOTE(JSON_EXTRACT(" + column + ",'$.access.purpose'))=?"
		values = append(values, o.Purpose)
	}
	if conditions == "" {
		return query, args
	}
	if joined {
		query += " AND EXISTS (SELECT 1 FROM conversations access_scope WHERE access_scope.tenant_id=" + table + ".tenant_id AND access_scope.id=" + table + ".conversation_id" + conditions + ")"
	} else {
		query += conditions
	}
	return query, append(args, values...)
}

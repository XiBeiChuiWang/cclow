package core

import "encoding/json"

// ResourceAccess is assigned by trusted application services, never by request metadata.
// It identifies ownership; it does not grant a caller access to an arbitrary resource.
type ResourceAccess struct {
	Mode    string `json:"mode"`
	Owner   string `json:"owner"`
	Source  string `json:"source,omitempty"`
	Purpose string `json:"purpose"`
}

// SubjectKey preserves historical service-key idempotency across key rotation.
// User calls use a structured identity so two end users cannot share request caches.
func (p Principal) SubjectKey() string {
	if p.UserID == nil {
		return p.SubjectType + ":" + p.SubjectID
	}
	raw, _ := json.Marshal([]string{"user-v1", p.SubjectType, p.SubjectID, *p.UserID})
	return string(raw)
}

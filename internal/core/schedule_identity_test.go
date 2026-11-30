package core

import "testing"

func TestScheduleExecutionIdentityIsFixedTarget(t *testing.T) {
	s := Schedule{ScheduleDefinition: ScheduleDefinition{ID: "nightly", AgentID: "inspector", BindingID: "feishu"}, TenantID: "project", InitiatedBy: Principal{SubjectType: "admin", SubjectID: "admin"}}
	p := s.Principal()
	if p.SubjectType != "schedule" || p.SubjectID != "nightly" || p.TenantID != "project" || p.IsAdmin() || len(p.AllowedAgentIDs) != 1 || p.AllowedAgentIDs[0] != "inspector" {
		t.Fatalf("schedule inherited administrator: %#v", p)
	}
}

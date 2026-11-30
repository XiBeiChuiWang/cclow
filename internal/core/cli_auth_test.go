package core

import "testing"

func TestCLIAuthBindingOwnership(t *testing.T) {
	for _, b := range []CLIAuthBinding{{ProviderID: "p", Mode: "user", ConnectionID: "other"}, {ProviderID: "p", Mode: "project"}, {ProviderID: "", Mode: "user"}} {
		if b.Validate() == nil {
			t.Fatalf("accepted invalid ownership: %+v", b)
		}
	}
	for _, b := range []CLIAuthBinding{{ProviderID: "p", Mode: "user"}, {ProviderID: "p", Mode: "project", ConnectionID: "c"}} {
		if e := b.Validate(); e != nil {
			t.Fatal(e)
		}
	}
}
func TestCLIAuthIdentityDoesNotBorrowConversationOwner(t *testing.T) {
	user := "u1"
	r := Run{InitiatedBy: Principal{UserID: &user, SubjectType: "application"}}
	if !r.PersonalCredentialsAllowed() {
		t.Fatal("trusted runtime user denied")
	}
	r.InitiatedBy.SubjectID = "channel:f"
	if r.PersonalCredentialsAllowed() {
		t.Fatal("unknown or group channel allowed")
	}
	r.CredentialContext = "private"
	if !r.PersonalCredentialsAllowed() {
		t.Fatal("private verified sender denied")
	}
	r.InitiatedBy.UserID = nil
	if r.PersonalCredentialsAllowed() {
		t.Fatal("missing sender allowed")
	}
}

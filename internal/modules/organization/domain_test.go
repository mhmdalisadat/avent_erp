package organization

import "testing"

func TestValidRole(t *testing.T) {
	if !ValidRole(RoleOwner) || !ValidRole(RoleAdmin) || !ValidRole(RoleMember) {
		t.Fatal("expected built-in roles to be valid")
	}
	if ValidRole("superuser") {
		t.Fatal("unexpected role")
	}
}

func TestPermissions(t *testing.T) {
	if !CanAdminister(RoleOwner) || !CanAdminister(RoleAdmin) {
		t.Fatal("owner/admin should administer")
	}
	if CanAdminister(RoleMember) {
		t.Fatal("member should not administer")
	}
	if !CanManageFiscalYear(RoleOwner) || CanManageFiscalYear(RoleMember) {
		t.Fatal("fiscal year permissions incorrect")
	}
	if !CanManageMembers(RoleAdmin) || CanManageMembers(RoleMember) {
		t.Fatal("member management permissions incorrect")
	}
}

package rbac

import "testing"

func TestProjectPermissionMatrix(t *testing.T) {
	cases := []struct {
		role       string
		permission string
		allowed    bool
	}{
		{RoleProjectViewer, PermProjectRead, true},
		{RoleProjectViewer, PermProjectModelsWrite, false},
		{RoleProjectOperator, PermProjectRead, true},
		{RoleProjectOperator, PermProjectModelsWrite, true},
		{RoleProjectOperator, PermProjectPricingWrite, false},
		{RoleProjectAdmin, PermProjectMembersWrite, true},
		{RoleProjectAdmin, PermProjectPricingWrite, true},
		{"", PermProjectRead, false},
	}
	for _, tc := range cases {
		if got := ProjectHas(tc.role, tc.permission); got != tc.allowed {
			t.Fatalf("ProjectHas(%q, %q) = %v, want %v", tc.role, tc.permission, got, tc.allowed)
		}
	}
}

package rbac

// Project roles are scoped to one project and independent of the tenant role.
const (
	RoleProjectAdmin    = "project_admin"
	RoleProjectOperator = "project_operator"
	RoleProjectViewer   = "project_viewer"
)

// Project permissions.
const (
	PermProjectRead         = "project.read"
	PermProjectModelsWrite  = "project.models.write"
	PermProjectPricingWrite = "project.pricing.write"
	PermProjectMembersWrite = "project.members.write"
)

var projectMatrix = map[string]map[string]bool{
	RoleProjectAdmin: {
		PermProjectRead:         true,
		PermProjectModelsWrite:  true,
		PermProjectPricingWrite: true,
		PermProjectMembersWrite: true,
	},
	RoleProjectOperator: {
		PermProjectRead:        true,
		PermProjectModelsWrite: true,
	},
	RoleProjectViewer: {
		PermProjectRead: true,
	},
}

// ProjectHas reports whether a project role holds a permission.
func ProjectHas(role, permission string) bool {
	permissions, ok := projectMatrix[role]
	return ok && permissions[permission]
}

// ProjectRequire enforces a project permission.
func ProjectRequire(role, permission string) error {
	if !ProjectHas(role, permission) {
		return ErrForbidden
	}
	return nil
}

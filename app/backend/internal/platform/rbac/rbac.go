// Package rbac implements the static 21-permission matrix from ERD §5.6.1.
// Authorization is deny-by-default; route registration fails closed when a
// route has no policy.
package rbac

import "sort"

type Role string

const (
	RoleSuperAdmin Role = "SUPER_ADMIN"
	RoleAdmin      Role = "ADMIN"
	RoleViewer     Role = "VIEWER"
)

// Permission is an endpoint or field capability.
type Permission string

const (
	PermUsersManage         Permission = "users.manage"
	PermDivisionsRead       Permission = "divisions.read"
	PermDivisionsManage     Permission = "divisions.manage"
	PermCandidatesRead      Permission = "candidates.read"
	PermCandidatesReadPII   Permission = "candidates.read_pii"
	PermCandidatesWrite     Permission = "candidates.write"
	PermCandidatesAnonymize Permission = "candidates.anonymize"
	PermQuestionsRead       Permission = "questions.read"
	PermQuestionsAnswerKey  Permission = "questions.read_answer_key"
	PermQuestionsWrite      Permission = "questions.write"
	PermMediaWrite          Permission = "media.write"
	PermGroupsRead          Permission = "groups.read"
	PermGroupsWrite         Permission = "groups.write"
	PermGroupsPublish       Permission = "groups.publish"
	PermAuditRead           Permission = "audit.read"
	// Phase 2 / 3 permissions are declared now so the matrix stays complete;
	// their routes arrive with those phases.
	PermAttemptsRead     Permission = "attempts.read"
	PermAttemptsGrade    Permission = "attempts.grade"
	PermAnalyticsRead    Permission = "analytics.read"
	PermExportsRun       Permission = "exports.run"
	PermAttemptsManage   Permission = "attempts.manage"
	PermCategoriesManage Permission = "categories.manage"
)

var allPermissions = []Permission{
	PermUsersManage, PermDivisionsRead, PermDivisionsManage,
	PermCandidatesRead, PermCandidatesReadPII, PermCandidatesWrite, PermCandidatesAnonymize,
	PermQuestionsRead, PermQuestionsAnswerKey, PermQuestionsWrite, PermMediaWrite,
	PermGroupsRead, PermGroupsWrite, PermGroupsPublish, PermAuditRead,
	PermAttemptsRead, PermAttemptsGrade, PermAttemptsManage,
	PermAnalyticsRead, PermExportsRun, PermCategoriesManage,
}

var superAdmin = set(allPermissions...)

var admin = set(
	PermDivisionsRead,
	PermCandidatesRead, PermCandidatesReadPII, PermCandidatesWrite,
	PermQuestionsRead, PermQuestionsAnswerKey, PermQuestionsWrite, PermMediaWrite,
	PermGroupsRead, PermGroupsWrite, PermGroupsPublish,
	PermAttemptsRead, PermAttemptsGrade, PermAttemptsManage,
	PermAnalyticsRead, PermExportsRun,
)

var viewer = set(
	PermDivisionsRead,
	PermCandidatesRead,
	PermQuestionsRead,
	PermGroupsRead,
	PermAttemptsRead,
	PermAnalyticsRead,
)

var matrix = map[Role]map[Permission]struct{}{
	RoleSuperAdmin: superAdmin,
	RoleAdmin:      admin,
	RoleViewer:     viewer,
}

func set(perms ...Permission) map[Permission]struct{} {
	m := make(map[Permission]struct{}, len(perms))
	for _, p := range perms {
		m[p] = struct{}{}
	}
	return m
}

// Has reports whether role holds permission. Unknown roles and permissions
// always fail closed.
func Has(role string, perm Permission) bool {
	perms, ok := matrix[Role(role)]
	if !ok {
		return false
	}
	_, ok = perms[perm]
	return ok
}

// PermissionsFor returns the role's permissions in stable sorted order.
func PermissionsFor(role string) []string {
	perms, ok := matrix[Role(role)]
	if !ok {
		return nil
	}
	out := make([]string, 0, len(perms))
	for p := range perms {
		out = append(out, string(p))
	}
	sort.Strings(out)
	return out
}

// KnownPermission reports whether p belongs to the catalog.
func KnownPermission(p Permission) bool {
	for _, known := range allPermissions {
		if known == p {
			return true
		}
	}
	return false
}

// AllPermissions exposes the catalog for the startup policy audit.
func AllPermissions() []Permission {
	out := make([]Permission, len(allPermissions))
	copy(out, allPermissions)
	return out
}

// ValidRole reports whether the role is part of the fixed matrix.
func ValidRole(role string) bool {
	_, ok := matrix[Role(role)]
	return ok
}

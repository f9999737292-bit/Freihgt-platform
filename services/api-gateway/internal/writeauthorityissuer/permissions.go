package writeauthorityissuer

import (
	"context"
	"errors"
	"strings"

	"github.com/freight-platform/api-gateway/internal/companycontext"
	"github.com/freight-platform/api-gateway/internal/routeauth"
	"github.com/freight-platform/shared-go/writeauthority"
)

// ErrPermissionAuthorityUnavailable means the existing RBAC permission proof cannot be obtained.
var ErrPermissionAuthorityUnavailable = errors.New("writeauthorityissuer: permission authority unavailable")

// PermissionAuthority proves operation-level document.* permission using existing identity RBAC.
// Membership alone is never sufficient. Unknown or unavailable permission proofs DENY.
type PermissionAuthority interface {
	HasPermission(ctx context.Context, reqCtx routeauth.RequestContext, userID, companyID, permission string) (bool, error)
}

// DenyPermissionAuthority always denies (fail-closed default).
type DenyPermissionAuthority struct{}

func (DenyPermissionAuthority) HasPermission(context.Context, routeauth.RequestContext, string, string, string) (bool, error) {
	return false, nil
}

// StaticPermissionAuthority is a test double keyed by "userID|companyID|permission".
type StaticPermissionAuthority map[string]bool

func (s StaticPermissionAuthority) HasPermission(_ context.Context, _ routeauth.RequestContext, userID, companyID, permission string) (bool, error) {
	key := userID + "|" + companyID + "|" + permission
	return s[key], nil
}

// IdentityPermissionAuthority resolves document.* permissions through identity role_permissions.
type IdentityPermissionAuthority struct {
	identity *companycontext.IdentityClient
}

func NewIdentityPermissionAuthority(identity *companycontext.IdentityClient) *IdentityPermissionAuthority {
	return &IdentityPermissionAuthority{identity: identity}
}

func (a *IdentityPermissionAuthority) HasPermission(ctx context.Context, reqCtx routeauth.RequestContext, userID, companyID, permission string) (bool, error) {
	if a == nil || a.identity == nil {
		return false, ErrPermissionAuthorityUnavailable
	}
	permission = strings.TrimSpace(permission)
	if permission == "" {
		return false, nil
	}
	memberships, err := a.identity.ListUserCompanies(ctx, reqCtx, userID)
	if err != nil {
		return false, err
	}
	var matched *companycontext.UserCompany
	for i := range memberships {
		if strings.EqualFold(strings.TrimSpace(memberships[i].CompanyID), companyID) {
			matched = &memberships[i]
			break
		}
	}
	if matched == nil {
		return false, nil
	}
	if len(matched.RoleIDs) == 0 {
		// ACTIVE membership with no roles cannot prove a document.* permission.
		return false, nil
	}
	for _, roleID := range matched.RoleIDs {
		codes, err := a.identity.ListRolePermissions(ctx, reqCtx, roleID)
		if err != nil {
			// ListRolePermissions outage must fail closed (never treat as empty allow/deny skip).
			if errors.Is(err, routeauth.ErrIdentityUnauthorized) || errors.Is(err, routeauth.ErrIdentityForbidden) {
				return false, err
			}
			return false, errors.Join(ErrPermissionAuthorityUnavailable, err)
		}
		for _, code := range codes {
			if strings.EqualFold(strings.TrimSpace(code), permission) {
				return true, nil
			}
		}
	}
	return false, nil
}

// permissionForOperation maps an allowlisted write operation to an existing document.* permission name.
// Unknown operations return ok=false and must DENY before Issue.
func permissionForOperation(op writeauthority.Operation) (string, bool) {
	switch op {
	case writeauthority.OpDocumentCreate,
		writeauthority.OpDocumentFileUpload,
		writeauthority.OpDocumentAttachmentCreate,
		writeauthority.OpDocumentAttachmentFinalize,
		writeauthority.OpDocumentReadyForSigning,
		writeauthority.OpDocumentCancel,
		writeauthority.OpDocumentArchive:
		return string(op), true
	default:
		return "", false
	}
}

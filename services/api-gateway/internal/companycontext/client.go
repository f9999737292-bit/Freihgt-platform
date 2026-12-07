package companycontext

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/freight-platform/api-gateway/internal/platform/httpredirect"
	"github.com/freight-platform/api-gateway/internal/routeauth"
)

type UserCompany struct {
	CompanyID   string
	CompanyType string
	RoleCodes   []string
	RoleIDs     []string
}

type IdentityClient struct {
	httpClient *http.Client
	baseURL    string
}

func NewIdentityClient(httpClient *http.Client, identityURL string) *IdentityClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &IdentityClient{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(identityURL, "/"),
	}
}

type listUserCompaniesResponse struct {
	Items []struct {
		CompanyID   string `json:"company_id"`
		CompanyType string `json:"company_type"`
		Roles       []struct {
			RoleID string `json:"role_id"`
			Code   string `json:"code"`
		} `json:"roles"`
	} `json:"items"`
}

func (c *IdentityClient) ListUserCompanies(ctx context.Context, reqCtx routeauth.RequestContext, userID string) ([]UserCompany, error) {
	endpoint := fmt.Sprintf("%s/v1/users/%s/companies?tenant_id=%s&status=ACTIVE", c.baseURL, userID, reqCtx.TenantID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	c.applyHeaders(req, reqCtx)

	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, routeauth.ErrIdentityUnauthorized
	case http.StatusForbidden:
		return nil, routeauth.ErrIdentityForbidden
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("identity service returned %d", resp.StatusCode)
	}

	var payload listUserCompaniesResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	result := make([]UserCompany, 0, len(payload.Items))
	for _, item := range payload.Items {
		roles := make([]string, 0, len(item.Roles))
		roleIDs := make([]string, 0, len(item.Roles))
		for _, role := range item.Roles {
			if code := strings.TrimSpace(role.Code); code != "" {
				roles = append(roles, code)
			}
			if id := strings.TrimSpace(role.RoleID); id != "" {
				roleIDs = append(roleIDs, id)
			}
		}
		result = append(result, UserCompany{
			CompanyID:   item.CompanyID,
			CompanyType: item.CompanyType,
			RoleCodes:   roles,
			RoleIDs:     roleIDs,
		})
	}
	return result, nil
}

type listRolePermissionsResponse struct {
	Items []struct {
		Code string `json:"code"`
	} `json:"items"`
}

// ListRolePermissions returns permission codes assigned to a role via existing identity RBAC.
func (c *IdentityClient) ListRolePermissions(ctx context.Context, reqCtx routeauth.RequestContext, roleID string) ([]string, error) {
	roleID = strings.TrimSpace(roleID)
	if roleID == "" {
		return nil, fmt.Errorf("role_id is required")
	}
	endpoint := fmt.Sprintf("%s/v1/roles/%s/permissions?tenant_id=%s", c.baseURL, roleID, reqCtx.TenantID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	c.applyHeaders(req, reqCtx)

	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, routeauth.ErrIdentityUnauthorized
	case http.StatusForbidden:
		return nil, routeauth.ErrIdentityForbidden
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("identity service returned %d", resp.StatusCode)
	}

	var payload listRolePermissionsResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(payload.Items))
	for _, item := range payload.Items {
		if code := strings.TrimSpace(item.Code); code != "" {
			codes = append(codes, code)
		}
	}
	return codes, nil
}

type listUserRolesResponse struct {
	Items []struct {
		Code      string  `json:"code"`
		CompanyID *string `json:"company_id"`
	} `json:"items"`
}

// ListUserTenantRoles returns tenant-global role codes (company_id absent) for PLATFORM_ADMIN semantics.
func (c *IdentityClient) ListUserTenantRoles(ctx context.Context, reqCtx routeauth.RequestContext, userID string) ([]string, error) {
	endpoint := fmt.Sprintf("%s/v1/users/%s/roles?tenant_id=%s", c.baseURL, userID, reqCtx.TenantID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	c.applyHeaders(req, reqCtx)

	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, routeauth.ErrIdentityUnauthorized
	case http.StatusForbidden:
		return nil, routeauth.ErrIdentityForbidden
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("identity service returned %d", resp.StatusCode)
	}

	var payload listUserRolesResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	codes := make([]string, 0)
	for _, item := range payload.Items {
		if item.CompanyID != nil {
			continue
		}
		if code := strings.TrimSpace(item.Code); code != "" {
			codes = append(codes, code)
		}
	}
	return codes, nil
}

func (c *IdentityClient) do(req *http.Request) (*http.Response, error) {
	if c == nil || c.httpClient == nil || req == nil {
		return nil, httpredirect.ErrRejected
	}
	return httpredirect.Do(c.httpClient, c.baseURL, req)
}

func (c *IdentityClient) applyHeaders(req *http.Request, reqCtx routeauth.RequestContext) {
	if reqCtx.AuthToken != "" {
		req.Header.Set("Authorization", reqCtx.AuthToken)
	}
	if reqCtx.TenantID != "" {
		req.Header.Set("X-Tenant-ID", reqCtx.TenantID)
	}
	if reqCtx.UserID != "" {
		req.Header.Set("X-User-ID", reqCtx.UserID)
	}
}

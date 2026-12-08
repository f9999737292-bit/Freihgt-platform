package writeauthorityissuer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/api-gateway/internal/platform/httpredirect"
)

const (
	parentAuthorityValue = "parent_shipment"
	maxAuthorityBody     = 64 << 10
	defaultAuthorityTTL  = 3 * time.Second
)

// ShipmentAuthorityClient calls shipment-service internal parent-proof endpoint.
type ShipmentAuthorityClient struct {
	httpClient *http.Client
	baseURL    string
	token      string
}

type shipmentParentResponse struct {
	ShipmentID      string   `json:"shipment_id"`
	TenantID        string   `json:"tenant_id"`
	PartyCompanyIDs []string `json:"party_company_ids"`
	ShipmentStatus  string   `json:"shipment_status"`
	Authority       string   `json:"authority"`
}

// NewShipmentAuthorityClient builds a redirect-safe client for the configured shipment base URL.
func NewShipmentAuthorityClient(httpClient *http.Client, baseURL, internalToken string) *ShipmentAuthorityClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultAuthorityTTL}
	}
	return &ShipmentAuthorityClient{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:      strings.TrimSpace(internalToken),
	}
}

func (c *ShipmentAuthorityClient) ProveShipmentParent(ctx context.Context, tenantID, shipmentID, companyID string) (ShipmentParentProof, error) {
	if c == nil || c.httpClient == nil || c.baseURL == "" || c.token == "" {
		return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
	}
	tenantID = strings.TrimSpace(tenantID)
	shipmentID = strings.TrimSpace(shipmentID)
	companyID = strings.TrimSpace(companyID)
	if _, err := uuid.Parse(tenantID); err != nil {
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	}
	if _, err := uuid.Parse(shipmentID); err != nil {
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	}
	if _, err := uuid.Parse(companyID); err != nil {
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	}

	endpoint := fmt.Sprintf("%s/internal/v1/shipments/%s/resource-authority?company_id=%s",
		c.baseURL, url.PathEscape(shipmentID), url.QueryEscape(companyID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
	}
	// Trusted inputs only: configured internal token + verified JWT tenant.
	req.Header.Set("X-Internal-Service-Token", c.token)
	req.Header.Set("X-Tenant-ID", tenantID)

	resp, err := httpredirect.Do(c.httpClient, c.baseURL, req)
	if err != nil {
		// Timeout, cancel, redirect reject/limit, dial errors — fail closed as unavailable.
		return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAuthorityBody+1))
	if err != nil {
		return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
	}
	if len(body) > maxAuthorityBody {
		return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
	}

	switch resp.StatusCode {
	case http.StatusOK:
		// continue
	case http.StatusUnauthorized:
		return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
	case http.StatusForbidden, http.StatusConflict, http.StatusNotFound, http.StatusBadRequest:
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	case http.StatusServiceUnavailable, http.StatusGatewayTimeout, http.StatusBadGateway:
		return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
	default:
		if resp.StatusCode >= 500 {
			return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
		}
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	}

	var payload shipmentParentResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
	}
	return c.validateParentResponse(payload, tenantID, shipmentID, companyID)
}

func (c *ShipmentAuthorityClient) validateParentResponse(payload shipmentParentResponse, tenantID, shipmentID, companyID string) (ShipmentParentProof, error) {
	if !strings.EqualFold(strings.TrimSpace(payload.Authority), parentAuthorityValue) {
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	}
	if !uuidEqual(payload.ShipmentID, shipmentID) || !uuidEqual(payload.TenantID, tenantID) {
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	}
	status := strings.ToUpper(strings.TrimSpace(payload.ShipmentStatus))
	if status == "" || status == "CANCELLED" || status == "DELETED" {
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	}
	parties := make([]string, 0, len(payload.PartyCompanyIDs))
	matched := false
	for _, raw := range payload.PartyCompanyIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, err := uuid.Parse(id); err != nil {
			return ShipmentParentProof{}, ErrResourceAuthorityDenied
		}
		parties = append(parties, id)
		if uuidEqual(id, companyID) {
			matched = true
		}
	}
	if !matched || len(parties) == 0 {
		// Company existence elsewhere is not authority; party set must include company.
		return ShipmentParentProof{}, ErrResourceAuthorityDenied
	}
	return ShipmentParentProof{
		ShipmentID:      shipmentID,
		TenantID:        tenantID,
		PartyCompanyIDs: parties,
		ShipmentStatus:  status,
		Authority:       parentAuthorityValue,
	}, nil
}

func uuidEqual(a, b string) bool {
	pa, errA := uuid.Parse(strings.TrimSpace(a))
	pb, errB := uuid.Parse(strings.TrimSpace(b))
	if errA != nil || errB != nil {
		return false
	}
	return pa == pb
}

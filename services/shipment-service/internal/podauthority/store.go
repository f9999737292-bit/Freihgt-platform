package podauthority

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	LoadAction(ctx context.Context, operatingTenantID, executionID, actionID uuid.UUID) (ActionFacts, error)
	LoadParent(ctx context.Context, tenantID, shipmentID uuid.UUID) (ParentFacts, error)
	EvidencePresent(ctx context.Context, operatingTenantID, executionID, actionID uuid.UUID) (bool, error)
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) LoadAction(ctx context.Context, operatingTenantID, executionID, actionID uuid.UUID) (ActionFacts, error) {
	if s == nil || s.pool == nil {
		return ActionFacts{}, ErrUnavailable
	}
	rows, err := s.pool.Query(ctx, loadActionSQL, operatingTenantID, executionID, actionID)
	if err != nil {
		return ActionFacts{}, ErrUnavailable
	}
	defer rows.Close()
	var found []ActionFacts
	for rows.Next() {
		facts, scanErr := scanAction(rows)
		if scanErr != nil {
			return ActionFacts{}, ErrUnavailable
		}
		found = append(found, facts)
	}
	if err := rows.Err(); err != nil {
		return ActionFacts{}, ErrUnavailable
	}
	if len(found) != 1 {
		return ActionFacts{}, deny(ReasonAuthorityDenied)
	}
	return found[0], nil
}

func (s *PostgresStore) LoadParent(ctx context.Context, tenantID, shipmentID uuid.UUID) (ParentFacts, error) {
	if s == nil || s.pool == nil {
		return ParentFacts{}, ErrUnavailable
	}
	var facts ParentFacts
	var deleted timeScanner
	err := s.pool.QueryRow(ctx, loadParentSQL, shipmentID, tenantID).Scan(
		&facts.ShipmentID,
		&facts.TenantID,
		&facts.Status,
		&deleted,
		&facts.ShipperCompanyID,
		&facts.ConsigneeCompanyID,
		&facts.CarrierCompanyID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ParentFacts{}, deny(ReasonAuthorityDenied)
	}
	if err != nil {
		return ParentFacts{}, ErrUnavailable
	}
	facts.Deleted = deleted.set
	return facts, nil
}

func (s *PostgresStore) EvidencePresent(ctx context.Context, operatingTenantID, executionID, actionID uuid.UUID) (bool, error) {
	if s == nil || s.pool == nil {
		return false, ErrUnavailable
	}
	var present bool
	if err := s.pool.QueryRow(ctx, evidenceSQL, operatingTenantID, executionID, actionID).Scan(&present); err != nil {
		return false, ErrUnavailable
	}
	return present, nil
}

type timeScanner struct{ set bool }

func (t *timeScanner) Scan(src any) error {
	if src == nil {
		t.set = false
		return nil
	}
	t.set = true
	return nil
}

func scanAction(row pgx.Row) (ActionFacts, error) {
	var f ActionFacts
	var shipmentDeleted timeScanner
	var driverDeleted timeScanner
	var vehicleDeleted timeScanner
	var relationshipStatus *string
	var driverStatus *string
	var vehicleStatus *string
	err := row.Scan(
		&f.ShipmentID,
		&f.ShipmentTenantID,
		&f.ShipmentStatus,
		&shipmentDeleted,
		&f.ShipperCompanyID,
		&f.ConsigneeCompanyID,
		&f.SourceCarrierCompanyID,
		&f.ExecutionID,
		&f.OperatingTenantID,
		&f.OperatingCarrierID,
		&f.ExecutionDriverID,
		&f.ExecutionVehicleID,
		&f.RevisionID,
		&f.RevisionStatus,
		&f.ActionID,
		&f.ExecutionStopID,
		&f.ActionShipmentID,
		&f.ActionShipmentTenantID,
		&f.CargoID,
		&f.ActionType,
		&f.ActionStatus,
		&f.ActionVersion,
		&f.ActiveSlotMatches,
		&f.ActionOnActiveRevision,
		&f.RelationshipID,
		&f.RelationshipVersionID,
		&f.PinOperatingCarrierID,
		&f.PinSourceCarrierID,
		&relationshipStatus,
		&f.HeadVersionID,
		&f.DriverRowID,
		&f.DriverTenantID,
		&f.DriverCarrierID,
		&driverStatus,
		&driverDeleted,
		&f.VehicleRowID,
		&f.VehicleTenantID,
		&f.VehicleCarrierID,
		&vehicleStatus,
		&vehicleDeleted,
	)
	if err != nil {
		return ActionFacts{}, err
	}
	f.ShipmentDeleted = shipmentDeleted.set
	f.DriverDeleted = driverDeleted.set
	f.VehicleDeleted = vehicleDeleted.set
	f.RelationshipStatus = textOrEmpty(relationshipStatus)
	f.DriverStatus = textOrEmpty(driverStatus)
	f.VehicleStatus = textOrEmpty(vehicleStatus)
	return f, nil
}

func textOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

const loadActionSQL = `
SELECT
    s.id, s.tenant_id, s.status, s.deleted_at,
    s.shipper_company_id, s.consignee_company_id, s.carrier_company_id,
    e.id, e.operating_tenant_id, e.carrier_company_id, e.driver_id, e.vehicle_id,
    r.id, r.status,
    a.id, a.execution_stop_id, a.shipment_id, a.shipment_tenant_id, a.cargo_id,
    a.action_type, a.status, a.version,
    COALESCE(slot.execution_id = e.id, false),
    (ra.action_id IS NOT NULL),
    pin.relationship_id, pin.relationship_version_id, pin.operating_carrier_company_id, pin.source_company_id,
    h.status, h.current_version_id,
    d.id, d.tenant_id, d.carrier_company_id, d.status, d.deleted_at,
    v.id, v.tenant_id, v.carrier_company_id, v.status, v.deleted_at
FROM transport.transport_execution_actions a
JOIN transport.transport_execution_stops st ON st.id = a.execution_stop_id
JOIN transport.transport_executions e
    ON e.id = st.execution_id AND e.operating_tenant_id = st.operating_tenant_id
JOIN transport.transport_execution_revisions r
    ON r.id = e.current_revision_id AND r.execution_id = e.id AND r.operating_tenant_id = e.operating_tenant_id
JOIN transport.shipments s ON s.id = a.shipment_id AND s.tenant_id = a.shipment_tenant_id
LEFT JOIN transport.transport_execution_active_shipments slot
    ON slot.shipment_tenant_id = a.shipment_tenant_id AND slot.shipment_id = a.shipment_id
LEFT JOIN transport.transport_execution_revision_actions ra
    ON ra.revision_id = r.id AND ra.action_id = a.id
LEFT JOIN transport.transport_execution_carrier_relationship_pins pin
    ON pin.execution_revision_id = r.id
   AND pin.shipment_tenant_id = a.shipment_tenant_id
   AND pin.shipment_id = a.shipment_id
LEFT JOIN company.carrier_relationship_heads h ON h.relationship_id = pin.relationship_id
LEFT JOIN transport.drivers d ON d.id = e.driver_id
LEFT JOIN transport.vehicles v ON v.id = e.vehicle_id
WHERE e.operating_tenant_id = $1 AND e.id = $2 AND a.id = $3
`

const loadParentSQL = `
SELECT id, tenant_id, status, deleted_at, shipper_company_id, consignee_company_id, carrier_company_id
FROM transport.shipments
WHERE id = $1 AND tenant_id = $2
`

const evidenceSQL = `
SELECT EXISTS (
    SELECT 1
    FROM documents.pod_delivery_action_evidence
    WHERE operating_tenant_id = $1 AND execution_id = $2 AND execution_action_id = $3
)
`

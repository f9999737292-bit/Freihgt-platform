package podauthority

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestC1A2CMigrationContract(t *testing.T) {
	up, err := os.ReadFile("../../../../infrastructure/migrations/000108_pod_completed_delivery_evidence_authority.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.ReplaceAll(string(up), "\r\n", "\n")
	if !strings.Contains(body, strings.TrimSpace(EvidenceFunctionSQL)) {
		t.Fatal("000108 function body drifted")
	}
	if !strings.Contains(body, strings.TrimSpace(EvidenceFunctionPrivilegeSQL)) {
		t.Fatal("000108 privilege statements drifted")
	}
	if strings.Contains(strings.ToUpper(body), "GRANT SELECT") || strings.Contains(strings.ToLower(body), "current_setting(") {
		t.Fatal("000108 grants table SELECT or trusts a GUC")
	}
	down, err := os.ReadFile("../../../../infrastructure/migrations/000108_pod_completed_delivery_evidence_authority.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(down), "DROP FUNCTION IF EXISTS transport.pod_completed_delivery_evidence_exists") {
		t.Fatal("000108 down does not drop the function")
	}
}

func TestC1A2CCommandEvidenceReader(t *testing.T) {
	if strings.Contains(strings.ToLower(CommandEvidenceQuery), "http") || strings.Contains(CommandEvidenceQuery, "documents.") {
		t.Fatal("A2C-010 reader query must be the function call only")
	}
	if !strings.Contains(CommandEvidenceQuery, "transport.pod_completed_delivery_evidence_exists") {
		t.Fatal("reader query lost the authority function")
	}
	if strings.Contains(EvidenceFunctionPrivilegeSQL, "GRANT SELECT") {
		t.Fatal("privilege contract granted table SELECT")
	}

	subject := EvidenceSubject{
		OperatingTenantID: uuid.New(),
		ExecutionID:       uuid.New(),
		ExecutionActionID: uuid.New(),
		ShipmentID:        uuid.New(),
		ShipmentTenantID:  uuid.New(),
		CargoID:           uuid.New(),
	}
	if _, err := (CommandEvidenceAuthority{}).CompletedEvidence(context.Background(), subject); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("A2C-008 err=%v", err)
	}

	recorder := &recordingQuerier{err: errors.New("permission denied")}
	if present, err := (CommandEvidenceAuthority{}).CompletedEvidence(ContextWithQuerier(context.Background(), recorder), subject); present || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("A2C-007 present=%v err=%v", present, err)
	}
	if recorder.calls != 1 || recorder.acquired {
		t.Fatalf("A2C-009 calls=%d acquired=%v", recorder.calls, recorder.acquired)
	}

	recorder.err = nil
	recorder.present = true
	present, err := (CommandEvidenceAuthority{}).CompletedEvidence(ContextWithQuerier(context.Background(), recorder), subject)
	if err != nil || !present || recorder.calls != 2 || len(recorder.args) != 6 {
		t.Fatalf("present=%v err=%v calls=%d args=%d", present, err, recorder.calls, len(recorder.args))
	}
}

type recordingQuerier struct {
	calls    int
	present  bool
	err      error
	args     []any
	acquired bool
}

func (q *recordingQuerier) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	q.calls++
	q.args = args
	return rowResult{present: q.present, err: q.err}
}

type rowResult struct {
	present bool
	err     error
}

func (r rowResult) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != 1 {
		return errors.New("scan width")
	}
	flag, ok := dest[0].(*bool)
	if !ok {
		return errors.New("scan type")
	}
	*flag = r.present
	return nil
}

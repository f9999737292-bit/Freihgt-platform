//go:build integration

package latesubmission

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/rfx-service/internal/domain"
)

// RF-001..RF-010: concurrent Submit must not deadlock when the pool is saturated
// and audit runs inside the same transaction that holds FOR UPDATE.

func TestRF001_010_ConcurrentSubmitLimitedPool(t *testing.T) {
	env := setupTestEnvWithMaxConns(t, 4)
	fix := seedBuyerFixture(t, env)
	event, q := seedPublishedEventAfterDeadline(t, env, fix)
	ctx := context.Background()

	created, err := env.lateSvc.CreateRequest(ctx, fix.CarrierAct, event.ID, fix.CarrierID, uuid.NewString(), domain.CreateLateSubmissionRequestInput{
		ReasonCode: domain.LateSubmissionReasonOther, ReasonText: "x", RequestedUntil: time.Now().UTC().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("create late request: %v", err)
	}
	from := time.Now().UTC().Add(-time.Minute)
	until := from.Add(2 * time.Hour)
	approveRequest(t, env, fix, event.ID, created.ID, created.Version, from, until)

	ws, err := env.crSvc.GetWorkspace(ctx, fix.CarrierAct, event.ID, fix.CarrierID)
	if err != nil {
		t.Fatalf("workspace: %v", err)
	}
	saved, err := env.crSvc.SaveAnswers(ctx, fix.CarrierAct, event.ID, fix.CarrierID, domain.AnswerBatchPatchInput{
		ExpectedSaveVersion: ws.Response.SaveVersion,
		Answers:             []domain.AnswerPatchItem{{QuestionID: q.ID, Value: json.RawMessage(`"ok"`)}},
	})
	if err != nil {
		t.Fatalf("save answers: %v", err)
	}
	ws, err = env.crSvc.GetWorkspace(ctx, fix.CarrierAct, event.ID, fix.CarrierID)
	if err != nil {
		t.Fatalf("reload workspace: %v", err)
	}
	_ = saved

	if env.pool.Config().MaxConns != 4 {
		t.Fatalf("RF-001 expected MaxConns=4, got %d", env.pool.Config().MaxConns)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var wins, fails int
		var firstErr error
		const sharedKey = "rf-shared-key"
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				// Same idempotency key: one business mutation, others replay/conflict (RF-007).
				_, err := env.crSvc.Submit(ctx, fix.CarrierAct, event.ID, fix.CarrierID, ws.Response.SaveVersion, sharedKey)
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					wins++
				} else {
					fails++
					if firstErr == nil {
						firstErr = err
					}
				}
			}()
		}
		wg.Wait()
		mu.Lock()
		defer mu.Unlock()
		if wins < 1 {
			t.Errorf("RF-002 expected >=1 business success, wins=%d fails=%d firstErr=%v", wins, fails, firstErr)
		}
		if wins+fails != 4 {
			t.Errorf("RF-003 expected 4 settled outcomes, wins=%d fails=%d", wins, fails)
		}
		if wins != 1 {
			// After first submit, others should conflict / already-submitted, not hang.
			t.Logf("RF-002/003 wins=%d fails=%d (exactly-one preferred; >=1 required)", wins, fails)
		}
	}()

	select {
	case <-done:
	case <-time.After(45 * time.Second):
		t.Fatal("RF-001/RF-009: concurrent submit hung under MaxConns=4 (pool exhaustion with row lock)")
	}

	var submittedCount int
	if err := env.pool.QueryRow(ctx, `
		SELECT count(*) FROM rfx.rfx_responses
		WHERE tenant_id = $1 AND rfx_event_id = $2 AND participant_company_id = $3 AND status = 'SUBMITTED' AND deleted_at IS NULL
	`, fix.TenantID, event.ID, fix.CarrierID).Scan(&submittedCount); err != nil {
		t.Fatalf("count submitted: %v", err)
	}
	if submittedCount != 1 {
		t.Fatalf("RF-002 exactly one business mutation expected, submitted=%d", submittedCount)
	}

	var consumed int
	if err := env.pool.QueryRow(ctx, `
		SELECT count(*) FROM rfx.rfx_late_submission_requests
		WHERE tenant_id = $1 AND rfx_event_id = $2 AND carrier_company_id = $3 AND status = 'CONSUMED'
	`, fix.TenantID, event.ID, fix.CarrierID).Scan(&consumed); err != nil {
		t.Fatalf("count consumed: %v", err)
	}
	if consumed != 1 {
		t.Fatalf("RF-004 late permission consumed exactly once, got %d", consumed)
	}

	// RF-007: same idempotency key must not create a second SUBMITTED row.
	var idemCount int
	if err := env.pool.QueryRow(ctx, `
		SELECT count(*) FROM rfx.rfx_idempotency_records
		WHERE tenant_id = $1 AND idempotency_key = $2
	`, fix.TenantID, "rf-shared-key").Scan(&idemCount); err != nil {
		t.Fatalf("RF-007 idempotency lookup: %v", err)
	}
	if idemCount < 1 {
		t.Fatalf("RF-007 expected stored idempotency record, count=%d", idemCount)
	}
	if err := env.pool.QueryRow(ctx, `
		SELECT count(*) FROM rfx.rfx_responses
		WHERE tenant_id = $1 AND rfx_event_id = $2 AND participant_company_id = $3 AND status = 'SUBMITTED' AND deleted_at IS NULL
	`, fix.TenantID, event.ID, fix.CarrierID).Scan(&submittedCount); err != nil {
		t.Fatalf("recount submitted: %v", err)
	}
	if submittedCount != 1 {
		t.Fatalf("RF-007 must keep exactly one submit, submitted=%d", submittedCount)
	}

	// RF-008 tenant isolation: foreign tenant cannot submit/read this response path.
	_, err = env.crSvc.Submit(ctx, fix.CrossTenant, event.ID, fix.CarrierID, ws.Response.SaveVersion, uuid.NewString())
	if err == nil {
		t.Fatal("RF-008 foreign tenant submit must be denied")
	}
}

func TestRF005_006_SubmitAuditFailureRollback(t *testing.T) {
	env, fix, event, q, saved := seedApprovedLateWindow(t)
	ctx := context.Background()
	_, err := env.crSvc.SaveAnswers(ctx, fix.CarrierAct, event.ID, fix.CarrierID, domain.AnswerBatchPatchInput{
		ExpectedSaveVersion: saved.SaveVersion,
		Answers:             []domain.AnswerPatchItem{{QuestionID: q.ID, Value: json.RawMessage(`"ok"`)}},
	})
	if err != nil {
		t.Fatalf("save answers: %v", err)
	}
	ws, err := env.crSvc.GetWorkspace(ctx, fix.CarrierAct, event.ID, fix.CarrierID)
	if err != nil {
		t.Fatalf("workspace: %v", err)
	}

	env.auditRepo.SetInjectRecordFailure(true)
	t.Cleanup(func() { env.auditRepo.SetInjectRecordFailure(false) })

	_, err = env.crSvc.Submit(ctx, fix.CarrierAct, event.ID, fix.CarrierID, ws.Response.SaveVersion, uuid.NewString())
	if err == nil {
		t.Fatal("RF-005 expected submit audit failure")
	}

	var submittedCount int
	if err := env.pool.QueryRow(ctx, `
		SELECT count(*) FROM rfx.rfx_responses
		WHERE tenant_id = $1 AND id = $2 AND status = 'SUBMITTED' AND deleted_at IS NULL
	`, fix.TenantID, ws.Response.ID).Scan(&submittedCount); err != nil {
		t.Fatalf("count submitted: %v", err)
	}
	if submittedCount != 0 {
		t.Fatalf("RF-005 business mutation must roll back, submitted=%d", submittedCount)
	}

	var auditCount int
	if err := env.pool.QueryRow(ctx, `
		SELECT count(*) FROM rfx.audit_events
		WHERE tenant_id = $1 AND entity_type = 'rfx_response' AND entity_id = $2 AND action = 'response.submitted'
	`, fix.TenantID, ws.Response.ID).Scan(&auditCount); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if auditCount != 0 {
		t.Fatalf("RF-006 orphan audit records after rollback, count=%d", auditCount)
	}

	var consumed int
	if err := env.pool.QueryRow(ctx, `
		SELECT count(*) FROM rfx.rfx_late_submission_requests
		WHERE tenant_id = $1 AND rfx_event_id = $2 AND carrier_company_id = $3 AND status = 'CONSUMED'
	`, fix.TenantID, event.ID, fix.CarrierID).Scan(&consumed); err != nil {
		t.Fatalf("count consumed: %v", err)
	}
	if consumed != 0 {
		t.Fatalf("RF-005 late permission must roll back with submit, consumed=%d", consumed)
	}
}

func TestRF009_010_ConcurrentSubmitRepeatAndCancel(t *testing.T) {
	// 20 concurrent-submit rounds on one isolated DB with MaxConns=4.
	env := setupTestEnvWithMaxConns(t, 4)
	fix := seedBuyerFixture(t, env)
	const repeats = 20
	for n := 0; n < repeats; n++ {
		n := n
		t.Run("round_"+uuid.NewString()[:8], func(t *testing.T) {
			event, q := seedPublishedEventAfterDeadline(t, env, fix)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			created, err := env.lateSvc.CreateRequest(ctx, fix.CarrierAct, event.ID, fix.CarrierID, uuid.NewString(), domain.CreateLateSubmissionRequestInput{
				ReasonCode: domain.LateSubmissionReasonOther, ReasonText: "x", RequestedUntil: time.Now().UTC().Add(24 * time.Hour),
			})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			from := time.Now().UTC().Add(-time.Minute)
			until := from.Add(2 * time.Hour)
			approveRequest(t, env, fix, event.ID, created.ID, created.Version, from, until)
			ws, err := env.crSvc.GetWorkspace(ctx, fix.CarrierAct, event.ID, fix.CarrierID)
			if err != nil {
				t.Fatalf("workspace: %v", err)
			}
			_, err = env.crSvc.SaveAnswers(ctx, fix.CarrierAct, event.ID, fix.CarrierID, domain.AnswerBatchPatchInput{
				ExpectedSaveVersion: ws.Response.SaveVersion,
				Answers:             []domain.AnswerPatchItem{{QuestionID: q.ID, Value: json.RawMessage(`"ok"`)}},
			})
			if err != nil {
				t.Fatalf("save: %v", err)
			}
			ws, err = env.crSvc.GetWorkspace(ctx, fix.CarrierAct, event.ID, fix.CarrierID)
			if err != nil {
				t.Fatalf("reload: %v", err)
			}

			done := make(chan struct{})
			go func() {
				defer close(done)
				var wg sync.WaitGroup
				for i := 0; i < 4; i++ {
					wg.Add(1)
					go func(i int) {
						defer wg.Done()
						key := uuid.NewString()
						if i == 0 {
							key = "repeat-shared-" + event.ID.String()
						}
						_, _ = env.crSvc.Submit(ctx, fix.CarrierAct, event.ID, fix.CarrierID, ws.Response.SaveVersion, key)
					}(i)
				}
				wg.Wait()
			}()

			select {
			case <-done:
			case <-ctx.Done():
				t.Fatalf("RF-009/010 round %d hung or context cancelled without release: %v", n, ctx.Err())
			}

			var submittedCount int
			if err := env.pool.QueryRow(context.Background(), `
				SELECT count(*) FROM rfx.rfx_responses
				WHERE tenant_id = $1 AND rfx_event_id = $2 AND participant_company_id = $3 AND status = 'SUBMITTED' AND deleted_at IS NULL
			`, fix.TenantID, event.ID, fix.CarrierID).Scan(&submittedCount); err != nil {
				t.Fatalf("count: %v", err)
			}
			if submittedCount != 1 {
				t.Fatalf("round %d expected exactly one submit, got %d", n, submittedCount)
			}
		})
	}
}

func TestE7INT28ConcurrentSubmitOneResult_LimitedPool(t *testing.T) {
	// Regression of the CI hang: same assertions as INT28 with MaxConns=4.
	env := setupTestEnvWithMaxConns(t, 4)
	fix := seedBuyerFixture(t, env)
	event, q := seedPublishedEventAfterDeadline(t, env, fix)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	created, err := env.lateSvc.CreateRequest(ctx, fix.CarrierAct, event.ID, fix.CarrierID, uuid.NewString(), domain.CreateLateSubmissionRequestInput{
		ReasonCode: domain.LateSubmissionReasonOther, ReasonText: "x", RequestedUntil: time.Now().UTC().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	from := time.Now().UTC().Add(-time.Minute)
	until := from.Add(2 * time.Hour)
	approveRequest(t, env, fix, event.ID, created.ID, created.Version, from, until)
	ws, err := env.crSvc.GetWorkspace(ctx, fix.CarrierAct, event.ID, fix.CarrierID)
	if err != nil {
		t.Fatalf("workspace: %v", err)
	}
	_, err = env.crSvc.SaveAnswers(ctx, fix.CarrierAct, event.ID, fix.CarrierID, domain.AnswerBatchPatchInput{
		ExpectedSaveVersion: ws.Response.SaveVersion,
		Answers:             []domain.AnswerPatchItem{{QuestionID: q.ID, Value: json.RawMessage(`"ok"`)}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	ws, err = env.crSvc.GetWorkspace(ctx, fix.CarrierAct, event.ID, fix.CarrierID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}

	done := make(chan struct{})
	var wins, fails int
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		var mu sync.Mutex
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				key := "submit-key-" + uuid.NewString()
				if i == 0 {
					key = "shared-key"
				}
				_, err := env.crSvc.Submit(ctx, fix.CarrierAct, event.ID, fix.CarrierID, ws.Response.SaveVersion, key)
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					wins++
				} else {
					fails++
				}
			}(i)
		}
		wg.Wait()
	}()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatalf("INT28 limited-pool hung: %v", ctx.Err())
	}
	if wins < 1 {
		t.Fatalf("expected at least one successful submit, wins=%d fails=%d", wins, fails)
	}
}

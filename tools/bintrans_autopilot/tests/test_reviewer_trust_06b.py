"""H06B audit, stop, and dry-run worker checks. No database and no provider call."""

from __future__ import annotations

import os
import tempfile
import unittest
from pathlib import Path

from bintrans_autopilot.audit_gateway import AuditFinding, AuditPacket
from bintrans_autopilot.postgres_queue import JobLease, JobStatus, QueueError
from bintrans_autopilot.reviewer_trust import SignedApproval, SyntheticTrustRoot
from bintrans_autopilot.supervisor import WorkerObservation
from bintrans_autopilot.tests._harness import open_gateway, open_supervisor
from bintrans_autopilot.worker import AutopilotWorker

SHA = "a" * 40
OTHER = "b" * 40
REPO = "f9999737292-bit/bintrans-autopilot-security-lab"
TASK = "task-06b"
SCOPE = "read_only_ci"
COMMAND = "python -m unittest tools.bintrans_autopilot.tests.test_reviewer_trust_06b"


class _Queue:
    def __init__(self):
        self.autopilot_enabled = False
        self.paid_automation_enabled = False
        self.claims = 0
        self.completes = 0

    def requeue_expired(self, tenant_id: str) -> int:
        del tenant_id
        return 0

    def claim(self, tenant_id: str, owner: str, lease_seconds: int):
        del lease_seconds
        self.claims += 1
        if self.claims > 1:
            return None
        return JobLease("job-1", tenant_id, "token-1", owner, 1, "RUNNING")

    def get_status(self, tenant_id: str, job_id: str) -> JobStatus:
        return JobStatus(job_id, tenant_id, "ping", 1, "RUNNING", 1, 3, "")

    def renew_lease(self, *args):
        del args

    def complete(self, tenant_id: str, job_id: str, owner: str, lease_token: str) -> JobStatus:
        del owner, lease_token
        self.completes += 1
        return JobStatus(job_id, tenant_id, "ping", 1, "SUCCEEDED", 1, 3, "")

    def fail(self, *args, **kwargs):
        del args, kwargs
        raise QueueError("not_used")


class ReviewerTrustTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.root = SyntheticTrustRoot(repository=REPO)
        self.gateway = open_gateway(
            journal_path=Path(self._tmp.name) / "audit.jsonl",
            observed_head=SHA,
        )
        self.gateway.bind_trust(self.root.verifier(task_id=TASK, action_scope=SCOPE))

    def tearDown(self):
        self._tmp.cleanup()

    def _packet(self, approval=None, **overrides):
        values = {
            "commit_sha": SHA,
            "test_command": COMMAND,
            "test_result": "PASS",
            "reviewer": "agent-j",
            "verdict": "PASS",
            "approval": approval,
        }
        values.update(overrides)
        return AuditPacket(**values)

    def test_h06b_001_fake_reviewer_name_is_not_a_credential(self):
        decision = self.gateway.submit(self._packet())
        self.assertEqual(decision.reason, "missing_approval")
        self.assertFalse(decision.reviewer_authenticated)
        self.assertFalse(decision.merge_authorized)

    def test_h06b_002_synthetic_reviewer_is_accepted_without_enabling_runtime(self):
        approval = self.root.issue(commit_sha=SHA, task_id=TASK, action_scope=SCOPE)
        decision = self.gateway.submit(self._packet(approval))
        self.assertEqual(decision.reason, "reviewer_accepted")
        self.assertEqual(decision.finding_gate, "accepted")
        self.assertTrue(decision.reviewer_authenticated)
        self.assertFalse(decision.merge_authorized)
        self.assertFalse(decision.paid_automation_enabled)
        self.assertFalse(decision.production_enabled)
        self.assertFalse(decision.ci_verified)

    def test_h06b_003_worker_signature_cannot_approve(self):
        approval = self.root.issue_as_worker(commit_sha=SHA, task_id=TASK, action_scope=SCOPE)
        decision = self.gateway.submit(self._packet(approval))
        self.assertEqual(decision.reason, "self_approval")
        self.assertFalse(decision.reviewer_authenticated)

    def test_h06b_004_stale_head_is_rejected(self):
        approval = self.root.issue(commit_sha=OTHER, task_id=TASK, action_scope=SCOPE)
        decision = self.gateway.submit(self._packet(approval))
        self.assertEqual(decision.reason, "stale_head")

    def test_h06b_005_wrong_repository_is_rejected(self):
        approval = self.root.issue(
            commit_sha=SHA,
            task_id=TASK,
            action_scope=SCOPE,
            repository="f9999737292-bit/Freihgt-platform",
        )
        decision = self.gateway.submit(self._packet(approval))
        self.assertEqual(decision.reason, "wrong_repository")

    def test_h06b_006_wrong_scope_and_task_are_rejected(self):
        other_scope = self.root.issue(commit_sha=SHA, task_id=TASK, action_scope="deploy")
        other_task = self.root.issue(commit_sha=SHA, task_id="task-other", action_scope=SCOPE)
        self.assertEqual(self.gateway.submit(self._packet(other_scope)).reason, "wrong_scope")
        self.assertEqual(self.gateway.submit(self._packet(other_task)).reason, "wrong_task")

    def test_h06b_007_revoked_approval_is_rejected(self):
        approval = self.root.issue(commit_sha=SHA, task_id=TASK, action_scope=SCOPE)
        self.root.revoke(approval.approval_id)
        decision = self.gateway.submit(self._packet(approval))
        self.assertEqual(decision.reason, "revoked_approval")

    def test_h06b_008_missing_controller_grant_is_rejected(self):
        approval = self.root.issue(commit_sha=SHA, task_id=TASK, action_scope=SCOPE, controller=False)
        decision = self.gateway.submit(self._packet(approval))
        self.assertEqual(decision.reason, "controller_required")
        self.assertFalse(decision.merge_authorized)

    def test_unknown_and_malformed_approvals_are_rejected(self):
        unknown = SignedApproval(REPO, SHA, TASK, SCOPE, "reviewer", "someone-else", "id", "ab" * 32, "cd" * 32)
        issued = self.root.issue(commit_sha=SHA, task_id=TASK, action_scope=SCOPE)
        malformed = SignedApproval(
            issued.repository,
            issued.commit_sha,
            issued.task_id,
            issued.action_scope,
            issued.role,
            issued.key_id,
            issued.approval_id,
            "00" * 32,
            issued.controller_signature,
        )
        self.assertEqual(self.gateway.submit(self._packet(unknown)).reason, "unknown_reviewer")
        self.assertEqual(self.gateway.submit(self._packet(malformed)).reason, "malformed_approval")

    def test_blocking_finding_still_wins_over_a_valid_signature(self):
        approval = self.root.issue(commit_sha=SHA, task_id=TASK, action_scope=SCOPE)
        packet = self._packet(approval, findings=(AuditFinding("J-1", "HIGH", True),))
        decision = self.gateway.submit(packet)
        self.assertEqual(decision.reason, "blocking_severity")
        self.assertFalse(decision.reviewer_authenticated)

    def test_worker_and_supervisor_do_not_hold_the_signer(self):
        root = Path(__file__).resolve().parents[1]
        for name in ("worker.py", "supervisor.py"):
            text = (root / name).read_text(encoding="utf-8")
            self.assertNotIn("reviewer_trust", text)
            self.assertNotIn("bind_trust", text)
            self.assertNotIn("SyntheticTrustRoot", text)
        supervisor = open_supervisor(tenant_id="tenant-a", state_path=Path(self._tmp.name) / "restarts.jsonl")
        self.assertFalse(supervisor.autopilot_enabled)
        self.assertFalse(supervisor.auto_merge_enabled)
        self.assertFalse(supervisor.auto_deploy_enabled)
        self.assertFalse(supervisor.worker_enabled)

    def test_h06b_019_stop_survives_a_new_supervisor(self):
        prior = os.environ.get("AUTOPILOT_EMERGENCY_STOP")
        os.environ["AUTOPILOT_EMERGENCY_STOP"] = "true"
        try:
            first = open_supervisor(tenant_id="tenant-a", state_path=Path(self._tmp.name) / "stop-a.jsonl")
            observation = WorkerObservation("worker-a", "tenant-a", 0, 0, 0, 0, 0)
            self.assertEqual(first.observe(observation).reason, "emergency_stop")
            second = open_supervisor(tenant_id="tenant-a", state_path=Path(self._tmp.name) / "stop-b.jsonl")
            self.assertEqual(second.observe(observation).action, "stop")
        finally:
            if prior is None:
                os.environ.pop("AUTOPILOT_EMERGENCY_STOP", None)
            else:
                os.environ["AUTOPILOT_EMERGENCY_STOP"] = prior

    def test_h06b_020_and_021_one_claim_is_not_completed_twice(self):
        queue = _Queue()
        worker = AutopilotWorker(queue, lambda: None, mode="dry_run", tenant_id="tenant-a", owner="worker-a", allow={"ping"})
        self.assertEqual(worker.run_once(), "completed")
        self.assertEqual(worker.run_once(), "idle")
        self.assertEqual(queue.completes, 1)
        self.assertEqual(queue.claims, 2)
        self.assertFalse(worker.autopilot_enabled)

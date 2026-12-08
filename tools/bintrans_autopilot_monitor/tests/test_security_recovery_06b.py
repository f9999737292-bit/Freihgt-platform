"""H06B ledger, STOP, and adapter checks. Offline only."""

from __future__ import annotations

import sqlite3
import sys
import tempfile
import threading
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "src"))

from bintrans_monitor.budget_gate import (  # noqa: E402
    AdapterResult,
    BudgetDeny,
    BudgetGate,
    DispatchRequest,
    FakeDispatchAdapter,
    backup_ledger,
    initialize_campaign,
    restore_ledger,
)
from bintrans_monitor.dispatch_adapter import (  # noqa: E402
    CredentialProvider,
    DispatchNotSent,
    GitHubDispatchAdapter,
    OfflineTransport,
    RealGitHubTransport,
    TrustedRefBinding,
)

SHA = "ab" * 20
REPO = "example/budget-lab"
WORKFLOW = "monitor-budget"
REF = "refs/heads/main"


def _request(dispatch_id: str, **overrides: object) -> DispatchRequest:
    values = {
        "dispatch_id": dispatch_id,
        "idempotency_key": dispatch_id + "-key",
        "repository": REPO,
        "workflow": WORKFLOW,
        "expected_sha": SHA,
        "job_count": 1,
        "per_job_minutes": 10,
        "paid_ai_calls": 0,
        "run_attempt": 1,
        "campaign_id": "camp-1",
    }
    values.update(overrides)
    return DispatchRequest(**values)  # type: ignore[arg-type]


class _Flip:
    def __init__(self, gate: BudgetGate):
        self.gate = gate
        self.calls = 0

    def dispatch(self, request, binding=None):
        del request, binding
        self.calls += 1
        self.gate.set_emergency_stop("on")
        return AdapterResult("accepted", "run-flip", 1, SHA)


class SecurityRecoveryTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name) / "root"
        self.root.mkdir()
        self.path = self.root / "ledger.sqlite"
        initialize_campaign(
            self.path,
            campaign_id="camp-1",
            repository=REPO,
            workflow=WORKFLOW,
            expected_sha=SHA,
        )
        self.gate = BudgetGate.open(self.path)
        self.gate.set_emergency_stop("off")

    def tearDown(self):
        try:
            self.gate.close()
        except sqlite3.ProgrammingError:
            pass
        self._tmp.cleanup()

    def test_h06b_009_two_connections_reserve_without_oversubscribe(self):
        results: list[str] = []

        def reserve(dispatch_id: str) -> None:
            gate = BudgetGate.open(self.path)
            try:
                gate.reserve(_request(dispatch_id))
                results.append("ok")
            except BudgetDeny as exc:
                results.append(exc.code)
            finally:
                gate.close()

        threads = (
            threading.Thread(target=reserve, args=("d1",)),
            threading.Thread(target=reserve, args=("d2",)),
        )
        for thread in threads:
            thread.start()
        for thread in threads:
            thread.join()
        self.assertEqual(sorted(results), ["concurrent_run", "ok"])
        self.assertEqual(self.gate.available_minutes(), 49)

    def test_h06b_010_budget_exhaustion_fails_closed(self):
        for index in range(5):
            request = _request(f"spent-{index}")
            self.gate.reserve(request)
            self.gate.dispatch(request, FakeDispatchAdapter(AdapterResult("accepted", f"run-{index}", 1, SHA)))
            self.gate.reconcile(
                request.dispatch_id,
                [{"job_id": "job", "minutes": 11, "conclusion": "success"}],
                run_id=f"run-{index}",
                run_attempt=1,
            )
        self.assertEqual(self.gate.available_minutes(), 5)
        with self.assertRaises(BudgetDeny) as caught:
            self.gate.reserve(_request("overflow"))
        self.assertEqual(caught.exception.code, "insufficient_minutes")

    def test_h06b_011_duplicate_dispatch_id_is_rejected(self):
        self.gate.reserve(_request("same"))
        with self.assertRaises(BudgetDeny):
            self.gate.reserve(_request("same"))

    def test_h06b_013_backup_contains_the_committed_reservation(self):
        self.gate.reserve(_request("kept"))
        destination = self.root / "backup.sqlite"
        backup_ledger(self.path, destination, self.root)
        connection = sqlite3.connect(destination)
        try:
            row = connection.execute(
                "SELECT dispatch_id, status, reserved_minutes FROM dispatches"
            ).fetchone()
        finally:
            connection.close()
        self.assertEqual(row, ("kept", "RESERVED", 11))

    def test_h06b_014_restored_ledger_cannot_reserve_again(self):
        self.gate.reserve(_request("old"))
        backup = self.root / "old.sqlite"
        backup_ledger(self.path, backup, self.root)
        self.gate.close()
        restore_ledger(backup, self.path, self.root, expected_campaign_id="camp-1")
        self.gate = BudgetGate.open(self.path)
        self.assertEqual(self.gate.recovery_state(), "RECOVERY_REQUIRED")
        self.gate.set_emergency_stop("off")
        with self.assertRaises(BudgetDeny) as caught:
            self.gate.reserve(_request("after-restore"))
        self.assertEqual(caught.exception.code, "recovery_required")

    def test_h06b_015_corrupt_backup_fails_closed(self):
        broken = self.root / "broken.sqlite"
        broken.write_bytes(b"not a database")
        with self.assertRaises(BudgetDeny) as caught:
            restore_ledger(broken, self.root / "restored.sqlite", self.root, expected_campaign_id="camp-1")
        self.assertEqual(caught.exception.code, "corrupted_ledger")

    def test_h06b_016_stop_before_dispatch_makes_no_adapter_call(self):
        request = _request("stopped")
        self.gate.reserve(request)
        self.gate.set_emergency_stop("on")
        adapter = _Flip(self.gate)
        with self.assertRaises(BudgetDeny) as caught:
            self.gate.dispatch(request, adapter)
        self.assertEqual(caught.exception.code, "emergency_stop")
        self.assertEqual(adapter.calls, 0)

    def test_h06b_017_and_018_stop_after_the_adapter_entered_holds_unknown(self):
        request = _request("race")
        self.gate.reserve(request)
        adapter = _Flip(self.gate)
        with self.assertRaises(BudgetDeny) as caught:
            self.gate.dispatch(request, adapter)
        self.assertEqual(caught.exception.code, "dispatch_unknown")
        self.assertEqual(adapter.calls, 1)
        held = self.gate._require("race")
        self.assertEqual(held["status"], "DISPATCH_UNKNOWN")
        self.assertTrue(self.gate.blocked())
        with self.assertRaises(BudgetDeny) as nxt:
            self.gate.reserve(_request("later"))
        self.assertEqual(nxt.exception.code, "emergency_stop")

    def test_h06b_019_reopen_keeps_stop(self):
        self.gate.set_emergency_stop("on")
        self.gate.close()
        self.gate = BudgetGate.open(self.path)
        with self.assertRaises(BudgetDeny) as caught:
            self.gate.reserve(_request("after-restart"))
        self.assertEqual(caught.exception.code, "emergency_stop")

    def test_h06b_023_and_024_wrong_repository_and_branch_never_post(self):
        transport = OfflineTransport(lambda method, path, body: (_ for _ in ()).throw(AssertionError("network")))
        adapter = GitHubDispatchAdapter(
            transport,
            repository=REPO,
            workflow=WORKFLOW,
            allowed_ref=REF,
            expected_sha=SHA,
        )
        binding = TrustedRefBinding(REF, SHA, REPO, WORKFLOW)
        with self.assertRaises(DispatchNotSent) as foreign:
            adapter.dispatch(_request("foreign", repository="f9999737292-bit/Freihgt-platform"), binding)
        self.assertEqual(foreign.exception.code, "repository_rejected")
        other = TrustedRefBinding("refs/heads/other", SHA, REPO, WORKFLOW)
        with self.assertRaises(DispatchNotSent) as branch:
            adapter.dispatch(_request("branch"), other)
        self.assertEqual(branch.exception.code, "sha_unbound")
        self.assertEqual(transport.calls, [])

    def test_h06b_028_and_029_paid_dispatch_and_live_transport_stay_closed(self):
        with self.assertRaises(BudgetDeny) as caught:
            self.gate.reserve(_request("paid", provider_billed=True))
        self.assertEqual(caught.exception.code, "provider_cap_unproven")
        with self.assertRaises(BudgetDeny) as live:
            RealGitHubTransport().exchange("POST", "/repos/example/budget-lab", {})
        self.assertEqual(live.exception.code, "real_transport_disabled")
        with self.assertRaises(BudgetDeny) as secret:
            CredentialProvider().live_secret()
        self.assertEqual(secret.exception.code, "live_credentials_absent")

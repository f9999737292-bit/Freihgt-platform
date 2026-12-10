"""Synthetic read-only transport checks. No live GitHub call is made."""

from __future__ import annotations

import io
import json
import os
import runpy
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "src"))

from bintrans_monitor.cli import main as cli_main  # noqa: E402
from bintrans_monitor.engine import (  # noqa: E402
    EXIT_CI_NOT_SUCCESS,
    EXIT_EMERGENCY_STOP,
    EXIT_REPORT_CLEAR,
    EXIT_SECURITY,
    EXIT_UNKNOWN,
    EXPECTED_REPOSITORY,
    MonitorError,
    StopSource,
)
from bintrans_monitor.read_only import (  # noqa: E402
    API_HOST,
    DisabledLiveExchange,
    DocumentExchange,
    Limits,
    MockClock,
    ReadOnlySession,
    Shutdown,
    SyntheticReadCredential,
    authorize,
    canonical_jobs,
    canonical_run,
    task_proposal,
)

SHA = "0755e2f29c92a96fdf14c4444aa8e3d815c17619"
OTHER_SHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
RUN_ID = 45708990001
SECRET = "synthetic-read-only"


def run_body(conclusion="success", attempt=1, sha=SHA, run_id=RUN_ID, repository=None):
    body = {
        "id": run_id,
        "name": "CI",
        "head_sha": sha,
        "status": "completed",
        "conclusion": conclusion,
        "run_attempt": attempt,
    }
    if repository is not None:
        body["repository"] = repository
    return body


def page_body(conclusion="success", attempt=1, sha=SHA, run_id=RUN_ID, name="docs-only-placeholder", job_id=90001):
    return {
        "total_count": 1,
        "jobs": [
            {
                "id": job_id,
                "run_id": run_id,
                "name": name,
                "status": "completed",
                "conclusion": conclusion,
                "head_sha": sha,
                "run_attempt": attempt,
            }
        ],
    }


class ScriptedExchange:
    def __init__(self, script):
        self.script = list(script)
        self.calls = []
        self.timeouts = []
        self.headers = []

    def exchange(self, method, url, *, headers, timeout):
        self.calls.append((method, url))
        self.timeouts.append(timeout)
        self.headers.append(dict(headers))
        item = self.script.pop(0)
        if isinstance(item, Exception):
            raise item
        return item


class ReadOnlyTests(unittest.TestCase):
    def _session(self, exchange, **kwargs):
        return ReadOnlySession(exchange, credential=SyntheticReadCredential(SECRET), **kwargs)

    def _classify(self, conclusion="success", sha=SHA, expected=SHA, attempt=1, job_attempt=None):
        run = run_body(conclusion, attempt, sha)
        page = page_body(conclusion, job_attempt if job_attempt is not None else attempt, sha)
        return self._session(DocumentExchange(run, [page])).classify(RUN_ID, expected, StopSource("false"))

    def _cli(self, args, stop="false"):
        saved = os.environ.get("AUTOPILOT_EMERGENCY_STOP")
        buffer = io.StringIO()
        try:
            if stop is None:
                os.environ.pop("AUTOPILOT_EMERGENCY_STOP", None)
            else:
                os.environ["AUTOPILOT_EMERGENCY_STOP"] = stop
            with redirect_stdout(buffer):
                code = cli_main(args)
        finally:
            if saved is None:
                os.environ.pop("AUTOPILOT_EMERGENCY_STOP", None)
            else:
                os.environ["AUTOPILOT_EMERGENCY_STOP"] = saved
        return code, buffer.getvalue()

    def _files(self, run, page):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        root = Path(directory.name)
        (root / "run.json").write_text(json.dumps(run), encoding="utf-8")
        (root / "jobs-1.json").write_text(json.dumps(page), encoding="utf-8")
        return [
            "--api-run",
            str(root / "run.json"),
            "--api-jobs-dir",
            str(root),
            "--run-id",
            str(RUN_ID),
            "--expected-sha",
            SHA,
            "--repository",
            EXPECTED_REPOSITORY,
        ]

    def test_h_ro_001_explicit_command_required(self):
        code, output = self._cli(["read-only"])
        self.assertEqual(code, EXIT_UNKNOWN)
        self.assertIn("classifier_failed", output)
        flags = self._files(run_body(), page_body())
        code, output = self._cli(["read-only", *flags])
        self.assertEqual(code, EXIT_REPORT_CLEAR)
        self.assertIn('"classification":"SUCCESS"', output)

    def test_h_ro_002_empty_argv_rejected(self):
        code, output = self._cli([])
        self.assertEqual(code, EXIT_SECURITY)
        self.assertIn("empty_argv", output)
        self.assertNotIn("LAUNCHED", output)

    def test_h_ro_003_get_allowlisted_request_accepted(self):
        url = canonical_run(RUN_ID)
        self.assertEqual(authorize("GET", url), url)
        report = self._classify()
        self.assertEqual(report.ci_result, "SUCCESS")

    def test_h_ro_004_post_rejected(self):
        with self.assertRaises(MonitorError) as caught:
            authorize("POST", canonical_run(RUN_ID))
        self.assertEqual(str(caught.exception), "method_rejected")

    def test_h_ro_005_put_rejected(self):
        with self.assertRaises(MonitorError) as caught:
            authorize("PUT", canonical_run(RUN_ID))
        self.assertEqual(str(caught.exception), "method_rejected")

    def test_h_ro_006_patch_rejected(self):
        with self.assertRaises(MonitorError) as caught:
            authorize("PATCH", canonical_jobs(RUN_ID, 1))
        self.assertEqual(str(caught.exception), "method_rejected")

    def test_h_ro_007_delete_rejected(self):
        with self.assertRaises(MonitorError) as caught:
            authorize("DELETE", canonical_run(RUN_ID))
        self.assertEqual(str(caught.exception), "method_rejected")

    def test_h_ro_008_workflow_dispatch_endpoint_rejected(self):
        url = f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}/actions/workflows/ci/dispatches"
        with self.assertRaises(MonitorError) as caught:
            authorize("GET", url)
        self.assertEqual(str(caught.exception), "endpoint_rejected")

    def test_h_ro_009_workflow_rerun_endpoint_rejected(self):
        url = f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}/actions/runs/{RUN_ID}/rerun"
        with self.assertRaises(MonitorError) as caught:
            authorize("GET", url)
        self.assertEqual(str(caught.exception), "endpoint_rejected")

    def test_h_ro_010_foreign_repository_rejected(self):
        url = f"https://{API_HOST}/repos/other/repo/actions/runs/{RUN_ID}"
        with self.assertRaises(MonitorError) as caught:
            authorize("GET", url)
        self.assertEqual(str(caught.exception), "repository_rejected")

    def test_h_ro_011_arbitrary_url_rejected(self):
        with self.assertRaises(MonitorError) as caught:
            authorize("GET", "https://evil.example/repos/x/actions/runs/1")
        self.assertEqual(str(caught.exception), "host_rejected")

    def test_h_ro_012_foreign_redirect_rejected(self):
        exchange = ScriptedExchange([(302, {"location": "https://evil.example/collect"}, b"")])
        session = self._session(exchange)
        with self.assertRaises(MonitorError) as caught:
            session.fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "redirect_rejected")
        self.assertEqual(exchange.calls, [("GET", canonical_run(RUN_ID))])

    def test_h_ro_013_credential_not_forwarded_to_foreign_host(self):
        exchange = ScriptedExchange([(302, {"location": "https://evil.example/collect"}, b"")])
        session = self._session(exchange)
        with self.assertRaises(MonitorError):
            session.fetch_run(RUN_ID)
        self.assertEqual(len(exchange.headers), 1)
        self.assertNotIn("evil.example", exchange.calls[0][1])
        self.assertTrue(exchange.headers[0]["Authorization"].startswith("Bearer "))

    def test_h_ro_014_exact_commit_sha_binding(self):
        report = self._classify(expected=OTHER_SHA)
        self.assertEqual(report.error, "sha_rejected")
        self.assertNotEqual(report.ci_result, "SUCCESS")
        matched = self._classify()
        self.assertEqual(matched.observations[0]["head_sha"], SHA)

    def test_h_ro_015_run_attempt_preserved(self):
        report = self._classify(attempt=2, job_attempt=2)
        self.assertEqual(report.observations[0]["run_attempt"], 2)
        self.assertEqual(report.ci_result, "SUCCESS")

    def test_h_ro_016_malformed_response_rejected(self):
        exchange = ScriptedExchange([(200, {}, b"{")])
        with self.assertRaises(MonitorError) as caught:
            self._session(exchange).fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "malformed_json")

    def test_h_ro_017_unauthorized_fails_closed_without_retry(self):
        for status in (401, 403):
            exchange = ScriptedExchange([(status, {}, b"{}"), (200, {}, b"{}")])
            with self.assertRaises(MonitorError) as caught:
                self._session(exchange).fetch_run(RUN_ID)
            self.assertEqual(str(caught.exception), "unauthorized")
            self.assertEqual(len(exchange.calls), 1)

    def test_h_ro_018_rate_limit_handling_bounded(self):
        body = json.dumps(run_body()).encode("utf-8")
        exchange = ScriptedExchange([(429, {}, b"{}"), (429, {}, b"{}"), (200, {}, body)])
        clock = MockClock()
        session = self._session(exchange, clock=clock, limits=Limits(max_retries=2, max_backoff=4))
        document = session.fetch_run(RUN_ID)
        self.assertEqual(document["id"], RUN_ID)
        self.assertEqual(len(exchange.calls), 3)
        self.assertEqual(clock.sleeps, [1.0, 2.0])
        exhausted = ScriptedExchange([(429, {}, b"{}")] * 3)
        with self.assertRaises(MonitorError) as caught:
            self._session(exhausted, limits=Limits(max_retries=2)).fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "rate_limited")
        self.assertEqual(len(exhausted.calls), 3)

    def test_h_ro_019_retry_count_bounded(self):
        exchange = ScriptedExchange([(500, {}, b"{}")] * 4)
        with self.assertRaises(MonitorError) as caught:
            self._session(exchange, limits=Limits(max_retries=2)).fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "unavailable")
        self.assertEqual(len(exchange.calls), 3)

    def test_h_ro_020_request_timeout_enforced(self):
        exchange = ScriptedExchange([TimeoutError()] * 3)
        session = self._session(exchange, limits=Limits(max_retries=2, timeout=5))
        with self.assertRaises(MonitorError) as caught:
            session.fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "timeout")
        self.assertEqual(exchange.timeouts, [5, 5, 5])

    def test_h_ro_021_oversized_response_rejected(self):
        exchange = ScriptedExchange([(200, {}, b"x" * 300)])
        with self.assertRaises(MonitorError) as caught:
            self._session(exchange, limits=Limits(max_bytes=128)).fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "oversized")

    def test_h_ro_022_credential_redaction(self):
        exchange = ScriptedExchange([(200, {}, f"token {SECRET}".encode("utf-8"))])
        with self.assertRaises(MonitorError) as caught:
            self._session(exchange).fetch_run(RUN_ID)
        self.assertNotIn(SECRET, str(caught.exception))
        self.assertIn("REDACTED", str(caught.exception))

    def test_h_ro_023_no_paid_dispatch_available(self):
        source = Path(ROOT / "src" / "bintrans_monitor" / "read_only.py").read_text(encoding="utf-8")
        self.assertNotIn("dispatch_adapter", source)
        report = self._classify("failure")
        self.assertEqual(report.cursor_calls, 0)
        self.assertEqual(report.github_mutations, 0)
        self.assertIsNone(task_proposal(report))

    def test_h_ro_024_no_repository_mutation_available(self):
        url = f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}/contents/README.md"
        with self.assertRaises(MonitorError):
            authorize("GET", url)
        report = self._classify()
        self.assertEqual(report.github_mutations, 0)

    def test_h_ro_025_no_merge_or_deployment(self):
        for suffix in ("/merges", "/deployments"):
            url = f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}{suffix}"
            with self.assertRaises(MonitorError) as caught:
                authorize("GET", url)
            self.assertEqual(str(caught.exception), "endpoint_rejected")

    def test_h_ro_026_fixture_mode_preserved(self):
        flags = self._files(run_body(), page_body())
        code, output = self._cli(flags)
        self.assertEqual(code, EXIT_REPORT_CLEAR)
        self.assertIn('"classification":"SUCCESS"', output)

    def test_h_ro_027_failure_classification(self):
        report = self._classify("failure")
        self.assertEqual(report.ci_result, "FAILURE")
        self.assertEqual(report.exit_code, EXIT_CI_NOT_SUCCESS)
        self.assertEqual(report.observations[0]["job_name"], "docs-only-placeholder")

    def test_h_ro_028_task_proposal_has_no_execution_authority(self):
        executed = []
        report = self._classify("failure")
        proposal = task_proposal(report)
        self.assertIsNone(proposal)
        self.assertEqual(executed, [])
        self.assertEqual(report.actions, [])

    def test_h_ro_029_shutdown_prevents_further_polling(self):
        exchange = ScriptedExchange([(200, {}, json.dumps(run_body()).encode("utf-8"))])
        shutdown = Shutdown()
        session = self._session(exchange, shutdown=shutdown)
        shutdown.request()
        with self.assertRaises(MonitorError) as caught:
            session.fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "shutdown")
        self.assertEqual(exchange.calls, [])

    def test_h_ro_030_live_network_disabled_by_default(self):
        session = ReadOnlySession()
        self.assertIsInstance(session.exchange, DisabledLiveExchange)
        with self.assertRaises(MonitorError) as caught:
            session.fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "live_transport_disabled")
        source = Path(ROOT / "src" / "bintrans_monitor" / "read_only.py").read_text(encoding="utf-8")
        self.assertNotIn("urlopen", source)
        self.assertNotIn("import socket", source)

    def test_h_ro_031_module_entrypoint_invokes_main(self):
        flags = self._files(run_body(), page_body())
        argv = sys.argv
        saved = os.environ.get("AUTOPILOT_EMERGENCY_STOP")
        sys.argv = ["bintrans_monitor.cli", "read-only", *flags]
        os.environ["AUTOPILOT_EMERGENCY_STOP"] = "false"
        buffer = io.StringIO()
        try:
            with redirect_stdout(buffer):
                with self.assertRaises(SystemExit) as caught:
                    runpy.run_module("bintrans_monitor.cli", run_name="__main__")
        finally:
            sys.argv = argv
            if saved is None:
                os.environ.pop("AUTOPILOT_EMERGENCY_STOP", None)
            else:
                os.environ["AUTOPILOT_EMERGENCY_STOP"] = saved
        self.assertEqual(caught.exception.code, EXIT_REPORT_CLEAR)
        self.assertIn('"classification":"SUCCESS"', buffer.getvalue())

    def test_h_ro_032_empty_argv_cannot_reach_dispatch(self):
        before = "bintrans_autopilot" in sys.modules
        code, output = self._cli(["dispatch"])
        self.assertEqual(code, EXIT_SECURITY)
        self.assertIn("unknown_command", output)
        self.assertEqual("bintrans_autopilot" in sys.modules, before)
        code, output = self._cli([])
        self.assertIn("empty_argv", output)
        self.assertNotIn("bintrans_autopilot", output)

    def test_h_ro_033_encoded_endpoint_bypass_rejected(self):
        encoded = (
            f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}/actions/runs/{RUN_ID}/%2e%2e/dispatches"
        )
        with self.assertRaises(MonitorError) as caught:
            authorize("GET", encoded)
        self.assertEqual(str(caught.exception), "encoded_path_rejected")
        dotted = f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}/actions/runs/{RUN_ID}/jobs/../dispatches"
        with self.assertRaises(MonitorError) as caught:
            authorize("GET", dotted)
        self.assertEqual(str(caught.exception), "endpoint_rejected")

    def test_h_ro_034_pagination_cannot_leave_scope(self):
        body = json.dumps(page_body()).encode("utf-8")
        link = f'<{f"https://evil.example/repos/{EXPECTED_REPOSITORY}/actions/runs/{RUN_ID}/jobs?per_page=100&page=2"}>; rel="next"'
        exchange = ScriptedExchange([(200, {"link": link}, body)])
        with self.assertRaises(MonitorError) as caught:
            self._session(exchange).fetch_jobs(RUN_ID)
        self.assertEqual(str(caught.exception), "pagination_rejected")
        self.assertEqual(len(exchange.calls), 1)
        self.assertNotIn("evil.example", exchange.calls[0][1])

    def test_h_ro_035_response_repository_mismatch_rejected(self):
        run = run_body(repository={"full_name": "other/repo"})
        exchange = DocumentExchange(run, [page_body()])
        with self.assertRaises(MonitorError) as caught:
            self._session(exchange).fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "repository_mismatch")

    def test_h_ro_036_response_run_attempt_mismatch_rejected(self):
        run = run_body(attempt=1)
        page = page_body(attempt=2)
        with self.assertRaises(MonitorError) as caught:
            self._session(DocumentExchange(run, [page])).classify(RUN_ID, SHA, StopSource("false"))
        self.assertEqual(str(caught.exception), "attempt_mismatch")

    def test_h_ro_037_synthetic_failure_fixture_classified(self):
        report = self._classify("failure")
        self.assertEqual(report.ci_result, "FAILURE")
        self.assertEqual(report.observations[0]["conclusion"], "failure")
        self.assertNotEqual(report.ci_result, "SUCCESS")

    def test_h_ro_038_task_proposal_cannot_trigger_execution(self):
        report = self._classify("failure")
        self.assertIsNone(task_proposal(report))
        self.assertEqual(report.actions, [])
        self.assertEqual(report.retries, 0)
        self.assertFalse(report.untrusted_text_executed)

    def test_h_ro_039_emergency_stop_remains_effective(self):
        flags = self._files(run_body(), page_body())
        for value in (None, "true", "no"):
            code, output = self._cli(["read-only", *flags], stop=value)
            self.assertEqual(code, EXIT_EMERGENCY_STOP, value)
            self.assertIn("DENIED", output)
        allowed, output = self._cli(["read-only", *flags], stop="false")
        self.assertEqual(allowed, EXIT_REPORT_CLEAR)
        self.assertNotIn("LAUNCHED", output)

    def test_h_ro_040_live_network_unavailable_by_default(self):
        with self.assertRaises(MonitorError) as caught:
            ReadOnlySession().fetch_jobs(RUN_ID)
        self.assertEqual(str(caught.exception), "live_transport_disabled")

    def test_cancelled_unknown_and_missing_jobs(self):
        cancelled = self._classify("cancelled")
        self.assertEqual(cancelled.ci_result, "CANCELLED")
        unknown = self._classify("mystery")
        self.assertEqual(unknown.ci_result, "UNKNOWN")
        self.assertEqual(unknown.exit_code, EXIT_UNKNOWN)
        empty = page_body()
        empty["jobs"] = []
        empty["total_count"] = 0
        report = self._session(DocumentExchange(run_body(), [empty])).classify(RUN_ID, SHA, StopSource("false"))
        self.assertEqual(report.error, "jobs_empty")
        self.assertNotEqual(report.ci_result, "SUCCESS")


if __name__ == "__main__":
    unittest.main()

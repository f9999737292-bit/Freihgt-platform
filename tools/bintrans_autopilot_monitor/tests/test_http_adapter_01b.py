"""Synthetic HTTP adapter checks. No connection to api.github.com is opened."""

from __future__ import annotations

import json
import os
import ssl
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "src"))

from bintrans_monitor.engine import EXPECTED_REPOSITORY, MonitorError, StopReading, StopSource  # noqa: E402
from bintrans_monitor.http_adapter import (  # noqa: E402
    CONNECT_TIMEOUT,
    MAX_HEADER_BYTES,
    READ_TIMEOUT,
    DisabledConnector,
    PreparedRequest,
    ReadOnlyHttpAdapter,
    StdlibHttpsConnector,
    assert_public_destination,
    perform_https_get,
    read_bounded,
    required_tls_context,
    stdlib_connection_factory,
)
from bintrans_monitor.read_only import (  # noqa: E402
    API_HOST,
    DisabledLiveExchange,
    Limits,
    MockClock,
    ReadOnlySession,
    SyntheticReadCredential,
    canonical_jobs,
    canonical_run,
)

SHA = "0755e2f29c92a96fdf14c4444aa8e3d815c17619"
RUN_ID = 45708990001
SECRET = "synthetic-read-only"
JSON_HEADERS = {"Content-Type": "application/json"}


def approved(path: str) -> str:
    return f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}{path}"


class Spy:
    def __init__(self, result=(200, JSON_HEADERS, b"{}")):
        self.calls = []
        self.result = result

    def send(self, request):
        self.calls.append(request)
        if isinstance(self.result, Exception):
            raise self.result
        if callable(self.result):
            return self.result(request)
        return self.result


class FlipStop:
    def __init__(self, value="false"):
        self.value = value

    def read(self):
        return StopReading(self.value)


class FakeSock:
    def __init__(self):
        self.timeout = None

    def settimeout(self, value):
        self.timeout = value


class FakeResponse:
    def __init__(self, status=200, headers=None, reads=None, infinite=False):
        self.status = status
        self.headers = headers if headers is not None else dict(JSON_HEADERS)
        self._reads = list(reads or [b"{}"])
        self.infinite = infinite
        self.calls = 0

    def read(self, n):
        self.calls += 1
        if self.infinite:
            return b"x" * n
        if not self._reads:
            return b""
        chunk = self._reads.pop(0)
        return chunk[:n]


class FakeConn:
    def __init__(self, response=None, connect_error=None, response_error=None):
        self.response = response or FakeResponse()
        self.connect_error = connect_error
        self.response_error = response_error
        self.sock = FakeSock()
        self.requested = None
        self.closed = False
        self.connects = 0

    def connect(self):
        self.connects += 1
        if self.connect_error is not None:
            raise self.connect_error

    def request(self, method, target, headers=None):
        self.requested = (method, target, headers)

    def getresponse(self):
        if self.response_error is not None:
            raise self.response_error
        return self.response

    def close(self):
        self.closed = True


class HttpAdapterTests(unittest.TestCase):
    def setUp(self):
        self.spy = Spy()
        self.adapter = ReadOnlyHttpAdapter(self.spy, stop=StopSource("false"), limits=Limits())

    def exchange(self, method, url):
        return self.adapter.exchange(method, url, headers={"Authorization": "Bearer " + SECRET}, timeout=5)

    def assert_blocked(self, method, url):
        with self.assertRaises(MonitorError):
            self.exchange(method, url)
        self.assertEqual(self.spy.calls, [])

    def prepared(self, **kwargs):
        values = {
            "method": "GET",
            "url": canonical_run(RUN_ID),
            "headers": {"Authorization": "Bearer " + SECRET, "Accept-Encoding": "identity"},
            "connect_timeout": CONNECT_TIMEOUT,
            "read_timeout": READ_TIMEOUT,
            "max_bytes": 262_144,
            "max_header_bytes": MAX_HEADER_BYTES,
        }
        values.update(kwargs)
        return PreparedRequest(**values)

    def test_h_http_001_valid_get(self):
        status, headers, body = self.exchange("GET", canonical_run(RUN_ID))
        self.assertEqual(status, 200)
        self.assertEqual(body, b"{}")
        self.assertEqual(len(self.spy.calls), 1)
        request = self.spy.calls[0]
        self.assertEqual(request.method, "GET")
        self.assertEqual(request.url, canonical_run(RUN_ID))
        self.assertEqual(headers["Content-Type"], "application/json")

    def test_h_http_002_post_rejected_before_socket(self):
        self.assert_blocked("POST", canonical_run(RUN_ID))

    def test_h_http_003_put_rejected(self):
        self.assert_blocked("PUT", canonical_run(RUN_ID))

    def test_h_http_004_patch_rejected(self):
        self.assert_blocked("PATCH", canonical_run(RUN_ID))

    def test_h_http_005_delete_rejected(self):
        self.assert_blocked("DELETE", canonical_run(RUN_ID))

    def test_h_http_006_foreign_hostname_rejected(self):
        self.assert_blocked("GET", "https://evil.example/repos/f9999737292-bit/Freihgt-platform/actions/runs/1")

    def test_h_http_007_http_scheme_rejected(self):
        self.assert_blocked("GET", f"http://{API_HOST}/repos/{EXPECTED_REPOSITORY}/actions/runs/1")

    def test_h_http_008_unexpected_port_rejected(self):
        self.assert_blocked("GET", f"https://{API_HOST}:444/repos/{EXPECTED_REPOSITORY}/actions/runs/1")

    def test_h_http_009_userinfo_rejected(self):
        self.assert_blocked("GET", f"https://user:pass@{API_HOST}/repos/{EXPECTED_REPOSITORY}/actions/runs/1")

    def test_h_http_010_encoded_path_rejected(self):
        self.assert_blocked("GET", approved("/actions/runs/1/%2e%2e/dispatches"))

    def test_h_http_011_double_encoded_path_rejected(self):
        self.assert_blocked("GET", approved("/actions/runs/1/%252e%252e/dispatches"))

    def test_h_http_012_wrong_repository_rejected(self):
        self.assert_blocked("GET", f"https://{API_HOST}/repos/other/repo/actions/runs/1")

    def test_h_http_013_unknown_endpoint_rejected(self):
        self.assert_blocked("GET", approved("/actions/secrets"))
        self.assert_blocked("GET", approved("/contents/README.md"))

    def test_h_http_014_private_address_rejected(self):
        self.assert_blocked("GET", "https://10.0.0.1/latest")
        self.assert_blocked("GET", "https://127.0.0.1/")
        dials = []
        connector = StdlibHttpsConnector(resolver=lambda host: ["10.1.2.3"], dial=lambda *args: dials.append(args))
        with self.assertRaises(MonitorError) as caught:
            connector.send(self.prepared())
        self.assertEqual(str(caught.exception), "private_destination")
        self.assertEqual(dials, [])
        with self.assertRaises(MonitorError):
            assert_public_destination("192.168.1.1")

    def test_h_http_015_cloud_metadata_rejected(self):
        self.assert_blocked("GET", "https://169.254.169.254/latest/meta-data/")
        self.assert_blocked("GET", "https://metadata.google.internal/")
        dials = []
        connector = StdlibHttpsConnector(
            resolver=lambda host: ["169.254.169.254"],
            dial=lambda *args: dials.append(args),
        )
        with self.assertRaises(MonitorError) as caught:
            connector.send(self.prepared())
        self.assertEqual(str(caught.exception), "private_destination")
        self.assertEqual(dials, [])

    def test_h_http_016_foreign_redirect_rejected(self):
        self.spy.result = (302, {"location": "https://evil.example/collect", "Content-Type": "application/json"}, b"")
        session = ReadOnlySession(self.adapter, credential=SyntheticReadCredential(SECRET))
        with self.assertRaises(MonitorError) as caught:
            session.fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "redirect_rejected")
        self.assertEqual(len(self.spy.calls), 1)
        self.assertEqual(self.spy.calls[0].url, canonical_run(RUN_ID))

    def test_h_http_017_credential_not_forwarded(self):
        self.spy.result = (302, {"location": "https://evil.example/collect"}, b"")
        os.environ["GITHUB_TOKEN"] = "ambient-github-token"
        os.environ["GH_TOKEN"] = "ambient-gh-token"
        try:
            status, _headers, _body = self.exchange("GET", canonical_run(RUN_ID))
            self.assertEqual(status, 302)
        finally:
            os.environ.pop("GITHUB_TOKEN", None)
            os.environ.pop("GH_TOKEN", None)
        self.assertEqual(len(self.spy.calls), 1)
        header = self.spy.calls[0].headers["Authorization"]
        self.assertEqual(header, "Bearer " + SECRET)
        self.assertNotIn("ambient-github-token", header)
        self.assertNotIn("ambient-gh-token", json.dumps(self.spy.calls[0].headers))

    def test_h_http_018_automatic_redirect_disabled(self):
        self.assertEqual(self.adapter.automatic_redirects, 0)
        self.spy.result = (302, {"location": canonical_run(RUN_ID), "Content-Type": "application/json"}, b"")
        status, _headers, _body = self.exchange("GET", canonical_run(RUN_ID))
        self.assertEqual(status, 302)
        self.assertEqual(len(self.spy.calls), 1)
        connection = FakeConn(
            FakeResponse(status=302, headers={"location": "https://evil.example/next", "Content-Type": "application/json"}, reads=[b""])
        )
        holder = {}

        def factory(host, port, timeout, context):
            holder["target"] = (host, port, timeout)
            return connection

        status, headers, _body = perform_https_get(self.prepared(), connection_factory=factory, context=required_tls_context())
        self.assertEqual(status, 302)
        self.assertEqual(connection.connects, 1)
        self.assertEqual(holder["target"][0], API_HOST)
        self.assertNotIn("evil.example", connection.requested[1])
        self.assertEqual(headers["location"], "https://evil.example/next")

    def test_h_http_019_pagination_reauthorization(self):
        pages = {"count": 0}

        def respond(request):
            pages["count"] += 1
            if request.url.endswith("/jobs?per_page=100&page=1"):
                link = f'<{canonical_jobs(RUN_ID, 2)}>; rel="next"'
                body = json.dumps({"total_count": 1, "jobs": []}).encode("utf-8")
                return 200, {"Content-Type": "application/json", "link": link}, body
            self.assertEqual(request.url, canonical_jobs(RUN_ID, 2))
            body = json.dumps({"total_count": 1, "jobs": []}).encode("utf-8")
            return 200, JSON_HEADERS, body

        self.spy.result = respond
        session = ReadOnlySession(self.adapter, credential=SyntheticReadCredential(SECRET))
        documents = session.fetch_jobs(RUN_ID)
        self.assertEqual(len(documents), 2)
        self.assertEqual(pages["count"], 2)
        foreign = Spy(
            (
                200,
                {"Content-Type": "application/json", "link": '<https://evil.example/jobs?page=2>; rel="next"'},
                b'{"total_count":0,"jobs":[]}',
            )
        )
        adapter = ReadOnlyHttpAdapter(foreign, stop=StopSource("false"))
        with self.assertRaises(MonitorError) as caught:
            ReadOnlySession(adapter, credential=SyntheticReadCredential(SECRET)).fetch_jobs(RUN_ID)
        self.assertEqual(str(caught.exception), "pagination_rejected")
        self.assertEqual(len(foreign.calls), 1)

    def test_h_http_020_tls_validation_required(self):
        context = required_tls_context()
        self.assertTrue(context.check_hostname)
        self.assertEqual(context.verify_mode, ssl.CERT_REQUIRED)
        source = (ROOT / "src" / "bintrans_monitor" / "http_adapter.py").read_text(encoding="utf-8")
        self.assertIn("create_default_context", source)
        self.assertNotIn("_create_unverified_context", source)
        weak = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        weak.check_hostname = False
        weak.verify_mode = ssl.CERT_NONE
        from bintrans_monitor.http_adapter import require_tls

        with self.assertRaises(MonitorError) as caught:
            require_tls(weak)
        self.assertEqual(str(caught.exception), "tls_validation_required")

    def test_h_http_021_hostname_validation_required(self):
        self.assertTrue(required_tls_context().check_hostname)
        self.assert_blocked("GET", "https://api.github.com.evil.example/repos/x/y/actions/runs/1")

    def test_h_http_022_ambient_proxy_ignored(self):
        os.environ["HTTP_PROXY"] = "http://127.0.0.1:9"
        os.environ["HTTPS_PROXY"] = "http://127.0.0.1:9"
        try:
            self.exchange("GET", canonical_run(RUN_ID))
        finally:
            os.environ.pop("HTTP_PROXY", None)
            os.environ.pop("HTTPS_PROXY", None)
        self.assertEqual(self.spy.calls[0].url, canonical_run(RUN_ID))
        self.assertNotIn("127.0.0.1", self.spy.calls[0].url)
        from bintrans_monitor.http_adapter import PROXY_POLICY, proxy_policy

        self.assertEqual(proxy_policy(), "IGNORE_ENVIRONMENT")
        self.assertEqual(PROXY_POLICY, "IGNORE_ENVIRONMENT")
        source = (ROOT / "src" / "bintrans_monitor" / "http_adapter.py").read_text(encoding="utf-8")
        self.assertNotIn("getproxies", source)

    def test_h_http_023_ambient_credential_fallback_rejected(self):
        os.environ["GITHUB_TOKEN"] = "ambient-github-token"
        try:
            status, _headers, _body = self.adapter.exchange("GET", canonical_run(RUN_ID), headers={}, timeout=5)
        finally:
            os.environ.pop("GITHUB_TOKEN", None)
        self.assertEqual(status, 200)
        self.assertNotIn("Authorization", self.spy.calls[0].headers)
        self.assertNotIn("ambient-github-token", json.dumps(self.spy.calls[0].headers))

    def test_h_http_024_connect_timeout(self):
        connection = FakeConn(connect_error=TimeoutError("connect"))
        with self.assertRaises(TimeoutError):
            perform_https_get(
                self.prepared(),
                connection_factory=lambda *args: connection,
                context=required_tls_context(),
            )
        self.assertEqual(connection.connects, 1)
        self.assertTrue(connection.closed)
        self.assertIsNone(connection.requested)

    def test_h_http_025_read_timeout(self):
        connection = FakeConn(response_error=TimeoutError("read"))
        with self.assertRaises(TimeoutError):
            perform_https_get(
                self.prepared(read_timeout=5),
                connection_factory=lambda *args: connection,
                context=required_tls_context(),
            )
        self.assertEqual(connection.sock.timeout, 5)
        self.assertTrue(connection.closed)

    def test_h_http_026_total_deadline(self):
        clock = MockClock()
        adapter = ReadOnlyHttpAdapter(self.spy, clock=clock, limits=Limits(max_duration=30))
        clock.now = 30.1
        with self.assertRaises(MonitorError) as caught:
            adapter.exchange("GET", canonical_run(RUN_ID), headers={}, timeout=5)
        self.assertEqual(str(caught.exception), "duration_limit")
        self.assertEqual(self.spy.calls, [])

    def test_h_http_027_oversized_body_rejected(self):
        response = FakeResponse(reads=[b"x" * 300])
        with self.assertRaises(MonitorError) as caught:
            read_bounded(response, 128)
        self.assertEqual(str(caught.exception), "oversized")
        self.assertLess(response.calls, 5)

    def test_h_http_028_unbounded_stream_rejected(self):
        response = FakeResponse(reads=[b"x" * 16, b"", b"y"])
        with self.assertRaises(MonitorError) as caught:
            read_bounded(response, 16)
        self.assertEqual(str(caught.exception), "unbounded_stream")
        infinite = FakeResponse(infinite=True)
        with self.assertRaises(MonitorError) as caught:
            read_bounded(infinite, 32)
        self.assertEqual(str(caught.exception), "oversized")
        self.assertLess(infinite.calls, 5)

    def test_h_http_029_rate_limit_bounded(self):
        calls = {"count": 0}

        def respond(_request):
            calls["count"] += 1
            if calls["count"] < 3:
                return 429, JSON_HEADERS, b"{}"
            return 200, JSON_HEADERS, json.dumps({"id": RUN_ID, "status": "completed", "conclusion": "success", "head_sha": SHA, "run_attempt": 1}).encode()

        self.spy.result = respond
        clock = MockClock()
        session = ReadOnlySession(
            self.adapter,
            credential=SyntheticReadCredential(SECRET),
            clock=clock,
            limits=Limits(max_retries=2, max_backoff=4),
        )
        document = session.fetch_run(RUN_ID)
        self.assertEqual(document["id"], RUN_ID)
        self.assertEqual(calls["count"], 3)
        self.assertEqual(clock.sleeps, [1.0, 2.0])

    def test_h_http_030_retry_count_bounded(self):
        self.spy.result = (500, JSON_HEADERS, b"{}")
        session = ReadOnlySession(
            self.adapter,
            credential=SyntheticReadCredential(SECRET),
            limits=Limits(max_retries=2),
        )
        with self.assertRaises(MonitorError) as caught:
            session.fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "unavailable")
        self.assertEqual(len(self.spy.calls), 3)

    def test_h_http_031_stop_before_io(self):
        self.adapter.stop = StopSource("true")
        with self.assertRaises(MonitorError) as caught:
            self.exchange("GET", canonical_run(RUN_ID))
        self.assertEqual(str(caught.exception), "emergency_stop")
        self.assertEqual(self.spy.calls, [])

    def test_h_http_032_stop_between_retries(self):
        stop = FlipStop("false")

        def respond(_request):
            stop.value = "true"
            return 429, JSON_HEADERS, b"{}"

        self.spy.result = respond
        session = ReadOnlySession(self.adapter, credential=SyntheticReadCredential(SECRET), limits=Limits(max_retries=2))
        session._stop = stop
        self.adapter.stop = stop
        with self.assertRaises(MonitorError) as caught:
            session.fetch_run(RUN_ID)
        self.assertEqual(str(caught.exception), "emergency_stop")
        self.assertEqual(len(self.spy.calls), 1)

    def test_h_http_033_credential_redaction(self):
        self.spy.result = (200, JSON_HEADERS, f"token {SECRET}".encode("utf-8"))
        session = ReadOnlySession(self.adapter, credential=SyntheticReadCredential(SECRET))
        with self.assertRaises(MonitorError) as caught:
            session.fetch_run(RUN_ID)
        self.assertNotIn(SECRET, str(caught.exception))
        self.assertIn("REDACTED", str(caught.exception))

    def test_h_http_034_sha_and_attempt_binding(self):
        def respond(request):
            if request.url == canonical_run(RUN_ID):
                body = {
                    "id": RUN_ID,
                    "name": "CI",
                    "head_sha": SHA,
                    "status": "completed",
                    "conclusion": "success",
                    "run_attempt": 1,
                    "repository": {"full_name": EXPECTED_REPOSITORY},
                }
                return 200, JSON_HEADERS, json.dumps(body).encode("utf-8")
            job = {
                "id": 90001,
                "run_id": RUN_ID,
                "name": "docs-only-placeholder",
                "status": "completed",
                "conclusion": "success",
                "head_sha": SHA,
                "run_attempt": 1,
            }
            return 200, JSON_HEADERS, json.dumps({"total_count": 1, "jobs": [job]}).encode("utf-8")

        self.spy.result = respond
        session = ReadOnlySession(self.adapter, credential=SyntheticReadCredential(SECRET))
        report = session.classify(RUN_ID, SHA, StopSource("false"))
        self.assertEqual(report.ci_result, "SUCCESS")
        self.assertEqual(report.observations[0]["head_sha"], SHA)
        # The jobs page below carries a different attempt and must fail closed.
        holder = {"phase": "run"}

        def mismatch(request):
            if holder["phase"] == "run":
                holder["phase"] = "jobs"
                body = {"id": RUN_ID, "status": "completed", "conclusion": "success", "head_sha": SHA, "run_attempt": 1}
                return 200, JSON_HEADERS, json.dumps(body).encode("utf-8")
            job = {"id": 1, "run_id": RUN_ID, "name": "docs-only-placeholder", "status": "completed", "conclusion": "success", "head_sha": SHA, "run_attempt": 2}
            return 200, JSON_HEADERS, json.dumps({"total_count": 1, "jobs": [job]}).encode("utf-8")

        mismatched = Spy(mismatch)
        adapter = ReadOnlyHttpAdapter(mismatched, stop=StopSource("false"))
        with self.assertRaises(MonitorError) as caught:
            ReadOnlySession(adapter, credential=SyntheticReadCredential(SECRET)).classify(RUN_ID, SHA, StopSource("false"))
        self.assertEqual(str(caught.exception), "attempt_mismatch")

    def test_h_http_035_live_network_disabled_by_default(self):
        self.assertIsInstance(ReadOnlySession().exchange, DisabledLiveExchange)
        with self.assertRaises(MonitorError) as caught:
            ReadOnlyHttpAdapter().exchange("GET", canonical_run(RUN_ID), headers={}, timeout=5)
        self.assertEqual(str(caught.exception), "live_transport_disabled")
        self.assertIsInstance(ReadOnlyHttpAdapter().connector, DisabledConnector)
        connector = StdlibHttpsConnector()
        with self.assertRaises(MonitorError) as caught:
            connector.send(self.prepared())
        self.assertEqual(str(caught.exception), "live_transport_disabled")
        cli = (ROOT / "src" / "bintrans_monitor" / "cli.py").read_text(encoding="utf-8")
        self.assertNotIn("ReadOnlyHttpAdapter", cli)
        self.assertNotIn("stdlib_connection_factory", cli)
        self.assertTrue(callable(stdlib_connection_factory))


if __name__ == "__main__":
    unittest.main()

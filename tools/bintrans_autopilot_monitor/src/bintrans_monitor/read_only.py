"""Scoped GitHub read-only session.

The session builds the two GET URLs already used by the monitor candidate.
It does not accept an arbitrary URL, open a network connection, or import the dispatch adapter.
A live exchange is disabled unless a test supplies a mock.
"""

from __future__ import annotations

import json
import re
from dataclasses import dataclass
from urllib.parse import urlsplit

from bintrans_monitor.engine import (
    EXIT_EMERGENCY_STOP,
    EXPECTED_REPOSITORY,
    FixtureTransport,
    MonitorError,
    _finish_early,
    evaluate_stop,
    run_monitor,
)
from bintrans_monitor.github_adapter import assemble

API_HOST = "api.github.com"
MAX_PAGES = 50
_RUN = re.compile(r"^/repos/([^/]+)/([^/]+)/actions/runs/([0-9]{1,12})$")
_JOBS = re.compile(r"^/repos/([^/]+)/([^/]+)/actions/runs/([0-9]{1,12})/jobs$")
_FORBIDDEN = (
    "/dispatches",
    "/rerun",
    "/cancel",
    "/merges",
    "/deployments",
    "/contents/",
    "/git/",
    "/hooks",
    "/actions/secrets",
    "/pulls",
)


@dataclass(frozen=True)
class Limits:
    max_requests: int = 51
    max_duration: float = 30.0
    timeout: float = 5.0
    max_retries: int = 2
    max_backoff: float = 4.0
    max_bytes: int = 262_144
    max_pages: int = MAX_PAGES
    connect_timeout: float = 3.0
    read_timeout: float = 5.0
    max_header_bytes: int = 8_192


class MockClock:
    """Deterministic clock. sleep advances the clock and does not wait."""

    def __init__(self) -> None:
        self.now = 0.0
        self.sleeps: list[float] = []

    def time(self) -> float:
        return self.now

    def sleep(self, seconds: float) -> None:
        self.sleeps.append(seconds)
        self.now += seconds


class Shutdown:
    def __init__(self) -> None:
        self.requested = False

    def request(self) -> None:
        self.requested = True


class SyntheticReadCredential:
    """Test-only credential. Live token material is never read here."""

    def __init__(self, secret: str = "synthetic-read-only") -> None:
        if not secret or secret.startswith(("ghp_", "github_pat_")):
            raise MonitorError("credential_rejected")
        self.secret = secret

    def authorization(self) -> str:
        return "Bearer " + self.secret

    def redact(self, text: str) -> str:
        return str(text).replace(self.secret, "REDACTED")


class DisabledLiveExchange:
    """Default exchange. It fails closed and imports no network client."""

    def exchange(self, method: str, url: str, *, headers: dict, timeout: float) -> tuple:
        del method, url, headers, timeout
        raise MonitorError("live_transport_disabled")


class DocumentExchange:
    """Serve one prepared run and its job pages for canonical URLs only."""

    def __init__(self, run: dict, pages: list[dict]) -> None:
        self.run = run
        self.pages = pages
        self.calls: list[tuple[str, str]] = []

    def exchange(self, method: str, url: str, *, headers: dict, timeout: float) -> tuple:
        del headers, timeout
        self.calls.append((method, url))
        run_id = int(self.run["id"])
        if url == canonical_run(run_id):
            return 200, {}, json.dumps(self.run).encode("utf-8")
        for index, page in enumerate(self.pages, start=1):
            if url == canonical_jobs(run_id, index):
                return 200, {}, json.dumps(page).encode("utf-8")
        raise MonitorError("endpoint_rejected")


def canonical_run(run_id: int) -> str:
    _run_id(run_id)
    return f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}/actions/runs/{run_id}"


def canonical_jobs(run_id: int, page: int) -> str:
    _run_id(run_id)
    if not isinstance(page, int) or isinstance(page, bool) or page < 1 or page > MAX_PAGES:
        raise MonitorError("page_rejected")
    return (
        f"https://{API_HOST}/repos/{EXPECTED_REPOSITORY}/actions/runs/{run_id}/jobs"
        f"?per_page=100&page={page}"
    )


def authorize(method: str, url: str) -> str:
    """Return the canonical URL or fail closed. This function performs no I/O."""
    if method != "GET":
        raise MonitorError("method_rejected")
    if not isinstance(url, str) or any(mark in url for mark in (" ", "\n", "\r", "\\", "@")):
        raise MonitorError("url_rejected")
    if "%" in url:
        raise MonitorError("encoded_path_rejected")
    parts = urlsplit(url)
    if parts.scheme != "https" or parts.hostname != API_HOST or parts.port not in (None, 443):
        raise MonitorError("host_rejected")
    if parts.username or parts.password or parts.fragment:
        raise MonitorError("url_rejected")
    path = parts.path
    if ".." in path or "//" in path or any(segment in path for segment in _FORBIDDEN):
        raise MonitorError("endpoint_rejected")
    run_match = _RUN.fullmatch(path)
    if run_match:
        if parts.query:
            raise MonitorError("query_rejected")
        _repository(run_match.group(1), run_match.group(2))
        return canonical_run(int(run_match.group(3)))
    jobs_match = _JOBS.fullmatch(path)
    if jobs_match:
        _repository(jobs_match.group(1), jobs_match.group(2))
        if parts.query != f"per_page=100&page={_page(parts.query)}":
            raise MonitorError("query_rejected")
        return canonical_jobs(int(jobs_match.group(3)), _page(parts.query))
    raise MonitorError("endpoint_rejected")


def task_proposal(report: object) -> None:
    """Existing policy does not turn a classification into an executable task."""
    del report
    return None


class ReadOnlySession:
    def __init__(
        self,
        exchange: object | None = None,
        *,
        credential: SyntheticReadCredential | None = None,
        clock: MockClock | None = None,
        shutdown: Shutdown | None = None,
        limits: Limits | None = None,
    ) -> None:
        self.exchange = exchange if exchange is not None else DisabledLiveExchange()
        self.credential = credential if credential is not None else SyntheticReadCredential()
        self.clock = clock if clock is not None else MockClock()
        self.shutdown = shutdown if shutdown is not None else Shutdown()
        self.limits = limits if limits is not None else Limits()
        self.started = self.clock.time()
        self.requests = 0
        self.urls: list[str] = []
        self._stop = None

    def classify(self, run_id: int, expected_sha: str, stop) -> object:
        self._stop = stop
        allowed, reason = evaluate_stop(stop.read())
        if not allowed:
            return _finish_early(EXIT_EMERGENCY_STOP, "DENIED", reason, EXPECTED_REPOSITORY)
        run = self.fetch_run(run_id)
        pages = self.fetch_jobs(run_id)
        _duplicates(pages)
        _attempts(run, pages)
        payload = assemble(run, pages, EXPECTED_REPOSITORY, run_id)
        self._guard_stop()
        return run_monitor(
            stop,
            FixtureTransport(payload),
            EXPECTED_REPOSITORY,
            expected_sha=expected_sha,
        )

    def fetch_run(self, run_id: int) -> dict:
        document, _headers = self._request(canonical_run(run_id))
        for key in ("id", "status", "conclusion", "head_sha", "run_attempt"):
            if key not in document:
                raise MonitorError("schema_rejected")
        if int(document["id"]) != run_id:
            raise MonitorError("run_mismatch")
        repository = document.get("repository")
        if isinstance(repository, dict) and repository.get("full_name") != EXPECTED_REPOSITORY:
            raise MonitorError("repository_mismatch")
        return document

    def fetch_jobs(self, run_id: int) -> list[dict]:
        pages: list[dict] = []
        page = 1
        while True:
            self._guard_stop()
            document, headers = self._request(canonical_jobs(run_id, page))
            jobs = document.get("jobs")
            if not isinstance(jobs, list):
                raise MonitorError("schema_rejected")
            pages.append(document)
            target = _next_url(headers.get("link") or headers.get("Link") or "")
            if not target:
                break
            if target != canonical_jobs(run_id, page + 1):
                raise MonitorError("pagination_rejected")
            page += 1
            if page > self.limits.max_pages:
                raise MonitorError("page_limit")
        return pages

    def _request(self, url: str) -> tuple[dict, dict]:
        self._guard_stop()
        canonical = authorize("GET", url)
        redirects = 0
        attempt = 0
        while True:
            self._budget()
            self._guard_stop()
            self.requests += 1
            self.urls.append(canonical)
            try:
                status, headers, body = self.exchange.exchange(
                    "GET",
                    canonical,
                    headers={"Authorization": self.credential.authorization()},
                    timeout=self.limits.timeout,
                )
            except TimeoutError:
                status, headers, body = 0, {}, b""
                timed_out = True
            else:
                timed_out = False
            headers = headers or {}
            body = body or b""
            self._guard_stop()
            if self.credential.secret.encode() in body:
                revealed = body.decode("utf-8", errors="replace")
                raise MonitorError(self.credential.redact(revealed))
            if status in (301, 302, 303, 307, 308):
                self._guard_stop()
                location = str(headers.get("location") or headers.get("Location") or "")
                try:
                    target = authorize("GET", location)
                except MonitorError:
                    raise MonitorError("redirect_rejected") from None
                if redirects >= 1:
                    raise MonitorError("redirect_rejected")
                canonical = target
                redirects += 1
                continue
            if timed_out or status >= 500 or status == 429:
                if attempt >= self.limits.max_retries:
                    if status == 429:
                        raise MonitorError("rate_limited")
                    if timed_out:
                        raise MonitorError("timeout")
                    raise MonitorError("unavailable")
                self._guard_stop()
                delay = min(float(2 ** attempt), self.limits.max_backoff)
                if self.clock.time() + delay - self.started > self.limits.max_duration:
                    raise MonitorError("duration_limit")
                self.clock.sleep(delay)
                attempt += 1
                continue
            if status in (401, 403):
                raise MonitorError("unauthorized")
            if status == 404:
                raise MonitorError("not_found")
            if status != 200:
                raise MonitorError("status_rejected")
            if len(body) > self.limits.max_bytes:
                raise MonitorError("oversized")
            try:
                document = json.loads(body.decode("utf-8"))
            except (UnicodeError, json.JSONDecodeError):
                raise MonitorError("malformed_json") from None
            if not isinstance(document, dict):
                raise MonitorError("schema_rejected")
            return document, headers

    def _guard_stop(self) -> None:
        if self._stop is None:
            return
        allowed, _reason = evaluate_stop(self._stop.read())
        if not allowed:
            raise MonitorError("emergency_stop")

    def _budget(self) -> None:
        if self.shutdown.requested:
            raise MonitorError("shutdown")
        if self.requests >= self.limits.max_requests:
            raise MonitorError("request_limit")
        if self.clock.time() - self.started > self.limits.max_duration:
            raise MonitorError("duration_limit")


def classify_documents(run: dict, pages: list[dict], run_id: int, expected_sha: str, stop) -> object:
    return ReadOnlySession(DocumentExchange(run, pages)).classify(run_id, expected_sha, stop)


def _run_id(value: int) -> None:
    if not isinstance(value, int) or isinstance(value, bool) or value <= 0 or value > 999_999_999_999:
        raise MonitorError("run_id_rejected")


def _page(query: str) -> int:
    if not query.startswith("per_page=100&page="):
        raise MonitorError("query_rejected")
    raw = query.removeprefix("per_page=100&page=")
    if not raw.isdigit() or str(int(raw)) != raw:
        raise MonitorError("query_rejected")
    page = int(raw)
    if page < 1 or page > MAX_PAGES:
        raise MonitorError("page_rejected")
    return page


def _repository(owner: str, name: str) -> None:
    if f"{owner}/{name}" != EXPECTED_REPOSITORY:
        raise MonitorError("repository_rejected")


def _next_url(link: str) -> str:
    if not link:
        return ""
    for part in link.split(","):
        if 'rel="next"' not in part and "rel=next" not in part:
            continue
        start = part.find("<")
        end = part.find(">")
        if start < 0 or end < start:
            raise MonitorError("pagination_rejected")
        return part[start + 1 : end]
    return ""


def _duplicates(pages: list[dict]) -> None:
    seen: dict[object, dict] = {}
    for page in pages:
        for job in page.get("jobs") or []:
            if not isinstance(job, dict):
                raise MonitorError("schema_rejected")
            job_id = job.get("id")
            previous = seen.get(job_id)
            if previous is not None and previous != job:
                raise MonitorError("duplicate_job")
            seen[job_id] = job


def _attempts(run: dict, pages: list[dict]) -> None:
    attempt = run.get("run_attempt")
    for page in pages:
        for job in page.get("jobs") or []:
            if job.get("run_attempt") != attempt:
                raise MonitorError("attempt_mismatch")

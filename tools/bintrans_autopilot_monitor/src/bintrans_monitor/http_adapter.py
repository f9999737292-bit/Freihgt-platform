"""HTTPS GET adapter for the existing read-only monitor session.

The adapter authorizes a URL before it asks a connector to run. The default
connector does not open a socket. Proxy environment variables and ambient
tokens are not read. Redirects are not followed inside this adapter.
"""

from __future__ import annotations

import ipaddress
import ssl
from dataclasses import dataclass
from urllib.parse import urlsplit

from bintrans_monitor.engine import MonitorError, evaluate_stop
from bintrans_monitor.read_only import API_HOST, Limits, MockClock, authorize

CONNECT_TIMEOUT = 3.0
READ_TIMEOUT = 5.0
MAX_HEADER_BYTES = 8_192
MAX_AUTOMATIC_REDIRECTS = 0
PROXY_POLICY = "IGNORE_ENVIRONMENT"
IGNORED_PROXY_VARIABLES = (
    "HTTP_PROXY",
    "HTTPS_PROXY",
    "ALL_PROXY",
    "NO_PROXY",
    "http_proxy",
    "https_proxy",
    "all_proxy",
    "no_proxy",
)
_JSON_TYPES = {"application/json", "application/vnd.github+json"}


@dataclass(frozen=True)
class PreparedRequest:
    method: str
    url: str
    headers: dict
    connect_timeout: float
    read_timeout: float
    max_bytes: int
    max_header_bytes: int


class DisabledConnector:
    """Default connector. It fails closed and opens no socket."""

    def send(self, request: PreparedRequest) -> tuple:
        del request
        raise MonitorError("live_transport_disabled")


class StdlibHttpsConnector:
    """Message implementation for an already authorized HTTPS GET.

    A resolver and dial are injected by tests. Omitting dial leaves the
    connector unable to open a socket.
    """

    def __init__(self, *, resolver=None, dial=None) -> None:
        self.resolver = resolver
        self.dial = dial

    def send(self, request: PreparedRequest) -> tuple:
        parts = urlsplit(request.url)
        if parts.scheme != "https":
            raise MonitorError("scheme_rejected")
        if parts.hostname != API_HOST or parts.port not in (None, 443):
            raise MonitorError("host_rejected")
        if parts.username or parts.password or parts.fragment:
            raise MonitorError("url_rejected")
        _reject_ip_literal(parts.hostname or "")
        addresses = _resolve(self, parts.hostname or "")
        for address in addresses:
            assert_public_destination(address)
        if self.dial is None:
            raise MonitorError("live_transport_disabled")
        context = required_tls_context()
        return self.dial(request, addresses, context)


class ReadOnlyHttpAdapter:
    """Exchange used by ReadOnlySession. Authorization precedes connector.send."""

    def __init__(
        self,
        connector: object | None = None,
        *,
        stop=None,
        clock: MockClock | None = None,
        limits: Limits | None = None,
    ) -> None:
        self.connector = connector if connector is not None else DisabledConnector()
        self.stop = stop
        self.clock = clock if clock is not None else MockClock()
        self.limits = limits if limits is not None else Limits()
        self.started = self.clock.time()
        self.automatic_redirects = MAX_AUTOMATIC_REDIRECTS

    def exchange(self, method: str, url: str, *, headers: dict, timeout: float) -> tuple:
        self._stop()
        canonical = authorize(method, url)
        self._stop()
        self._deadline()
        request = PreparedRequest(
            method="GET",
            url=canonical,
            headers=_outbound_headers(headers),
            connect_timeout=min(self.limits.connect_timeout, float(timeout)),
            read_timeout=min(self.limits.read_timeout, float(timeout)),
            max_bytes=self.limits.max_bytes,
            max_header_bytes=self.limits.max_header_bytes,
        )
        self._stop()
        status, response_headers, body = self.connector.send(request)
        self._stop()
        if self.automatic_redirects != 0:
            raise MonitorError("redirect_policy_rejected")
        return status, response_headers or {}, body or b""

    def _stop(self) -> None:
        if self.stop is None:
            return
        allowed, _reason = evaluate_stop(self.stop.read())
        if not allowed:
            raise MonitorError("emergency_stop")

    def _deadline(self) -> None:
        if self.clock.time() - self.started > self.limits.max_duration:
            raise MonitorError("duration_limit")


def required_tls_context() -> ssl.SSLContext:
    context = ssl.create_default_context()
    require_tls(context)
    return context


def require_tls(context: ssl.SSLContext) -> None:
    if context is None or not context.check_hostname or context.verify_mode != ssl.CERT_REQUIRED:
        raise MonitorError("tls_validation_required")


def perform_https_get(request: PreparedRequest, *, connection_factory, context: ssl.SSLContext) -> tuple:
    """Run one GET on a supplied connection. This function does not follow redirects."""

    require_tls(context)
    parts = urlsplit(request.url)
    if parts.scheme != "https" or parts.hostname != API_HOST or parts.port not in (None, 443):
        raise MonitorError("host_rejected")
    target = parts.path or "/"
    if parts.query:
        target = target + "?" + parts.query
    connection = connection_factory(parts.hostname, 443, request.connect_timeout, context)
    try:
        connection.connect()
        sock = getattr(connection, "sock", None)
        if sock is not None:
            sock.settimeout(request.read_timeout)
        connection.request(request.method, target, headers=request.headers)
        response = connection.getresponse()
        header_map = header_items(getattr(response, "headers", {}))
        if header_size(header_map) > request.max_header_bytes:
            raise MonitorError("header_limit")
        if content_encoding(header_map) not in ("", "identity"):
            raise MonitorError("encoding_rejected")
        body = read_bounded(response, request.max_bytes)
        if response.status in (301, 302, 303, 307, 308):
            return response.status, header_map, body
        if content_type(header_map) not in _JSON_TYPES:
            raise MonitorError("content_type_rejected")
        return response.status, header_map, body
    finally:
        close = getattr(connection, "close", None)
        if close is not None:
            close()


def stdlib_connection_factory(host: str, port: int, timeout: float, context: ssl.SSLContext):
    """Build a stdlib HTTPS connection. The default adapter never calls this."""

    import http.client

    require_tls(context)
    if host != API_HOST or port != 443:
        raise MonitorError("host_rejected")
    return http.client.HTTPSConnection(host, port, timeout=timeout, context=context)


def read_bounded(response: object, max_bytes: int) -> bytes:
    chunks: list[bytes] = []
    remaining = max_bytes + 1
    while remaining > 0:
        block = response.read(min(8_192, remaining))
        if not block:
            break
        if not isinstance(block, bytes):
            raise MonitorError("body_rejected")
        chunks.append(block)
        remaining -= len(block)
    body = b"".join(chunks)
    if len(body) > max_bytes:
        raise MonitorError("oversized")
    extra = response.read(1)
    if extra:
        raise MonitorError("unbounded_stream")
    return body


def assert_public_destination(address: str) -> None:
    try:
        parsed = ipaddress.ip_address(address)
    except ValueError as exc:
        raise MonitorError("destination_rejected") from exc
    if (
        parsed.is_private
        or parsed.is_loopback
        or parsed.is_link_local
        or parsed.is_multicast
        or parsed.is_reserved
        or parsed.is_unspecified
    ):
        raise MonitorError("private_destination")


def system_resolver(hostname: str) -> list[str]:
    """Name resolution stays disabled until a future pilot supplies a resolver."""

    del hostname
    raise MonitorError("live_transport_disabled")


def _resolve(connector: StdlibHttpsConnector, hostname: str) -> list[str]:
    if connector.resolver is None:
        raise MonitorError("live_transport_disabled")
    found = list(connector.resolver(hostname))
    if not found:
        raise MonitorError("destination_unresolved")
    return found


def _reject_ip_literal(hostname: str) -> None:
    try:
        ipaddress.ip_address(hostname)
    except ValueError:
        return
    raise MonitorError("ip_literal_rejected")


def proxy_policy() -> str:
    """Environment proxy variables are ignored. No proxy is configured."""

    return PROXY_POLICY


def _outbound_headers(headers: dict | None) -> dict:
    """Copy only an already supplied Authorization value. Environment is ignored."""

    source = headers or {}
    outbound = {
        "Accept": "application/vnd.github+json",
        "Accept-Encoding": "identity",
    }
    authorization = source.get("Authorization")
    if authorization is not None:
        if not isinstance(authorization, str) or any(mark in authorization for mark in ("\n", "\r")):
            raise MonitorError("header_rejected")
        outbound["Authorization"] = authorization
    return outbound


def header_items(headers: object) -> dict:
    if headers is None:
        return {}
    if isinstance(headers, dict):
        return {str(key): str(value) for key, value in headers.items()}
    items = getattr(headers, "items", None)
    if items is None:
        raise MonitorError("header_rejected")
    return {str(key): str(value) for key, value in items()}


def header_size(headers: dict) -> int:
    return sum(len(key) + len(value) + 4 for key, value in headers.items())


def content_encoding(headers: dict) -> str:
    return _header(headers, "content-encoding").lower()


def content_type(headers: dict) -> str:
    return _header(headers, "content-type").split(";", 1)[0].strip().lower()


def _header(headers: dict, name: str) -> str:
    for key, value in headers.items():
        if key.lower() == name:
            return value.strip()
    return ""

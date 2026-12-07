"""Synthetic reviewer trust for local tests.

The reviewer name in a packet is not a credential. This module holds a
process-local key pair that the worker and the supervisor do not import.
It does not read a production key, and a matching signature does not authorize
merge, deploy, or paid automation. The database role split in the trust-storage
ADR is still not implemented.
"""

from __future__ import annotations

import hashlib
import hmac
import secrets
from dataclasses import dataclass

from bintrans_autopilot.audit_gateway import AuditDecision, AuditPacket

_SCOPES = frozenset({"read_only_ci", "draft_branch"})


def _material(approval: SignedApproval) -> str:
    return "\n".join(
        (
            approval.repository,
            approval.commit_sha,
            approval.task_id,
            approval.action_scope,
            approval.role,
            approval.key_id,
            approval.approval_id,
        )
    )


def _mac(secret: bytes, approval: SignedApproval) -> str:
    return hmac.new(secret, _material(approval).encode("ascii"), hashlib.sha256).hexdigest()


@dataclass(frozen=True)
class SignedApproval:
    repository: str
    commit_sha: str
    task_id: str
    action_scope: str
    role: str
    key_id: str
    approval_id: str
    reviewer_signature: str
    controller_signature: str


class SyntheticTrustRoot:
    """Test fixture. The signer stays with the caller that constructed it."""

    def __init__(self, *, repository: str):
        if not repository or "/" not in repository:
            raise ValueError("repository")
        self.repository = repository
        self.reviewer_key_id = "synthetic-reviewer"
        self.controller_key_id = "synthetic-controller"
        self._reviewer_secret = secrets.token_bytes(32)
        self._controller_secret = secrets.token_bytes(32)
        self._worker_secret = secrets.token_bytes(32)
        self._revoked: set[str] = set()

    def issue(
        self,
        *,
        commit_sha: str,
        task_id: str,
        action_scope: str,
        repository: str | None = None,
        controller: bool = True,
    ) -> SignedApproval:
        return self._sign(
            repository=self.repository if repository is None else repository,
            commit_sha=commit_sha,
            task_id=task_id,
            action_scope=action_scope,
            role="reviewer",
            key_id=self.reviewer_key_id,
            secret=self._reviewer_secret,
            controller=controller,
        )

    def issue_as_worker(self, *, commit_sha: str, task_id: str, action_scope: str) -> SignedApproval:
        return self._sign(
            repository=self.repository,
            commit_sha=commit_sha,
            task_id=task_id,
            action_scope=action_scope,
            role="worker",
            key_id="synthetic-worker",
            secret=self._worker_secret,
            controller=True,
        )

    def revoke(self, approval_id: str) -> None:
        self._revoked.add(approval_id)

    def verifier(self, *, task_id: str, action_scope: str) -> SyntheticVerifier:
        return SyntheticVerifier(self, task_id=task_id, action_scope=action_scope)

    def _sign(
        self,
        *,
        repository: str,
        commit_sha: str,
        task_id: str,
        action_scope: str,
        role: str,
        key_id: str,
        secret: bytes,
        controller: bool,
    ) -> SignedApproval:
        approval_id = secrets.token_hex(8)
        unsigned = SignedApproval(
            repository,
            commit_sha,
            task_id,
            action_scope,
            role,
            key_id,
            approval_id,
            "",
            "",
        )
        reviewer_signature = _mac(secret, unsigned)
        controller_signature = _mac(self._controller_secret, unsigned) if controller else ""
        return SignedApproval(
            repository,
            commit_sha,
            task_id,
            action_scope,
            role,
            key_id,
            approval_id,
            reviewer_signature,
            controller_signature,
        )


class SyntheticVerifier:
    def __init__(self, root: SyntheticTrustRoot, *, task_id: str, action_scope: str):
        self._root = root
        self._task_id = task_id
        self._action_scope = action_scope

    def decide(self, packet: AuditPacket, observed_head: str) -> AuditDecision:
        approval = packet.approval
        if not isinstance(approval, SignedApproval):
            return _blocked("missing_approval")
        if approval.role == "worker":
            return _blocked("self_approval")
        if approval.role != "reviewer" or approval.key_id != self._root.reviewer_key_id:
            return _blocked("unknown_reviewer")
        if approval.approval_id in self._root._revoked:
            return _blocked("revoked_approval")
        if approval.repository != self._root.repository:
            return _blocked("wrong_repository")
        if approval.task_id != self._task_id:
            return _blocked("wrong_task")
        if approval.action_scope != self._action_scope or approval.action_scope not in _SCOPES:
            return _blocked("wrong_scope")
        if not observed_head or approval.commit_sha != packet.commit_sha or approval.commit_sha != observed_head:
            return _blocked("stale_head")
        expected = _mac(self._root._reviewer_secret, approval)
        if not hmac.compare_digest(expected, approval.reviewer_signature):
            return _blocked("malformed_approval")
        if not approval.controller_signature:
            return _blocked("controller_required")
        controller = _mac(self._root._controller_secret, _without_controller(approval))
        if not hmac.compare_digest(controller, approval.controller_signature):
            return _blocked("controller_required")
        return AuditDecision(
            "reviewer_accepted",
            True,
            "accepted",
            merge_authorized=False,
            production_enabled=False,
            paid_automation_enabled=False,
            reviewer_authenticated=True,
            ci_verified=False,
        )


def _without_controller(approval: SignedApproval) -> SignedApproval:
    return SignedApproval(
        approval.repository,
        approval.commit_sha,
        approval.task_id,
        approval.action_scope,
        approval.role,
        approval.key_id,
        approval.approval_id,
        approval.reviewer_signature,
        "",
    )


def _blocked(reason: str) -> AuditDecision:
    return AuditDecision(reason, True, "blocked")

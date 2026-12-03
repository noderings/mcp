#!/usr/bin/env python3
"""Strip payment, console-session, and guest-password fields from vendored protos.

The MCP server does not call these RPCs. Field numbers are reserved so a later
backend sync does not reuse them. Run after scripts/proto-sync.sh copies protos.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

DROP_SERVICES = {
    "ProviderConnectService",
    "ManualPayoutService",
    "PayoutInvoiceService",
    "PayoutConfigurationService",
    "WebhookService",
    "PaymentMethodService",
    "MetricsCredentialService",
    "HookScriptService",
    "ChatService",
}

DROP_MESSAGES = {
    "GetVNCConsoleRequest",
    "GetVNCConsoleResponse",
    "ConsumeVNCConsoleSessionRequest",
    "ConsumeVNCConsoleSessionResponse",
    "ChangePasswordRequest",
    "SetPasswordRequest",
    "ResetPasswordRequest",
    "ForgotPasswordRequest",
    "ProviderStripeActivityEvent",
    "ProviderStripePaymentMethodDetails",
    "ProviderStripeTransaction",
    "CreateConnectAccountRequest",
    "CreateConnectAccountResponse",
    "GetConnectAccountResponse",
    "StartConnectOAuthRequest",
    "StartConnectOAuthResponse",
    "CompleteConnectOAuthRequest",
    "CompleteConnectOAuthResponse",
    "CreateConnectTaxSessionResponse",
    "ConnectTaxAddress",
    "ConnectTaxSettingsDetails",
    "GetConnectTaxSettingsResponse",
    "UpdateConnectTaxSettingsRequest",
    "UpdateConnectTaxSettingsResponse",
    "ConnectTaxRegistration",
    "ListConnectTaxRegistrationsResponse",
    "CreateConnectTaxRegistrationRequest",
    "CreateConnectTaxRegistrationResponse",
    "ExpireConnectTaxRegistrationRequest",
    "ExpireConnectTaxRegistrationResponse",
    "ConnectAccount",
    "CreateManualPayoutRequest",
    "CreateManualPayoutResponse",
    "GetManualPayoutResponse",
    "ManualPayout",
    "PayoutInvoice",
    "ListPayoutInvoicesRequest",
    "ListPayoutInvoicesResponse",
    "GetPayoutInvoiceRequest",
    "GetPayoutInvoiceResponse",
    "GetProviderRevenueRequest",
    "ProviderRevenueWaterfall",
    "GetProviderRevenueResponse",
    "PayoutConfiguration",
    "GetPayoutConfigurationResponse",
    "UpdatePayoutConfigurationRequest",
    "HandleWebhookRequest",
    "HandleWebhookResponse",
    "AttachPaymentMethodRequest",
    "AttachPaymentMethodResponse",
    "ListPaymentMethodsRequest",
    "ListPaymentMethodsResponse",
    "SetDefaultPaymentMethodRequest",
    "SetDefaultPaymentMethodResponse",
    "RemovePaymentMethodRequest",
    "RemovePaymentMethodResponse",
    "PaymentMethod",
    "MetricsWriteCredential",
    "CreateMetricsWriteCredentialRequest",
    "CreateMetricsWriteCredentialResponse",
    "ListMetricsWriteCredentialsRequest",
    "ListMetricsWriteCredentialsResponse",
    "RevokeMetricsWriteCredentialRequest",
    "RotateMetricsWriteCredentialRequest",
    "ListHookScriptsRequest",
    "ListHookScriptsResponse",
    "UpsertHookScriptRequest",
    "DeleteHookScriptRequest",
    "HookScript",
    "ChatRequest",
    "ChatResponse",
    "LoginRequest",
    "LoginResponse",
    "LoginMfaVerifyRequest",
    "GenerateInstallCommandRequest",
    "GenerateInstallCommandResponse",
    "UploadInboundPeeringConfigRequest",
    "UploadInboundPeeringConfigResponse",
}

DROP_ENUMS = {"PayoutScheduleType", "PayoutStatus", "HookSubject", "LifecycleHook"}

DROP_RPCS = {
    "GetVNCConsole",
    "ConsumeVNCConsoleSession",
    "ChangePassword",
    "SetPassword",
    "ResetPassword",
    "ForgotPassword",
}

# Credential and hypervisor-CPU fields the tools never set or return.
DROP_FIELDS = {
    "password",
    "old_password",
    "new_password",
    "has_password",
    "proxmox_cpu_type",
    "stripe_processing_fee",
    "stripe_warning",
    "client_secret",
    "user_data",
    "session_token",
    "payment_method_token",
    "kubeconfig",
    "login_session_id",
    # Saved-card ids on domain orders. MCP never pays: checkout happens in the portal.
    "payment_method_id",
    # Customer card details on provider customer records.
    "payment_method_brand",
    "payment_method_last4",
}

BLOCK_RE = re.compile(r"(?m)^(message|service|enum) ([A-Za-z0-9_]+) \{")
FIELD_RE = re.compile(
    r"^(?:repeated|optional|required)?\s*"
    r"(?P<type>map\s*<[^>]+>|[A-Za-z0-9_.]+)\s+"
    r"(?P<name>[A-Za-z0-9_]+)\s*=\s*(?P<num>\d+)\b",
    re.S,
)
RPC_RE = re.compile(r"^rpc\s+([A-Za-z0-9_]+)\s*\(\s*([A-Za-z0-9_.]+)")
RET_RE = re.compile(r"returns\s*\(\s*([A-Za-z0-9_.]+)")


def match_brace(text: str, open_at: int) -> int:
    if text[open_at] != "{":
        raise ValueError("expected {")
    i = open_at
    depth = 0
    n = len(text)
    while i < n:
        if text.startswith("//", i):
            nl = text.find("\n", i)
            i = n if nl < 0 else nl + 1
            continue
        if text.startswith("/*", i):
            end = text.find("*/", i + 2)
            i = n if end < 0 else end + 2
            continue
        c = text[i]
        if c == '"':
            i += 1
            while i < n and text[i] != '"':
                if text[i] == "\\":
                    i += 2
                    continue
                i += 1
            i += 1
            continue
        if c == "{":
            depth += 1
        elif c == "}":
            depth -= 1
            if depth == 0:
                return i
        i += 1
    raise ValueError("unbalanced brace")


def blocks(text: str) -> list[tuple[int, int, str, str]]:
    found = []
    for match in BLOCK_RE.finditer(text):
        brace = match.end() - 1
        end = match_brace(text, brace)
        found.append((match.start(), end + 1, match.group(1), match.group(2)))
    return found


def comment_prefix_start(text: str, start: int) -> int:
    """Include the comment lines directly above a dropped block."""
    line_start = text.rfind("\n", 0, start) + 1
    prefix = text[:line_start]
    lines = prefix.splitlines(keepends=True)
    eaten = 0
    while lines:
        stripped = lines[-1].strip()
        if stripped == "" or stripped.startswith("//") or stripped.startswith("/*"):
            eaten += len(lines[-1])
            lines.pop()
            continue
        break
    return start - eaten


def drop_blocks(text: str) -> str:
    spans = []
    for start, end, kind, name in blocks(text):
        if kind == "service" and name in DROP_SERVICES:
            spans.append((comment_prefix_start(text, start), end))
        elif kind == "message" and name in DROP_MESSAGES:
            spans.append((comment_prefix_start(text, start), end))
        elif kind == "enum" and name in DROP_ENUMS:
            spans.append((comment_prefix_start(text, start), end))
    for start, end in reversed(spans):
        text = text[:start] + text[end:]
    return text


def skip_ws_comment(text: str, i: int) -> int:
    n = len(text)
    while i < n:
        if text[i] in " \t\r\n":
            i += 1
            continue
        if text.startswith("//", i):
            nl = text.find("\n", i)
            i = n if nl < 0 else nl + 1
            continue
        if text.startswith("/*", i):
            end = text.find("*/", i + 2)
            i = n if end < 0 else end + 2
            continue
        break
    return i


def statement_end(text: str, start: int) -> int:
    """End index (exclusive) of the statement that starts at start, depth 0."""
    i = skip_ws_comment(text, start)
    if i >= len(text):
        return len(text)
    head = text[i : i + 32]
    if re.match(r"(message|enum|oneof|extend|service)\b", head):
        brace = text.find("{", i)
        if brace < 0:
            raise ValueError("block without brace")
        return match_brace(text, brace) + 1
    depth_brace = 0
    depth_bracket = 0
    n = len(text)
    while i < n:
        if text.startswith("//", i):
            nl = text.find("\n", i)
            i = n if nl < 0 else nl + 1
            continue
        if text.startswith("/*", i):
            end = text.find("*/", i + 2)
            i = n if end < 0 else end + 2
            continue
        c = text[i]
        if c == '"':
            i += 1
            while i < n and text[i] != '"':
                if text[i] == "\\":
                    i += 2
                    continue
                i += 1
            i += 1
            continue
        if c == "{" and depth_brace == 0 and depth_bracket == 0:
            end = match_brace(text, i) + 1
            if end < n and text[end] == ";":
                end += 1
            return end
        if c == "{":
            depth_brace += 1
        elif c == "}":
            if depth_brace == 0 and depth_bracket == 0:
                return i
            depth_brace -= 1
        elif c == "[":
            depth_bracket += 1
        elif c == "]":
            depth_bracket -= 1
        elif c == ";" and depth_brace == 0 and depth_bracket == 0:
            return i + 1
        i += 1
    return n


def code_only(stmt: str) -> str:
    stmt = re.sub(r"/\*.*?\*/", "", stmt, flags=re.S)
    stmt = re.sub(r"//.*?$", "", stmt, flags=re.M)
    return stmt.strip()


def type_name(raw: str) -> str:
    raw = re.sub(r"\s+", "", raw)
    if raw.startswith("map<"):
        return raw
    return raw.rsplit(".", 1)[-1]


def transform_interior(inner: str, kind: str) -> str:
    out: list[str] = []
    reserved: list[int] = []
    i = 0
    n = len(inner)
    while i < n:
        nxt = skip_ws_comment(inner, i)
        if nxt >= n:
            out.append(inner[i:])
            break
        end = statement_end(inner, nxt)
        gap = inner[i:nxt]
        stmt = inner[nxt:end]
        code = code_only(stmt)
        drop = False
        if kind == "message":
            field = FIELD_RE.match(code)
            if field and (
                field.group("name") in DROP_FIELDS
                or type_name(field.group("type")) in DROP_MESSAGES
            ):
                drop = True
                reserved.append(int(field.group("num")))
        elif kind == "service" and code.startswith("rpc "):
            rpc = RPC_RE.match(code)
            ret = RET_RE.search(code)
            if rpc and (
                rpc.group(1) in DROP_RPCS
                or type_name(rpc.group(2)) in DROP_MESSAGES
                or (ret and type_name(ret.group(1)) in DROP_MESSAGES)
            ):
                drop = True
        if drop:
            # Keep a single newline so messages do not run together.
            if out and not out[-1].endswith("\n"):
                out.append("\n")
            i = end
            continue
        out.append(gap)
        out.append(stmt)
        i = end
    body = "".join(out)
    if reserved:
        nums = ", ".join(str(n) for n in sorted(set(reserved)))
        body = f"\n  reserved {nums};{body}"
    return body


def rewrite_blocks(text: str) -> str:
    found = blocks(text)
    for start, end, kind, _name in reversed(found):
        if kind not in {"message", "service", "enum"}:
            continue
        brace = text.find("{", start, end)
        close = end - 1
        inner = text[brace + 1 : close]
        if kind == "enum":
            updated = transform_enum(inner)
        else:
            updated = transform_interior(inner, kind)
        text = text[: brace + 1] + updated + text[close:]
    return text


def transform_enum(inner: str) -> str:
    kept: list[str] = []
    reserved: list[int] = []
    for line in inner.splitlines(keepends=True):
        match = re.match(r"\s*([A-Za-z0-9_]+)\s*=\s*(\d+)\s*;", line)
        if match and re.search(r"STRIPE|VNC|PASSWORD", match.group(1)):
            reserved.append(int(match.group(2)))
            continue
        kept.append(line)
    body = "".join(kept)
    if reserved:
        nums = ", ".join(str(n) for n in sorted(set(reserved)))
        body = f"\n  reserved {nums};{body}"
    return body


SENSITIVE_COMMENT = re.compile(
    r"stripe|vnc|novnc|\brfb\b|proxmox_cpu|proxmox cpu|\bpassword\b",
    re.I,
)


def scrub_comments(text: str) -> str:
    text = text.replace("password or ", "")
    text = text.replace(" or password", "")
    text = text.replace("password, ", "")
    text = text.replace("ssh_key_ids, must", "ssh_key_ids must")
    text = text.replace(
        "Either user_data, ssh_key_ids must be provided, but only one.",
        "Either user_data or ssh_key_ids must be provided, but only one.",
    )
    kept = []
    for line in text.splitlines(keepends=True):
        newline = "\n" if line.endswith("\n") else ""
        body = line[:-1] if newline else line

        def repl(match: re.Match[str]) -> str:
            if SENSITIVE_COMMENT.search(match.group(0)):
                return ""
            return match.group(0)

        body = re.sub(r"(^|\s)//[^\n]*", repl, body)
        if body.strip() in {
            "// Manual Payout messages",
            "// PayoutInvoice messages",
            "// Payout Configuration",
        }:
            continue
        if body.strip() == "" and line.strip().startswith("//"):
            continue
        kept.append(body.rstrip() + newline)
    return "".join(kept)


def process(text: str) -> str:
    text = drop_blocks(text)
    text = rewrite_blocks(text)
    text = scrub_comments(text)
    text = re.sub(r"\n{3,}", "\n\n", text)
    if not text.endswith("\n"):
        text += "\n"
    return text


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: proto-public-surface.py proto/v1", file=sys.stderr)
        return 2
    root = Path(sys.argv[1])
    if not root.is_dir():
        print(f"not a directory: {root}", file=sys.stderr)
        return 2
    for path in sorted(root.glob("*.proto")):
        original = path.read_text()
        updated = process(original)
        if updated != original:
            path.write_text(updated)
            print(f"stripped {path.name}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

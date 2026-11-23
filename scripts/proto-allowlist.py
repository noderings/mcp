#!/usr/bin/env python3
"""Reduce vendored backend protos to the API surface the MCP server calls.

Run by scripts/proto-sync.sh right after the backend protos are copied, before
scripts/proto-public-surface.py. It:

1. removes every comment (backend comments describe internal behaviour);
2. keeps only the services and RPCs listed in scripts/proto-allowlist.txt;
3. keeps only the messages and enums those RPCs reach, directly or through
   other messages, plus any listed as `type Name` in the allow-list;
4. deletes proto files that end up empty and drops imports nothing uses.

Usage: proto-allowlist.py <allowlist.txt> <proto dir>
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

BLOCK_RE = re.compile(r"(?m)^(message|service|enum) ([A-Za-z0-9_]+) \{")
RPC_RE = re.compile(
    r"\brpc\s+([A-Za-z0-9_]+)\s*\(\s*(?:stream\s+)?([A-Za-z0-9_.]+)\s*\)\s*"
    r"returns\s*\(\s*(?:stream\s+)?([A-Za-z0-9_.]+)\s*\)"
)
IDENT_RE = re.compile(r"\b(?:proto\.v1\.)?([A-Z][A-Za-z0-9_]*)\b")
IMPORT_RE = re.compile(r'(?m)^import\s+"([^"]+)";\n')

# External imports and the text that shows they are used.
EXTERNAL_USE = {
    "google/api/annotations.proto": r"\(google\.api\.http\)",
    "google/api/field_behavior.proto": r"\(google\.api\.field_behavior\)",
    "google/api/visibility.proto": r"\(google\.api\.[a-z_]*visibility\)",
    "google/protobuf/empty.proto": r"google\.protobuf\.Empty\b",
    "google/protobuf/struct.proto": r"google\.protobuf\.(Struct|Value|ListValue|NullValue)\b",
    "google/protobuf/timestamp.proto": r"google\.protobuf\.Timestamp\b",
    "google/protobuf/duration.proto": r"google\.protobuf\.Duration\b",
    "google/protobuf/wrappers.proto": r"google\.protobuf\.[A-Za-z]+Value\b",
    "google/protobuf/field_mask.proto": r"google\.protobuf\.FieldMask\b",
    "buf/validate/validate.proto": r"\(buf\.validate\.",
    "protoc-gen-openapiv2/options/annotations.proto": r"grpc\.gateway\.protoc_gen_openapiv2",
}


def skip_string(text: str, i: int) -> int:
    quote = text[i]
    i += 1
    while i < len(text) and text[i] != quote:
        i += 2 if text[i] == "\\" else 1
    return i + 1


def strip_comments(text: str) -> str:
    out = []
    i, n = 0, len(text)
    while i < n:
        c = text[i]
        if c in "\"'":
            j = skip_string(text, i)
            out.append(text[i:j])
            i = j
        elif text.startswith("//", i):
            nl = text.find("\n", i)
            i = n if nl < 0 else nl
        elif text.startswith("/*", i):
            end = text.find("*/", i + 2)
            i = n if end < 0 else end + 2
        else:
            out.append(c)
            i += 1
    lines = [line.rstrip() for line in "".join(out).splitlines()]
    return "\n".join(lines) + "\n"


def match_brace(text: str, open_at: int) -> int:
    depth = 0
    i = open_at
    while i < len(text):
        c = text[i]
        if c in "\"'":
            i = skip_string(text, i)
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
    for m in BLOCK_RE.finditer(text):
        end = match_brace(text, m.end() - 1)
        found.append((m.start(), end + 1, m.group(1), m.group(2)))
    return found


def short(name: str) -> str:
    return name.rsplit(".", 1)[-1]


def rpc_spans(body: str) -> list[tuple[int, int, str, str, str]]:
    spans = []
    for m in RPC_RE.finditer(body):
        i = m.end()
        while i < len(body) and body[i] in " \t\n":
            i += 1
        end = match_brace(body, i) + 1 if i < len(body) and body[i] == "{" else body.index(";", i) + 1
        spans.append((m.start(), end, m.group(1), short(m.group(2)), short(m.group(3))))
    return spans


def load_allowlist(path: Path) -> tuple[set[str], set[str]]:
    rpcs, types = set(), set()
    for raw in path.read_text().splitlines():
        line = raw.split("#", 1)[0].strip()
        if not line:
            continue
        if line.startswith("type "):
            types.add(line[5:].strip())
        elif re.fullmatch(r"[A-Za-z0-9_]+\.[A-Za-z0-9_]+", line):
            rpcs.add(line)
        else:
            raise SystemExit(f"bad allow-list line: {raw!r}")
    return rpcs, types


def main() -> int:
    if len(sys.argv) != 3:
        print("usage: proto-allowlist.py <allowlist.txt> <proto dir>", file=sys.stderr)
        return 2
    allowed_rpcs, keep_types = load_allowlist(Path(sys.argv[1]))
    root = Path(sys.argv[2])
    files = {p.name: strip_comments(p.read_text()) for p in sorted(root.glob("*.proto"))}

    # Trim services to the allowed RPCs and collect the root types.
    roots = set(keep_types)
    seen_rpcs = set()
    for name, text in files.items():
        for start, end, kind, svc in reversed(blocks(text)):
            if kind != "service":
                continue
            brace = text.index("{", start)
            body = text[brace + 1 : end - 1]
            kept_any = False
            for s, e, rpc, req, resp in reversed(rpc_spans(body)):
                if f"{svc}.{rpc}" in allowed_rpcs:
                    kept_any = True
                    seen_rpcs.add(f"{svc}.{rpc}")
                    roots.update({req, resp})
                else:
                    body = body[:s] + body[e:]
            if kept_any:
                text = text[: brace + 1] + body + text[end - 1 :]
            else:
                text = text[:start] + text[end:]
        files[name] = text

    missing = sorted(allowed_rpcs - seen_rpcs)
    if missing:
        print("allow-listed RPCs not found in backend protos:", ", ".join(missing), file=sys.stderr)
        return 1

    # Reachable messages and enums.
    defs = {}
    for name, text in files.items():
        for start, end, kind, typ in blocks(text):
            if kind != "service":
                defs[typ] = (name, text[start:end])
    missing_types = sorted(t for t in keep_types if t not in defs)
    if missing_types:
        print("allow-listed types not found:", ", ".join(missing_types), file=sys.stderr)
        return 1
    reach, queue = set(), [t for t in roots if t in defs]
    while queue:
        typ = queue.pop()
        if typ in reach:
            continue
        reach.add(typ)
        body = defs[typ][1]
        body = body[body.index("{") :]
        for ref in IDENT_RE.findall(body):
            if ref in defs and ref not in reach:
                queue.append(ref)

    for name, text in list(files.items()):
        for start, end, kind, typ in reversed(blocks(text)):
            if kind != "service" and typ not in reach:
                text = text[:start] + text[end:]
        files[name] = text

    # Delete empty files, then drop unused imports.
    empty = {n for n, t in files.items() if not blocks(t)}
    owner = {typ: f for typ, (f, _) in defs.items() if typ in reach}
    for name in sorted(files):
        if name in empty:
            continue
        text = files[name]
        used_local = {owner[r] for r in IDENT_RE.findall(IMPORT_RE.sub("", text)) if r in owner}

        def keep_import(m: re.Match[str]) -> str:
            path = m.group(1)
            if path.startswith("proto/v1/"):
                target = path.rsplit("/", 1)[-1]
                return m.group(0) if target not in empty and target in used_local and target != name else ""
            pattern = EXTERNAL_USE.get(path)
            if pattern is None or re.search(pattern, text):
                return m.group(0)
            return ""

        text = IMPORT_RE.sub(keep_import, text)
        text = re.sub(r"\n{3,}", "\n\n", text)
        files[name] = text

    for name, text in files.items():
        path = root / name
        if name in empty:
            path.unlink()
            print(f"dropped {name} (nothing the MCP server calls)")
        else:
            path.write_text(text)
    print(f"kept {len(seen_rpcs)} RPCs and {len(reach)} messages/enums")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

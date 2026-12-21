"""Read-only Codex rollout accounting. Persists metadata, never message content.

One tool row joins the original call and its matching result. Native savings
compare the verified full original with all recorded result text, including
any tool wrapper. This is a full-original comparison, not billing or a
prediction of Codex's hypothetical raw-output truncation.
"""
from __future__ import annotations

import gzip
from contextlib import closing
import hashlib
import io
import json
import ntpath
import re
import sqlite3
from pathlib import Path

import tiktoken

ENCODER = tiktoken.get_encoding("o200k_base")
MAX_RECALL = 8 * 1024 * 1024
KNOWN_AUDIT = "01a29793-12f0-7673-bfed-dc8b13f517b3"
UUID = re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}", re.I)
SAFE_ID = re.compile(r"^[A-Za-z0-9_.:-]{1,140}$")
SAFE_LABEL = re.compile(r"^[A-Za-z0-9_. -]{1,80}$")
NATIVE_HINT = re.compile(
    r"^\[full output: & '(?:[^'\r\n]|'')+[/\\]rtk-codex\.exe' recall ([a-f0-9]{32}) --full\]\s*$",
    re.M | re.I,
)
LEGACY_HINT = re.compile(r"^\[full output: rtk recall ([a-f0-9]{16})\]\s*$", re.M | re.I)
ANY_HINT = re.compile(r"\[full output:[^\r\n]*?\brecall\s+([a-f0-9]{16,32})\b", re.I)
RECALL_CMD = re.compile(
    r"""(?:^|[;\n|])\s*(?:&\s+)?(?:(?:['"][^'"\r\n]*rtk-codex\.exe['"])|(?:[^\s;|]*rtk-codex(?:\.exe)?)|rtk(?:\.exe)?|\$rtk)\s+recall\s+['"]?([a-f0-9]{16,32})\b""",
    re.I,
)
TRUNCATED = re.compile(
    r"(?im)^(?:Warning: truncated output|Output truncated|\[.*?output (?:truncated|clipped)\]|Original token count:).*|…\s*\d+ tokens truncated|\.\.\.\s*\d+ tokens truncated"
)
FAILED_RECALL = re.compile(
    r"(?im)RTK recall: (?:missing|invalid|ambiguous)|(?:rtk(?:-codex)?(?:\.exe)?)[^\r\n]{0,100}(?:not recognized|not found)|(?:Process exited with code|exit code:)\s*[1-9]\d*|[\"']exit_code[\"']\s*:\s*[1-9]\d*"
)
JS_SHELL = re.compile(r"\btools\.(?:exec_command|shell_command)\s*\(")
JS_CMD_LITERAL = re.compile(r"""\btools\.(?:exec_command|shell_command)\s*\(\s*\{\s*(?:cmd|command)\s*:\s*(?P<literal>"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\x60(?:\\.|[^\x60\\])*\x60)""", re.S)
PRODUCER = re.compile(
    r"^(?:(?:npm|pnpm|yarn|bun) (?:run )?(?:test|build|lint|typecheck|check)|(?:mvn|gradle|gradlew) (?:test|build)|ninja(?: -j \d+)?|make(?: (?:all|test|build|check))?|node --test|(?:python3? -m )?(?:pytest|unittest)|cargo (?:test|build|check|clippy)|go (?:test|build|vet)|dotnet (?:test|build)|(?:npx )?(?:tsc|eslint|vitest run|jest)|ruff check|cmake --build|msbuild|git (?:log|status))(?:\s|$)",
    re.I,
)
USAGE_FIELDS = ("input_tokens", "cached_input_tokens", "cache_write_input_tokens", "output_tokens", "reasoning_output_tokens", "total_tokens")


def tokens(text: str) -> int:
    return len(ENCODER.encode_ordinary(text))


def digest(text: str) -> str:
    return hashlib.sha256(text.encode("utf-8", "replace")).hexdigest()


def safe_id(value, default=""):
    return value if isinstance(value, str) and SAFE_ID.fullmatch(value) else default


def safe_label(value, default="unknown"):
    return value if isinstance(value, str) and SAFE_LABEL.fullmatch(value) else default


def parse_json(value):
    if isinstance(value, dict):
        return value
    try:
        parsed = json.loads(value)
        return parsed if isinstance(parsed, dict) else {}
    except (TypeError, ValueError):
        return {}


def output_text(value):
    if isinstance(value, str):
        return [value], False
    if isinstance(value, list):
        blocks = [item["text"] for item in value if isinstance(item, dict) and isinstance(item.get("text"), str)]
        return blocks, len(blocks) != len(value)
    return [], value is not None


def js_literal(value):
    """Decode the simple literal subset only; reject interpolation and code."""
    if value[0] == '"':
        try:
            return json.loads(value)
        except ValueError:
            return None
    if value[0] == chr(96) and "${" in value:
        return None
    body = value[1:-1]
    table = {"\\": "\\", "'": "'", '"': '"', chr(96): chr(96), "n": "\n", "r": "\r", "t": "\t"}
    try:
        return re.sub(r"\\(.)", lambda m: table[m[1]], body, flags=re.S)
    except KeyError:
        return None


def literal_command(name: str, text: str):
    parsed = parse_json(text)
    if name.lower().split("__")[-1] in ("exec_command", "shell_command", "bash", "terminal"):
        return next((parsed[k] for k in ("cmd", "command") if isinstance(parsed.get(k), str)), None)
    if name.lower().split("__")[-1] != "exec":
        return None
    # A single literal nested command excludes batch calls or computed JS.
    if len(JS_SHELL.findall(text)) != 1:
        return None
    match = JS_CMD_LITERAL.search(text)
    if not match:
        return None
    # If the enclosing script conditionally or repeatedly executes the call,
    # the result is not attributable to just this one literal.
    if re.search(r"\b(?:for|while|if)\s*\(|Promise\.all|\.map\s*\(", text):
        return None
    return js_literal(match["literal"])


def classify(name: str, text: str, command: str | None):
    """Stable coarse buckets and allowlisted command-family representatives."""
    leaf = name.lower().split("__")[-1]
    if command:
        s = command.strip()
        if RECALL_CMD.search(s):
            return "shell/recall", "rtk recall"
        rules = [
            (r"\b(?:Get-Content|cat|type|head|tail|Get-Item|Get-ChildItem|ls)\b", "shell/read"),
            (r"\b(?:rg|grep|Select-String|findstr|find)\b", "shell/search"),
            (r"\bgit\s+(?:status|log|diff|show|rev-parse|ls-files|branch)\b", "shell/git"),
            (r"\b(?:npm|pnpm|yarn|bun)\s+(?:run\s+)?(?:test|build|lint|check|typecheck)\b|\b(?:node --test|pytest|unittest|cargo test|cargo build|go test|go build|dotnet test|dotnet build|tsc|eslint|ruff check|ninja|make)\b", "shell/build-test"),
        ]
        matches = [(match, group) for pattern, group in rules if (match := re.search(pattern, s, re.I))]
        if matches:
            match, group = min(matches, key=lambda pair: pair[0].start())
            return group, safe_label(re.sub(r"\s+", " ", match.group()).lower(), group)
        return "shell/other", "other shell"
    if leaf in ("write_stdin", "wait"):
        return "shell/poll", leaf
    if leaf == "exec":
        if re.search(r"\btools\.web__run\s*\(", text):
            return "research/web", "web.run"
        if JS_SHELL.search(text) or re.search(r"\btools\.write_stdin\s*\(", text):
            return "shell/batch", "shell batch"
        if re.search(r"\btools\.apply_patch\s*\(", text):
            return "edit/patch", "apply_patch"
        if re.search(r"\btools\.mcp__", text):
            return "connector/batch", "connector batch"
        return "code/exec", "code exec"
    if leaf in ("spawn_agent", "send_message", "followup_task", "wait_agent", "list_agents", "interrupt_agent", "list_agent_models"):
        return "agent/coordination", leaf
    if leaf in ("js", "js_reset"):
        return "ui/automation", leaf
    if leaf == "apply_patch":
        return "edit/patch", leaf
    if leaf in ("run", "web_run"):
        return "research/web", leaf
    return "tool/other", safe_label(leaf, "other")


def actual_producer(command):
    if not command:
        return False
    s = command.strip()
    # Literal automatic producer grammar is intentionally narrower than shell
    # syntax. Reject docs/read replay, raw mode, redirection and compound code.
    if ("# raw" in s or any(ch in s for ch in "\r\n$;{}") or
            re.search(r"\b(?:Get-Content|Out-File|Write-Output|echo|cat)\b", s, re.I)):
        return False
    if PRODUCER.match(s):
        return True
    # Explicit native filter/run command (not a recall or diagnostic mention).
    return bool(re.match(r"""(?:&\s+)?(?:['"][^'"\r\n]*rtk-codex\.exe['"]|\S*rtk-codex\.exe)\s+(?:run|filter|git)\b""", s, re.I))


def framed_text(block):
    """Known shell envelopes only, otherwise retain text as an uncertain wrapper."""
    parsed = parse_json(block)
    if isinstance(parsed.get("output"), str) and any(k in parsed for k in ("exit_code", "session_id", "wall_time_seconds", "chunk_id")):
        return parsed["output"], True
    # functions.exec publishes a synthetic script-result envelope.
    match = re.match(r"(?s)^(?:Script completed|Wall time:|Chunk ID:|Process exited with code|Final output:|Output:)[^\r\n]*\r?\n", block)
    if match:
        marker = re.search(r"(?m)^Output:\s*\r?\n", block[:2000])
        if marker:
            payload = block[marker.end():]
            nested = parse_json(payload)
            if isinstance(nested.get("output"), str) and any(k in nested for k in ("exit_code", "session_id", "wall_time_seconds", "chunk_id")):
                return nested["output"], True
            return payload, True
        marker = re.search(r"(?m)^Final output:\s*\r?\n", block[:2000])
        if marker:
            payload = block[marker.end():]
            nested = parse_json(payload)
            if isinstance(nested.get("output"), str) and any(k in nested for k in ("exit_code", "session_id", "wall_time_seconds", "chunk_id")):
                return nested["output"], True
            return payload, True
    return block, False


def original_tokens(home: Path, hash_id: str):
    """Read retained originals through their immutable storage formats.

    Native hashes are SHA-256 prefixes. Legacy SQLite IDs are validated against
    the stored row and complete byte count, and gzip verifies its CRC, but do
    not assert SHA identity. No adapter recall call or timestamp update.
    """
    store = home / "rtk-output-state" / "entries"
    try:
        if len(hash_id) == 32:
            path = store / (hash_id + ".gz")
            if path.is_symlink():
                return None, "unverified_hint"
            with gzip.open(path, "rb") as f:
                raw = f.read(MAX_RECALL + 1)
            if len(raw) > MAX_RECALL or hashlib.sha256(raw).hexdigest()[:32] != hash_id:
                return None, "unverified_hint"
            return tokens(raw.decode("utf-8", "strict")), "confirmed_native_view"
        if len(hash_id) == 16:
            path = store / (hash_id + ".db")
            if path.is_symlink() or not path.is_file():
                return None, "legacy_unknown"
            with closing(sqlite3.connect(path.resolve().as_uri() + "?mode=ro&immutable=1", uri=True)) as conn:
                row = conn.execute(
                    "SELECT hash,byte_size,truncated,codec,blob FROM recall WHERE hash=?", (hash_id,)
                ).fetchone()
            if not row or row[0] != hash_id or row[1] > MAX_RECALL or row[2] or row[3] != "gzip":
                return None, "legacy_unknown"
            with gzip.GzipFile(fileobj=io.BytesIO(row[4])) as f:
                raw = f.read(MAX_RECALL + 1)
            if len(raw) != row[1] or len(raw) > MAX_RECALL:
                return None, "legacy_unknown"
            return tokens(raw.decode("utf-8", "strict")), "legacy_store_verified"
    except FileNotFoundError:
        return None, "missing_raw"
    except (OSError, ValueError, EOFError, sqlite3.Error):
        return None, "unverified_hint" if len(hash_id) == 32 else "legacy_unknown"
    return None, "unverified_hint"


class SessionScanner:
    def __init__(self, codex_home: Path, fallback_session_id: str = "", state: dict | None = None):
        self.home = Path(codex_home)
        physical = UUID.findall(fallback_session_id) if isinstance(fallback_session_id, str) else []
        self.physical_id = physical[-1].lower() if physical else ""
        self.session_id = self.physical_id or safe_id(fallback_session_id, "unknown")
        self.own_meta_seen = False
        self.skip_inherited = False
        self.inherited_events_skipped = 0
        self.parent_session_id = None
        self.project = "unknown"
        self.scope = "day_to_day"
        self.origin = "unknown"
        self.model = "unknown"
        self.effort = "unknown"
        self.calls = {}
        self.raw_cache = {}
        self.completed = set()
        if state:
            for key in ("physical_id", "session_id", "project", "scope", "origin", "model", "effort", "own_meta_seen", "skip_inherited", "inherited_events_skipped", "parent_session_id"):
                setattr(self, key, state.get(key, getattr(self, key)))
            self.calls = state.get("calls", {})
            self.completed = set(state.get("completed", []))

    def state(self):
        value = {k: getattr(self, k) for k in ("physical_id", "session_id", "project", "scope", "origin", "model", "effort", "own_meta_seen", "skip_inherited", "inherited_events_skipped", "parent_session_id", "calls")}
        value["completed"] = sorted(self.completed)
        return value

    def set_project(self, cwd):
        if not isinstance(cwd, str) or not cwd:
            return
        project = safe_label(ntpath.basename(cwd.rstrip("/\\")))
        self.project = project
        if project.lower() in ("rtk-codex", "go-ex", "session-audit", "session-stress", "v12-final-live"):
            self.scope = "rtk_audit"

    def row(self, kind, event, ordinal, suffix=""):
        ts = event.get("timestamp", "")
        timestamp = ts if isinstance(ts, str) and re.fullmatch(r"[0-9TtZz: .+\-]{10,64}", ts) else ""
        return dict(kind=kind, event_id=f"{self.session_id}:{kind}:{suffix or ordinal}",
                    session_id=self.session_id, timestamp=timestamp, project=self.project, scope=self.scope,
                    origin=self.origin, model=self.model, effort=self.effort, parent_session_id=self.parent_session_id,
                    inherited_events_skipped=self.inherited_events_skipped)

    def feed(self, event: dict, ordinal: int) -> list[dict]:
        p = event.get("payload", {})
        if not isinstance(p, dict):
            return []
        t = event.get("type")
        typ = p.get("type")
        if t == "session_meta":
            meta_id = safe_id(p.get("id"), safe_id(p.get("session_id")))
            source = p.get("source")
            # Physical rollout UUID is the owning thread. Fork rollouts can
            # contain a foreign metadata record and the parent's copied
            # history, including old tool results and old turns.
            if self.physical_id and meta_id and meta_id.lower() != self.physical_id:
                self.parent_session_id = meta_id
                if meta_id == KNOWN_AUDIT:
                    self.scope = "rtk_audit"
                self.skip_inherited = True
                self.calls.clear()
                return []
            if self.own_meta_seen and meta_id and meta_id != self.session_id:
                self.parent_session_id = meta_id
                if meta_id == KNOWN_AUDIT:
                    self.scope = "rtk_audit"
                self.skip_inherited = True
                self.calls.clear()
                return []
            if not self.own_meta_seen:
                self.session_id = self.physical_id or meta_id or self.session_id
                self.own_meta_seen = True
                self.set_project(p.get("cwd"))
                if isinstance(source, dict) and "subagent" in source:
                    self.origin = "subagent"
                    parent = source.get("subagent", {})
                    if isinstance(parent, dict):
                        spawn = parent.get("thread_spawn", {})
                        if isinstance(spawn, dict):
                            self.parent_session_id = safe_id(spawn.get("parent_thread_id")) or None
                    session_parent = safe_id(p.get("session_id"))
                    if not self.parent_session_id and session_parent and session_parent != self.session_id:
                        self.parent_session_id = session_parent
                    if KNOWN_AUDIT in json.dumps(source):
                        self.scope = "rtk_audit"
                elif isinstance(source, str):
                    self.origin = safe_label(source.lower())
                elif isinstance(p.get("originator"), str):
                    self.origin = safe_label(p["originator"].lower())
                if self.session_id == KNOWN_AUDIT:
                    self.scope = "rtk_audit"
            return []
        if self.skip_inherited:
            if t == "event_msg" and typ == "thread_settings_applied" and p.get("thread_id") == self.session_id:
                self.skip_inherited = False
                self.calls.clear()
            else:
                self.inherited_events_skipped += 1
            return []
        if t == "turn_context":
            self.set_project(p.get("cwd"))
            self.model = safe_label(p.get("model"))
            self.effort = safe_label(p.get("effort"))
            return [self.row("turn", event, ordinal)]
        if t == "event_msg" and typ == "token_count":
            info = p.get("info")
            if not isinstance(info, dict) or not isinstance(info.get("total_token_usage"), dict):
                return []
            total = info["total_token_usage"]
            last = info.get("last_token_usage") or {}
            row = self.row("usage", event, ordinal)
            row["usage"] = {k: total[k] for k in USAGE_FIELDS if isinstance(total.get(k), int)}
            row["last_usage"] = {k: last[k] for k in USAGE_FIELDS if isinstance(last.get(k), int)}
            row["context_window"] = info.get("model_context_window") if isinstance(info.get("model_context_window"), int) else None
            return [row]
        if t != "response_item":
            return []
        cid = safe_id(p.get("call_id"))
        if typ in ("function_call", "custom_tool_call"):
            if not cid or cid in self.completed:
                return []
            name = safe_id(p.get("name"), "unknown")
            text = p.get("arguments", p.get("input", ""))
            if not isinstance(text, str):
                text = json.dumps(text, ensure_ascii=False)
            command = literal_command(name, text)
            group, family = classify(name, text, command)
            recovery = RECALL_CMD.findall(command or "")
            recovery_hash = recovery[0].lower() if len(recovery) == 1 else None
            flags = []
            if recovery_hash:
                flags.append("confirmed_recovery")
            elif re.search(r"\brecall\s+[a-f0-9]{16,32}\b", text, re.I):
                flags.append("recovery_mention")
            if actual_producer(command):
                flags.append("eligible_producer")
            self.calls[cid] = dict(tool=name, group=group, command_family=family, input_tokens=tokens(text),
                                   command_hash=digest(name + "\0" + text), recovery_hash=recovery_hash, flags=flags)
            return []
        if typ not in ("function_call_output", "custom_tool_call_output"):
            return []
        if cid and cid in self.completed:
            return []
        if cid:
            self.completed.add(cid)
        row = self.row("tool", event, ordinal, cid or str(ordinal))
        call = self.calls.pop(cid, None)
        if call is None:
            call = dict(tool="unknown", group="tool/unmatched", command_family="unknown", input_tokens=None,
                        command_hash=None, recovery_hash=None, flags=["unobserved_input"])
        row.update(call)
        flags = list(row["flags"])
        blocks, media = output_text(p.get("output"))
        text = "\n".join(blocks)
        row.update(output_tokens=sum(tokens(b) for b in blocks), output_hash=digest(text) if blocks and not media else None,
                   raw_tokens=None, view_tokens=None, savings_tokens=None, recall_hash=None, recovery_tokens=None)
        if media:
            flags.append("nontext")
        if TRUNCATED.search(text):
            flags.append("truncated")
        if re.search(r'(?im)^Script running with cell ID|^Wall time:.*\n.*running with session ID|[\"\']session_id[\"\']\s*:\s*\d+', text):
            flags.append("partial_output")
        if row["recovery_hash"]:
            row["recovery_tokens"] = (row["input_tokens"] or 0) + row["output_tokens"]
            if FAILED_RECALL.search(text):
                flags.append("failed_recovery")
        else:
            extracted = [framed_text(b)[0] for b in blocks]
            all_hints = ANY_HINT.findall("\n".join(extracted))
            native = [h.lower() for b in extracted for h in NATIVE_HINT.findall(b)]
            legacy = [h.lower() for b in extracted for h in LEGACY_HINT.findall(b)]
            strict = native + legacy
            if all_hints:
                if len(strict) != 1 or len(all_hints) != 1 or "eligible_producer" not in flags or "recovery_mention" in flags:
                    flags.append("ambiguous_hint")
                else:
                    hid = strict[0]
                    row["recall_hash"] = hid
                    if hid not in self.raw_cache:
                        self.raw_cache[hid] = original_tokens(self.home, hid)
                    raw, confidence = self.raw_cache[hid]
                    flags.append(confidence)
                    row["raw_tokens"] = raw
                    # The original is exact/verified within its own store.
                    # Count the whole recorded result as view, conservatively
                    # charging wrapper overhead. Unknown truncation cannot
                    # establish comparative savings.
                    row["view_tokens"] = row["output_tokens"]
                    if raw is not None and not any(f in flags for f in ("truncated", "partial_output", "nontext")):
                        row["savings_tokens"] = raw - row["view_tokens"]
                        flags.append("lower_bound")
            elif "eligible_producer" in flags:
                flags.append("raw_bypass")
        row["flags"] = list(dict.fromkeys(flags))
        return [row]

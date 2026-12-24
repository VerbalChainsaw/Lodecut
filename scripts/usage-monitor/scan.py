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
AUDIT_COMPONENTS = frozenset(("lodecut", "rtk-codex", "go-ex", "session-audit", "session-stress",
                              "v12-final-live", "rc2-worktree", "rc2-runtime", "rc2-validation",
                              "rtk-performance", "architecture-audit", "live-acceptance"))


def audit_workdir(cwd):
    return isinstance(cwd, str) and bool(
        AUDIT_COMPONENTS.intersection(re.split(r"[/\\]+", cwd.lower())))


UUID = re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}", re.I)
SAFE_ID = re.compile(r"^[A-Za-z0-9_.:-]{1,140}$")
SAFE_LABEL = re.compile(r"^[A-Za-z0-9_. -]{1,80}$")
# Transcripts from before version 1.4.0 hold the old name, RTK-Codex.


def either_name(text):
    return re.escape(text).replace(re.escape("@LDC-"), "@(?:LDC|RTK)-")


def has_marker(body, *markers):
    return any(m in body or m.replace("@LDC-", "@RTK-").replace("[Lodecut ", "[RTK ") in body for m in markers)


NATIVE_HANDLE = r"& '(?:[^'\r\n]|'')+[/\\](?:lodecut|rtk-codex)\.exe' recall ([a-f0-9]{32})"
NATIVE_INLINE = r"\[full output: " + NATIVE_HANDLE + r" --full\]"
NATIVE_HINT = re.compile(r"^" + NATIVE_INLINE + r"[^\S\r\n]*\r?$", re.M | re.I)
STDERR_HEADER_TEXT = ("@LDC-UNITTEST-1 Exact Python unittest stderr. @LDC-OK lists passing method names in order: "
                      "NAME (CLASS.NAME) ... ok, with declared newline. @LDC-FILE keeps exact path and frame details. "
                      "Use --find 'TEXT' or --grep REGEX for original lines. ")
STDERR_HEADER = re.compile(r"^" + either_name(STDERR_HEADER_TEXT) + NATIVE_INLINE + r"\r?$", re.M)
STDERR_FOOTER = re.compile(r"^@(?:LDC|RTK)-END stderr " + NATIVE_INLINE + r"\r?$", re.M)
SNAPSHOT_HEADER = re.compile(
    r"^\[(?:Lodecut|RTK) snapshot (retained|UNCHANGED against prior verified snapshot \(stdout, stderr and exit match\)); "
    r"(stdout|stderr); exit (-?\d+)\]\r?\n" + NATIVE_INLINE +
    r"\r?\nUse --find TEXT or --grep REGEX --context 2 on this recall command for narrow recovery\.\r?$",
    re.M,
)
SNAPSHOT_FOOTER = re.compile(r"^\[(?:Lodecut|RTK) snapshot stderr recovery\] " + NATIVE_INLINE + r"\r?$", re.M)
PAGE_HEADER = re.compile(r"^Paged records ([0-9]{1,4})-([0-9]{1,4}) of ([0-9]{1,4}); keys \[.*\]; '-' unquoted = missing\r?$", re.M)
TABLE_HEADER = re.compile(r"^(?:JSON array|NDJSON): ([0-9]{1,4}) rows; keys \[.*\]; '-' unquoted = missing\r?$", re.M)
PAGE_NEXT = re.compile(r"^\[next rows: " + NATIVE_HANDLE + r" --table-(?:dict-)?page ([0-9]{1,4})\]\r?$", re.M | re.I)
GENERAL_VIEW = re.compile(r"\[x[0-9]+\]|\[previous [0-9]+ lines x[0-9]+ total\]|"
                          r"\[(?:Go package|Cargo) PASS:| ordered progress records; template|"
                          r"\[Large terminal output: exact original retained for narrow recovery\]")
SEARCH_HEADER_TEXT = ("@LDC-RG-1 Exact rg rows; each @LDC-FILE JSON path prefixes following original "
                      "line numbers and text until the next @LDC-FILE.")
SEARCH_ROOT_HEADER_TEXT = ("@LDC-RG-2 Exact rg rows. Path = @LDC-ROOT prefix + @F part + "
                           "optional @LDC-TAIL suffix. Original line numbers and text follow each @F.")
SEARCH_HEADER = re.compile(r"^(?:" + either_name(SEARCH_HEADER_TEXT) + "|" +
                           either_name(SEARCH_ROOT_HEADER_TEXT) + r")\r?$", re.M)
SEARCH_ROOT = re.compile(r"^@(?:LDC|RTK)-ROOT ", re.M)
SEARCH_FILE = re.compile(r"^@(?:LDC|RTK)-FILE ", re.M)
SEARCH_SHORT_FILE = re.compile(r"^@F ", re.M)
SEARCH_ARG = re.compile(r"""(?:--color=never|[a-zA-Z0-9_.:/\\\-]+|'[^'\r\n`]+'|"[^"\r\n$`]+")""")
SEARCH_FLAG = {"-n", "--line-number", "-nH", "-Hn", "-H", "--with-filename", "--no-heading",
               "--color=never", "-F", "--fixed-strings", "-i", "--ignore-case",
               "-S", "--smart-case", "--hidden", "--no-ignore"}
SEARCH_VALUE_FLAG = {"-g", "--glob", "-t", "--type", "-m", "--max-count", "--max-depth", "-e", "--regexp", "--color", "--sort"}
LEGACY_HINT = re.compile(r"^\[full output: rtk recall ([a-f0-9]{16})\]\s*$", re.M | re.I)
ANY_HINT = re.compile(r"\[full output:[^\r\n]*?\brecall\s+([a-f0-9]{16,32})\b", re.I)
RECALL_CMD = re.compile(
    r"""(?:^|[;\n|])\s*(?:&\s+)?(?:(?:['"][^'"\r\n]*(?:lodecut|rtk-codex)\.exe['"])|(?:[^\s;|]*(?:lodecut|rtk-codex)(?:\.exe)?)|rtk(?:\.exe)?|\$rtk)\s+recall\s+['"]?([a-f0-9]{16,32})\b""",
    re.I,
)
TRUNCATED = re.compile(
    r"(?im)^(?:Warning: truncated output|Output truncated|\[.*?output (?:truncated|clipped)\]|Original token count:).*|…\s*\d+ tokens truncated|\.\.\.\s*\d+ tokens truncated"
)
FAILED_RECALL = re.compile(
    r"(?im)(?:Lodecut|RTK) recall: (?:missing|invalid|ambiguous)|(?:lodecut|rtk(?:-codex)?)(?:\.exe)?[^\r\n]{0,100}(?:not recognized|not found)|(?:Process exited with code|exit code:)\s*[1-9]\d*|[\"']exit_code[\"']\s*:\s*[1-9]\d*|^No exact literal match\.?$|^table page row out of range|^invalid native recall entry"
)
JS_SHELL = re.compile(r"\btools\.(?:exec_command|shell_command)\s*\(")
JS_TOOL = re.compile(r"\btools\.[A-Za-z0-9_]+\s*\(")
JS_STRING = r"""(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\x60(?:\\.|[^\x60\\])*\x60)"""
# Workdir, time and token bounds are often passed before cmd. Admit only
# literal known options; computed variables/objects are not attributable.
JS_PRE_OPTION = r"(?:(?:workdir|shell)\s*:\s*" + JS_STRING + r"|(?:yield_time_ms|max_output_tokens)\s*:\s*[0-9]+|(?:login|tty)\s*:\s*(?:true|false))\s*,\s*"
JS_CMD_LITERAL = re.compile(r"\btools\.(?:exec_command|shell_command)\s*\(\s*\{\s*(?:" + JS_PRE_OPTION
                            + r")*(?:cmd|command)\s*:\s*(?P<literal>" + JS_STRING + r")", re.S)
PRODUCER = re.compile(
    r"^(?:(?:npm|pnpm|yarn|bun) (?:run )?(?:test|build|lint|typecheck|check)|(?:mvn|gradle|gradlew) (?:test|build)|ninja(?: -j \d+)?|make(?: (?:all|test|build|check))?|node --test|(?:python3? -m )?(?:pytest|unittest)|python3? -B -m unittest|cargo (?:test|build|check|clippy)|go (?:test|build|vet)|dotnet (?:test|build)|(?:npx )?(?:tsc|eslint|vitest run|jest)|ruff check|cmake --build|msbuild|git (?:log|status))(?:\s|$)",
    re.I,
)
JOB_ARG = r"""(?: (?:[a-zA-Z0-9_.][a-zA-Z0-9_./-]*|'[a-zA-Z0-9_.][a-zA-Z0-9_./ -]*'|"[a-zA-Z0-9_.][a-zA-Z0-9_./ -]*"|-q|-v|-vv|--(?:quiet|verbose|noEmit|runInBand|workspace|all-targets|release|locked|offline|no-build|no-restore)))*"""
EXPLICIT_JOB = re.compile(
    r"(?:npm|pnpm|yarn|bun) (?:run )?(?:test|build|lint|typecheck|check)|(?:mvn|gradle|gradlew) (?:test|build)|"
    r"ninja(?: -j [1-9][0-9]{0,2})?|make(?: (?:all|test|build|check))?|"
    r"(?:node --test|(?:python3? -m )?(?:pytest|unittest)|python3? -B -m unittest|cargo (?:test|build|check|clippy)|"
    r"go (?:test|build|vet)|dotnet (?:test|build)|(?:npx )?(?:tsc|eslint|vitest run|jest)|ruff check|cmake --build|msbuild)" + JOB_ARG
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
    if len(JS_SHELL.findall(text)) != 1 or len(JS_TOOL.findall(text)) != 1:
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


def search_producer(command):
    """Conservative subset of the native bare literal rg search grammar."""
    start = re.match(r"^rg(?:\.exe)? ", command)
    if (not start or len(command) > 2048 or
            re.search(r"[\x00-\x1f\x7f-\x9f\u2018-\u201f]|secret|passwd|password|token|credential|auth|api[-_]?key|\.env|\.pem", command, re.I)):
        return False
    args = []
    pos = start.end() - 1
    while pos < len(command):
        if command[pos] != " ":
            return False
        pos += 1
        while pos < len(command) and command[pos] == " ":
            pos += 1
        if pos == len(command):
            return False
        match = SEARCH_ARG.match(command, pos)
        if not match:
            return False
        value = match[0]
        args.append(value[1:-1] if value[0] in ("'", '"') else value)
        pos = match.end()
    numbered = False
    pattern = False
    end_options = False
    i = 0
    while i < len(args):
        arg = args[i]
        if end_options:
            pattern = True
        elif arg == "--":
            end_options = True
        elif arg in SEARCH_FLAG:
            numbered = numbered or arg in ("-n", "--line-number", "-nH", "-Hn")
        elif arg in SEARCH_VALUE_FLAG:
            i += 1
            if i == len(args):
                return False
            val = args[i]
            if arg in ("-m", "--max-count", "--max-depth") and not (val.isascii() and val.isdecimal() and len(val) <= 18):
                return False
            if arg == "--color" and val != "never":
                return False
            if arg == "--sort" and val != "path":
                return False
            pattern = pattern or arg in ("-e", "--regexp")
        elif arg.startswith("-"):
            return False
        else:
            pattern = True
        i += 1
    return numbered and pattern


def producer_mode(command):
    """Identify literal producer intent. Specialized views require matching intent."""
    if not command:
        return None
    s = command.strip()
    if search_producer(s):
        return "search"
    mode = "general"
    explicit = re.search(r" # (?:lodecut|rtk)-(stderr|pages|repeat|evidence)$", s)
    if explicit:
        mode = {"repeat": "snapshot", "evidence": "general"}.get(explicit[1], explicit[1])
        s = s[:explicit.start()]
        if any(ch in s for ch in "|&<>"):
            return None
    # Literal automatic producer grammar is intentionally narrower than shell
    # syntax. Reject docs/read replay, raw mode, redirection and compound code.
    if ("#" in s or any(ch in s for ch in "\r\n$;{}") or
            re.search(r"\b(?:Get-Content|Out-File|Write-Output|echo|cat)\b", s, re.I)):
        return None
    if mode != "general":
        git = mode == "snapshot" and re.fullmatch(r"git (?:status(?: --short| -s| --porcelain)?|log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}))?)", s)
        if git:
            return mode
        if re.search(r"secret|passwd|password|token|credential|auth|api[-_]?key|\.env|json|xml|junit|sarif|watch|reporter|interactive|\.pem", s, re.I):
            return None
        if EXPLICIT_JOB.fullmatch(s) or re.fullmatch(r"(?:node|python3?) [a-zA-Z0-9_.][a-zA-Z0-9_./-]*\.(?:js|cjs|mjs|py)", s):
            return mode
        return None
    if PRODUCER.match(s):
        if (not explicit and EXPLICIT_JOB.fullmatch(s) and re.match(r"^python3? (?:-B )?-m unittest ", s)
                and any(arg in ("-v", "--verbose") for arg in s.split())
                and not any(ch in s for ch in "|&<>")):
            return "stderr"
        return "general"
    # Explicit native filter/run command (not a recall or diagnostic mention).
    native = re.match(r"""(?:&\s+)?(?:['"][^'"\r\n]*(?:lodecut|rtk-codex)\.exe['"]|\S*(?:lodecut|rtk-codex)\.exe)\s+(.+)$""", s, re.I)
    if not native:
        return None
    args = native[1]
    if re.fullmatch(r"filter --table-(?:dict-)?pages", args):
        return "pages"
    if re.match(r"terminal (?:Stderr|Pages) -- \S", args):
        return "stderr" if args.startswith("terminal Stderr") else "pages"
    if re.match(r"snapshot [A-Za-z0-9_.:-]{1,128} -- \S", args):
        return "snapshot"
    return "general" if re.match(r"(?:run|filter|git)\b", args) else None


def actual_producer(command):
    return producer_mode(command) is not None


def recovery_identity(command):
    if not command:
        return None, None
    s = command.strip()
    # A common status-propagating suffix is part of the same request, not
    # another producer. Reject additional calls and computed shell input.
    s = re.sub(r";\s*exit \$LASTEXITCODE\s*$", "", s, flags=re.I)
    unquoted = re.sub(r"'(?:[^']|'')*'|\"(?:[^\"]|\"\")*\"", "", s)
    if re.search(r"[;\r\n|<>]|(?<!^)\s&\s", unquoted):
        return None, None
    m = RECALL_CMD.match(s)
    if not m:
        return None, None
    tail = s[m.end():]
    mode = "pages" if re.match(r"\s+--table-(?:dict-)?page(?:\s|$)", tail) else None
    return m[1].lower(), mode


def represented_originals(mode, body):
    """Recognize exact emitted marker relationships, not arbitrary repeated hints.

    Returns the represented stream IDs, and whether one possible companion
    stream is absent. Distinct explicit snapshot labels can legitimately
    represent identical bytes twice. Duplicate edge hints never do.
    """
    all_ids = [h.lower() for h in ANY_HINT.findall(body)]
    stand = [h.lower() for h in NATIVE_HINT.findall(body)]
    legacy = [h.lower() for h in LEGACY_HINT.findall(body)]
    if not all_ids or not mode:
        return None
    if mode == "stderr":
        head = STDERR_HEADER.findall(body)
        foot = STDERR_FOOTER.findall(body)
        if head or foot:
            if (len(head) != 1 or foot != head or len(stand) > 1 or legacy
                    or len(all_ids) != 2 + len(stand)):
                return None
            first = STDERR_HEADER.search(body)
            last = STDERR_FOOTER.search(body)
            if first.start() >= last.start():
                return None
            if stand:
                # The actual final stdout view precedes final stderr
                # presentation. Require its known native view marker too,
                # rather than attributing an arbitrary copied recall line.
                stdout_hint = NATIVE_HINT.search(body)
                if stdout_hint.start() >= first.start() or not GENERAL_VIEW.search(body[:first.start()]):
                    return None
            # The single ordinary native stdout view, if present, follows
            # the same separate-stream contract. Identical IDs without two
            # explicit stream labels do not establish two originals.
            ids = list(dict.fromkeys(stand + head))
            return ids, len(ids) != 2
        # Recognized stdout-only compression remains a valid lower bound.
        if (len(stand) == len(all_ids) == 1 and not legacy and GENERAL_VIEW.search(body)
                and not has_marker(body, "@LDC-UNITTEST-1", "@LDC-END stderr")):
            return stand, True
        return None
    if mode == "snapshot":
        heads = SNAPSHOT_HEADER.findall(body)
        tails = SNAPSHOT_FOOTER.findall(body)
        if not heads or len(heads) > 2 or len({h[1] for h in heads}) != len(heads) or len({(h[0], h[2]) for h in heads}) != 1:
            return None
        ids = [h[3] for h in heads]
        expected_tail = [h[3] for h in heads if h[0] == "retained" and h[1] == "stderr"]
        if tails != expected_tail or stand != ids or legacy or len(all_ids) != len(ids) + len(tails):
            return None
        return ids, len(ids) != 2
    if mode == "pages":
        page = PAGE_HEADER.findall(body)
        table = TABLE_HEADER.findall(body)
        nxt = PAGE_NEXT.findall(body)
        if len(stand) != 1 or len(all_ids) != 1 or legacy or len(page) + len(table) != 1:
            return None
        header = (PAGE_HEADER if page else TABLE_HEADER).search(body)
        hint = NATIVE_HINT.search(body)
        if not header.start() < hint.start() or (nxt and PAGE_NEXT.search(body).start() < hint.start()):
            return None
        if page:
            start, end, total = map(int, page[0])
            if start != 1 or not 1 <= end <= total <= 8192:
                return None
            if (end < total and nxt != [(stand[0], str(end + 1))]) or (end == total and nxt):
                return None
        elif nxt:
            return None
        # The page represents stdout; the other stream may be present.
        return stand, True
    if mode == "search":
        header = SEARCH_HEADER.search(body)
        hint = NATIVE_HINT.search(body)
        affixed = bool(header and "-RG-2 " in header[0])
        group = (SEARCH_SHORT_FILE if affixed else SEARCH_FILE).search(body)
        root = list(SEARCH_ROOT.finditer(body))
        root_ok = (len(root) == 1 and hint and group and hint.start() < root[0].start() < group.start()
                   if affixed else not root)
        if (header and len(SEARCH_HEADER.findall(body)) == 1 and hint and group and root_ok and
                header.start() < hint.start() < group.start() and len(stand) == len(all_ids) == 1
                and not legacy and not has_marker(body, "@LDC-UNITTEST-1", "@LDC-END stderr", "[Lodecut snapshot ", "Paged records ")):
            # rg's stdout is exact; any separate stderr companion is unknown.
            return stand, True
        return None
    if has_marker(body, "@LDC-UNITTEST-1", "@LDC-END stderr", "[Lodecut snapshot ", "Paged records ", "@LDC-RG-1", "@LDC-RG-2"):
        return None
    strict = stand + legacy
    return (strict, False) if len(strict) == len(all_ids) == 1 else None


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
    store = home / "lodecut-output-state" / "entries"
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
        if audit_workdir(cwd):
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
                if audit_workdir(p.get("cwd")):
                    self.scope = "rtk_audit"
                self.skip_inherited = True
                self.calls.clear()
                return []
            if self.own_meta_seen and meta_id and meta_id != self.session_id:
                self.parent_session_id = meta_id
                if audit_workdir(p.get("cwd")):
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
                elif isinstance(source, str):
                    self.origin = safe_label(source.lower())
                elif isinstance(p.get("originator"), str):
                    self.origin = safe_label(p["originator"].lower())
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
            recovery_hash, recovery_mode = recovery_identity(command)
            flags = []
            if recovery_hash:
                flags.append("confirmed_recovery")
            elif re.search(r"\brecall\s+[a-f0-9]{16,32}\b", text, re.I):
                flags.append("recovery_mention")
            mode = producer_mode(command) if not recovery_hash else None
            if mode:
                flags.append("eligible_producer")
            self.calls[cid] = dict(tool=name, group=group, command_family=family, input_tokens=tokens(text),
                                   command_hash=digest(name + "\0" + text), recovery_hash=recovery_hash, flags=flags,
                                   rtk_mode=mode, recovery_mode=recovery_mode)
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
        row.update(accounting_schema=2, output_tokens=sum(tokens(b) for b in blocks), output_hash=digest(text) if blocks and not media else None,
                   raw_tokens=None, view_tokens=None, savings_tokens=None, recall_hash=None, recall_hashes=[], recovery_tokens=None)
        extracted = [framed_text(b)[0] for b in blocks]
        body = "\n".join(extracted)
        if media:
            flags.append("nontext")
        if TRUNCATED.search(text) or TRUNCATED.search(body):
            flags.append("truncated")
        if re.search(r'(?im)^Script running with cell ID|^Wall time:.*\n.*running with session ID|[\"\']session_id[\"\']\s*:\s*\d+', text):
            flags.append("partial_output")
        if row["recovery_hash"]:
            row["recovery_tokens"] = (row["input_tokens"] or 0) + row["output_tokens"]
            if "partial_output" in flags or "nontext" in flags:
                # Charge the observed portion, while making clear that a
                # later poll or media payload may have an unobserved cost.
                flags.append("incomplete_recovery_cost")
            if FAILED_RECALL.search(text) or FAILED_RECALL.search(body):
                flags.append("failed_recovery")
        else:
            all_hints = ANY_HINT.findall(body)
            if all_hints:
                mode = row.get("rtk_mode") or ("general" if "eligible_producer" in flags else None)
                attribution = (represented_originals(mode, body)
                               if "eligible_producer" in flags and "recovery_mention" not in flags
                               and (mode == "general" or sum(bool(x.strip()) for x in extracted) == 1) else None)
                if attribution is None:
                    flags.append("ambiguous_hint")
                else:
                    ids, partial = attribution
                    row["recall_hashes"] = list(dict.fromkeys(ids))
                    row["recall_hash"] = ids[0]
                    row["rtk_mode"] = mode
                    if partial:
                        flags.append("partial_baseline")
                    if len(ids) == 2:
                        flags.append("multiple_streams")
                    originals = []
                    for hid in ids:
                        if hid not in self.raw_cache:
                            self.raw_cache[hid] = original_tokens(self.home, hid)
                        raw, confidence = self.raw_cache[hid]
                        originals.append(raw)
                        flags.append(confidence)
                    raw = sum(originals) if all(n is not None for n in originals) else None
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

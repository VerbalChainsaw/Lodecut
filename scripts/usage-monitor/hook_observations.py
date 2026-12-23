"""Bounded, privacy-minimal native hook observations.

The adapter records only decisions and terminal byte counts. These receipts
are independent of transcript token comparisons and never estimate model tokens.
"""
from __future__ import annotations

from collections import Counter, defaultdict
from datetime import date, datetime, timedelta, timezone
import json
import os
from pathlib import Path
import re
import stat

DAYS = 30
DAILY_CAP = 2 * 1024 * 1024
MAX_LINE = 4096
MAX_DIRECTORY_ENTRIES = 4096
FILENAME = re.compile(r"^(\d{4}-\d{2}-\d{2})\.jsonl$")
ID = re.compile(r"^[a-f0-9]{32}$")
SESSION = re.compile(r"^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
SCOPES = ("day_to_day", "rtk_audit", "unknown")
FAMILIES = ("search", "read", "build-test", "git", "other", "private")
MODES = ("Search", "Stderr", "Pages", "Repeat", "Rerun", "Store", "View", "Git", "Legacy", "raw")
REASONS = ("rewritten", "raw_optout", "compound", "unsupported", "missing_scope", "other")
BYTE_KEYS = ("raw_out_bytes", "raw_err_bytes", "view_out_bytes", "view_err_bytes")
STDOUT_ONLY_MODES = ("Store", "View", "Pages", "Search")
BOTH_STREAM_MODES = ("Stderr", "Repeat", "Rerun")
DECISION_KEYS = {"kind", "id", "at", "session", "scope", "family", "mode", "decision", "reason"}
COMPLETION_KEYS = {"kind", "id", "at", "mode", "status", "complete", *BYTE_KEYS}


def _date_time(value):
    if not isinstance(value, str) or len(value) > 40:
        return None
    try:
        result = datetime.fromisoformat(value.replace("Z", "+00:00"))
        return result.astimezone(timezone.utc) if result.tzinfo is not None else None
    except (ValueError, OverflowError):
        return None


def _link(info):
    return stat.S_ISLNK(info.st_mode) or bool(
        getattr(info, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400)
    )


def _parse(line, expected_day):
    try:
        value = json.loads(line)
    except (ValueError, UnicodeError):
        return None
    if not isinstance(value, dict) or not isinstance(value.get("id"), str) or not ID.fullmatch(value["id"]):
        return None
    when = _date_time(value.get("at"))
    if when is None or when.date() != expected_day:
        return None
    if value.get("kind") == "decision":
        if set(value) != DECISION_KEYS:
            return None
        session = value["session"]
        if not isinstance(session, str) or (session and not SESSION.fullmatch(session)):
            return None
        if value["scope"] not in SCOPES or value["family"] not in FAMILIES:
            return None
        if value["scope"] != "unknown" and not session:
            return None
        if value["decision"] == "rewrite":
            if value["mode"] not in MODES[:-1] or value["reason"] != "rewritten":
                return None
        elif value["decision"] == "bypass":
            if value["mode"] != "raw" or value["reason"] not in REASONS[1:]:
                return None
        else:
            return None
    elif value.get("kind") == "completion":
        if set(value) != COMPLETION_KEYS or value["mode"] not in MODES[:-1]:
            return None
        if type(value["status"]) is not int or not -(1 << 31) <= value["status"] < (1 << 31):
            return None
        if type(value["complete"]) is not bool:
            return None
        if any(type(value[k]) is not int or not 0 <= value[k] < (1 << 63) for k in BYTE_KEYS):
            return None
        if value["mode"] in STDOUT_ONLY_MODES and (value["raw_err_bytes"] != 0 or value["view_err_bytes"] != 0):
            return None
    else:
        return None
    return {**value, "_dt": when}


def _prune_old(directory, retention_day, coverage):
    # Own only strictly dated regular receipt files. Never descend into other
    # directories or follow symlinks/junctions to delete unrelated user data.
    try:
        with os.scandir(directory) as entries:
            for ordinal, entry in enumerate(entries):
                if ordinal >= MAX_DIRECTORY_ENTRIES:
                    coverage["retention_scan_limited"] = True
                    return
                match = FILENAME.fullmatch(entry.name)
                if not match:
                    continue
                try:
                    day = date.fromisoformat(match[1])
                    if day >= retention_day:
                        continue
                    info = entry.stat(follow_symlinks=False)
                    if _link(info) or not stat.S_ISREG(info.st_mode):
                        continue
                    Path(entry.path).unlink()
                    coverage["old_files_pruned"] += 1
                except (OSError, ValueError):
                    coverage["retention_errors"] += 1
    except OSError:
        coverage["retention_errors"] += 1


def _read(directory, now, retention_day, prune):
    records = {}
    conflicts = set()
    days_read = set()
    days_saturated = set()
    coverage = {
        "available": False,
        "unsafe_directory": False,
        "files_read": 0,
        "bytes_read": 0,
        "invalid_records": 0,
        "incomplete_lines": 0,
        "duplicate_records": 0,
        "conflicting_records": 0,
        "future_records": 0,
        "unreadable_files": 0,
        "unsafe_files": 0,
        "oversized_files": 0,
        "files_near_daily_cap": 0,
        "old_files_pruned": 0,
        "retention_errors": 0,
        "retention_scan_limited": False,
    }
    try:
        for path in (directory.parent, directory):
            if not path.exists() and not path.is_symlink():
                return records, conflicts, days_read, days_saturated, coverage
            info = path.lstat()
            if _link(info) or not stat.S_ISDIR(info.st_mode):
                coverage["unsafe_directory"] = True
                return records, conflicts, days_read, days_saturated, coverage
    except OSError:
        coverage["unsafe_directory"] = True
        return records, conflicts, days_read, days_saturated, coverage
    coverage["available"] = True
    if prune:
        _prune_old(directory, retention_day, coverage)
    for offset in range(DAYS):
        day = retention_day + timedelta(days=offset)
        path = directory / (day.isoformat() + ".jsonl")
        try:
            info = path.lstat()
            if _link(info) or not stat.S_ISREG(info.st_mode):
                coverage["unsafe_files"] += 1
                continue
            if info.st_size > DAILY_CAP:
                coverage["oversized_files"] += 1
            if info.st_size >= DAILY_CAP - MAX_LINE:
                coverage["files_near_daily_cap"] += 1
                days_saturated.add(day)
            with path.open("rb") as stream:
                data = stream.read(DAILY_CAP)
        except FileNotFoundError:
            continue
        except OSError:
            coverage["unreadable_files"] += 1
            continue
        coverage["files_read"] += 1
        days_read.add(day)
        coverage["bytes_read"] += len(data)
        # Only complete lines. A concurrent native append can leave an
        # unfinished final record; it belongs to a future snapshot.
        lines = data.split(b"\n")
        if lines[-1]:
            coverage["incomplete_lines"] += 1
        for line in lines[:-1]:
            if not line or len(line) > MAX_LINE:
                coverage["invalid_records"] += 1
                continue
            rec = _parse(line, day)
            if rec is None:
                coverage["invalid_records"] += 1
                continue
            if rec["_dt"] > now:
                coverage["future_records"] += 1
                continue
            key = (rec["kind"], rec["id"])
            if key in records:
                # Retries can have different timestamps but cannot disagree
                # on the observation. Conflicting IDs are excluded entirely.
                prior = records[key]
                if {k: v for k, v in rec.items() if k not in ("at", "_dt")} == {
                    k: v for k, v in prior.items() if k not in ("at", "_dt")
                }:
                    coverage["duplicate_records"] += 1
                    if rec["_dt"] < prior["_dt"]:
                        records[key] = rec
                else:
                    coverage["conflicting_records"] += 1
                    conflicts.add(rec["id"])
            else:
                records[key] = rec
    return records, conflicts, days_read, days_saturated, coverage


def _summarize(decisions, matched):
    rewrites = [d for d in decisions if d["decision"] == "rewrite"]
    completions = [matched[d["id"]] for d in rewrites if d["id"] in matched]
    complete = [c for c in completions if c["complete"]]
    raw = [c["raw_out_bytes"] + c["raw_err_bytes"] for c in complete]
    view = [c["view_out_bytes"] + c["view_err_bytes"] for c in complete]
    return {
        "decisions": len(decisions),
        "rewrites": len(rewrites),
        "bypasses": len(decisions) - len(rewrites),
        "matched_completions": len(completions),
        "missing_completions": len(rewrites) - len(completions),
        "incomplete_completions": len(completions) - len(complete),
        "matched_complete_byte_pairs": len(complete),
        "matched_complete_stdout_only_pairs": sum(c["mode"] in STDOUT_ONLY_MODES for c in complete),
        "matched_complete_both_stream_pairs": sum(c["mode"] in BOTH_STREAM_MODES for c in complete),
        "matched_complete_other_stream_scope_pairs": sum(
            c["mode"] not in STDOUT_ONLY_MODES + BOTH_STREAM_MODES for c in complete
        ),
        "nonzero_status_completions": sum(c["status"] != 0 for c in completions),
        "positive_byte_pairs": sum(r > v for r, v in zip(raw, view)),
        "negative_byte_pairs": sum(r < v for r, v in zip(raw, view)),
        "raw_bytes": sum(raw) if complete else None,
        "view_bytes": sum(view) if complete else None,
        "net_byte_reduction": sum(raw) - sum(view) if complete else None,
        "positive_byte_reduction": sum(max(0, r - v) for r, v in zip(raw, view)) if complete else None,
        "by_family": dict(Counter(d["family"] for d in decisions)),
        "bypass_reasons": dict(Counter(d["reason"] for d in decisions if d["decision"] == "bypass")),
    }


def _breakdown(decisions, matched, key, values):
    groups = defaultdict(list)
    for d in decisions:
        groups[d[key]].append(d)
    return {label: _summarize(groups[label], matched) for label in values if groups[label]}


def _window(start, now, records, conflicts, days_read, saturated, retention_start):
    begin = max(start, retention_start)
    decisions = {ident: rec for (kind, ident), rec in records.items() if kind == "decision" and ident not in conflicts}
    completions = {ident: rec for (kind, ident), rec in records.items() if kind == "completion" and ident not in conflicts}
    matched = {}
    mismatched = set()
    for ident, completion in completions.items():
        decision = decisions.get(ident)
        if decision is None:
            continue
        if (decision["decision"] != "rewrite" or decision["mode"] != completion["mode"]
                or completion["_dt"] < decision["_dt"]):
            mismatched.add(ident)
            continue
        matched[ident] = completion
    selected = [rec for rec in decisions.values() if begin <= rec["_dt"] <= now]
    observed = [rec for rec in completions.values() if begin <= rec["_dt"] <= now]
    active_days = set()
    if begin <= now:
        active_days = {begin.date() + timedelta(days=i) for i in range((now.date() - begin.date()).days + 1)}
    result = _summarize(selected, matched)
    result.update({
        "start": begin.isoformat(),
        "end": now.isoformat(),
        "retention_limited": begin > start,
        "days_with_receipts": len(active_days & days_read),
        "days_without_receipt_file": len(active_days - days_read),
        "days_near_daily_cap": len(active_days & saturated),
        "observed_completion_records": len(observed),
        "orphan_completion_records": sum(c["id"] not in decisions for c in observed),
        "mismatched_completion_records": sum(c["id"] in mismatched for c in observed),
        "unknown_scope_decisions": sum(d["scope"] == "unknown" for d in selected),
        "by_scope": _breakdown(selected, matched, "scope", SCOPES),
        "by_mode": _breakdown(selected, matched, "mode", MODES),
    })
    for scope, summary in result["by_scope"].items():
        summary["by_mode"] = _breakdown([d for d in selected if d["scope"] == scope], matched, "mode", MODES)
    return result


def hook_report(home: Path, now: datetime, since: datetime, deployment=None, *, prune=True):
    """Read bounded metadata only; reports never expose individual IDs or commands."""
    now = now.astimezone(timezone.utc)
    since = since.astimezone(timezone.utc)
    retention_day = now.date() - timedelta(days=DAYS - 1)
    retention_start = datetime.combine(retention_day, datetime.min.time(), tzinfo=timezone.utc)
    # The scheduled observer monitors the actual Codex home's native store;
    # private or disposable processes may override their own store location.
    directory = Path(home) / "lodecut-output-state" / "hook-observations"
    records, conflicts, days_read, saturated, coverage = _read(directory, now, retention_day, prune)
    coverage.update({
        "retention_days": DAYS,
        "daily_byte_cap": DAILY_CAP,
        "conflicting_ids_excluded": len(conflicts),
        "observation_limits": (
            "Hook receipts are best effort: missing hooks, disabled recording, lock contention, "
            "daily saturation, or alternate state directories can omit observations. "
            "Days without a file are unobserved, not zero activity."
        ),
    })
    result = {
        "coverage": coverage,
        "rolling": _window(since, now, records, conflicts, days_read, saturated, retention_start),
        "since_deployment": None,
        "interpretation": (
            "Native decision and byte counts are separate from transcript accounting. "
            "Complete matched byte pairs show measured-stream adapter I/O only. Store, View, Pages and Search "
            "count stdout; inherited stderr has zero measured delta and unknown absolute volume. "
            "Completed Stderr and Repeat capture both streams. These bytes do not measure model-visible tokens, "
            "actual recovery cost, task success, or billing."
        ),
    }
    deployed = _date_time(deployment.get("deployed_at")) if isinstance(deployment, dict) else None
    if deployed is not None and deployed <= now:
        result["since_deployment"] = _window(deployed, now, records, conflicts, days_read, saturated, retention_start)
    return result

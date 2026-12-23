"""Privacy-minimal rollups of observed Codex token and Lodecut recovery records."""
from __future__ import annotations

from collections import Counter, defaultdict
from datetime import datetime, timedelta, timezone
import hashlib
import re
from typing import Iterable


USAGE_FIELDS = (
    "input_tokens", "cached_input_tokens", "cache_write_input_tokens",
    "output_tokens", "reasoning_output_tokens", "total_tokens",
)
LARGE_RESULT = 5000
RTK_MODES = ("general", "stderr", "pages", "snapshot", "search")


def _int(value, default=0):
    return value if type(value) is int and value >= 0 else default


def _signed(value):
    return value if type(value) is int else None


def _label(value, fallback):
    # Inputs to this module are scanner labels, never original commands or paths.
    # Reject markup, paths, control characters, and other unexpected strings.
    if isinstance(value, str) and 0 < len(value) <= 80 and re.fullmatch(r"[A-Za-z0-9._ +:-]+", value):
        return value
    if value:
        return fallback + " " + hashlib.sha256(str(value).encode()).hexdigest()[:8]
    return fallback


def _group(value):
    if isinstance(value, str) and re.fullmatch(r"(?:shell/(?:recall|read|search|git|build-test|other|poll|batch)|research/web|edit/patch|connector/batch|code/exec|agent/coordination|ui/automation|tool/(?:other|unmatched))", value):
        return value
    return _label(value, "unknown group")


def _session(value):
    return _label("session-" + hashlib.sha256(str(value).encode()).hexdigest()[:12], "session")


def _date(value, tz):
    try:
        dt = value if isinstance(value, datetime) else datetime.fromisoformat(str(value).replace("Z", "+00:00"))
    except (TypeError, ValueError):
        return None
    return dt.replace(tzinfo=tz) if dt.tzinfo is None else dt.astimezone(tz)


def _flags(record):
    values = record.get("flags")
    return [x for x in values if isinstance(x, str)] if isinstance(values, list) else []


def _flag_matches(record, *words):
    return any(word in flag.lower().replace("-", "_") for flag in _flags(record) for word in words)


def _scope(record):
    return "rtk_audit" if record.get("scope") == "rtk_audit" else "day_to_day"


def _token_total(records, field):
    return sum(_int(r.get(field)) for r in records)


def _compared(record):
    return (
        _signed(record.get("savings_tokens")) is not None
        and _int(record.get("raw_tokens"), None) is not None
        and _int(record.get("view_tokens"), None) is not None
    )


def _recovery(record):
    cost = _int(record.get("recovery_tokens"), None)
    return bool(record.get("recovery_hash")) or (cost is not None and cost > 0) or _flag_matches(record, "failed_recovery", "recovery_failed")


def _producer_hashes(record):
    # Multi-stream RC2 output has more than one attributable original. A
    # repeated handle (such as the stderr tail) is only one recovery key.
    values = record.get("recall_hashes")
    hashes = {h.lower() for h in values if isinstance(h, str) and h} if isinstance(values, list) else set()
    legacy = record.get("recall_hash")
    if isinstance(legacy, str) and legacy:
        hashes.add(legacy.lower())
    return hashes


def _hint(record):
    return bool(_producer_hashes(record)) or _flag_matches(record, "recall_hint", "missing_raw", "raw_missing", "expired", "ambiguous_hint", "unverified_hint", "legacy_unknown")


def _producer_mode(record):
    mode = record.get("rtk_mode")
    if mode in RTK_MODES:
        return mode
    if _compared(record) or _hint(record) or _flag_matches(record, "eligible_producer", "raw_bypass"):
        return "general"
    return None


def _associate_recoveries(rows):
    """Link each actual lookup once to observable earlier producers.

    A hash can be shared by repeated snapshots or different view modes. Only
    assign a mode when a measured original is known and all earlier observed
    candidates for the same session/hash agree about their mode. The total
    recovery charge does not depend on such attribution.
    """
    prior_modes = defaultdict(set)
    measured = set()
    for row in rows:
        if row.get("kind") != "tool":
            continue
        session = row.get("session_id")
        if _recovery(row):
            h = row.get("recovery_hash")
            key = (session, h.lower()) if session and isinstance(h, str) and h else None
            linked = key is not None and key in measured
            modes = prior_modes.get(key, set())
            row["_recovery_linked"] = linked
            row["_recovery_mode"] = next(iter(modes)) if linked and len(modes) == 1 else None
            continue
        if not session:
            continue
        mode = _producer_mode(row)
        for h in _producer_hashes(row):
            key = (session, h)
            prior_modes[key].add(mode)
            if _compared(row):
                measured.add(key)


def deployment_info(value):
    """Validate only the safe, immutable identity fields in a deployment marker."""
    if not isinstance(value, dict):
        return None
    version, sha = value.get("version"), value.get("sha256")
    if not (isinstance(version, str) and re.fullmatch(r"[A-Za-z0-9._+-]{1,64}", version)
            and isinstance(sha, str) and re.fullmatch(r"[0-9a-fA-F]{64}", sha)):
        return None
    try:
        when = datetime.fromisoformat(value["deployed_at"].replace("Z", "+00:00"))
    except (AttributeError, KeyError, TypeError, ValueError):
        return None
    if when.tzinfo is None:
        return None
    info = {"deployed_at": when.astimezone(timezone.utc).isoformat(), "version": version, "sha256": sha.lower()}
    try:
        accounting = datetime.fromisoformat(value["accounting_started_at"].replace("Z", "+00:00"))
        if accounting.tzinfo is not None and accounting >= when:
            info["accounting_started_at"] = accounting.astimezone(timezone.utc).isoformat()
    except (AttributeError, KeyError, TypeError, ValueError):
        pass
    return info


def _counter_values(record):
    usage = record.get("usage")
    if not isinstance(usage, dict):
        return {}
    # Be tolerant of both the scanner's flat cumulative dict and native usage envelope.
    values = usage.get("total_token_usage", usage)
    if not isinstance(values, dict):
        return {}
    return {f: values[f] for f in USAGE_FIELDS if _int(values.get(f), None) is not None}


def _last_counter_values(record):
    values = record.get("last_usage")
    if not isinstance(values, dict):
        return {}
    return {f: values[f] for f in USAGE_FIELDS if _int(values.get(f), None) is not None}


def _usage_deltas(rows):
    """Validate cumulative jumps against last usage in the same rollout stream."""
    previous = {}
    events = []
    for record in rows:
        if record.get("kind") != "usage":
            continue
        current = _counter_values(record)
        if not current:
            continue
        # Native root session IDs are reused across multiple child rollouts.
        # The collector supplies a stable opaque source-stream key. Without
        # it, counters from different streams cannot safely be differenced.
        stream = record.get("usage_stream")
        prior = previous.get(stream, {}) if stream else {}
        if stream:
            previous[stream] = current
        fields = current.keys() & prior.keys()
        reset = any(current[k] < prior[k] for k in fields)
        delta = {k: current[k] - prior[k] for k in fields}
        last = _last_counter_values(record)
        event = dict(record)
        event["_usage_baseline"] = bool(stream) and not bool(prior)
        event["_usage_reset"] = reset
        event["_usage_missing_stream"] = not bool(stream)
        event["_usage_delta"] = {}
        event["_usage_unverified"] = False
        event["_usage_duplicate"] = False
        if stream and prior and not reset:
            if delta and all(v == 0 for v in delta.values()):
                event["_usage_duplicate"] = True
            elif "input_tokens" not in delta or "input_tokens" not in last or any(
                delta[k] != last[k] for k in delta.keys() & last.keys()
            ):
                # A resumed file can jump past unobserved model requests.
                # Leave the entire uncertain increment out of the sum.
                event["_usage_unverified"] = True
            else:
                event["_usage_delta"] = {k: delta[k] for k in delta.keys() & last.keys()}
        events.append(event)
    return events


def _usage_rollup(rows):
    result = Counter()
    observed = Counter()
    noncached = Counter()
    for record in rows:
        delta = record["_usage_delta"]
        for key, value in delta.items():
            result[key] += value
            observed[key] += 1
        if "input_tokens" in delta and "cached_input_tokens" in delta and delta["input_tokens"] >= delta["cached_input_tokens"]:
            noncached["tokens"] += delta["input_tokens"] - delta["cached_input_tokens"]
            noncached["samples"] += 1
    return {
        "snapshots": len(rows),
        "increment_snapshots": sum(bool(r["_usage_delta"]) for r in rows),
        "initial_baselines": sum(r["_usage_baseline"] for r in rows),
        "counter_resets": sum(r["_usage_reset"] for r in rows),
        "missing_stream_snapshots": sum(r["_usage_missing_stream"] for r in rows),
        "unverified_increments": sum(r["_usage_unverified"] for r in rows),
        "duplicate_snapshots": sum(r["_usage_duplicate"] for r in rows),
        "increments": {k: result[k] if observed[k] else None for k in USAGE_FIELDS},
        "non_cached_input_tokens": noncached["tokens"] if noncached["samples"] else None,
        "non_cached_input_samples": noncached["samples"],
        "field_samples": {k: observed[k] for k in USAGE_FIELDS},
    }


def _representative(record):
    return {
        "project": _label(record.get("project"), "unknown project"),
        "session": _session(record.get("session_id", "")),
        "group": _group(record.get("group")),
        "command_family": _label(record.get("command_family"), "unknown command family"),
        "tool": _label(record.get("tool"), "unknown tool"),
        "input_tokens": _int(record.get("input_tokens")),
        "output_tokens": _int(record.get("output_tokens")),
    }


def _opportunity(group):
    normalized = group.lower()
    if "recover" in normalized or "recall" in normalized:
        return "Query the needed line or context from the exact recovery entry. Investigate repeated or unsuccessful lookup attempts."
    if any(x in normalized for x in ("read", "content", "file", "search", "grep", "config", "trace", "list", "inspect")):
        return "Use bounded reads, precise searches and small representative matches. Preserve all distinct relevant facts and request full evidence when needed."
    if any(x in normalized for x in ("build", "test", "lint", "compiler", "terminal", "shell", "exec", "command")):
        return "Inspect large command results for repeated or templated records. Measure a reversible representative view with every variable retained."
    return "Review representative large results for narrower queries, repeated records, or duplicate retrieval. Measure a change before counting avoidable tokens."


def _by_group(rows):
    grouped = defaultdict(list)
    for record in rows:
        grouped[_group(record.get("group"))].append(record)
    result = []
    for label, items in grouped.items():
        ordered = sorted(items, key=lambda r: _int(r.get("output_tokens")), reverse=True)
        seen = set()
        repeated_rows = []
        for r in items:
            digest = r.get("output_hash")
            key = (r.get("session_id"), digest)
            if digest and _int(r.get("output_tokens")) > 0:
                if key in seen:
                    repeated_rows.append(r)
                seen.add(key)
        result.append({
            "group": label,
            "calls": len(items),
            "input_tokens": _token_total(items, "input_tokens"),
            "output_tokens": _token_total(items, "output_tokens"),
            "large_results": sum(_int(r.get("output_tokens")) >= LARGE_RESULT for r in items),
            "repeat_output_instances_within_group": len(repeated_rows),
            "repeat_output_tokens_within_group": _token_total(repeated_rows, "output_tokens"),
            "representative": _representative(ordered[0]),
            "next_check": _opportunity(label),
        })
    return sorted(result, key=lambda r: (-r["output_tokens"], -r["input_tokens"], r["group"]))


def _duplicate_records(tools, key):
    prior = set()
    repeats = []
    for r in tools:
        digest = r.get(key)
        if not digest:
            continue
        if key == "output_hash" and _int(r.get("output_tokens")) <= 0:
            continue
        pair = (r.get("session_id"), digest)
        if pair in prior:
            repeats.append(r)
        prior.add(pair)
    return repeats


def _comparison_coverage(hints, measured):
    return {
        "partial_baseline_compared_outputs": sum(_flag_matches(r, "partial_baseline") for r in measured),
        "multiple_stream_compared_outputs": sum(_flag_matches(r, "multiple_streams") for r in measured),
        "truncated_hint_outputs": sum(_flag_matches(r, "truncated") for r in hints),
        "partial_result_hint_outputs": sum(_flag_matches(r, "partial_output", "nontext") for r in hints),
        "ambiguous_hint_outputs": sum(_flag_matches(r, "ambiguous_hint") for r in hints),
        "missing_or_unverified_original_hint_outputs": sum(_flag_matches(r, "missing_raw", "raw_missing", "expired", "unverified_hint", "legacy_unknown") for r in hints),
    }


def _recovery_coverage(recoveries):
    incomplete = [r for r in recoveries if _flag_matches(r, "incomplete_recovery_cost")]
    unknown = sum(_int(r.get("recovery_tokens"), None) is None for r in recoveries)
    return {
        "unknown_recovery_attempts": unknown,
        "incomplete_recovery_attempts": len(incomplete),
        "incomplete_recovery_observed_cost_tokens": _token_total(incomplete, "recovery_tokens"),
        "recovery_cost_coverage": "known costs only; unknown or incomplete attempts" if incomplete or unknown else "recorded costs for observed attempts",
    }


def _mode_rollups(tools):
    outputs = defaultdict(list)
    lookups = defaultdict(list)
    for row in tools:
        if _recovery(row):
            lookups[row.get("_recovery_mode") or "unattributed_recovery"].append(row)
        elif (mode := _producer_mode(row)) is not None:
            outputs[mode].append(row)
    result = {}
    for mode in (*RTK_MODES, "unattributed_recovery"):
        items = outputs[mode]
        recoveries = lookups[mode]
        measured = [r for r in items if _compared(r)]
        hints = [r for r in items if _hint(r)]
        known_recoveries = [r for r in recoveries if _int(r.get("recovery_tokens"), None) is not None]
        gross = sum(r["savings_tokens"] for r in measured) if measured else None
        cost = _token_total(known_recoveries, "recovery_tokens")
        result[mode] = {
            "observed_outputs": len(items),
            "compared_outputs": len(measured),
            "candidate_or_hint_outputs": len(hints),
            "unmeasured_hint_outputs": sum(not _compared(r) for r in hints),
            "raw_bypass_flagged": sum(_flag_matches(r, "raw_bypass") for r in items),
            "observed_original_tokens": _token_total(measured, "raw_tokens") if measured else None,
            "observed_view_tokens": _token_total(measured, "view_tokens") if measured else None,
            "gross_savings_tokens": gross,
            "recovery_attempts": len(recoveries),
            **_recovery_coverage(recoveries),
            "observed_recovery_cost_tokens": cost,
            "failed_recovery_attempts": sum(_flag_matches(r, "failed_recovery", "recovery_failed", "recall_failed", "failed_recall") for r in recoveries),
            # Ambiguous/unmatched costs are in the unattributed row and are
            # charged in full in the overall net. Avoid suggesting a
            # mode-level net has absorbed those separate charges.
            "net_after_attributed_recovery_tokens": None if gross is None else gross - cost,
            "net_after_known_attributed_recovery_tokens": None if gross is None else gross - cost,
            "comparison_coverage": _comparison_coverage(hints, measured),
        }
    return result


def _aggregate(rows, usage, *, details=True):
    tools = [r for r in rows if r.get("kind") == "tool"]
    measured = [r for r in tools if _compared(r)]
    hints = [r for r in tools if not _recovery(r) and _hint(r)]
    unmeasured = [r for r in hints if not _compared(r)]
    gross = sum(r["savings_tokens"] for r in measured) if measured else None
    recoveries = [r for r in tools if _recovery(r)]
    measured_recoveries = [r for r in recoveries if _int(r.get("recovery_tokens"), None) is not None]
    recovery_cost = _token_total(measured_recoveries, "recovery_tokens")
    unmatched = [r for r in measured_recoveries if not r.get("_recovery_linked")]
    unattributed = [r for r in measured_recoveries if not r.get("_recovery_mode")]
    unmeasured_ids = {id(r) for r in unmeasured}
    legacy = [r for r in measured if _flag_matches(r, "legacy_store_verified")]
    native = [r for r in measured if not _flag_matches(r, "legacy_store_verified")]
    flags = Counter(
        _label(flag, "unknown flag")
        for r in tools
        for flag in set(_flags(r))
    )
    verified_zero = sum(r["savings_tokens"] == 0 for r in measured)
    positive = sum(r["savings_tokens"] > 0 for r in measured)
    negative = sum(r["savings_tokens"] < 0 for r in measured)
    net = None if gross is None else gross - recovery_cost
    raw = _token_total(measured, "raw_tokens") if measured else None
    eligible_count = sum(_flag_matches(r, "eligible_producer") for r in tools)
    current_schema_count = sum(r.get("accounting_schema") == 2 for r in tools)
    result = {
        "sessions": len({r.get("session_id") for r in rows if r.get("session_id")}),
        "turn_records": sum(r.get("kind") == "turn" for r in rows),
        "tool_calls": len(tools),
        "tool_input_tokens": _token_total(tools, "input_tokens"),
        "tool_output_tokens": _token_total(tools, "output_tokens"),
        "model_usage": _usage_rollup(usage),
        "rtk": {
            "compared_outputs": len(measured),
            "positive_outputs": positive,
            "zero_savings_outputs": verified_zero,
            "negative_outputs": negative,
            "candidate_or_hint_outputs": len(hints),
            "unmeasured_hint_outputs": len(unmeasured),
            "other_outputs_without_counterfactual": sum(not _compared(r) and id(r) not in unmeasured_ids for r in tools),
            "raw_bypass_flagged": sum(_flag_matches(r, "raw_bypass") for r in tools),
            "eligible_producer_outputs": eligible_count,
            "eligible_percent_of_tool_calls": round(100 * eligible_count / len(tools), 2) if tools else None,
            "compared_percent_of_tool_calls": round(100 * len(measured) / len(tools), 2) if tools else None,
            "compared_percent_of_hint_outputs": round(100 * sum(_compared(r) for r in hints) / len(hints), 2) if hints else None,
            "updated_accounting_tool_records": current_schema_count,
            "legacy_accounting_tool_records": len(tools) - current_schema_count,
            "native_compared_outputs": len(native),
            "native_gross_savings_tokens": sum(r["savings_tokens"] for r in native) if native else None,
            "legacy_compared_outputs": len(legacy),
            "legacy_gross_savings_tokens": sum(r["savings_tokens"] for r in legacy) if legacy else None,
            "observed_original_tokens": raw,
            "observed_view_tokens": _token_total(measured, "view_tokens") if measured else None,
            "gross_savings_tokens": gross,
            "recovery_attempts": len(recoveries),
            "measured_recovery_attempts": len(measured_recoveries),
            **_recovery_coverage(recoveries),
            "unresolved_recovery_mentions": sum(_flag_matches(r, "recovery_mention") and not _recovery(r) for r in tools),
            "observed_recovery_cost_tokens": recovery_cost,
            "unlinked_recovery_cost_tokens": _token_total(unmatched, "recovery_tokens"),
            "unlinked_recovery_attempts": len(unmatched),
            "unattributed_recovery_cost_tokens": _token_total(unattributed, "recovery_tokens"),
            "unattributed_recovery_attempts": len(unattributed),
            "failed_recovery_attempts": sum(_flag_matches(r, "failed_recovery", "recovery_failed", "recall_failed", "failed_recall") for r in recoveries),
            "net_measured_tokens": net,
            "net_after_known_recovery_tokens": net,
            "net_percent_of_measured_original": round(100 * net / raw, 2) if net is not None and raw else None,
            "coverage": "measured subset only" if measured else "unknown comparison baseline",
            "comparison_coverage": _comparison_coverage(hints, measured),
        },
        "flags": dict(flags.most_common()),
    }
    if details:
        result["rtk"]["by_mode"] = _mode_rollups(tools)
        repeats = _duplicate_records(tools, "output_hash")
        commands = _duplicate_records(tools, "command_hash")
        seen_pairs=set()
        same_pairs=[]
        for row in tools:
            if not row.get("command_hash") or not row.get("output_hash") or _int(row.get("output_tokens"))<10:continue
            pair=(row.get("session_id"),row["command_hash"],row["output_hash"])
            if pair in seen_pairs:same_pairs.append(row)
            seen_pairs.add(pair)
        groups = _by_group(tools)
        large = sorted((r for r in tools if _int(r.get("output_tokens")) >= LARGE_RESULT),
                       key=lambda r: _int(r.get("output_tokens")), reverse=True)
        result["waste"] = {
            "by_group": groups,
            "repeat_output_instances": len(repeats),
            "repeat_output_tokens": _token_total(repeats, "output_tokens"),
            "repeat_command_instances": len(commands),
            "repeat_command_input_tokens": _token_total(commands, "input_tokens"),
            "strict_same_call_and_output_instances": len(same_pairs),
            "strict_same_call_and_output_tokens": _token_total(same_pairs, "output_tokens"),
            "large_result_count": len(large),
            "large_result_tokens": _token_total(large, "output_tokens"),
            "largest_results": [_representative(r) for r in large[:12]],
            "repeat_examples": [_representative(r) for r in sorted(repeats, key=lambda r: _int(r.get("output_tokens")), reverse=True)[:5]],
        }
    return result


def _window(rows, usage, start, end, *, details):
    subset = [r for r in rows if start <= r["_dt"] <= end]
    increments = [r for r in usage if start <= r["_dt"] <= end]
    result = {"start": start.isoformat(), "end": end.isoformat()}
    for scope in ("day_to_day", "rtk_audit"):
        data = [r for r in subset if _scope(r) == scope]
        counters = [r for r in increments if _scope(r) == scope]
        result[scope] = _aggregate(data, counters, details=details)
    return result


def _group_rollups(rows, usage, field):
    values = defaultdict(list)
    for r in rows:
        raw = r.get(field)
        label = _session(raw) if field == "session_id" else _label(raw, "unknown project")
        values[label].append(r)
    counters = defaultdict(list)
    for r in usage:
        raw = r.get(field)
        label = _session(raw) if field == "session_id" else _label(raw, "unknown project")
        counters[label].append(r)
    groups = []
    for label, records in values.items():
        group = {"label": label}
        if field == "session_id":
            group["projects"] = sorted({_label(r.get("project"), "unknown project") for r in records})
        group.update(_aggregate(records, counters[label], details=False))
        groups.append(group)
    return sorted(groups, key=lambda r: (-r["tool_output_tokens"], r["label"]))


def build_report(records: Iterable[dict], now: datetime, since: datetime, meta: dict | None = None) -> dict:
    """Build a JSON-compatible report, never copying original tool text or paths."""
    if now.tzinfo is None:
        now = now.astimezone()
    tz = now.tzinfo
    since = _date(since, tz)
    if since is None or since > now:
        raise ValueError("since must be a valid date before now")
    prepared = []
    seen = set()
    invalid = duplicate = 0
    for record in records:
        if not isinstance(record, dict) or record.get("kind") not in ("tool", "usage", "turn"):
            invalid += 1
            continue
        timestamp = _date(record.get("timestamp"), tz)
        if timestamp is None:
            invalid += 1
            continue
        identity = (record.get("session_id"), record.get("event_id"))
        if identity[1] is not None:
            if identity in seen:
                duplicate += 1
                continue
            seen.add(identity)
        if timestamp <= now:
            prepared.append(dict(record, _dt=timestamp))
    # Preserve ledger order for equal timestamps, as native events share timestamps.
    prepared.sort(key=lambda r: r["_dt"])
    _associate_recoveries(prepared)
    usage = _usage_deltas(prepared)
    today = now.replace(hour=0, minute=0, second=0, microsecond=0)
    week = max(since, today - timedelta(days=6))
    day_to_day = [r for r in prepared if week <= r["_dt"] <= now and _scope(r) == "day_to_day"]
    day_usage = [r for r in usage if week <= r["_dt"] <= now and _scope(r) == "day_to_day"]
    daily = []
    start = week.replace(hour=0, minute=0, second=0, microsecond=0)
    while start <= today:
        day_start = max(start, week)
        day_end = min(start + timedelta(days=1) - timedelta(microseconds=1), now)
        day = _window(prepared, usage, day_start, day_end, details=False)
        day["day"] = start.date().isoformat()
        daily.append(day)
        start += timedelta(days=1)
    # Metadata can contain source filenames. Keep only counts and boolean status.
    metadata = {_label(k, "metadata"): v for k, v in (meta or {}).items() if type(v) in (int, bool)}
    inventory=(meta or {}).get("recall_inventory")
    if isinstance(inventory,dict):
        metadata["recall_inventory"]={k:_int(inventory.get(k)) for k in (
            "native_entries","legacy_entries","entries_with_measured_view","entries_without_measured_view")}
    metadata["window_note"]="Counts cover observed local transcript events. Missing days or absent comparisons are unknown; archived/deleted/missing data and model-facing truncation limit coverage."
    deployment = deployment_info((meta or {}).get("deployment"))
    since_deployment = None
    since_accounting_start = None
    if deployment:
        deployed_at = _date(deployment["deployed_at"], tz)
        retained_from = _date((meta or {}).get("retention_start"), tz)
        deployment_start = max(deployed_at, retained_from) if retained_from else deployed_at
        if deployment_start <= now:
            subset = [r for r in prepared if deployment_start <= r["_dt"] <= now]
            counters = [r for r in usage if deployment_start <= r["_dt"] <= now and _scope(r) == "day_to_day"]
            since_deployment = {
                "start": deployment_start.isoformat(),
                "end": now.isoformat(),
                "retention_limited": deployment_start > deployed_at,
                "excluded_validation_tool_calls": sum(r.get("kind") == "tool" and _scope(r) == "rtk_audit" for r in subset),
                "day_to_day": _aggregate([r for r in subset if _scope(r) == "day_to_day"], counters),
            }
            accounting_start = _date(deployment.get("accounting_started_at"), tz)
            if accounting_start is not None:
                since_deployment["day_to_day_tool_calls_before_accounting_start"] = sum(r.get("kind") == "tool" and _scope(r) == "day_to_day" and r["_dt"] < accounting_start for r in subset)
                accounting_start = max(accounting_start, deployment_start)
                if accounting_start <= now:
                    accounted = [r for r in subset if accounting_start <= r["_dt"] and _scope(r) == "day_to_day"]
                    accounted_usage = [r for r in counters if accounting_start <= r["_dt"]]
                    since_accounting_start = {
                        "start": accounting_start.isoformat(), "end": now.isoformat(),
                        "day_to_day": _aggregate(accounted, accounted_usage),
                    }
    return {
        "schema_version": 1,
        "generated_at": now.isoformat(),
        "scan_metadata": metadata,
        "invalid_records": invalid,
        "duplicate_events_ignored": duplicate,
        "deployment": deployment,
        "since_deployment": since_deployment,
        "since_accounting_start": since_accounting_start,
        "today": _window(prepared, usage, max(today, since), now, details=True),
        "last_7_days": _window(prepared, usage, week, now, details=True),
        "daily": daily,
        "day_to_day_projects": _group_rollups(day_to_day, day_usage, "project"),
        "day_to_day_sessions": _group_rollups(day_to_day, day_usage, "session_id"),
        "interpretation": [
            "Tool text counts use the scanner's offline tokenizer. They are recorded result/argument tokens, not causal bill estimates.",
            "Gross Lodecut savings compare only measured original/view pairs. Whole result envelopes may conservatively increase observed view cost. Missing, grouped or truncated evidence stays unmeasured.",
            "Net after known recovery costs subtracts recorded recall command and result tokens, including costs without a matched measured producer. Partial or nontext lookups can have unobserved continuation costs. Their known fragments are charged once, and incomplete and unknown attempts are shown separately. The net is a measured-subset comparison after known costs only and can be negative.",
            "When only one stream can be verified, the baseline contains that retained original and the entire result is charged. These partial-baseline comparisons are conservative. Mode-level net subtracts attributed recovery costs; any unassigned recovery is charged exactly once in the overall net.",
            "The deployment window is an observation cutoff, not a version attestation for every tool call. It excludes validation sessions and includes known recoveries made during that period, including older-entry lookups. Derived-data retention and scan coverage bound the observed window.",
            "A period with no measured comparison has unknown savings. An explicitly measured zero is distinct from an output with no original baseline.",
            "Model usage increments are validated against last_usage within each distinct rollout stream. Root session IDs can span multiple streams. Initial baselines, duplicate snapshots, resets, missing stream IDs and jumps unverified by last_usage are excluded.",
            "Repeated exact outputs, repeated command text and large results are review opportunities. Their totals can overlap and repeated work may be necessary.",
        ],
    }


def summarize(records, *, as_of=None, days=7, meta=None):
    now = as_of or datetime.now().astimezone()
    if days < 1:
        raise ValueError("days must be positive")
    since = now.replace(hour=0, minute=0, second=0, microsecond=0) - timedelta(days=days-1)
    return build_report(records, now, since, meta)


def _number(value):
    return "unknown" if value is None else f"{value:,}"


def _rtk_row(label, data):
    r = data["rtk"]
    return (f"| {label} | {data['sessions']:,} | {data['tool_calls']:,} | "
            f"{_number(r['observed_original_tokens'])} | {_number(r['observed_view_tokens'])} | "
            f"{r['observed_recovery_cost_tokens']:,} | {_number(r['net_measured_tokens'])} | "
            f"{r['compared_outputs']:,} / {r['unmeasured_hint_outputs']:,} |")


def _usage_section(label, data):
    u = data["model_usage"]
    inc = u["increments"]
    return (f"| {label} | {_number(inc['input_tokens'])} | {_number(inc['cached_input_tokens'])} | "
            f"{_number(inc['cache_write_input_tokens'])} | {_number(inc['output_tokens'])} | "
            f"{_number(inc['reasoning_output_tokens'])} | {u['increment_snapshots']:,} / {u['snapshots']:,} |")


def _mode_section(data):
    modes = data["rtk"].get("by_mode", {})
    lines = [
        "| View mode | Outputs | Compared / unmeasured hints | Partial baseline | Original | View | Known recall cost | Incomplete / unknown recall | Net after known attributed recall |",
        "|---|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for mode, values in modes.items():
        coverage = values["comparison_coverage"]
        label = mode.replace("_", " ")
        lines.append(f"| {label} | {values['observed_outputs']:,} | {values['compared_outputs']:,} / {values['unmeasured_hint_outputs']:,} | "
                     f"{coverage['partial_baseline_compared_outputs']:,} | {_number(values['observed_original_tokens'])} | "
                     f"{_number(values['observed_view_tokens'])} | {values['observed_recovery_cost_tokens']:,} | "
                     f"{values['incomplete_recovery_attempts']:,} / {values['unknown_recovery_attempts']:,} | {_number(values['net_after_known_attributed_recovery_tokens'])} |")
    return lines


def _hook_observation_section(observations):
    if not isinstance(observations, dict):
        return []
    coverage = observations["coverage"]
    lines = [
        "## Native hook observations",
        "",
        observations["interpretation"],
        "",
        "Receipt data is available." if coverage["available"] else "Hook receipt data is unavailable.",
        f"{coverage['files_read']:,} UTC daily files read; {coverage['invalid_records']:,} invalid records, "
        f"{coverage['incomplete_lines']:,} incomplete lines, {coverage['duplicate_records']:,} duplicate events ignored, "
        f"{coverage['conflicting_ids_excluded']:,} conflicting IDs excluded, {coverage['future_records']:,} future events excluded.",
        f"{coverage['files_near_daily_cap']:,} daily files near or at the byte cap; {coverage['oversized_files']:,} oversized, "
        f"{coverage['unsafe_files']:,} unsafe and {coverage['unreadable_files']:,} unreadable files. "
        f"Retention scan limited: {coverage['retention_scan_limited']}. Retention errors: {coverage['retention_errors']:,}.",
        coverage["observation_limits"],
        "",
        "| Window/scope | Decisions | Rewrites | Bypasses | Complete pairs / stdout-only | Missing / incomplete completions | Raw measured bytes | View measured bytes | Net byte reduction | Positive byte reduction |",
        "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]

    def row(label, value):
        return (f"| {label} | {value['decisions']:,} | {value['rewrites']:,} | {value['bypasses']:,} | "
                f"{value['matched_complete_byte_pairs']:,} / {value['matched_complete_stdout_only_pairs']:,} | {value['missing_completions']:,} / {value['incomplete_completions']:,} | "
                f"{_number(value['raw_bytes'])} | {_number(value['view_bytes'])} | {_number(value['net_byte_reduction'])} | "
                f"{_number(value['positive_byte_reduction'])} |")

    for label, key in (("Rolling", "rolling"), ("Since deployment", "since_deployment")):
        window = observations.get(key)
        if window is None:
            continue
        lines.append(row(label + " (all scopes)", window))
        for scope, summary in window["by_scope"].items():
            lines.append(row(label + " / " + scope, summary))
    lines.append("")
    for label, key in (("Rolling", "rolling"), ("Since deployment", "since_deployment")):
        window = observations.get(key)
        if window is None:
            continue
        lines.extend([
            f"{label}: {window['start']} through {window['end']}; {window['days_without_receipt_file']:,} UTC days without "
            f"receipts, {window['days_near_daily_cap']:,} near-cap days, {window['unknown_scope_decisions']:,} unknown-scope "
            f"decisions, {window['orphan_completion_records']:,} orphan and {window['mismatched_completion_records']:,} mismatched completion records.",
            "Retention limits this window." if window["retention_limited"] else "",
            "",
        ])
        normal = window["by_scope"].get("day_to_day")
        if normal:
            reasons = ", ".join(f"{reason}: {count:,}" for reason, count in sorted(normal["bypass_reasons"].items()))
            families = ", ".join(f"{family}: {count:,}" for family, count in sorted(normal["by_family"].items()))
            lines.append(f"{label} day-to-day bypass reasons: {reasons or 'none observed'}. Hook families: {families or 'none observed'}.")
            lines.append("")
            lines.append("| Day-to-day mode | Decisions | Rewrites | Complete / stdout-only | Missing / incomplete | Raw measured bytes | View measured bytes | Net byte reduction |")
            lines.append("|---|---:|---:|---:|---:|---:|---:|---:|")
            for mode, data in normal["by_mode"].items():
                lines.append(f"| {mode} | {data['decisions']:,} | {data['rewrites']:,} | {data['matched_complete_byte_pairs']:,} / {data['matched_complete_stdout_only_pairs']:,} | "
                             f"{data['missing_completions']:,} / {data['incomplete_completions']:,} | {_number(data['raw_bytes'])} | "
                             f"{_number(data['view_bytes'])} | {_number(data['net_byte_reduction'])} |")
            lines.append("")
    return lines


def render_markdown(report):
    today = report["today"]
    week = report["last_7_days"]
    data = week["day_to_day"]
    rtk = data["rtk"]
    waste = data["waste"]
    lines = [
        "# Codex usage and Lodecut savings",
        "",
        f"Updated {report['generated_at']}. Window {week['start']} through {week['end']}.",
        "",
    ]
    lines.extend(_hook_observation_section(report.get("hook_observations")))
    epoch = report.get("since_deployment")
    accounting_epoch = report.get("since_accounting_start")
    deployment = report.get("deployment")
    if epoch and deployment:
        active = epoch["day_to_day"]
        summary = active["rtk"]
        coverage = summary["comparison_coverage"]
        lines.extend([
            f"## Since local {deployment['version']} deployment",
            "",
            f"Installed-adapter marker {deployment['deployed_at']}, SHA-256 `{deployment['sha256']}`. Observed coverage from {epoch['start']} through {epoch['end']}.",
            "Derived metadata retention limits this period." if epoch["retention_limited"] else "",
            f"Day-to-day only ({epoch['excluded_validation_tool_calls']:,} validation tool records excluded). These are observed retained-original/result comparisons, including actual lookup arguments and results.",
            "",
            "| Window | Sessions | Calls | Original | View | Known recall cost | Net after known costs | Compared / unmeasured hints |",
            "|---|---:|---:|---:|---:|---:|---:|---:|",
            _rtk_row("Since deployment", active),
            *([_rtk_row("Since accounting upgrade", accounting_epoch["day_to_day"])] if accounting_epoch else []),
            "",
            f"Coverage denominator: {summary['eligible_producer_outputs']:,} positively recognized eligible outputs and {summary['compared_outputs']:,} measured comparisons among {active['tool_calls']:,} observed tool records. Other calls lack an attributable comparison.",
            f"Parser provenance: {summary['updated_accounting_tool_records']:,} records marked by the updated observer and {summary['legacy_accounting_tool_records']:,} older/unmarked records.",
            *([f"The accounting upgrade marker is {deployment['accounting_started_at']}. {epoch.get('day_to_day_tool_calls_before_accounting_start',0):,} day-to-day tool records occurred between deployment and that marker. Earlier records were not reset or reprocessed; the upgrade-window row isolates later observations."] if deployment.get("accounting_started_at") else []),
            f"Coverage: {coverage['partial_baseline_compared_outputs']:,} retained-stream-only comparisons, {coverage['multiple_stream_compared_outputs']:,} multiple-stream comparisons, {coverage['truncated_hint_outputs']:,} truncated, {coverage['partial_result_hint_outputs']:,} partial or nontext, {coverage['ambiguous_hint_outputs']:,} ambiguous, and {coverage['missing_or_unverified_original_hint_outputs']:,} missing or unverified original hint outputs (flags can overlap).",
            f"Recovery: {summary['recovery_attempts']:,} confirmed attempts, {summary['unknown_recovery_attempts']:,} unknown costs, {summary['incomplete_recovery_attempts']:,} incomplete attempts ({summary['incomplete_recovery_observed_cost_tokens']:,} known fragment tokens charged), {summary['failed_recovery_attempts']:,} flagged failed, {summary['unlinked_recovery_cost_tokens']:,} tokens without a linked measured original. Unattributed charges of {summary['unattributed_recovery_cost_tokens']:,} tokens are included in the overall net. {summary['unresolved_recovery_mentions']:,} unresolved recovery mentions are excluded from confirmed attempts and costs.",
            "",
            "### RC2 view-mode accounting",
            "",
            *_mode_section(active),
            "",
            "Mode-level net includes only known, unambiguously attributed recovery. The overall net also deducts known unattributed recovery once. Incomplete attempts may have unobserved costs. Unknown means insufficient baseline, not zero savings.",
            "",
        ])
    elif deployment:
        lines.extend([f"Deployment marker for {deployment['version']} has no elapsed observation window yet.", ""])
    lines.extend([
        "## Actual day-to-day tool results",
        "",
        "Original and view tokens cover only measured comparisons. Recovery includes command and result costs.",
        "",
        "| Window | Sessions | Calls | Original | View | Known recall cost | Net after known costs | Compared / unmeasured hints |",
        "|---|---:|---:|---:|---:|---:|---:|---:|",
        _rtk_row("Today", today["day_to_day"]),
        _rtk_row("Last 7 days", data),
        "",
        f"Observed tool text this week includes {data['tool_input_tokens']:,} argument tokens and {data['tool_output_tokens']:,} result tokens.",
        f"Measured comparisons had {rtk['positive_outputs']:,} positive, {rtk['zero_savings_outputs']:,} zero and {rtk['negative_outputs']:,} negative savings. "
        f"{rtk['other_outputs_without_counterfactual']:,} other tool results lack a measured original comparison.",
        f"Measured native gross was {_number(rtk['native_gross_savings_tokens'])} tokens ({rtk['native_compared_outputs']:,} pairs); legacy gross was {_number(rtk['legacy_gross_savings_tokens'])} ({rtk['legacy_compared_outputs']:,} pairs). {rtk['raw_bypass_flagged']:,} raw-bypass results were flagged; {rtk['eligible_producer_outputs']:,} positively recognized eligible producer outputs.",
        f"Recovery attempts with recorded costs {rtk['measured_recovery_attempts']:,} of {rtk['recovery_attempts']:,}. "
        f"{rtk['incomplete_recovery_attempts']:,} incomplete attempts contributed {rtk['incomplete_recovery_observed_cost_tokens']:,} known tokens. {rtk['failed_recovery_attempts']:,} flagged failed; {_number(rtk['unlinked_recovery_cost_tokens'])} tokens had no linked measured original in scanned history. {rtk['unresolved_recovery_mentions']:,} unresolved mentions were excluded from confirmed attempts and costs.",
        "",
        "## Daily trend",
        "",
        "| Day | Sessions | Calls | Original | View | Known recall cost | Net after known costs | Compared / unmeasured hints |",
        "|---|---:|---:|---:|---:|---:|---:|---:|",
        *[_rtk_row(day["day"], day["day_to_day"]) for day in report["daily"]],
        "",
        "## Reported model usage",
        "",
        "Validated cumulative-counter increments within distinct rollout streams. Cache and reasoning are reported separately; input/output columns include their relevant subsets.",
        "",
        "| Window | Input | Cached input | Cache write | Output | Reasoning | Increment / total snapshots |",
        "|---|---:|---:|---:|---:|---:|---:|",
        _usage_section("Today", today["day_to_day"]),
        _usage_section("Last 7 days", data),
        "",
        f"Paired non-cached input this week: {_number(data['model_usage']['non_cached_input_tokens'])} tokens over {data['model_usage']['non_cached_input_samples']:,} verified increments (input minus reported cache reads).",
        f"Excluded usage snapshots: {data['model_usage']['unverified_increments']:,} unverified jumps, {data['model_usage']['counter_resets']:,} resets, {data['model_usage']['missing_stream_snapshots']:,} missing stream IDs.",
        "",
        "## Representative token-waste investigations",
        "",
        f"Repeated exact results consumed {waste['repeat_output_tokens']:,} result tokens across {waste['repeat_output_instances']:,} repeats within sessions. "
        f"Repeated command fingerprints used {waste['repeat_command_input_tokens']:,} argument tokens ({waste['repeat_command_instances']:,} repeats).",
        f"Matching command and output fingerprints within the same rollout (outputs >=10 tokens) repeated {waste['strict_same_call_and_output_tokens']:,} result tokens over {waste['strict_same_call_and_output_instances']:,} occurrences. This stricter signal still includes legitimate repeated polls.",
        f"Results of at least {LARGE_RESULT:,} tokens accounted for {waste['large_result_tokens']:,} tokens across {waste['large_result_count']:,} calls. These overlapping observations are candidates for review.",
        "",
        "| Tool group | Calls | Argument tokens | Result tokens | Large results | Representative next check |",
        "|---|---:|---:|---:|---:|---|",
    ])
    for g in waste["by_group"][:12]:
        example = g["representative"]
        lines.append(f"| {g['group']} | {g['calls']:,} | {g['input_tokens']:,} | {g['output_tokens']:,} | "
                     f"{g['large_results']:,} | {example['project']}, {example['command_family']}, {example['output_tokens']:,} result tokens. {g['next_check']} |")
    if not waste["by_group"]:
        lines.append("| No observed day-to-day tool results | 0 | 0 | 0 | 0 | Await further observations |")
    if waste["largest_results"]:
        lines += ["", "Largest recorded results (local pseudonymous session labels)", "",
                  "| Project | Session | Group | Result tokens |", "|---|---|---|---:|"]
        lines += [f"| {e['project']} | {e['session']} | {e['group']} | {e['output_tokens']:,} |" for e in waste["largest_results"][:8]]
    if waste["repeat_examples"]:
        lines += ["", "Representative exact repeated results", "",
                  "| Project | Session | Group | Repeat result tokens |", "|---|---|---|---:|"]
        lines += [f"| {e['project']} | {e['session']} | {e['group']} | {e['output_tokens']:,} |" for e in waste["repeat_examples"]]
    for title, key in (("Projects", "day_to_day_projects"), ("Sessions", "day_to_day_sessions")):
        entries = report[key]
        lines += ["", f"## {title} by tool result volume", "", "| Label | Calls | Result tokens | Compared | Net after known costs |", "|---|---:|---:|---:|---:|"]
        for p in entries[:15]:
            name = p["label"] + (" (" + ", ".join(p["projects"]) + ")" if "projects" in p else "")
            lines.append(f"| {name} | {p['tool_calls']:,} | {p['tool_output_tokens']:,} | {p['rtk']['compared_outputs']:,} | {_number(p['rtk']['net_measured_tokens'])} |")
        if len(entries) > 15:
            lines.append(f"| {len(entries)-15} additional entries in JSON | | | | |")
    context = sorted(report["day_to_day_sessions"],
                     key=lambda group: -(group["model_usage"]["increments"].get("input_tokens") or 0))
    if any(g["model_usage"]["increment_snapshots"] for g in context):
        lines += ["", "## Largest reported model context volumes", "",
                  "Repeatedly processing long contexts can increase cumulative input usage. Cache reads and non-cached input remain separate; the table does not estimate how much would be avoidable.",
                  "", "| Session | Input tokens | Cached input | Paired non-cached input | Verified increments |",
                  "|---|---:|---:|---:|---:|"]
        for group in context[:10]:
            usage = group["model_usage"]
            increments = usage["increments"]
            if usage["increment_snapshots"]:
                lines.append(f"| {group['label']} ({', '.join(group['projects'])}) | {_number(increments['input_tokens'])} | "
                             f"{_number(increments['cached_input_tokens'])} | {_number(usage['non_cached_input_tokens'])} | "
                             f"{usage['increment_snapshots']:,} |")
    lines += ["", "## Benchmark and Lodecut development sessions (excluded above)", "",
              "| Window | Sessions | Calls | Original | View | Known recall cost | Net after known costs | Compared / unmeasured hints |",
              "|---|---:|---:|---:|---:|---:|---:|---:|",
              _rtk_row("Today", today["rtk_audit"]), _rtk_row("Last 7 days", week["rtk_audit"]),
              "", "## Evidence limits", ""]
    if report["scan_metadata"]:
        metadata = report["scan_metadata"]
        if metadata.get("coverage_partial"):
            lines.extend(["**Partial scan.** These results cover the records processed so far.", ""])
        lines.extend(["Scan status: " + ", ".join(f"{k}={v}" for k, v in metadata.items()) + ".", ""])
    if data["flags"]:
        lines.append("Observed flags: " + ", ".join(f"{k}={v:,}" for k, v in data["flags"].items()) + ".")
        lines.append("")
    lines += ["- " + item for item in report["interpretation"]]
    lines.append("")
    inventory=report.get("scan_metadata",{}).get("recall_inventory",{})
    if inventory:
        lines.extend(["","## Recall inventory",
            f"Current-window store contains {inventory.get('native_entries',0):,} native and {inventory.get('legacy_entries',0):,} legacy entries. "
            f"{inventory.get('entries_with_measured_view',0):,} are linked to a measured view and {inventory.get('entries_without_measured_view',0):,} have no measured view. "
            "Unmatched entries may come from manual or benchmark runs, grouped responses, or missing session evidence. No savings are inferred."])
    return "\n".join(lines)

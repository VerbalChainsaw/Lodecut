"""Off-path incremental Codex usage observer. Stores only derived metadata.

Run under the current user. Never changes Codex hooks, sessions or recall data.
Session file names identify cursors; content is processed in memory only.
"""
from __future__ import annotations

import argparse
import contextlib
import datetime as dt
import json
import os
import pathlib
import re
import sqlite3
import sys
import time

from scan import SessionScanner
from report import build_report, deployment_info, render_markdown
from hook_observations import hook_report

UTC = dt.timezone.utc
MIB = 1024 * 1024


def stamp(value: dt.datetime) -> str:
    return value.astimezone(UTC).isoformat(timespec="microseconds")


def parse_stamp(value, fallback: dt.datetime) -> str:
    try:
        parsed = dt.datetime.fromisoformat(str(value).replace("Z", "+00:00"))
        if parsed.tzinfo is None:
            return stamp(fallback)
        return stamp(parsed)
    except (TypeError, ValueError):
        return stamp(fallback)


def write_atomic(path: pathlib.Path, content: str):
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_name(path.name + f".{os.getpid()}.tmp")
    try:
        tmp.write_text(content, encoding="utf-8")
        os.replace(tmp, path)
    finally:
        if tmp.is_file():
            with contextlib.suppress(OSError):
                tmp.unlink()


def write_json(path, value):
    write_atomic(path, json.dumps(value, indent=2, ensure_ascii=False) + "\n")


def read_deployment(state):
    """Read only the optional local deployment identity, with a size bound."""
    path = state / "deployment.json"
    try:
        if path.is_symlink() or not path.is_file():
            return None, path.exists() or path.is_symlink()
        with path.open("rb") as handle:
            data = handle.read(4097)
        if len(data) > 4096:
            return None, True
        return deployment_info(json.loads(data)), True
    except (OSError, UnicodeDecodeError, ValueError):
        return None, True


@contextlib.contextmanager
def single_run(path: pathlib.Path):
    # Scheduler ignores overlapping runs; this also protects manual invocation.
    import msvcrt
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("a+b") as handle:
        if handle.seek(0, os.SEEK_END) == 0:
            handle.write(b"0")
            handle.flush()
        handle.seek(0)
        try:
            msvcrt.locking(handle.fileno(), msvcrt.LK_NBLCK, 1)
        except OSError:
            yield False
            return
        try:
            yield True
        finally:
            handle.seek(0)
            msvcrt.locking(handle.fileno(), msvcrt.LK_UNLCK, 1)


def connect(path: pathlib.Path) -> sqlite3.Connection:
    db = sqlite3.connect(path, timeout=15)
    db.row_factory = sqlite3.Row
    db.execute("PRAGMA journal_mode=WAL")
    db.execute("PRAGMA synchronous=NORMAL")
    db.executescript("""
        CREATE TABLE IF NOT EXISTS sources(
            name TEXT PRIMARY KEY, offset INTEGER NOT NULL,
            ordinal INTEGER NOT NULL, state TEXT NOT NULL,
            mtime_ns INTEGER NOT NULL, size INTEGER NOT NULL,
            last_scan TEXT NOT NULL, parse_errors INTEGER NOT NULL DEFAULT 0,
            resets INTEGER NOT NULL DEFAULT 0);
        CREATE TABLE IF NOT EXISTS events(
            event_id TEXT PRIMARY KEY, session_id TEXT NOT NULL,
            source TEXT NOT NULL, timestamp TEXT NOT NULL,
            kind TEXT NOT NULL, record TEXT NOT NULL);
        CREATE INDEX IF NOT EXISTS events_timestamp ON events(timestamp);
        CREATE INDEX IF NOT EXISTS events_session_kind ON events(session_id,kind,timestamp);
        CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);
    """)
    return db


def sources(home: pathlib.Path, cutoff: dt.datetime):
    # Session moves to archived_sessions retain the filename/ID. Prefer the
    # newest copy if a rename races discovery.
    found = {}
    for directory in ("sessions", "archived_sessions"):
        base = home / directory
        if not base.is_dir():
            continue
        for path in base.rglob("rollout-*.jsonl"):
            try:
                info = path.stat()
                if info.st_mtime < cutoff.timestamp():
                    continue
                prior = found.get(path.name)
                if prior is None or info.st_mtime_ns > prior[1].st_mtime_ns:
                    found[path.name] = (path, info)
            except (OSError, ValueError):
                continue
    return sorted(found.values(), key=lambda item: item[1].st_mtime_ns, reverse=True)


def scan_one(db, home, path, info, budget, now, retention_cutoff):
    old = db.execute("SELECT * FROM sources WHERE name=?", (path.name,)).fetchone()
    offset = old["offset"] if old else 0
    ordinal = old["ordinal"] if old else 0
    errors = old["parse_errors"] if old else 0
    resets = old["resets"] if old else 0
    state = json.loads(old["state"]) if old else None
    # A shortened file is observed as a reset. Historical events stay available;
    # stable event IDs prevent duplicate output and usage records on replay.
    if offset > info.st_size:
        offset, ordinal, state = 0, 0, None
        resets += 1
    if offset == info.st_size and old and old["mtime_ns"] == info.st_mtime_ns:
        return 0, 0, 0, True
    fallback = path.stem[-36:]
    scanner = SessionScanner(home, fallback_session_id=fallback, state=state)
    consumed, inserted, invalid = 0, 0, 0
    cutoff = stamp(retention_cutoff)
    # Open a stable snapshot. Stop on incomplete last line; the next run picks
    # it up. Each cursor update and its records commit in the same transaction.
    with path.open("rb") as source:
        source.seek(offset)
        with db:
            while source.tell() < info.st_size and (consumed < budget or consumed == 0):
                start = source.tell()
                line = source.readline()
                if not line or not line.endswith(b"\n") or source.tell() > info.st_size:
                    source.seek(start)
                    break
                ordinal += 1
                consumed += len(line)
                try:
                    event = json.loads(line)
                except (json.JSONDecodeError, UnicodeDecodeError):
                    invalid += 1
                    continue
                if not isinstance(event, dict):
                    invalid += 1
                    continue
                # Scanner handles only known events and returns safe records.
                # An unexpected parser error must roll back this file's batch.
                for item in scanner.feed(event, ordinal):
                    row = dict(item)
                    row["timestamp"] = parse_stamp(row.get("timestamp"), dt.datetime.fromtimestamp(info.st_mtime, UTC))
                    if row["timestamp"] < cutoff:
                        continue
                    event_id = str(row["event_id"])
                    session = str(row.get("session_id") or fallback)
                    kind = str(row.get("kind") or "unknown")
                    rec = json.dumps(row, ensure_ascii=False, separators=(",",":"))
                    result = db.execute(
                        "INSERT OR IGNORE INTO events VALUES(?,?,?,?,?,?)",
                        (event_id, session, path.name, row["timestamp"], kind, rec))
                    inserted += max(0, result.rowcount)
            position = source.tell()
            db.execute("""
                INSERT INTO sources VALUES(?,?,?,?,?,?,?,?,?)
                ON CONFLICT(name) DO UPDATE SET offset=excluded.offset,
                   ordinal=excluded.ordinal,state=excluded.state,mtime_ns=excluded.mtime_ns,
                   size=excluded.size,last_scan=excluded.last_scan,
                   parse_errors=excluded.parse_errors,resets=excluded.resets
                """, (path.name, position, ordinal,
                       json.dumps(scanner.state(), ensure_ascii=False,separators=(",",":")),
                       info.st_mtime_ns, info.st_size, stamp(now), errors+invalid, resets))
    return consumed, inserted, invalid, position == info.st_size


def available_records(db, since: dt.datetime):
    cutoff = stamp(since)
    # Usage deltas need the latest cumulative snapshot before the report window.
    query = """
      SELECT record,timestamp,source,kind FROM events WHERE timestamp>=?
      UNION ALL
      SELECT e.record,e.timestamp,e.source,e.kind FROM events e
       JOIN (SELECT source,MAX(timestamp) AS t FROM events
              WHERE kind='usage' AND timestamp<? GROUP BY source) b
         ON e.source=b.source AND e.timestamp=b.t AND e.kind='usage'
      ORDER BY timestamp
    """
    records=[]
    for row in db.execute(query,(cutoff,cutoff)):
        item=json.loads(row["record"])
        if row["kind"]=="usage":
            item["usage_stream"]=row["source"][-42:-6]
        records.append(item)
    return records


def recall_coverage(home, db, cutoff):
    """Inventory recovery entries without reading content or changing timestamps."""
    folder=home/"lodecut-output-state"/"entries"
    if not folder.is_dir():
        return {"native_entries":0,"legacy_entries":0,"entries_with_measured_view":0,"entries_without_measured_view":0}
    ids=set()
    native=legacy=0
    for p in folder.iterdir():
        if not re.fullmatch(r"(?:[0-9a-f]{32}\.gz|[0-9a-f]{16}\.db)",p.name,re.I):
            continue
        try:
            if not p.is_file() or p.is_symlink() or p.stat().st_mtime < cutoff.timestamp():
                continue
        except OSError:
            continue
        ids.add(p.stem.lower())
        if p.suffix.lower()==".gz":
            native+=1
        else:
            legacy+=1
    matched={str(row[0]).lower() for row in db.execute("""
        SELECT DISTINCT json_extract(record,'$.recall_hash') FROM events
        WHERE json_extract(record,'$.savings_tokens') IS NOT NULL
          AND json_extract(record,'$.recall_hash') IS NOT NULL
        UNION
        SELECT DISTINCT h.value FROM events, json_each(record,'$.recall_hashes') h
        WHERE json_extract(record,'$.savings_tokens') IS NOT NULL
          AND json_type(record,'$.recall_hashes')='array' AND h.type='text'
    """)}
    known=len(ids & matched)
    return {"native_entries":native,"legacy_entries":legacy,"entries_with_measured_view":known,"entries_without_measured_view":len(ids)-known}


def one_scan(home, state, report_dir, mirror_dir, days, initial_hours, max_mib, now=None):
    start = time.monotonic()
    now = now or dt.datetime.now(UTC)
    state.mkdir(parents=True, exist_ok=True)
    with single_run(state/"collector.lock") as locked:
        if not locked:
            return {"status":"busy"}
        db = connect(state/"metrics-v2.sqlite3")
        try:
            configured = db.execute("SELECT value FROM settings WHERE key='started_at'").fetchone()
            if not configured:
                with db:
                    db.execute("INSERT INTO settings VALUES('started_at',?)", (stamp(now),))
                started = now
            else:
                started = dt.datetime.fromisoformat(configured["value"])
            # Initial run favors active work in the previous requested hours;
            # subsequent runs incrementally backfill the rest of the window.
            cutoff = now - (dt.timedelta(hours=initial_hours) if not configured else dt.timedelta(days=days))
            paths = sources(home, cutoff)
            budget = max_mib * MIB
            consumed = inserted = invalid = completed = 0
            failed = []
            for path, info in paths:
                if consumed >= budget:
                    old = db.execute("SELECT offset,mtime_ns FROM sources WHERE name=?", (path.name,)).fetchone()
                    if old and old["offset"]==info.st_size and old["mtime_ns"]==info.st_mtime_ns:
                        completed+=1
                    continue
                try:
                    n, m, bad, finished = scan_one(db,home,path,info,budget-consumed,now,now-dt.timedelta(days=90))
                    consumed+=n
                    inserted+=m
                    invalid+=bad
                    completed+=int(finished)
                except Exception as exc:
                    failed.append({"source":path.stem[-36:],"error":type(exc).__name__})
            # Bound derived metadata only. No Codex or recall data is deleted.
            retention_start = now-dt.timedelta(days=90)
            with db:
                db.execute("DELETE FROM events WHERE timestamp<?",(stamp(retention_start),))
            local_now=now.astimezone()
            since=local_now.replace(hour=0,minute=0,second=0,microsecond=0)-dt.timedelta(days=days-1)
            count=db.execute("SELECT count(*) FROM events").fetchone()[0]
            earliest=db.execute("SELECT min(timestamp) FROM events").fetchone()[0]
            deployment, deployment_present = read_deployment(state)
            meta={
                "collector_started_at":stamp(started), "snapshot_at":stamp(now),
                "scan_cutoff":stamp(cutoff), "requested_history_days":days,
                "files_in_scan_window":len(paths),"files_at_snapshot_end":completed,
                "bytes_read_this_run":consumed,"new_metadata_records":inserted,
                "total_metadata_records":count,"oldest_record":earliest,
                "complete_lines_with_parse_errors_this_run":invalid,
                "failed_sources":failed,
                "historical_parse_errors":db.execute("SELECT COALESCE(sum(parse_errors),0) FROM sources").fetchone()[0],
                "coverage_partial":completed<len(paths) or bool(failed) or invalid>0 or (db.execute("SELECT COALESCE(sum(parse_errors),0) FROM sources").fetchone()[0]>0) or (not configured and initial_hours<days*24),
                "recall_inventory":recall_coverage(home,db,since),
                "deployment_manifest_present":deployment_present,
                "deployment_manifest_valid":deployment is not None,
                "deployment":deployment,
                "retention_start":stamp(retention_start),
                "duration_seconds":round(time.monotonic()-start,3),
                "note":"Observed local transcripts; first run prioritizes recent modified sessions; older active sessions are backfilled on later runs. No source log or recall contents are persisted by this collector."
            }
            # Preserve the rolling report while including all retained
            # metadata in the post-deployment cohort. Existing cursors and
            # schema remain intact; this is a read of derived records only.
            records_since = since
            if deployment:
                deployed_at=dt.datetime.fromisoformat(deployment["deployed_at"])
                records_since=min(since,max(deployed_at,retention_start))
            records=available_records(db,records_since)
            result=build_report(records,local_now,since,meta)
            result["hook_observations"]=hook_report(home,now,since,deployment)
            receipt=dict(meta,status="partial" if meta["coverage_partial"] else "ok")
            receipt["hook_observation_coverage"]=result["hook_observations"]["coverage"]
            rendered=render_markdown(result)
            for directory in [report_dir,mirror_dir]:
                if directory is None:
                    continue
                write_json(directory/"latest.json",result)
                write_atomic(directory/"latest.md",rendered)
                write_json(directory/"last-run.json",receipt)
            write_json(state/"last-run.json",receipt)
            return receipt
        finally:
            db.close()


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--codex-home",type=pathlib.Path,default=pathlib.Path.home()/".codex")
    p.add_argument("--state-dir",type=pathlib.Path)
    p.add_argument("--report-dir",type=pathlib.Path)
    p.add_argument("--mirror-dir",type=pathlib.Path)
    p.add_argument("--history-days",type=int,default=7)
    p.add_argument("--initial-hours",type=int,default=24)
    p.add_argument("--max-mib",type=int,default=192)
    args=p.parse_args()
    home=args.codex_home.resolve()
    state=(args.state_dir or home/"lodecut-output-state"/"usage-monitor").resolve()
    report_dir=(args.report_dir or state/"reports").resolve()
    try:
        if not home.joinpath("sessions").is_dir():
            raise FileNotFoundError("Codex session directory not found")
        if not (1<=args.history_days<=30 and 1<=args.initial_hours<=168 and 1<=args.max_mib<=2048):
            raise ValueError("invalid scan bounds")
        receipt=one_scan(home,state,report_dir,args.mirror_dir,args.history_days,args.initial_hours,args.max_mib)
        if sys.stdout is not None:
            print(json.dumps(receipt,ensure_ascii=False))
        return 0
    except Exception as exc:
        state.mkdir(parents=True,exist_ok=True)
        write_json(state/"last-error.json",{"status":"error","timestamp":stamp(dt.datetime.now(UTC)),"error_type":type(exc).__name__})
        if sys.stderr is not None:
            print(type(exc).__name__,str(exc),file=sys.stderr)
        return 1


if __name__=="__main__":
    raise SystemExit(main())

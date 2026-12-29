"""Public-history bulk lookup, exact recovery and strongest compact stock control."""
import argparse
import collections
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys
import tempfile
import time


def compact(value):
    return json.dumps(value, separators=(",", ":"), ensure_ascii=False)


def parse(raw):
    return json.loads(raw) if raw.lstrip().startswith(b"[") else [
        json.loads(line) for line in raw.splitlines() if line.strip()
    ]


def stock_select(rows, field, selectors, projection):
    # Stock uses the same compact representation, not an intentionally verbose
    # baseline. It scans once, with an ordinary dictionary of requested values.
    groups = {key: [] for key in selectors}
    for ordinal, row in enumerate(rows, 1):
        value = row.get(field)
        if type(value) is not str or value not in groups:
            continue
        cells = [row.get(k) for k in projection]
        missing = [i for i, k in enumerate(projection, 1) if k not in row]
        groups[value].append([ordinal, cells] + ([missing] if missing else []))
    return [{"fields": projection, "matches_by_selector": list(groups.values())}]


def stock_main():
    mode, source = sys.argv[2:4]
    p = Path(source)
    if mode == "capture":
        raw = subprocess.check_output(sys.argv[4:])
        p.write_bytes(raw)
        rows = parse(raw)
        result = {"records": len(rows), "fields": list(dict.fromkeys(k for r in rows for k in r))}
    else:
        field, projection = sys.argv[4:6]
        stop = sys.argv.index("--", 6) if mode == "once" else len(sys.argv)
        selectors = sys.argv[6:stop]
        if mode == "once":
            raw = subprocess.check_output(sys.argv[stop+1:])
            p.write_bytes(raw)
        else:
            raw = p.read_bytes()
        result = stock_select(parse(raw), field, selectors, projection.split(","))
    print(compact(result))


if len(sys.argv) > 1 and sys.argv[1] == "stock":
    stock_main()
    sys.exit(0)

p = argparse.ArgumentParser()
p.add_argument("--exe", required=True, type=Path)
p.add_argument("--corpus", required=True, type=Path)
p.add_argument("--repo", type=Path)
p.add_argument("--generate", action="store_true")
p.add_argument("--report", required=True, type=Path)
a = p.parse_args()
if a.generate:
    history = subprocess.check_output([
        "git", "-C", str(a.repo), "-c", "core.quotepath=false", "log", "-n", "110",
        "--no-merges", "--format=%x1e%H%x1f%ad", "--date=short", "--numstat",
        "aa07cdd0b99c716389bb0921125f2efb6ca8c0f1",
    ]).decode()
    rows = []
    for block in history.split("\x1e"):
        if not block.strip():
            continue
        lines = block.strip("\r\n").splitlines()
        commit, date = lines[0].split("\x1f")
        for line in lines[1:]:
            if not line.strip():
                continue
            added, removed, path = line.split("\t", 2)
            if added.isdigit() and removed.isdigit():
                rows.append({"commit": commit[:12], "date": date, "path": path,
                             "added": int(added), "deleted": int(removed)})
    a.corpus.write_bytes(b"".join((compact(r)+"\n").encode() for r in rows))
raw = a.corpus.read_bytes()
data = parse(raw)
try:
    import tiktoken
    enc = tiktoken.get_encoding("o200k_base")
except (ImportError, OSError):
    enc = None


def units(b):
    return len(enc.encode(b.decode("utf-8"), disallowed_special=())) if enc else len(b)


def cost(cmd, run):
    return units((subprocess.list2cmdline(cmd) if os.name == "nt" else shlex.join(cmd)).encode()) + units(run.stdout) + units(run.stderr)


def oracle(rows, field, values, fields):
    # Independent per-selector reference preserves missing vs null and ordinal.
    answer = []
    for value in values:
        group = []
        for i, row in enumerate(rows, 1):
            if type(row.get(field)) is str and row[field] == value:
                cells = [row.get(k) for k in fields]
                missing = [j for j, k in enumerate(fields, 1) if k not in row]
                group.append([i, cells] + ([missing] if missing else []))
        answer.append(group)
    return [{"fields": fields, "matches_by_selector": answer}]


def old_oracle(result):
    fields = result[0]["fields"]
    groups = []
    for group in result[0]["matches_by_selector"]:
        rows = []
        for row in group:
            ordinal, values, *missing = row
            absent = set(missing[0]) if missing else set()
            rows.append({"ordinal": ordinal, "values": {
                k: v for j, (k, v) in enumerate(zip(fields, values), 1) if j not in absent
            }})
        groups.append({"hits": len(rows), "rows": rows})
    return groups


report = {"corpus_rows": len(data), "corpus_sha256": hashlib.sha256(raw).hexdigest(),
          "unit": "o200k_base proxy tokens" if enc else "UTF-8 bytes",
          "host": sys.platform, "workloads": [], "controls": []}
with tempfile.TemporaryDirectory(prefix="lodecut-batch-") as tmp:
    root = Path(tmp)
    binary = root / ("lodecut.exe" if os.name == "nt" else "lodecut")
    shutil.copy2(a.exe.resolve(), binary)
    shutil.copy2(Path(__file__).resolve(), root / "b.py")
    (root/"producer.py").write_text(
        "import pathlib,sys\n"
        "with open(sys.argv[2],'ab') as f:f.write(b'x')\n"
        "sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())\n"
        "if len(sys.argv)>3:sys.stderr.buffer.write(b'fixture failure\\n');sys.exit(int(sys.argv[3]))\n",
        encoding="utf-8")
    env = os.environ.copy()
    env["LODECUT_STATE_DIR"] = str(root/"state")
    env["PATH"] = str(root)+os.pathsep+env["PATH"]
    env.pop("LODECUT_DISABLE", None)
    env.pop("LODECUT_RECALL_DISABLE", None)
    env["PYTHONIOENCODING"] = "utf-8"
    cli = ["lodecut"]
    py = [sys.executable, "-B"]
    stock = py+["b.py", "stock"]

    def run(cmd, e=env):
        start = time.perf_counter()
        r = subprocess.run(cmd, executable=str(binary) if cmd[0] == 'lodecut' else None, cwd=root, env=e, capture_output=True, timeout=60)
        return r, round((time.perf_counter()-start)*1000, 2)

    def ok(cmd, e=env):
        r, ms = run(cmd,e)
        assert r.returncode == 0, (r.returncode, r.stderr[:500], cmd[:4])
        return r, ms

    def producer(source, witness, *extra):
        return py+["producer.py", source, witness, *extra]

    def spec(field, values, fields):
        return compact([["select", field, values, fields]])

    def oldspec(field, values, fields):
        return compact([["get", [[field, value]], fields] for value in values])

    def check_witness(name):
        assert (root/name).read_bytes() == b"x", name

    def inspect(r, expected, snapshot=None):
        assert json.loads(r.stdout.splitlines()[0]) == expected, r.stdout[:200]
        if snapshot is not None:
            assert snapshot.encode() in r.stdout and b"[full output:" in r.stdout

    (root/"source.ndjson").write_bytes(raw)
    h = hashlib.sha256(raw).hexdigest()[:32]
    catcmd = cli+["run","--catalog","--"]+producer("source.ndjson","capture.witness")
    cat, catms = ok(catcmd)
    assert h.encode() in cat.stdout
    stockcap = stock+["capture","stock.ndjson"]+producer("source.ndjson","stock.witness")
    sc, scms = ok(stockcap)
    check_witness("capture.witness")
    check_witness("stock.witness")
    assert (root/"stock.ndjson").read_bytes()==raw
    # Query selection deliberately occurs after capture and source mutation.
    (root/"source.ndjson").write_bytes(b"source changed\n")
    report["capture_cost"] = {"candidate":cost(catcmd,cat),"stock":cost(stockcap,sc)}
    report["capture_ms"] = [catms,scms]
    counts = collections.Counter(x["path"] for x in data)
    many = sorted(counts, key=lambda k:(-counts[k],k))
    # Mix common and rare paths. Absent selector positions vary.
    fields = ["commit","date","added","deleted"]
    for n in [2,8,32,64]:
        left = (n-1)//2
        values = many[:left]+["absent-not-a-file"]+many[-(n-1-left):]
        assert len(values)==n and len(set(values))==n
        expected = oracle(data,"path",values,fields)
        cc = cli+["recall",h,"--lookup",spec("path",values,fields)]
        oc = cli+["recall",h,"--lookup",oldspec("path",values,fields)]
        ss = stock+["query","stock.ndjson","path",",".join(fields),*values]
        cr, cm = ok(cc); old, om = ok(oc); sr, sm = ok(ss)
        inspect(cr,expected);inspect(sr,expected);inspect(old,old_oracle(expected))
        report["workloads"].append({
            "selectors":n,"matches":sum(map(len,expected[0]["matches_by_selector"])),
            "candidate":cost(cc,cr),"legacy":cost(oc,old),"optimized_stock":cost(ss,sr),
            "candidate_output_bytes":len(cr.stdout),"legacy_output_bytes":len(old.stdout),
            "stock_output_bytes":len(sr.stdout),"ms":{"candidate":cm,"legacy":om,"stock":sm},
            "exact":True,"retrieval_rounds_each":1})
    allraw,_ = ok(cli+["recall",h,"--full"]);assert allraw.stdout==raw
    check_witness("capture.witness"); check_witness("stock.witness")
    report["controls"].append("late selection, source mutation, single producer execution and exact full recovery")
    # Known selector: query in the original call versus compact one-shot stock.
    (root/"source.ndjson").write_bytes(raw)
    values=[many[0],"absent-not-a-file",many[-1]]
    expected=oracle(data,"path",values,fields)
    cc=cli+["run","--query",spec("path",values,fields),"--"]+producer("source.ndjson","once.witness")
    oc=cli+["run","--query",oldspec("path",values,fields),"--"]+producer("source.ndjson","old-once.witness")
    ss=stock+["once","stock-once.ndjson","path",",".join(fields),*values,"--"]+producer("source.ndjson","stock-once.witness")
    cr,cm=ok(cc);old,om=ok(oc);sr,sm=ok(ss)
    inspect(cr,expected,h);inspect(old,old_oracle(expected),h);inspect(sr,expected)
    for w in ["once.witness","old-once.witness","stock-once.witness"]:check_witness(w)
    report["known_one_shot"]={"candidate":cost(cc,cr),"legacy":cost(oc,old),"optimized_stock":cost(ss,sr),"matches":sum(map(len,expected[0]["matches_by_selector"])),"exact":True,"producer_runs_each":1}
    # Irregular types, duplicates, zero-match, Unicode, absent-vs-null and
    # nested JSON. Reordered object keys are valid. Full recovery is byte exact.
    irregular=[]
    for i in range(80):
        r={"key": ["Ω","Ω","",None,7,"other"][i%6], "pad":"x"*130,
           "precise":9007199254740993+i, "nested":{"label":"-","i":i}}
        if i%3==0:r["optional"]=None
        elif i%3==1:r["optional"]="-"
        if i%2:r=dict(reversed(list(r.items())))
        irregular.append(r)
    frag=b"".join((compact(r)+"\n").encode() for r in irregular)
    (root/"irregular.ndjson").write_bytes(frag)
    ih=hashlib.sha256(frag).hexdigest()[:32]
    values=["","Ω","absent","7"];f=["precise","optional","nested"]
    wanted=oracle(irregular,"key",values,f)
    rr,_=ok(cli+["run","--query",spec("key",values,f),"--"]+producer("irregular.ndjson","irregular.witness"))
    inspect(rr,wanted,ih);check_witness("irregular.witness")
    full,_=ok(cli+["recall",ih,"--full"]);assert full.stdout==frag
    report["controls"].append("missing/null/empty/Unicode/numeric precision/nested values/duplicates/reordered keys")
    bad=[["select","key",["",""],f],["select","key",[None],f],["select","key",["Ω"],[None]],["select","key",[7],f],["select","key",[],f],["select","key",["Ω"],["optional","optional"]],["select","key",[str(i) for i in range(129)],f]]
    for i,op in enumerate(bad):
        witness=f"invalid-{i}.witness"
        r,_=run(cli+["run","--query",compact([op]),"--"]+producer("irregular.ndjson",witness))
        assert r.returncode==2 and not (root/witness).exists() and not r.stdout, (op,r.returncode)
    report["controls"].append("7 invalid shapes rejected before producer execution")
    for label,query in [("unknown-field",spec("key",["Ω"],["not-a-field"])),("unknown-selection",spec("unknown",["x"],f))]:
        r,_=run(cli+["run","--query",query,"--"]+producer("irregular.ndjson",label+".witness"))
        assert r.returncode==0 and r.stdout==frag and b"query not applied" in r.stderr
        check_witness(label+".witness")
        r,_=run(cli+["recall",ih,"--lookup",query]);assert r.returncode!=0 and not r.stdout
    report["controls"].append("unknown columns raw with notice on run, explicit error on recall")
    r,_=run(cli+["run","--query",spec("key",["Ω"],f),"--"]+producer("irregular.ndjson","failed.witness","7"))
    assert r.returncode==7 and r.stdout==frag and r.stderr==b"fixture failure\n",(r.returncode,r.stderr[:300])
    check_witness("failed.witness")
    report["controls"].append("failed producer exact stdout/stderr and exit 7; one execution")
    disabled=env|{"LODECUT_DISABLE":"1"}
    r,_=run(cli+["run","--query",spec("key",["Ω"],f),"--"]+producer("irregular.ndjson","disabled.witness"),disabled)
    assert r.returncode==0 and r.stdout==frag and b"query not applied" in r.stderr
    check_witness("disabled.witness")
    report["controls"].append("explicit opt-out preserved original and warning")
    report["raw_once"]={"evidence":units(raw),"replay_assuming_5_requests":units(raw)*5}
    sums={k:report["capture_cost"]["candidate" if k!="optimized_stock" else "stock"]+sum(w[k] for w in report["workloads"]) for k in ["candidate","legacy","optimized_stock"]}
    report["long_session_total"]=sums
    report["long_session_cumulative_evidence_replay"]={k:5*report["capture_cost"]["candidate" if k!="optimized_stock" else "stock"]+sum((4-i)*w[k] for i,w in enumerate(report["workloads"])) for k in sums}
a.report.write_text(json.dumps(report,indent=2,ensure_ascii=False)+"\n",encoding="utf-8")
print(json.dumps(report,ensure_ascii=False))

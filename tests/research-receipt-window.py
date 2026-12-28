"""Read bounded receipt metadata for one UTC day, then replay the native savings join.
Never read stored command output, transcripts, credentials, or project contents.
Only aggregates and rejection counts leave the disposable state.
"""
import argparse,collections,datetime as dt,hashlib,json,os,pathlib,stat,subprocess,tempfile
p=argparse.ArgumentParser()
p.add_argument("--exe",required=True,type=pathlib.Path)
p.add_argument("--day",required=True,type=dt.date.fromisoformat)
p.add_argument("--report",required=True,type=pathlib.Path)
a=p.parse_args()
exe=a.exe.resolve()
home=pathlib.Path.home()
codex=pathlib.Path(os.environ.get("CODEX_HOME",str(home/".codex")))
claude=pathlib.Path(os.environ.get("CLAUDE_CONFIG_DIR",str(home/".claude")))
roots=[("standalone",exe.parent/".lodecut-output-state"),("codex",codex/"lodecut-output-state"),
       ("claude",claude/"lodecut-output"/".lodecut-output-state"),("shared",home/".lodecut"/".lodecut-output-state")]
def regular_safe(path, directory=False):
    s=path.lstat()
    if s.st_mode & stat.S_IFMT(s.st_mode)==0: return False
    if stat.S_ISLNK(s.st_mode) or getattr(s,"st_file_attributes",0)&getattr(stat,"FILE_ATTRIBUTE_REPARSE_POINT",0):
        return False
    return stat.S_ISDIR(s.st_mode) if directory else stat.S_ISREG(s.st_mode)
# Only documented bounded fields. No command, stdout, query or local pathname is copied.
allowed={"kind","id","at","session","scope","family","mode","decision","reason",
         "status","raw_out_bytes","raw_err_bytes","view_out_bytes","view_err_bytes","complete",
         "app","project","source","raw_bytes","view_bytes","recall_bytes","status_known"}
ledger_rows=collections.defaultdict(list)
coverage=[]
seen=set()
latest=None
for role,normal in roots:
    # Same documented temporary-state suffix calculation.
    suffix=hashlib.sha256(str(normal).encode()).hexdigest()[:16]
    for placement,root in [("normal",normal),("temporary",pathlib.Path(tempfile.gettempdir())/("lodecut-output-state-"+suffix))]:
        if root in seen:continue
        seen.add(root)
        for ledger in ("hook-observations","portable-observations"):
            parent=root/ledger
            path=parent/(a.day.isoformat()+".jsonl")
            try:
                if not all(regular_safe(x,True) for x in (root,parent)) or not regular_safe(path):raise ValueError("unsafe path")
                total=path.stat().st_size
                if total>2*1024*1024:raise ValueError("file over native bound")
                with path.open("rb") as f: content=f.read(2*1024*1024+1)
                if len(content)>2*1024*1024:raise ValueError("grew beyond native bound")
            except FileNotFoundError:continue
            except (OSError,ValueError) as e:
                coverage.append({"role":role,"placement":placement,"ledger":ledger,"status":"rejected","error":type(e).__name__})
                continue
            counts=collections.Counter()
            for line in content.splitlines():
                if len(line)>4096:counts["rejected"]+=1;continue
                try:
                    obj=json.loads(line)
                    at=dt.datetime.fromisoformat(obj["at"].replace("Z","+00:00")).astimezone(dt.timezone.utc)
                    if at.date()!=a.day:raise ValueError("UTC day mismatch")
                    if latest is None or at>latest:latest=at
                    ledger_rows[ledger].append(json.dumps({k:v for k,v in obj.items() if k in allowed},separators=(",",":")))
                    counts["rows"]+=1
                except (ValueError,KeyError,TypeError):counts["rejected"]+=1
            coverage.append({"role":role,"placement":placement,"ledger":ledger,"status":"read","bytes":len(content),**counts})
with tempfile.TemporaryDirectory(prefix="lc-receipts-") as temp:
    root=pathlib.Path(temp)
    for ledger,rows in ledger_rows.items():
        folder=root/"lodecut-output-state"/ledger
        folder.mkdir(parents=True)
        body="\n".join(rows)+"\n"
        assert len(body.encode())<=2*1024*1024,"merged receipt exceeds native bound"
        (folder/(a.day.isoformat()+".jsonl")).write_text(body,encoding="utf-8",newline="\n")
    env={**os.environ,"LODECUT_STATE_DIR":temp}
    r=subprocess.run([str(exe),"savings","--opportunities"],env=env,capture_output=True,text=True,timeout=20)
    assert r.returncode==0,r.stderr
    s=subprocess.run([str(exe),"savings"],env=env,capture_output=True,text=True,timeout=20)
    assert s.returncode==0,s.stderr
    total=[x for x in s.stdout.splitlines() if x.startswith("TOTAL ") or x.startswith("Measured net:")]
out={"date_utc":a.day.isoformat(),"latest_observed_at":latest.isoformat() if latest else None,
     "coverage":coverage,"native_reconciled_opportunities":r.stdout.splitlines(),"native_total":total,
     "binary_sha256":hashlib.sha256(exe.read_bytes()).hexdigest()}
a.report.parent.mkdir(parents=True,exist_ok=True)
a.report.write_text(json.dumps(out,indent=2)+"\n",encoding="utf-8")
print(json.dumps(out))

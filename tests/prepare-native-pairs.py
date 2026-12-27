"""Prepare a public-only fixed corpus for matched native DeepSeek agent turns.

python tests/prepare-native-pairs.py BINARY EMPTY_DIRECTORY
Run with a verified Dev.4+ binary. No provider invocation happens here.
The native session runner consumes the generated fixture and independent oracle.
"""
import hashlib,json,os,subprocess,sys
from pathlib import Path
root=Path(__file__).resolve().parents[1]
exe=Path(sys.argv[1]).resolve()
dest=Path(sys.argv[2]).resolve()
dest.mkdir(parents=True,exist_ok=True)
if any(dest.iterdir()): raise SystemExit("Fixture directory must be empty")
pin="a1bcb43ccc1a2f0081e6d4227b9c1c24d105c674"
def git(*args): return subprocess.check_output(["git",*args],cwd=root)
assert git("rev-parse",pin).decode().strip()==pin
source=dest/"public-source";source.mkdir()
for name in ("native_state.go","platform_windows.go","platform_unix.go","storage_report.go"):
    (source/name).write_bytes(git("show",pin+":src/"+name))
history=[]
for line in git("log","-n","160","--format=%H%x09%ad%x09%s","--date=short",pin).decode("utf8").splitlines():
    cid,date,subject=line.split("\t",2);history.append(dict(commit_id=cid[:7],commit_date=date,commit_subject=subject))
assert len(history)==114 and len({x["commit_id"] for x in history})==114
(dest/"history.ndjson").write_bytes(("".join(json.dumps(x,ensure_ascii=False,separators=(",",":"))+"\n" for x in history)).encode("utf8"))
(dest/"history.txt").write_bytes(("".join(f"{x['commit_id']} {x['commit_subject']}\n" for x in history)).encode("utf8"))
(dest/"driver.json").write_text(json.dumps({"exe":str(exe),"sha256":hashlib.sha256(exe.read_bytes()).hexdigest(),"pin":pin,"arms":{"A1":"raw","A2":"compact","B1":"compact","B2":"raw","C1":"raw","C2":"compact"}}),encoding="utf8")
(dest/"run.py").write_text(r'''
import hashlib,json,os,subprocess,sys
from pathlib import Path
here=Path(__file__).resolve().parent
cfg=json.loads((here/"driver.json").read_text())
files=[str(here/"public-source"/name) for name in ("native_state.go","platform_windows.go","platform_unix.go","storage_report.go")]
rg=["rg","--no-heading","--color","never","--sort","path","-n","return",*files]
if sys.argv[1:] == ["_compound"]:
    sys.stdout.buffer.write(b"=== source ===\n"+subprocess.check_output(rg).decode("utf8").expandtabs(4).encode()+b"=== history ===\n"+(here/"history.txt").read_bytes())
    sys.exit()
if sys.argv[1:]==["_history"]:
    sys.stdout.buffer.write((here/"history.ndjson").read_bytes());sys.exit()
trial,route,*extra=sys.argv[1:]
mode=cfg["arms"][trial]
env={**os.environ,"LODECUT_STATE_DIR":str(here/"state"/trial)}
for key in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(key,None)
command={"search":rg,"history":[sys.executable,str(here/"run.py"),"_history"],"compound":[sys.executable,str(here/"run.py"),"_compound"],"tiny":[sys.executable,"-c","print(123)"]}.get(route)
if route=="recall":
    if mode!="compact" or not extra:raise SystemExit("Recall requires a compact trial and handle")
    cmd=[cfg["exe"],"recall",*extra]
elif route=="fail":
    cmd=[sys.executable,"-c","import sys; print('FAILED-CONTROL-37',file=sys.stderr);sys.exit(7)"]
elif route in ("search","history","compound","tiny") and not extra:
    options={"search":["--search"],"history":["--pages"],"compound":["--focus","--find","return nativeFilesystem(resolved)"]}.get(route)
    cmd=[cfg["exe"],"run",*options,"--",*command] if mode=="compact" and options else command
else:raise SystemExit("Unknown scenario")
r=subprocess.run(cmd,cwd=here,env=env,capture_output=True,timeout=40)
with (here/f"trace-{trial}.jsonl").open("a",encoding="utf8") as log:
    log.write(json.dumps({"route":route,"extra":extra,"exit":r.returncode,"stdout_bytes":len(r.stdout),"stderr_bytes":len(r.stderr),"stdout_sha256":hashlib.sha256(r.stdout).hexdigest(),"stdout_preview":r.stdout[:80].decode("utf8",errors="replace"),"stderr_preview":r.stderr[:80].decode("utf8",errors="replace")})+"\n")
sys.stdout.buffer.write(r.stdout);sys.stderr.buffer.write(r.stderr);sys.exit(r.returncode)
'''.lstrip(),encoding="utf8")
raw=subprocess.check_output(["rg","--no-heading","--color","never","--sort","path","-n","return",*[str(p) for p in source.glob("*.go")]])
line=next(x for x in raw.decode().splitlines() if "return nativeFilesystem(resolved)" in x)
filename,num,expression=line.rsplit(":",2)
truth={"initial":{"search_file":Path(filename).name,"search_line":int(num),"search_count":len(raw.splitlines()),"history_first_id":history[0]["commit_id"],"history_first_subject":history[0]["commit_subject"],"compound_line":expression.strip(),"tiny":123},"follow":{"row96_id":history[95]["commit_id"],"row96_subject":history[95]["commit_subject"],"row114_id":history[113]["commit_id"],"row114_subject":history[113]["commit_subject"],"compound_tail":(dest/"history.txt").read_text(encoding="utf8").splitlines()[-1],"all_ids":[r["commit_id"] for r in history]}}
# Oracle intentionally outside test fixture, so the model cannot read the answer.
print(json.dumps(truth,ensure_ascii=False))

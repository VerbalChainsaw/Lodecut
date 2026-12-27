"""Matched second-repository public corpus, frozen to Lodestar v3.1.2.
python tests/frozen-lodestar-targets.py LODECUT_BINARY LODESTAR_REPO [REPEATS]
Read-only git blobs/history; disposable evidence state. No model use.
"""
import hashlib,json,os,re,shlex,subprocess,sys,tempfile
from pathlib import Path
exe=str(Path(sys.argv[1]).resolve());repo=Path(sys.argv[2]).resolve();repeats=int(sys.argv[3]) if len(sys.argv)>3 else 2
pin="343a1e2e5624a771f73afaf2a089826aa3e5c903"
def git(*args): return subprocess.check_output(["git","-C",str(repo),*args])
assert git("rev-parse","v3.1.2^{commit}").decode().strip()==pin
try:
    import tiktoken
    enc=tiktoken.get_encoding("o200k_base")
    def cost(b): return len(enc.encode(b.decode("utf8")))
except ImportError:
    def cost(b): return None
def argv_cost(a): return cost((subprocess.list2cmdline(a) if os.name=="nt" else shlex.join(a)).encode())
def call(env,args): return subprocess.run(args,env=env,capture_output=True,timeout=45)
def ok(r): assert r.returncode==0,(r.returncode,r.stderr[:300]);return r.stdout
def paired(env,raw_args,options,needle):
    raw=ok(call(env,raw_args));cmd=[exe,"run",*options,"--",*raw_args];shown=ok(call(env,cmd))
    if shown==raw: return dict(raw_bytes=len(raw),shown_bytes=len(shown),reduced=False,exact=True,raw_proxy=cost(raw)+argv_cost(raw_args) if cost(raw) is not None else None,compact_proxy=cost(raw)+argv_cost(cmd) if cost(raw) is not None else None)
    handle=re.search(rb"recall ([a-f0-9]{32}) --full",shown)[1].decode()
    assert handle==hashlib.sha256(raw).hexdigest()[:32]
    assert ok(call(env,[exe,"recall",handle,"--full"]))==raw
    recall_args=[exe,"recall",handle,"--find",needle.decode().strip()]
    back=ok(call(env,recall_args));assert needle.strip() in back,(needle,back[:200])
    return dict(raw_bytes=len(raw),shown_bytes=len(shown),recall_bytes=len(back),reduced=True,exact=True,raw_proxy=cost(raw)+argv_cost(raw_args) if cost(raw) is not None else None,compact_proxy=cost(shown)+argv_cost(cmd)+cost(back)+argv_cost(recall_args) if cost(raw) is not None else None)
rows=[];results=[]
for line in git("log","-n","300","--format=%H%x09%ad%x09%s","--date=short",pin).decode().splitlines():
    cid,day,sub=line.split("\t",2);rows.append(dict(commit_id=cid[:7],commit_date=day,commit_subject=sub))
files=[name for name in git("ls-tree","-r","--name-only",pin,"src").decode().splitlines() if name.endswith(".mjs")]
assert len(files)>=24 and len(rows)==144 and len({r["commit_id"] for r in rows})==144,(len(files),len(rows))
for rep in range(repeats):
    with tempfile.TemporaryDirectory(prefix="lc-lodestar-") as temp:
        root=Path(temp);env={**os.environ,"LODECUT_STATE_DIR":str(root/"state")}
        for key in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(key,None)
        for name in files[:24]:
            path=root/"public-lodestar-source"/name;path.parent.mkdir(parents=True,exist_ok=True);path.write_bytes(git("show",pin+":"+name))
        for n,count,pattern in ((3,20,"return"),(12,100,"throw|catch"),(24,144,"return|throw|catch")):
            targets=[str(root/"public-lodestar-source"/p) for p in files[:n]]
            search=["rg","--no-heading","--color","never","--sort","path","-n",pattern,*targets]
            raw=ok(call(env,search));needle=raw.splitlines()[-1].split(b":",3)[-1].strip()
            # Use the full selected line for a later exact-recovery target.
            needle=raw.splitlines()[-1]
            s=paired(env,search,["--search"],needle)
            history=root/f"history-{count}.ndjson";history.write_bytes(b"".join((json.dumps(row,separators=(",",":"),ensure_ascii=False)+"\n").encode() for row in rows[:count]))
            read=[sys.executable,"-c","import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())",str(history)]
            original=ok(call(env,read));assert ok(call(env,[exe,"run","--",*read]))==original
            tail=original.splitlines()[-1];h=paired(env,read,["--pages"],tail)
            results.append(dict(repeat=rep+1,source_files=n,history_rows=count,search=s,history=h,machine_raw=True))
        # Failed actual git producer, not a simulated error.
        bad=["git","-C",str(repo),"show",pin+":this-file-does-not-exist-lodecut-check"]
        a=call(env,bad);b=call(env,[exe,"run","--",*bad])
        assert a.returncode!=0 and (a.returncode,a.stdout,a.stderr)==(b.returncode,b.stdout,b.stderr)
        results[-1]["failed_git_raw"]=True
print(json.dumps({"pin":pin,"binary_sha256":hashlib.sha256(Path(exe).read_bytes()).hexdigest(),"repeats":repeats,"results":results},indent=2))

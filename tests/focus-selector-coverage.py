"""Real pinned ripgrep text history, independent per-selector counts and exact recall.
Usage: python tests/focus-selector-coverage.py EXECUTABLE RIPGREP_CHECKOUT
No model calls. Uses a disposable local state directory.
"""
from pathlib import Path
import hashlib,json,os,re,subprocess,sys,tempfile

exe,repo=map(lambda p:str(Path(p).resolve()),sys.argv[1:3])
pin="af60c2de9d85e7f3d81c78601669468cf02dabab"
def run(args,env=None):
    return subprocess.run(args,capture_output=True,env=env,timeout=30)
def ok(result):
    assert result.returncode==0,result.stderr[:200]
    return result.stdout
assert ok(run(["git","-C",repo,"rev-parse","HEAD"])).decode().strip()==pin
cmd=["git","-C",repo,"log","-n130","--format=%h %ad %s","--abbrev=12","--date=short",pin]
raw=ok(run(cmd))
rows=raw.splitlines()
assert len(rows)==130
args=["--find","bb8172fe9baa","--find","style: apply rustfmt","--find","9da0995df4cd","--grep","bb8172fe9baa|74959a14cbcc"]
preds=[lambda l:b"bb8172fe9baa" in l,lambda l:b"style: apply rustfmt" in l,lambda l:b"9da0995df4cd" in l,lambda l:re.search(rb"bb8172fe9baa|74959a14cbcc",l)!=None]
counts=[sum(pred(l) for l in rows) for pred in preds]
expected=[(i+1,l) for i,l in enumerate(rows) if any(pred(l) for pred in preds)]
assert counts==[1,1,0,2] and len(expected)==2
with tempfile.TemporaryDirectory(prefix="lodecut-focus-coverage-") as temp:
    env={**os.environ,"LODECUT_STATE_DIR":temp}
    for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
    focused=ok(run([exe,"run","--focus",*args,"--",*cmd],env))
    assert b"[Matches per selector (request order, overlaps counted): 1=1 2=1 3=0 4=2]" in focused,focused[:400]
    for i,l in expected: assert str(i).encode()+b": "+l+b"\n" in focused
    assert b"2 matching lines of 130" in focused
    digest=hashlib.sha256(raw).hexdigest()[:32]
    assert digest.encode() in focused
    # These selectors were not part of the initial command. Fetch exactly once.
    late=[rows[i].split(b" ",1)[0] for i in (96,117)]
    assert all(x not in focused for x in late)
    later=ok(run([exe,"recall",digest,"--grep",b"|".join(late).decode()],env))
    assert later.splitlines()==[r for r in rows if any(x in r for x in late)]
    assert ok(run([exe,"recall",digest,"--full"],env))==raw
    assert ok(run([exe,"run","--raw","--",*cmd],env))==raw
    # Controlled failure wraps the real producer and preserves its exact stdout
    # even when an explicit focus request would have omitted irrelevant rows.
    child=[sys.executable,"-c","import subprocess,sys; p=subprocess.run(sys.argv[1:],capture_output=True);sys.stdout.buffer.write(p.stdout);sys.stderr.buffer.write(b'failure\\n');sys.exit(7)",*cmd]
    bad=run([exe,"run","--focus",*args,"--",*child],env)
    assert bad.returncode==7 and bad.stdout==raw and bad.stderr==b"failure\n"
    invalid=run([exe,"run","--focus","--grep","[","--",*cmd],env)
    assert invalid.returncode==2 and not invalid.stdout
    print(json.dumps({"pin":pin,"counts":counts,"selected":len(expected),"initial_raw_bytes":len(raw),"initial_focus_bytes":len(focused),"later_exact_bytes":len(later),"full_exact":True,"raw_exact":True,"failure_exit":bad.returncode,"invalid_regex_exit":invalid.returncode,"binary_sha256":hashlib.sha256(Path(exe).read_bytes()).hexdigest()}))

"""Independent native-model holdout: public Lodestar v3.1.2 data, exact withheld
record and absent-fact control. Prepare only; submits no model calls.
python tests/prepare-native-holdout.py BINARY LODESTAR_REPO FIXTURE REPORT_DIR
"""
import json,os,re,subprocess,sys
from pathlib import Path
exe,repo,root,out=map(lambda x:Path(x).resolve(),sys.argv[1:5])
root.mkdir(parents=True,exist_ok=True)
if any(root.iterdir()):raise SystemExit("Holdout directory must be empty")
pin="343a1e2e5624a771f73afaf2a089826aa3e5c903"
def git(*args):return subprocess.check_output(["git","-C",str(repo),*args])
assert git("rev-parse","v3.1.2^{commit}").decode().strip()==pin
files=[n for n in git("ls-tree","-r","--name-only",pin,"src").decode().splitlines() if n.endswith(".mjs")][:12]
targets=[]
for n in files:
    p=root/"public-source"/n;p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(git("show",pin+":"+n));targets.append(str(p))
search=["rg","--no-heading","--color","never","--sort","path","-n","throw|catch",*targets]
raw=subprocess.check_output(search)
hit=[x for x in raw.decode().splitlines() if 'Unsupported bootstrap metadata' in x];assert len(hit)==1
# Windows drive colons may precede the true path/line separator.
match=re.search(r":(\d+):",hit[0]);assert match
name=Path(hit[0][:match.start()]).name
history=[]
for entry in git("log","-n","100","--format=%H%x09%ad%x09%s","--date=short",pin).decode().splitlines():
    cid,day,subject=entry.split("\t",2);history.append(dict(commit_id=cid[:7],commit_date=day,commit_subject=subject))
assert len(history)==100 and len({x["commit_id"] for x in history})==100
h=root/"history.ndjson";h.write_bytes(b"".join((json.dumps(r,separators=(",",":"),ensure_ascii=False)+"\n").encode() for r in history))
read=[sys.executable,"-c","import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())",str(h)]
later=history[95];assert not any(x["commit_id"]=="0000000" for x in history)
oracle={"initial":{"error_file":name,"error_line":int(match[1]),"first_id":history[0]["commit_id"],"first_subject":history[0]["commit_subject"]},"holdout-follow":{"later_subject":later["commit_subject"],"later_date":later["commit_date"],"absent_subject":None}}
(out/"holdout-oracle.json").write_text(json.dumps(oracle,ensure_ascii=False),encoding="utf8")
for trial,compact in (("F1",False),("F2",True),("G1",True),("G2",False)):
    env={**os.environ,"LODECUT_STATE_DIR":str(root/"state"/trial)}
    for key in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(key,None)
    def invoke(args):return subprocess.run(args,env=env,capture_output=True,timeout=45)
    def good(args):
        r=invoke(args);assert r.returncode==0,(args,r.stderr[:150]);return r.stdout
    first=good([str(exe),"run","--search","--",*search] if compact else search)
    hist=good([str(exe),"run","--pages","--",*read] if compact else read)
    supplement=[]
    if compact:
        assert later["commit_id"].encode() not in hist
        for data,orig in ((first,raw),(hist,h.read_bytes())):
            key=re.search(rb"recall ([a-f0-9]{32}) --full",data)[1].decode()
            assert good([str(exe),"recall",key,"--full"])==orig
        handle=re.search(rb"recall ([a-f0-9]{32}) --full",hist)[1].decode()
        for cid in (later["commit_id"],"0000000"):
            argv=[str(exe),"recall",handle,"--grep",cid];r=invoke(argv)
            if cid==later["commit_id"]:assert later["commit_subject"].encode() in r.stdout and r.returncode==0
            else:assert b'"commit_id":"0000000"' not in r.stdout
            supplement.append("Command: recall "+handle+" --grep "+cid+"\nExit: "+str(r.returncode)+"\n"+r.stdout.decode("utf8")+r.stderr.decode("utf8"))
    prompt="Read these actual public Lodestar software repository results; do not call tools or access anything else. Return only one JSON object with error_file (basename), error_line (line number) for the exact message Unsupported bootstrap metadata, first_id and first_subject (first history row). Use null if unavailable.\n=== source search ===\n"+first.decode()+"\n=== history ===\n"+hist.decode()
    follow=f"Continue using the exact evidence: what are later_subject and later_date for commit {later['commit_id']} (history row 96), and absent_subject for commit 0000000? If the commit does not occur in this history, return JSON null. Never invent. No tools or outside sources. Return only a JSON object with those 3 keys. Supplemental exact evidence:\n"+("\n".join(supplement) if supplement else "No additional evidence; use the prior tool results.")
    (out/f"{trial}-evidence.json").write_text(json.dumps({"trial":trial,"prompts":[["initial",prompt],["holdout-follow",follow]]},ensure_ascii=False),encoding="utf8")
    print(trial,"compact" if compact else "raw",len(first),len(hist),sum(len(x.encode()) for x in supplement))

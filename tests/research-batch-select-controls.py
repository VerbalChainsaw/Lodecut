"""Qualify mixed typed operations against real Go test events and failure paths.

The test input is actual public-repo go test -json stdout, not invented event
records. Additional synthetic controls target atomicity and output bounds.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

p=argparse.ArgumentParser()
p.add_argument("--exe",required=True,type=Path)
p.add_argument("--events",required=True,type=Path)
p.add_argument("--generate",action="store_true")
p.add_argument("--report",required=True,type=Path)
a=p.parse_args()
if a.generate:
    r=subprocess.run(["go","test","./src","-run","^TestCompactPages","-count=1","-json"],capture_output=True,timeout=120)
    assert r.returncode==0,r.stderr[-2000:]
    a.events.write_bytes(r.stdout)
raw=a.events.read_bytes()
events=[json.loads(line) for line in raw.splitlines()]
assert any(e.get("Action")=="pass" and e.get("Test") for e in events)
assert not any(e.get("Action")=="fail" for e in events)
result={"event_rows":len(events),"sha256":hashlib.sha256(raw).hexdigest(),"host":sys.platform,"controls":[]}

with tempfile.TemporaryDirectory(prefix="lodecut-batch-controls-") as tmp:
    root=Path(tmp)
    exe=root/("lodecut.exe" if os.name=="nt" else "lodecut")
    shutil.copy2(a.exe.resolve(),exe)
    env=os.environ|{"LODECUT_STATE_DIR":str(root/"state"),"PATH":str(root)+os.pathsep+os.environ["PATH"]}
    for var in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE"):env.pop(var,None)
    (root/"produce.py").write_text("import pathlib,sys\nwith open(sys.argv[2],'ab') as f:f.write(b'x')\nsys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())\n",encoding="utf8")
    def run(*args):
        return subprocess.run([str(exe),*args],cwd=root,env=env,capture_output=True,timeout=60)
    def js(value):return json.dumps(value,separators=(",",":"),ensure_ascii=False)
    def capture(name,data):
        (root/name).write_bytes(data)
        h=hashlib.sha256(data).hexdigest()[:32]
        r=run("run","--catalog","--",sys.executable,"-B","produce.py",name,name+".witness")
        assert r.returncode==0 and h.encode() in r.stdout,(r.returncode,r.stdout[:100])
        assert (root/(name+".witness")).read_bytes()==b"x"
        return h
    h=capture("events.ndjson",raw)
    actions=["run","pass","not-an-action"]
    fields=["Package","Test","Elapsed","Output"]
    groups=[]
    for action in actions:
        rows=[]
        for i,event in enumerate(events,1):
            if event.get("Action")==action:
                missing=[j for j,f in enumerate(fields,1) if f not in event]
                rows.append([i,[event.get(f) for f in fields]]+([missing] if missing else []))
        groups.append(rows)
    ops=[["count",[["Action","pass"]]],["select","Action",actions,fields],["group",[],"Action"]]
    r=run("recall",h,"--lookup",js(ops))
    assert r.returncode==0,r.stderr[:300]
    ans=json.loads(r.stdout)
    assert ans[0]=={"hits":len(groups[1])}
    assert ans[1]=={"fields":fields,"matches_by_selector":groups}
    expected={}
    for e in events:expected[e["Action"]]=expected.get(e["Action"],0)+1
    assert ans[2]=={"groups":[list(x) for x in expected.items()],"hits":len(events)}
    assert run("recall",h,"--full").stdout==raw
    result["go_events"]={"selected":sum(map(len,groups)),"pass_rows":len(groups[1]),"output_bytes":len(r.stdout),"raw_bytes":len(raw),"exact":True}
    # Later unknown column must abort a mixed batch, not emit partial answers.
    r=run("recall",h,"--lookup",js([ops[0],["select","Action",["pass"],["missing-field"]]]))
    assert r.returncode!=0 and r.stdout==b""
    result["controls"].append("mixed count/select/group actual Go events and atomic invalid later operation")
    # A bounded result stays atomic even if the same valid large result is
    # requested multiple times. This stresses the combined 8 MiB ceiling.
    large=b"".join((js({"id":"picked","payload":"a"*40000,"ordinal":i})+"\n").encode() for i in range(35))
    lh=capture("large.ndjson",large)
    op=["select","id",["picked"],["payload"]]
    r=run("recall",lh,"--lookup",js([op]*7))
    assert r.returncode!=0 and r.stdout==b"" and b"bound" in r.stderr,(r.returncode,len(r.stdout),r.stderr[:300])
    assert run("recall",lh,"--full").stdout==large
    result["controls"].append("combined result bound, no partial output, original exact after rejection")
    # A duplicate key is an invalid original for typed selection. One-shot
    # query shows the exact original and the existing explicit fallback notice.
    bad=b'{"id":"picked","id":"other","payload":"'+b"x"*600+b'"}\n'
    bad*=5
    (root/"bad.ndjson").write_bytes(bad)
    r=run("run","--query",js([op]),"--",sys.executable,"-B","produce.py","bad.ndjson","bad.witness")
    assert r.returncode==0 and r.stdout==bad and b"query not applied" in r.stderr
    assert (root/"bad.witness").read_bytes()==b"x"
    result["controls"].append("duplicate original key raw with explicit warning; producer once")
a.report.write_text(json.dumps(result,indent=2)+"\n",encoding="utf8")
print(json.dumps(result))

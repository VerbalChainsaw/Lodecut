"""Held-out native Go test event stream, independent exact oracle, Windows/Linux."""
import argparse,hashlib,json,os,pathlib,shutil,subprocess,sys,tempfile
p=argparse.ArgumentParser();p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--events",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);a=p.parse_args()
raw=a.events.read_bytes();rows=[json.loads(l) for l in raw.splitlines()];hid=hashlib.sha256(raw).hexdigest()[:32]
with tempfile.TemporaryDirectory(prefix="lc-go-events-") as d:
 root=pathlib.Path(d);source=root/"events.ndjson";source.write_bytes(raw)
 exe=root/("lodecut.exe" if os.name=="nt" else "lodecut");shutil.copy2(a.exe,exe);exe.chmod(0o700)
 env={**os.environ,"LODECUT_STATE_DIR":str(root/"state"),"PATH":str(root)+os.pathsep+os.environ["PATH"]}
 for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
 def run(cmd):return subprocess.run(cmd,env=env,cwd=root,capture_output=True,timeout=30)
 def ok(cmd):
  r=run(cmd);assert r.returncode==0,(r.returncode,r.stderr[:240]);return r.stdout
 view=ok([str(exe),"run","--catalog","--",sys.executable,"-B","-c","import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())",source.name])
 assert hid.encode() in view
 # Derive late target from actual recorded test output, not a planted row.
 seed=next(r for r in rows if r.get("Action")=="run" and r.get("Test","").endswith("/short"))
 ops=[["related",[["Test",seed["Test"]],["Action","run"]],"Test",["Action","Test","Elapsed","Output"]],["count",[["Action","fail"]]]]
 cmd=[str(exe),"recall",hid,"--lookup",json.dumps(ops,separators=(",",":"))]
 out=ok(cmd)
 matches=[{"ordinal":i,"values":{k:r[k] for k in ("Action","Test","Elapsed","Output") if k in r}} for i,r in enumerate(rows,1) if r.get("Test")==seed["Test"]]
 expected=[{"hits":len(matches),"seed_hits":1,"rows":matches},{"hits":sum(r.get("Action")=="fail" for r in rows)}]
 assert json.loads(out)==expected
 stock=pathlib.Path(__file__).with_name("research-stock-related.py").resolve()
 assert json.loads(ok([sys.executable,"-B",str(stock),"query",source.name,cmd[-1]]))==expected
 # Producer's original disappears; the snapshot remains exact.
 source.unlink();assert ok(cmd)==out and ok([str(exe),"recall",hid,"--full"])==raw
 # Actual package-level pass doesn't have a Test key: relation cannot invent it.
 bad=run([str(exe),"recall",hid,"--lookup",json.dumps([["related",[["Action","pass"]],"Test",["Action","Test"]]])])
 assert bad.returncode!=0 and not bad.stdout and b"missing or non-string" in bad.stderr
 report={"corpus_sha256":hashlib.sha256(raw).hexdigest(),"records":len(rows),"raw_bytes":len(raw),"catalog_bytes":len(view),"lookup_bytes":len(out),"seed":seed["Test"],"related_rows":len(matches),"fail_count":expected[1]["hits"],"exact":True,"exact_after_source_deleted":True,"real_missing_join_rejected":True,"binary_sha256":hashlib.sha256(a.exe.read_bytes()).hexdigest()}
 a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf8");print(json.dumps(report))

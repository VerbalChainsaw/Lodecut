"""Typed batched lookup on exact retained real structured evidence."""
import argparse,hashlib,json,os,pathlib,shlex,subprocess,sys,tempfile
p=argparse.ArgumentParser();p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--corpus",type=pathlib.Path,required=True);p.add_argument("--fixtures",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);p.add_argument("--targeted",type=pathlib.Path);a=p.parse_args()
exe=str(a.exe.resolve());raw=a.corpus.read_bytes();assert hashlib.sha256(raw).hexdigest()=="c999ae832078f7d4b9698672a69df2059d67a06627118f922b92e9803036d1a9"
rows=[json.loads(l) for l in raw.splitlines()]
try:
 import tiktoken
 enc=tiktoken.get_encoding("o200k_base")
except (ImportError,OSError):enc=None
def size(b):return len(enc.encode(b.decode(),disallowed_special=())) if enc else len(b)
def cost(cmd,b):return size((subprocess.list2cmdline(cmd) if os.name=="nt" else shlex.join(cmd)).encode())+size(b)
def run(cmd,env,cwd):return subprocess.run(cmd,env=env,cwd=cwd,capture_output=True,timeout=30)
def ok(cmd,env,cwd):
 r=run(cmd,env,cwd);assert r.returncode==0,(r.returncode,r.stderr[:300]);return r.stdout
def oracle(data,ops):
 out=[]
 for op in ops:
  kind,where=op[:2];matched=[(i+1,r) for i,r in enumerate(data) if all(isinstance(r.get(k),str) and r[k]==v for k,v in where)]
  result={"hits":len(matched)}
  if kind=="get":result["rows"]=[{"ordinal":i,"values":{k:r[k] for k in op[2] if k in r}} for i,r in matched]
  out.append(result)
 return out
report={"binary_sha256":hashlib.sha256(a.exe.read_bytes()).hexdigest(),"unit":"o200k_base proxy tokens including argv" if enc else "bytes including argv","cases":[]}
with tempfile.TemporaryDirectory(prefix="lc-lookup-") as d:
 root=pathlib.Path(d);source=root/"captured.ndjson";source.write_bytes(raw);env={**os.environ,"LODECUT_STATE_DIR":str(root/"state")}
 for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
 producer=[sys.executable,"-B","-c","import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())",source.name]
 cmd=[exe,"run","--pages-preview","--",*producer]
 shown=ok(cmd,env,root);h=hashlib.sha256(raw).hexdigest()[:32];assert h.encode() in shown
 for file in sorted(a.fixtures.glob("case-*.json")):
  f=json.loads(file.read_text(encoding="utf8"));q=f["query"]
  ops=[["get",[["commit",r["commit"]],["path",r["path"]]],["added","deleted"]] for r in q["records"]]+[["count",[["commit",q["count_commit"]]]],["count",[["commit",q["absent_commit"]]]]]
  text=json.dumps(ops,ensure_ascii=False,separators=(",",":"));expected=oracle(rows,ops)
  # Compare the direct source answer independently; model not needed for facts.
  derived={"records":[v["rows"][0]["values"] for v in expected[:3]],"count":expected[3]["hits"],"absent_count":expected[4]["hits"]}
  assert derived==f["oracle"] and all(v["hits"]==1 for v in expected[:3])
  get=[exe,"recall",h,"--lookup",text];observed=ok(get,env,root);assert json.loads(observed)==expected
  stock=[sys.executable,"-B",str(pathlib.Path(__file__).with_name("research-stock-lookup.py")),source.name,text]
  stock_result=ok(stock,env,root);assert json.loads(stock_result)==expected
  changed=[dict(r) for r in rows];target=expected[0]["rows"][0]["ordinal"]-1;changed[target]["added"]=123456789
  source.write_bytes(b"".join((json.dumps(v,separators=(",",":"))+"\n").encode() for v in changed))
  assert oracle(changed,ops)!=expected and ok(get,env,root)==observed and ok([exe,"recall",h,"--full"],env,root)==raw
  source.write_bytes(raw)
  report["cases"].append({"fixture":file.stem,"facts":8,"exact":True,"lookup_cost":cost(get,observed),"lookup_payload":size(observed),"stock_direct_cost":cost(stock,stock_result),"stock_direct_payload":size(stock_result),"no_model_for_facts":True,"after_source_change":True})
  if a.targeted:
   a.targeted.mkdir(parents=True,exist_ok=True)
   (a.targeted/file.name).write_text(json.dumps({"query":q,"oracle":f["oracle"],"targeted":observed.decode()},ensure_ascii=False),encoding="utf8")
 # Independent edge: repeated string, absent, missing and null projections.
 synth=[{"id":"a","value":None},{"id":"a"},{"id":"b","value":"-"},{"id":"é","value":9007199254740993}]*200
 b=json.dumps(synth,ensure_ascii=True,separators=(",",":")).encode();source.write_bytes(b)
 v=ok(cmd,env,root);sid=hashlib.sha256(b).hexdigest()[:32];assert sid.encode() in v
 ops=[["get",[["id","a"]],["value"]],["get",[["id","é"]],["value"]],["count",[["id","absent"]]]]
 assert json.loads(ok([exe,"recall",sid,"--lookup",json.dumps(ops)],env,root))==oracle(synth,ops)
 for bad in ('[["get",[["unknown","a"]],["value"]]]','[["get",[["id","a"],["id","b"]],["value"]]]','[["count",[]]]','[["count",[["id",null]]]]','[["get",[["id","a"]],["value","value"]]]'):
  assert run([exe,"recall",sid,"--lookup",bad],env,root).returncode!=0
 report["edge"]="passed duplicate matches, omitted/null, escaped Unicode, huge integer, absent, invalid selectors"
a.report.parent.mkdir(parents=True,exist_ok=True);a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf8");print(json.dumps(report))

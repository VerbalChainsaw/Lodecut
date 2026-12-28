"""Phases 7–9: one execution, minimal manifest, same-snapshot semijoin and strongest stock."""
import argparse,collections,hashlib,json,os,pathlib,re,shlex,shutil,subprocess,sys,tempfile
p=argparse.ArgumentParser();p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--corpus",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);p.add_argument("--model-fixtures",type=pathlib.Path);a=p.parse_args()
raw=a.corpus.read_bytes()
assert hashlib.sha256(raw).hexdigest()=="c999ae832078f7d4b9698672a69df2059d67a06627118f922b92e9803036d1a9"
data=[json.loads(l) for l in raw.splitlines()];hid=hashlib.sha256(raw).hexdigest()[:32]
try:
 import tiktoken
 enc=tiktoken.get_encoding("o200k_base")
except (ImportError,OSError):enc=None
def units(b):return len(enc.encode(b.decode(),disallowed_special=())) if enc else len(b)
def cost(cmd,out):return units((subprocess.list2cmdline(cmd) if os.name=="nt" else shlex.join(cmd)).encode())+units(out)
def run(cmd,env,cwd):return subprocess.run(cmd,env=env,cwd=cwd,capture_output=True,timeout=40)
def ok(cmd,env,cwd):
 r=run(cmd,env,cwd)
 assert r.returncode==0,(r.returncode,r.stderr[:250],cmd[:4]);return r.stdout
def oracle(path):
 seed=[r for r in data if r["path"]==path];keys={r["commit"] for r in seed}
 rows=[{"ordinal":i,"values":{k:r[k] for k in ("commit","path","added","deleted")}} for i,r in enumerate(data,1) if r["commit"] in keys]
 return [{"hits":len(rows),"rows":rows,"seed_hits":len(seed)},{"hits":0}]
report={"unit":"o200k_base proxy tokens incl argv" if enc else "UTF-8 bytes incl argv","sha256":hashlib.sha256(a.exe.read_bytes()).hexdigest(),"corpus_records":len(data),"cases":[],"guards":[]}
with tempfile.TemporaryDirectory(prefix="lc-catalog-") as d:
 root=pathlib.Path(d);state=root/"state"
 # Use a verified short binary alias for both views and recovery.
 binary=root/("lodecut.exe" if os.name=="nt" else "lodecut");shutil.copy2(a.exe,binary);binary.chmod(0o700)
 os.environ["PATH"]=str(root)+os.pathsep+os.environ["PATH"]
 assert pathlib.Path(shutil.which("lodecut")).samefile(binary)
 env={**os.environ,"LODECUT_STATE_DIR":str(state)}
 for key in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(key,None)
 src=root/"source.ndjson";src.write_bytes(raw);producer=root/"produce.py"
 producer.write_text("import pathlib,sys\np=pathlib.Path(sys.argv[1]);p.write_bytes(p.read_bytes()+b'x' if p.exists() else b'x');sys.stdout.buffer.write(pathlib.Path('source.ndjson').read_bytes())\n",encoding="utf8")
 # Source capture is actual process, no double-run. Separate witnesses per arm.
 cmd=["lodecut","run","--catalog","--",sys.executable,"-B","produce.py","catalog.once"]
 cat=ok(cmd,env,root);assert (root/"catalog.once").read_bytes()==b"x" and hid.encode() in cat and b"696 records" in cat
 assert b"No rows sampled" in cat and data[0]["commit"].encode() not in cat
 assert ok(["lodecut","recall",hid,"--full"],env,root)==raw
 pagecmd=["lodecut","run","--pages-preview","--",sys.executable,"-B","produce.py","page.once"]
 page=ok(pagecmd,env,root);assert (root/"page.once").read_bytes()==b"x" and hid.encode() in page
 stockpath=pathlib.Path(__file__).with_name("research-stock-related.py").resolve()
 shutil.copyfile(stockpath,root/"stock.py")
 stockcmd=[sys.executable,"-B","stock.py","capture","captured.ndjson",sys.executable,"-B","produce.py","stock.once"]
 stockmanifest=ok(stockcmd,env,root);assert (root/"stock.once").read_bytes()==b"x" and (root/"captured.ndjson").read_bytes()==raw
 report["capture"]={"catalog":cost(cmd,cat),"pages_preview":cost(pagecmd,page),"raw_stdout":units(raw),"stock_capture_manifest":cost(stockcmd,stockmanifest),"catalog_payload":units(cat),"pages_payload":units(page),"stock_payload":units(stockmanifest),"producer_once_per_arm":True}
 # Unknown at initial capture; select paths independently after capture. Distinct
 # hit sizes including the exact no-match case, avoid pathological repeated tasks.
 freqs=collections.Counter(r["path"] for r in data)
 eligible=[k for k,c in freqs.items() if c==1 and 2<=len(oracle(k)[0]["rows"])<=15]
 paths=[eligible[-1],next(k for k,c in freqs.items() if c==2 and 3<=len(oracle(k)[0]["rows"])<=25),"absent/never-existed.go"]
 # Alter original source after capture to prove both strategies handle late queries.
 src.write_bytes(b'{"path":"changed after capture"}\n')
 for i,path in enumerate(paths):
  ops=[["related",[["path",path]],"commit",["commit","path","added","deleted"]],["count",[["path","absent/definitely-not-present.go"]]]]
  arg=json.dumps(ops,separators=(",",":"));expected=oracle(path)
  query=["lodecut","recall",hid,"--lookup",arg];result=ok(query,env,root);assert json.loads(result)==expected
  stockquery=[sys.executable,"-B","stock.py","query","captured.ndjson",arg];stock=ok(stockquery,env,root);assert json.loads(stock)==expected
  # Actual legacy two-round lookup: get seed commits, then get each group in one batch
  q1=["lodecut","recall",hid,"--lookup",json.dumps([["get",[["path",path]],["commit"]]],separators=(",",":"))]
  seed=ok(q1,env,root);keys=list(dict.fromkeys(r["values"]["commit"] for r in json.loads(seed)[0]["rows"]))
  legacy_ops=[["get",[["commit",k]],["commit","path","added","deleted"]] for k in keys]+[ops[1]]
  q2=["lodecut","recall",hid,"--lookup",json.dumps(legacy_ops,separators=(",",":"))];prior=ok(q2,env,root)
  combined={r["ordinal"]:r for group in json.loads(prior)[:-1] for r in group["rows"]}
  assert [r for _,r in sorted(combined.items())]==expected[0]["rows"] and json.loads(prior)[-1]==expected[1]
  report["cases"].append({"path":path,"seed_hits":expected[0]["seed_hits"],"related_hits":expected[0]["hits"],"exact":True,"catalog_lookup":cost(cmd,cat)+cost(query,result),"page_lookup":cost(pagecmd,page)+cost(query,result),"page_legacy_two_round":cost(pagecmd,page)+cost(q1,seed)+cost(q2,prior),"stock_capture_lookup":cost(stockcmd,stockmanifest)+cost(stockquery,stock),"catalog_query_cost":cost(query,result),"legacy_query_cost":cost(q1,seed)+cost(q2,prior),"stock_query_cost":cost(stockquery,stock),"catalog_query_rounds":1,"legacy_query_rounds":2,"stock_query_rounds":1})
  if a.model_fixtures:
   a.model_fixtures.mkdir(parents=True,exist_ok=True)
   (a.model_fixtures/f"case-{i}.json").write_text(json.dumps({"path":path,"catalog":cat.decode(),"stock_manifest":stockmanifest.decode(),"expected_ops":ops,"oracle":expected},ensure_ascii=False),encoding="utf8")
 assert ok(["lodecut","recall",hid,"--full"],env,root)==raw
 # Failure and raw safety. Capture only if successful and exact.
 failed=run(["lodecut","run","--catalog","--",sys.executable,"-B","-c","import pathlib,sys;sys.stdout.buffer.write(pathlib.Path('captured.ndjson').read_bytes());sys.stderr.write('fixture-failure');sys.exit(7)"],env,root)
 assert failed.returncode==7 and failed.stdout==raw and failed.stderr==b"fixture-failure";report["guards"].append("failed producer preserves exit 7 + both streams")
 for name,body in [("invalid",raw[:-50]),("binary",raw+b"\0"),("duplicate",b'{"path":"x","path":"y"}\n'*60),("secret",b'{"api_key":"synthetic-example","msg":"secret"}\n'*60),("small",b'{"a":"b"}\n')]:
  src.write_bytes(body)
  actual=ok(["lodecut","run","--catalog","--",sys.executable,"-B","produce.py",name+".once"],env,root)
  assert actual==body and (root/(name+".once")).read_bytes()==b"x",name
  report["guards"].append(name+" raw exact")
 src.write_bytes(raw)
 for name,e in [("disabled",{**env,"LODECUT_RECALL_DISABLE":"1"}),("storage_unavailable",{**env,"LODECUT_STATE_DIR":str(root/"catalog.once")})]:
  assert ok(["lodecut","run","--catalog","--",sys.executable,"-B","produce.py",name+".once"],e,root)==raw;report["guards"].append(name+" raw exact")
 # Missing/non-string seed must fail closed; no silently misleading join.
 badrows=[{"path":"seed","commit":None},{"path":"other","commit":"a"},{"path":"x","commit":"a"},{"path":"y","commit":"b"}]*100
 body=b"".join((json.dumps(r,separators=(",",":"))+"\n").encode() for r in badrows);src.write_bytes(body)
 fresh=ok(["lodecut","run","--catalog","--",sys.executable,"-B","produce.py","typed.once"],env,root);bid=hashlib.sha256(body).hexdigest()[:32];assert bid.encode() in fresh
 for op in ([["related",[["path","seed"]],"commit",["path"]]], [["related",[["path","seed"]],"nonexistent",["path"]]], [["related",[["path","seed"]],None,["path"]]], [["related",[["path","seed"]],"commit",["path","path"]]]):
  result=run(["lodecut","recall",bid,"--lookup",json.dumps(op,separators=(",",":"))],env,root)
  assert result.returncode!=0 and not result.stdout,op
 report["guards"].append("4 malformed or nonstring joins rejected without partial results")
 assert ok(["lodecut","recall",bid,"--full"],env,root)==body
a.report.parent.mkdir(parents=True,exist_ok=True);a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf8");print(json.dumps(report))

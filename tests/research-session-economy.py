"""Phase 10–12 native complete session receipts, no model or generated fake facts."""
import argparse,hashlib,json,os,pathlib,shlex,shutil,subprocess,sys,tempfile,collections,importlib.util
p=argparse.ArgumentParser();p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--repo",type=pathlib.Path);p.add_argument("--corpus",type=pathlib.Path,required=True);p.add_argument("--generate",action="store_true");p.add_argument("--report",type=pathlib.Path,required=True);p.add_argument("--model-fixtures",type=pathlib.Path);a=p.parse_args()
if a.generate:
 # New public history pinned before this feature; real numeric Git records.
 result=subprocess.check_output(["git","-C",str(a.repo),"-c","core.quotepath=false","log","-n","110","--no-merges","--format=%x1e%H%x1f%ad%x1f%s","--date=short","--numstat","8d5698fd83709e604f4fce4296bbfe6992dcb5bf"])
 records=[]
 for block in result.decode().split("\x1e"):
  if not block.strip():continue
  l=block.strip("\r\n").splitlines();commit,date,subject=l[0].split("\x1f",2)
  for row in l[1:]:
   if not row.strip():continue
   added,deleted,path=row.split("\t",2)
   # Keep real textual file-change inventory only for this integer workload.
   if not added.isdigit() or not deleted.isdigit():continue
   records.append({"commit":commit[:12],"date":date,"path":path,"added":int(added),"deleted":int(deleted)})
 a.corpus.write_bytes(b"".join((json.dumps(r,separators=(",",":"),ensure_ascii=False)+"\n").encode() for r in records))
raw=a.corpus.read_bytes();data=[json.loads(l) for l in raw.splitlines()]
try:
 import tiktoken
 enc=tiktoken.get_encoding("o200k_base")
except (ImportError,OSError):enc=None
def n(b):return len(enc.encode(b.decode(),disallowed_special=())) if enc else len(b)
def cost(cmd,b,stderr=b""):return n((subprocess.list2cmdline(cmd) if os.name=="nt" else shlex.join(cmd)).encode())+n(b)+n(stderr)
def js(x):return json.dumps(x,separators=(",",":"),ensure_ascii=False)
def oracle(rows,ops):
 # Separate implementation; check every scalar and group ordering against stock.
 ans=[]
 for kind,pred,*extra in ops:
  selected=[(i+1,r) for i,r in enumerate(rows) if all(r.get(k)==v and isinstance(r.get(k),str) for k,v in pred)]
  if kind=="related":
   field,fields=extra;vals={r[field] for _,r in selected};seed=len(selected);selected=[(i+1,r) for i,r in enumerate(rows) if r.get(field) in vals]
   ans.append({"hits":len(selected),"seed_hits":seed,"rows":[{"ordinal":i,"values":{k:r[k] for k in fields if k in r}} for i,r in selected]})
  elif kind=="sum":
   ans.append({"hits":len(selected),"sums":{f:sum(r[f] for _,r in selected) for f in extra[0]}})
  elif kind=="group":
   counts={}
   for _,r in selected:counts[r[extra[0]]]=counts.get(r[extra[0]],0)+1
   ans.append({"hits":len(selected),"groups":[[v,c] for v,c in counts.items()]})
  elif kind=="count":ans.append({"hits":len(selected)})
  elif kind=="get":ans.append({"hits":len(selected),"rows":[{"ordinal":i,"values":{k:r[k] for k in extra[0] if k in r}} for i,r in selected]})
 return ans
report={"unit":"o200k_base proxy incl command argv and stdout/stderr" if enc else "UTF-8 bytes incl argv and stdout/stderr","binary_sha256":hashlib.sha256(a.exe.read_bytes()).hexdigest(),"corpus_sha256":hashlib.sha256(raw).hexdigest(),"rows":len(data),"short":[],"long":[],"guards":[]}
with tempfile.TemporaryDirectory(prefix="lc-session-") as dd:
 root=pathlib.Path(dd);alias=root/("lodecut.exe" if os.name=="nt" else "lodecut");shutil.copy2(a.exe,alias);alias.chmod(0o700)
 os.environ["PATH"]=str(root)+os.pathsep+os.environ["PATH"];assert pathlib.Path(shutil.which("lodecut")).samefile(alias)
 env={**os.environ,"LODECUT_STATE_DIR":str(root/"state")}
 for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
 stock=root/"stock.py";shutil.copyfile(pathlib.Path(__file__).with_name("research-stock-session.py"),stock)
 (root/"producer.py").write_text("import pathlib,sys\np=pathlib.Path(sys.argv[2]);p.write_bytes(p.read_bytes()+b'x' if p.exists() else b'x');sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())\n",encoding="utf8")
 def run(cmd,e=env):return subprocess.run(cmd,cwd=root,env=e,capture_output=True,timeout=45)
 def ok(cmd,e=env):
  r=run(cmd,e);assert r.returncode==0,(r.returncode,r.stderr[:250],cmd[:5]);return r
 def producer(source,witness):return [sys.executable,"-B","producer.py",source,witness]
 def source(name,rows):
  b=b"".join((js(r)+"\n").encode() for r in rows);(root/name).write_bytes(b);return b,hashlib.sha256(b).hexdigest()[:32]
 def answer(r,h):
  assert h.encode() in r.stdout and b"[full output:" in r.stdout
  return json.loads(r.stdout.split(b"\n",1)[0])
 # Short session: known exact request. Small tasks stay direct (record forced overhead separately).
 shorts=[(4,[["sum",[],["added","deleted"]]]),(25,[["sum",[],["added","deleted"]]]),(80,[["group",[],"date"]]),(180,[["sum",[],["added","deleted"]],["group",[],"date"]])]
 for idx,(length,ops) in enumerate(shorts):
  rows=data[:length];name=f"s{idx}.ndjson";b,h=source(name,rows);spec=js(ops);expected=oracle(rows,ops)
  sc=[sys.executable,"-B","stock.py","once",f"stock{idx}.json",spec,*producer(name,f"s{idx}.stock")]
  sr=ok(sc);assert json.loads(sr.stdout)==expected and (root/f"s{idx}.stock").read_bytes()==b"x"
  cc=["lodecut","run","--query",spec,"--",*producer(name,f"s{idx}.query")]
  cr=ok(cc);assert (root/f"s{idx}.query").read_bytes()==b"x"
  applied=b"[full output:" in cr.stdout
  if applied:assert answer(cr,h)==expected and ok(["lodecut","recall",h,"--full"]).stdout==b
  else:assert cr.stdout==b and b"query not applied" in cr.stderr
  # Legacy policy: capture catalog then exact aggregate recall, if eligible.
  pc=["lodecut","run","--catalog","--",*producer(name,f"s{idx}.cat")];pr=ok(pc)
  prev=None
  if h.encode() in pr.stdout:
   gc=["lodecut","recall",h,"--lookup",spec];gr=ok(gc);assert json.loads(gr.stdout)==expected;prev=cost(pc,pr.stdout,pr.stderr)+cost(gc,gr.stdout,gr.stderr)
  # Adopt direct whenever raw fallback or cost loses to direct stock.
  querycost=cost(cc,cr.stdout,cr.stderr);stockcost=cost(sc,sr.stdout,sr.stderr)
  report["short"].append({"rows":length,"applied":applied,"stock":stockcost,"query":querycost,"legacy_catalog_recall":prev,"recommended":min(querycost,stockcost) if applied else stockcost,"direct_selected":not applied or stockcost<=querycost,"exact":True,"rounds":1,"raw":n(b)})
  if a.model_fixtures and idx in (2,3):
   a.model_fixtures.mkdir(parents=True,exist_ok=True)
   (a.model_fixtures/f"short-{idx}.json").write_text(js({"rows":length,"ops":ops,"oracle":expected,"source":name,"source_rows":rows}),encoding="utf8")
 # Long session: one capture, six sequential user requests, mixed exact aggregation
 # and early unknown relationships. Stock capture same guards only in Lodecut.
 name="long.ndjson";b,h=source(name,data)
 catcmd=["lodecut","run","--catalog","--",*producer(name,"long.cat")];cat=ok(catcmd);assert h.encode() in cat.stdout
 stcmd=[sys.executable,"-B","stock.py","capture","long-stock.ndjson",*producer(name,"long.stock")];st=ok(stcmd);assert (root/"long.cat").read_bytes()==(root/"long.stock").read_bytes()==b"x"
 legacycmd=["lodecut","run","--pages-preview","--",*producer(name,"long.legacy")];legacy=ok(legacycmd);assert h.encode() in legacy.stdout
 # Real late-selected dates, file paths, and commits after capture.
 dates=list(dict.fromkeys(r["date"] for r in data));paths=collections.Counter(r["path"] for r in data)
 unique=next(k for k,c in paths.items() if c==1)
 chosen=data[-1]["commit"]
 requests=[
  [["sum",[],["added","deleted"]],["group",[],"date"]],
  [["sum",[["date",dates[0]]],["added","deleted"]],["group",[["date",dates[0]]],"path"]],
  [["sum",[["commit",chosen]],["added","deleted"]],["count",[["commit","never-present"]]]],
  [["related",[["path",unique]],"commit",["path","added","deleted"]]],
  [["sum",[["date",dates[-1]]],["added","deleted"]],["group",[["date",dates[-1]]],"commit"]],
  [["sum",[["path","absent-file"]],["added","deleted"]],["group",[["path","absent-file"]],"date"]]
 ]
 # Original source changed; all arms still query captured snapshot.
 (root/name).write_bytes(b"changed")
 init={"candidate":cost(catcmd,cat.stdout,cat.stderr),"stock":cost(stcmd,st.stdout,st.stderr),"old":cost(catcmd,cat.stdout,cat.stderr)}
 report["long_initial"]=init
 # Raw-once context is an important favorable baseline: no later evidence re-read.
 rawcmd=["lodecut","run","--raw","--",*producer("long.ndjson","long.raw")]
 (root/"long.ndjson").write_bytes(raw)
 rr=ok(rawcmd);assert rr.stdout==raw and (root/"long.raw").read_bytes()==b"x"
 (root/"long.ndjson").write_bytes(b"changed")
 raw_once=cost(rawcmd,rr.stdout,rr.stderr)
 report["raw_once"]={"visible":raw_once,"cumulative_replay":raw_once*7,"evidence_calls":1,"model_requests_assumed":7,"accuracy":"not measured"}
 traffic={k:[v] for k,v in init.items()}
 # Legacy model would get all row projections and calculate sums/group counts; 
 # independently compute from exactly those returned rows rather than trust a model.
 for i,ops in enumerate(requests):
  spec=js(ops);expected=oracle(data,ops)
  cc=["lodecut","recall",h,"--lookup",spec];cr=ok(cc);assert json.loads(cr.stdout)==expected
  sc=[sys.executable,"-B","stock.py","query","long-stock.ndjson",spec];sr=ok(sc);assert json.loads(sr.stdout)==expected
  # Strong older Lodecut workflow already uses exact related/get/count; for aggregate compare
  # retained projected rows. For unfiltered aggregate use full raw (machine exact).
  old_cost=0;old_calls=0;old_exact=True
  # Best previous path: old get cannot accept an empty predicate; use full once for both.
  if any(x[0] in ("sum","group") and not x[1] for x in ops):
   fullcmd=["lodecut","recall",h,"--full"];fr=ok(fullcmd);assert fr.stdout==raw
   old_cost=cost(fullcmd,fr.stdout);old_calls=1
  else:
   oldops=[]
   for kind,pred,*extra in ops:
    if kind=="sum":oldops.append(["get",pred,extra[0]])
    elif kind=="group":oldops.append(["get",pred,[extra[0]]])
    else:oldops.append([kind,pred,*extra])
   oc=["lodecut","recall",h,"--lookup",js(oldops)];orr=ok(oc);old_cost=cost(oc,orr.stdout);old_calls=1
   # validate that each aggregate reconstructed from exact returned rows matches oracle.
   parsed=json.loads(orr.stdout)
   for op,res,want in zip(ops,parsed,expected):
    if op[0]=="sum":assert {"hits":res["hits"],"sums":{k:sum(r["values"][k] for r in res["rows"]) for k in op[2]}}==want
    elif op[0]=="group":
     counter=collections.Counter(r["values"][op[2]] for r in res["rows"]);assert {"hits":res["hits"],"groups":[[k,v] for k,v in counter.items()]}==want
    else:assert res==want
  row={"turn":i+1,"candidate":cost(cc,cr.stdout,cr.stderr),"stock":cost(sc,sr.stdout,sr.stderr),"old":old_cost,"exact":True,"candidate_calls":1,"stock_calls":1,"old_calls":old_calls}
  report["long"].append(row)
  for k in traffic:traffic[k].append(row[k])
  if a.model_fixtures:
   (a.model_fixtures/f"long-{i}.json").write_text(js({"ops":ops,"oracle":expected,"catalog":cat.stdout.decode(),"stock_manifest":st.stdout.decode(),"candidate_result":cr.stdout.decode(),"stock_result":sr.stdout.decode()}),encoding="utf8")
 assert ok(["lodecut","recall",h,"--full"]).stdout==raw
 # Session replay estimate: each subsequent request processes preceding visible turns.
 # This is not actual provider usage; fixed headers are reported separately.
 report["long_totals"]={k:{"visible":sum(v),"cumulative_replay":sum(sum(v[:i+1]) for i in range(len(v))),"calls":len(v)} for k,v in traffic.items()}
 # Protected and malformed semantics, exact signed/big arithmetic; zero absence;
 # matching wrong type must fail and never produce a partial aggregate.
 rows=[{"id":"a","v":9007199254740993},{"id":"a","v":-9007199254740991},{"id":"b","v":7},{"id":"c","v":0}]*60;b,h=source("edge.ndjson",rows)
 o=[["sum",[["id","a"]],["v"]],["sum",[["id","none"]],["v"]],["group",[],"id"]];cmd=["lodecut","run","--query",js(o),"--",*producer("edge.ndjson","edge.once")];r=ok(cmd);assert answer(r,h)==oracle(rows,o)
 report["guards"].append("integer arithmetic exact beyond 2^53, negative, zero/absent, stable groups")
 for malformed in ['[["sum",[],["v","v"]]]','[["count",[]]]','[["group",null,"id"]]','[["get",[],["id"]]]']:
  r=run(["lodecut","run","--query",malformed,"--",*producer("edge.ndjson","invalid.once")]);assert r.returncode==2 and not (root/"invalid.once").exists()
 report["guards"].append("four invalid plans rejected before producer executes")
 badrows=[{"id":"a","v":1},{"id":"a","v":None},{"id":"b","v":2},{"id":"c","v":3}]*60;b,bh=source("bad.ndjson",badrows)
 cap=ok(["lodecut","run","--catalog","--",*producer("bad.ndjson","bad.cat")]);assert bh.encode() in cap.stdout
 for ops in ([["sum",[],["v"]]], [["group",[],"v"]],[["sum",[],["unknown"]]]):
  r=run(["lodecut","recall",bh,"--lookup",js(ops)]);assert r.returncode!=0 and not r.stdout
 r=ok(["lodecut","run","--query",js([["sum",[],["v"]]]),"--",*producer("bad.ndjson","bad.query")]);assert r.stdout==b and b"query not applied" in r.stderr and (root/"bad.query").read_bytes()==b"x"
 report["guards"].append("untyped/unknown aggregation fails closed; explicit query raw with diagnostic")
 # Real producer failure should be unmodified, no fallback diagnostic.
 fail=run(["lodecut","run","--query",js(o),"--",sys.executable,"-B","-c","import sys,pathlib;sys.stdout.buffer.write(pathlib.Path('edge.ndjson').read_bytes());sys.stderr.write('failure');sys.exit(9)"])
 assert fail.returncode==9 and fail.stderr==b"failure" and fail.stdout==(root/"edge.ndjson").read_bytes()
 report["guards"].append("producer failure preserves stdout/stderr and exit 9")
 # Protected or unavailable retention should never imply that raw is a query answer.
 for tag,e in [("disabled",{**env,"LODECUT_RECALL_DISABLE":"1"}),("storefail",{**env,"LODECUT_STATE_DIR":str(root/"edge.once")})]:
  r=ok(["lodecut","run","--query",js(o),"--",*producer("edge.ndjson",tag+".once")],e)
  assert r.stdout==(root/"edge.ndjson").read_bytes() and b"query not applied" in r.stderr and (root/(tag+".once")).read_bytes()==b"x"
 report["guards"].append("disabled and unavailable storage preserve raw, explicit diagnostic")
 # Valid JSON whitespace in empty aggregate predicates and compact group tuples.
 r=ok(["lodecut","recall",h,"--lookup",'[["sum",[ ],["v"]],["group",[ ],"id"]]'])
 assert json.loads(r.stdout)==oracle([{"id":"a","v":9007199254740993},{"id":"a","v":-9007199254740991},{"id":"b","v":7},{"id":"c","v":0}]*60,[["sum",[],["v"]],["group",[],"id"]])
 report["guards"].append("whitespace accepted in explicit all-row predicate")
a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf8");print(js(report))

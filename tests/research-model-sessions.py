"""Actual local Qwen short/long planning sessions with real command execution."""
import argparse,hashlib,json,os,pathlib,shutil,socket,subprocess,time,urllib.request
import psutil
import tempfile
p=argparse.ArgumentParser();p.add_argument("--fixtures",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--corpus",type=pathlib.Path,required=True);p.add_argument("--direct-dsl",action="store_true");a=p.parse_args()
model="qwen2.5:3b";home=pathlib.Path.home()/".ollama"/"models"
manifest=home/"manifests"/"registry.ollama.ai"/"library"/"qwen2.5"/"3b"
m=json.loads(manifest.read_text());assert all((home/"blobs"/v["digest"].replace(":","-")).is_file() for v in m["layers"])
exe=shutil.which("ollama");assert exe
with socket.socket() as s:s.bind(("127.0.0.1",0));port=s.getsockname()[1]
env={**os.environ,"OLLAMA_HOST":f"127.0.0.1:{port}","OLLAMA_MODELS":str(home),"OLLAMA_NO_CLOUD":"1","CUDA_VISIBLE_DEVICES":"1","OLLAMA_KEEP_ALIVE":"2m"}
for k in ("HTTP_PROXY","HTTPS_PROXY","ALL_PROXY","http_proxy","https_proxy","all_proxy"):env.pop(k,None)
opener=urllib.request.build_opener(urllib.request.ProxyHandler({}));base=f"http://127.0.0.1:{port}"
def request(endpoint,body=None,timeout=120):
 q=urllib.request.Request(base+endpoint,data=json.dumps(body).encode() if body is not None else None,headers={"Content-Type":"application/json"})
 with opener.open(q,timeout=timeout) as r:return json.load(r)
a.report.parent.mkdir(parents=True,exist_ok=True)
report={"planner":"direct_tuple_examples" if a.direct_dsl else "generic_grammar","model":model,"manifest_sha256":hashlib.sha256(manifest.read_bytes()).hexdigest(),"local_only":True,"gpu_selection":"1","cases":[],"cleanup":False}
def persist():a.report.write_text(json.dumps(report,indent=2,ensure_ascii=False)+"\n",encoding="utf8")
log=(a.report.parent/"ollama-fixture.log").open("wb")
proc=subprocess.Popen([exe,"serve"],env=env,stdout=log,stderr=log,creationflags=subprocess.CREATE_NO_WINDOW if os.name=="nt" else 0)
try:
 deadline=time.monotonic()+25;tags=None
 while time.monotonic()<deadline:
  if proc.poll() is not None:raise RuntimeError(f"owned local process exited {proc.returncode}")
  try:tags=request("/api/tags",timeout=2);break
  except OSError:time.sleep(.25)
 assert tags and any(x["name"]==model for x in tags["models"]),"local model unavailable; no pull allowed"
 report["model_digest"]=next(x["digest"] for x in tags["models"] if x["name"]==model)
 raw=a.corpus.read_bytes()
 assert hashlib.sha256(raw).hexdigest()=="5d5e25f960e2c8fcae14e458f8c0c998858d0ecadb747e6035b4d553ad145d11"
 import sys
 with tempfile.TemporaryDirectory(prefix="lc-model-session-") as folder:
  root=pathlib.Path(folder);src=root/"source.ndjson";src.write_bytes(raw)
  lc=root/"lodecut.exe";shutil.copy2(a.exe,lc)
  stock=root/"stock.py";shutil.copy2(pathlib.Path(__file__).with_name("research-stock-session.py"),stock)
  tenv={**os.environ,"PATH":str(root)+os.pathsep+os.environ["PATH"],"LODECUT_STATE_DIR":str(root/"state")}
  for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):tenv.pop(k,None)
  def producer(name):return [sys.executable,"-B","-c","import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())",name]
  def tool(cmd):return subprocess.run(cmd,cwd=root,env=tenv,capture_output=True,timeout=30)
  def js(v):return json.dumps(v,separators=(",",":"),ensure_ascii=False)
  cat=tool([str(lc),"run","--catalog","--",*producer(src.name)]);assert cat.returncode==0
  cap=tool([sys.executable,"-B",str(stock),"capture","capture.ndjson",*producer(src.name)]);assert cap.returncode==0
  hid=hashlib.sha256(raw).hexdigest()[:32];assert hid.encode() in cat.stdout and json.loads(cap.stdout)["records"]==804
  src.write_bytes(b"changed after capture")
  # Constrained plan shape, no arbitrary executable or query language.
  string={"type":"string"};fields={"type":"array","items":string};pred={"type":"array","items":{"type":"object","required":["field","value"],"properties":{"field":string,"value":string},"additionalProperties":False}}
  operation={"type":"object","required":["kind","where","fields","field"],"properties":{"kind":{"type":"string","enum":["sum","group","count","related","get"]},"where":pred,"fields":fields,"field":string},"additionalProperties":False}
  schema={"type":"object","required":["ops"],"properties":{"ops":{"type":"array","minItems":1,"maxItems":3,"items":operation}},"additionalProperties":False}
  instruction=("You are an exact query planner. Do not calculate facts. Return only JSON containing ops. "
   "Each op has kind (sum/group/count/related/get), where (list of field/value exact string matches, empty for all rows in sum/group), "
   "fields (sum/get/related projection list, otherwise empty), field (group or related join key, otherwise empty string). "
   "sum adds integer quantities, group counts records per string value, count counts matching records, related finds every row sharing join values with seed records. "
   "Use exact schema names and values. Do not add operations or answer in prose.")
  def request_text(ops):
   sentences=[]
   for kind,where,*extra in ops:
    condition=" all records" if not where else " records where "+" and ".join(k+" equals "+js(v) for k,v in where)
    if kind=="sum":sentences.append("Total "+", ".join(extra[0])+" across"+condition+".")
    elif kind=="group":sentences.append("Count"+condition+" per distinct "+extra[0]+".")
    elif kind=="count":sentences.append("Count"+condition+".")
    elif kind=="related":sentences.append("Find every record sharing "+extra[0]+" with the seed"+condition+"; return "+", ".join(extra[1])+" in that order.")
   return " ".join(sentences)
  def compile_plan(p):
   ops=[]
   for x in p["ops"]:
    kind=x["kind"];where=[[q["field"],q["value"]] for q in x["where"]]
    if kind=="count":ops.append([kind,where])
    elif kind=="group":ops.append([kind,where,x["field"]])
    elif kind=="related":ops.append([kind,where,x["field"],x["fields"]])
    elif kind in ("sum","get"):ops.append([kind,where,x["fields"]])
    else:raise ValueError("unknown kind")
   return ops
  sessions=[]
  for file in sorted(a.fixtures.glob("short-*.json")):
   f=json.loads(file.read_text(encoding="utf8"));(root/file.stem).write_bytes(b"".join((js(row)+"\n").encode() for row in f["source_rows"]))
   sessions.append((file.stem,[f],True))
  sessions.append(("long",[json.loads(f.read_text(encoding="utf8")) for f in sorted(a.fixtures.glob("long-*.json"))],False))
  for idx,(name,fixtures,short) in enumerate(sessions):
   for arm in (["candidate","stock"] if idx%2==0 else ["stock","candidate"]):
    context="Known fields: commit,date,path,added,deleted." if short else (cat.stdout if arm=="candidate" else cap.stdout).decode()
    for turn,f in enumerate(fixtures,1):
     question=request_text(f["ops"])
     if a.direct_dsl:
      rules=('Convert each numbered request to its exact tuple, in order. Return {"ops":[...]} only. '
       'The following are examples using different fictitious fields; use actual schema names. '
       'Total amount in all rows: ["sum",[],["amount"]]. '
       'Count records per category: ["group",[],"category"]. NOT count. '
       'Total amount in category X: ["sum",[["category","X"]],["amount"]]. '
       'Count records per category for status ok: ["group",[["status","ok"]],"category"]. '
       'Count records with status absent: ["count",[["status","absent"]]]. '
       'Find every record sharing batch with seed path A, project path and amount: ["related",[["path","A"]],"batch",["path","amount"]]. '
       'Preserve request order and exact strings. Do not calculate or provide prose.')
      tasks="\n".join(f"{i+1}. {request_text([op])}" for i,op in enumerate(f["ops"]))
      prompt=rules+"\nSESSION EVIDENCE:\n"+context+"\nREQUESTS:\n"+tasks
     else:prompt=instruction+"\nSESSION EVIDENCE:\n"+context+"\nNEW REQUEST:\n"+question
     t=time.monotonic();r=request("/api/generate",{"model":model,"prompt":prompt,"stream":False,"format":"json" if a.direct_dsl else schema,"keep_alive":"2m","options":{"temperature":0,"seed":1701,"num_ctx":8192,"num_predict":384}},timeout=120)
     plan={};ops=[];answer=None;code=None;error=None;shown=""
     try:
      plan=json.loads(r["response"]);ops=plan["ops"] if a.direct_dsl else compile_plan(plan)
      # Apply the same common shape rules to stock and candidate; no call on
      # a malformed plan. Never repair incorrect semantics with the oracle.
      assert type(ops) is list and ops
      for op in ops:
       kind,where,*extra=op
       assert kind in ("sum","group","get","count","related") and type(where) is list
       assert where or kind in ("sum","group")
       assert all(type(x) is list and len(x)==2 and all(type(v) is str for v in x) for x in where)
       assert len(set(x[0] for x in where))==len(where)
       if kind in ("sum","get"):assert len(extra)==1 and type(extra[0]) is list and extra[0] and all(type(v) is str and v for v in extra[0])
       elif kind=="group":assert len(extra)==1 and type(extra[0]) is str and extra[0]
       elif kind=="count":assert not extra
       else:assert len(extra)==2 and type(extra[0]) is str and extra[0] and type(extra[1]) is list and extra[1]
     except (ValueError,KeyError,TypeError,AssertionError):ops=[]
     if ops:
      arg=js(ops)
      if short:
       cmd=([str(lc),"run","--query",arg,"--",*producer(name)] if arm=="candidate" else [sys.executable,"-B",str(stock),"once",name+".copy",arg,*producer(name)])
      else:
       cmd=([str(lc),"recall",hid,"--lookup",arg] if arm=="candidate" else [sys.executable,"-B",str(stock),"query","capture.ndjson",arg])
      try:
       q=tool(cmd);code=q.returncode
       if code==0:
        shown=q.stdout.decode()
        answer=json.loads(shown.split("\n",1)[0] if short and arm=="candidate" else shown)
       else:error="nonzero tool exit"
      except (ValueError,OSError,subprocess.TimeoutExpired) as e:error=type(e).__name__
     row={"session":name,"turn":turn,"arm":arm,"plan_exact":ops==f["ops"],"answer_exact":answer==f["oracle"],"prompt_eval_count":r.get("prompt_eval_count"),"eval_count":r.get("eval_count"),"elapsed_seconds":round(time.monotonic()-t,3),"plan":plan,"tool_exit":code,"error":error,"actual_tool_calls":1 if ops else 0}
     assert isinstance(row["prompt_eval_count"],int) and row["prompt_eval_count"]>0
     report["cases"].append(row);persist();print(name,turn,arm,"plan",row["plan_exact"],"answer",row["answer_exact"],"input",row["prompt_eval_count"],flush=True)
     # Real prior request and exact tool response, never substitute an oracle into context.
     if not short:context+="\nREQUEST: "+question+"\nPLAN: "+js(plan)+"\nRESULT: "+(shown if shown else "QUERY FAILED")

finally:
 try:
  if proc.poll() is None:
   try:request("/api/generate",{"model":model,"keep_alive":0},timeout=12)
   except Exception:pass
   owner=psutil.Process(proc.pid);children=owner.children(recursive=True)
   for child in children:
    try:child.terminate()
    except psutil.NoSuchProcess:pass
   proc.terminate()
   try:proc.wait(timeout=8)
   except subprocess.TimeoutExpired:proc.kill();proc.wait(timeout=5)
   _,alive=psutil.wait_procs(children,timeout=5)
   for child in alive:
    try:child.kill()
    except psutil.NoSuchProcess:pass
   _,alive=psutil.wait_procs(alive,timeout=5)
   report["cleanup"]=proc.poll() is not None and not alive
  else:report["cleanup"]=True
 finally:log.close();persist()
assert len(report["cases"])==16 and report["cleanup"]

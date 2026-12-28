"""Actual local Qwen query planner, executed against retained source and stock capture."""
import argparse,hashlib,json,os,pathlib,shutil,socket,subprocess,time,urllib.request
import psutil
import tempfile
p=argparse.ArgumentParser();p.add_argument("--fixtures",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--corpus",type=pathlib.Path,required=True);a=p.parse_args()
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
report={"model":model,"manifest_sha256":hashlib.sha256(manifest.read_bytes()).hexdigest(),"local_only":True,"gpu_selection":"1","cases":[],"cleanup":False}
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
 raw=a.corpus.read_bytes();assert hashlib.sha256(raw).hexdigest()=="c999ae832078f7d4b9698672a69df2059d67a06627118f922b92e9803036d1a9"
 with tempfile.TemporaryDirectory(prefix="lc-model-plan-") as folder:
  root=pathlib.Path(folder);src=root/"source.ndjson";src.write_bytes(raw)
  lc=root/"lodecut.exe";shutil.copy2(a.exe,lc)
  stock=root/"stock.py";shutil.copy2(pathlib.Path(__file__).with_name("research-stock-related.py"),stock)
  tenv={**os.environ,"PATH":str(root)+os.pathsep+os.environ["PATH"],"LODECUT_STATE_DIR":str(root/"state")}
  for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):tenv.pop(k,None)
  producer=[__import__("sys").executable,"-B","-c","import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())",src.name]
  def tool(cmd):
   q=subprocess.run(cmd,cwd=root,env=tenv,capture_output=True,timeout=30)
   return q
  cat=tool([str(lc),"run","--catalog","--",*producer]);assert cat.returncode==0
  cap=tool([__import__("sys").executable,"-B",str(stock),"capture","capture.ndjson",*producer]);assert cap.returncode==0
  hid=hashlib.sha256(raw).hexdigest()[:32]
  assert hid.encode() in cat.stdout and json.loads(cap.stdout)["records"]==696
  src.write_bytes(b"changed after capture")
  schema={"type":"object","additionalProperties":False,"required":["where_field","where_value","join_field","projection","absence_field","absence_value"],"properties":{"where_field":{"type":"string"},"where_value":{"type":"string"},"join_field":{"type":"string"},"projection":{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":6},"absence_field":{"type":"string"},"absence_value":{"type":"string"}}}
  for idx,file in enumerate(sorted(a.fixtures.glob("case-*.json"))):
   f=json.loads(file.read_text(encoding="utf8"));path=f["path"]
   for arm in (["catalog","stock"] if idx%2==0 else ["stock","catalog"]):
    manifest_text=(cat.stdout if arm=="catalog" else cap.stdout).decode()
    prompt=("Map the request onto a deterministic relation query; do not compute the answer. "
      "where_field/where_value select the seed records, join_field identifies all records belonging to the same group(s), "
      "projection lists requested columns in request order; absence_field/absence_value is an independent exact count. "
      "Return only JSON query plan. Use exact strings and field names.\nSCHEMA:\n"+manifest_text+
      "\nREQUEST: Find every file-change record belonging to any commit that modified "+json.dumps(path)+
      ". Return commit identifier, file path, lines added, lines deleted, in that order. Also count records for the file path \"absent/definitely-not-present.go\".")
    t=time.monotonic()
    r=request("/api/generate",{"model":model,"prompt":prompt,"stream":False,"format":schema,"keep_alive":"2m","options":{"temperature":0,"seed":1701,"num_ctx":8192,"num_predict":256}},timeout=120)
    try:plan=json.loads(r["response"]);ops=[["related",[[plan["where_field"],plan["where_value"]]],plan["join_field"],plan["projection"]],["count",[[plan["absence_field"],plan["absence_value"]]]]]
    except (ValueError,KeyError,TypeError):plan={};ops=[]
    answer=None;code=None;error=None
    if ops:
     arg=json.dumps(ops,separators=(",",":"))
     cmd=([str(lc),"recall",hid,"--lookup",arg] if arm=="catalog" else [__import__("sys").executable,"-B",str(stock),"query","capture.ndjson",arg])
     try:
      q=tool(cmd);code=q.returncode
      if code==0:answer=json.loads(q.stdout)
      else:error=q.stderr.decode(errors="replace")[:200]
     except (ValueError,OSError,subprocess.TimeoutExpired) as e:error=str(e)[:200]
    row={"fixture":file.stem,"arm":arm,"plan_exact":ops==f["expected_ops"],"answer_exact":answer==f["oracle"],"prompt_eval_count":r.get("prompt_eval_count"),"eval_count":r.get("eval_count"),"elapsed_seconds":round(time.monotonic()-t,3),"plan":plan,"tool_exit":code,"error":error,"actual_tool_calls":1 if ops else 0,"answer_hits":answer[0]["hits"] if isinstance(answer,list) and answer and isinstance(answer[0],dict) else None}
    assert isinstance(row["prompt_eval_count"],int) and row["prompt_eval_count"]>0
    report["cases"].append(row);persist();print(file.stem,arm,"plan",row["plan_exact"],"answer",row["answer_exact"],"input",row["prompt_eval_count"],flush=True)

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
assert len(report["cases"])==6 and report["cleanup"]

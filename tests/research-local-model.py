"""Finite local Qwen accuracy/evaluated-token experiment. No remote inference or model pull."""
import argparse,hashlib,json,os,pathlib,shutil,socket,subprocess,time,urllib.request
import psutil
p=argparse.ArgumentParser();p.add_argument("--fixtures",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);p.add_argument("--targeted-only",action="store_true");a=p.parse_args()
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
 for idx,file in enumerate(sorted(a.fixtures.glob("case-*.json"))):
  f=json.loads(file.read_text(encoding="utf-8"));q=f["query"];oracle=f["oracle"]
  for arm in (["targeted"] if a.targeted_only else (["raw","stock","compact"] if idx%2==0 else ["compact","stock","raw"])):
   prompt=("Use only the supplied evidence. NDJSON objects name fields. A matrix has keys for columns, "
     "and per-record ordinals may precede rows. A D-column list is a dictionary; @n refers to the zero-based entry in that column. "
     "A bare '-' denotes missing, a quoted '-' is a literal string. For the three records specified in query order return only "
     "JSON {\"records\":[{\"added\":value,\"deleted\":value},...],\"count\":number,\"absent_count\":number}. "
     "Count rows matching count_commit and absent_commit. Do not infer values.\\nQUERY:\\n"+json.dumps(q,separators=(",",":"))+"\\nEVIDENCE:\\n"+f[arm])
   if a.targeted_only:
    prompt=("Use only the typed lookup output. It is an array of five operation results, in query order. "
       "The first three each contain one row with a values object. The fourth and fifth hits are the exact count and absent_count. "
       "Return only JSON {\"records\":[{\"added\":value,\"deleted\":value},...],\"count\":number,\"absent_count\":number}. "
       "Do not invent or change values.\nQUERY:\n"+json.dumps(q,separators=(",",":"))+"\nLOOKUP OUTPUT:\n"+f[arm])
   t=time.monotonic()
   r=request("/api/generate",{"model":model,"prompt":prompt,"stream":False,"format":"json","keep_alive":"2m",
      "options":{"temperature":0,"seed":1701,"num_ctx":8192,"num_predict":256}},timeout=120)
   try:result=json.loads(r["response"])
   except (ValueError,KeyError):result={}
   score=0
   if isinstance(result,dict):
    records=result.get("records",[])
    if isinstance(records,list):
     for got,want in zip(records,oracle["records"]):
      if isinstance(got,dict):score+=sum(type(got.get(k)) is type(v) and got.get(k)==v for k,v in want.items())
    score+=sum(type(result.get(k)) is type(oracle[k]) and result.get(k)==oracle[k] for k in ("count","absent_count"))
   row={"fixture":file.stem,"arm":arm,"score":score,"possible":8,"all_exact":result==oracle,"prompt_eval_count":r.get("prompt_eval_count"),"eval_count":r.get("eval_count"),"elapsed_seconds":round(time.monotonic()-t,3),"response":result,"oracle":oracle}
   assert isinstance(row["prompt_eval_count"],int) and row["prompt_eval_count"]>0
   report["cases"].append(row);persist();print(file.stem,arm,"score",score,"input",row["prompt_eval_count"],flush=True)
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
assert len(report["cases"])==(2 if a.targeted_only else 6) and report["cleanup"]

"""Actual underlying rg file/search responses: exact counts and path recovery."""
import argparse,collections,hashlib,json,os,pathlib,shlex,shutil,subprocess,sys,tempfile,re
p=argparse.ArgumentParser();p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--repo",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);a=p.parse_args()
try:
 import tiktoken
 enc=tiktoken.get_encoding("o200k_base")
except (ImportError,OSError):enc=None
def n(b):return len(enc.encode(b.decode(),disallowed_special=())) if enc else len(b)
def cost(cmd,b):return n((subprocess.list2cmdline(cmd) if os.name=="nt" else shlex.join(cmd)).encode())+n(b)
with tempfile.TemporaryDirectory(prefix="lc-real-search-") as d:
 root=pathlib.Path(d);binary=root/("lodecut.exe" if os.name=="nt" else "lodecut");shutil.copy2(a.exe,binary);binary.chmod(0o700)
 os.environ["PATH"]=str(root)+os.pathsep+os.environ["PATH"];assert pathlib.Path(shutil.which("lodecut")).samefile(binary)
 env={**os.environ,"LODECUT_STATE_DIR":str(root/"state")}
 for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
 def run(cmd):return subprocess.run(cmd,cwd=a.repo,env=env,capture_output=True,timeout=30)
 def ok(cmd):
  r=run(cmd);assert r.returncode==0,(r.returncode,r.stderr[:250]);return r.stdout
 files=["src/pages.go","src/filter.go","src/terminal_evidence.go","src/portable_metrics.go"]
 # Small known source selector: exact native read, no wrapping.
 short=["rg","-n","--color","never","^func compactQuery\\(","src/pages.go"]
 line=ok(short);assert len(line.splitlines())==1 and b"func compactQuery" in line
 rawcmd=["rg","--json","--sort","path","^func ",*files];raw=ok(rawcmd);rows=[json.loads(l) for l in raw.splitlines()]
 # Actual known query: retrieve only exact count by event type and beginning file paths.
 ops=[["group",[],"type"],["get",[["type","begin"]],["data"]]]
 spec=json.dumps(ops,separators=(",",":"))
 cmd=["lodecut","run","--query",spec,"--",*rawcmd];view=ok(cmd)
 assert b"[full output:" in view
 got=json.loads(view.splitlines()[0]);m=re.search(rb"recall ([a-f0-9]{32}) --full",view);assert m
 record=ok(["lodecut","recall",m.group(1).decode(),"--full"]);assert hashlib.sha256(record).hexdigest()[:32].encode()==m.group(1)
 native=[json.loads(l) for l in record.splitlines()]
 expected=[{"hits":len(native),"groups":[[k,v] for k,v in collections.Counter(x["type"] for x in native).items()]},{"hits":sum(x["type"]=="begin" for x in native),"rows":[{"ordinal":i,"values":{"data":x["data"]}} for i,x in enumerate(native,1) if x["type"]=="begin"]}]
 assert got==expected
 # Independent optimized stock exact equivalent: run one actual rg, aggregate output.
 stockcmd=[sys.executable,"-B","-c",'import json,sys,subprocess,collections; r=[json.loads(l) for l in subprocess.check_output(sys.argv[1:]).splitlines()];print(json.dumps([{"hits":len(r),"groups":list(collections.Counter(x["type"] for x in r).items())},{"hits":sum(x["type"]=="begin" for x in r),"rows":[{"ordinal":i,"values":{"data":x["data"]}} for i,x in enumerate(r,1) if x["type"]=="begin"]}],separators=(",",":")))',*rawcmd]
 stock=ok(stockcmd);assert json.loads(stock)==expected
 # Favor a pre-existing optimized stock helper, just as the long-session test.
 # Isolated byte-identical copy of the same public source keeps short relative args.
 for file in files:
  dest=root/file;dest.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(a.repo/file,dest)
 shutil.copyfile(pathlib.Path(__file__).with_name("research-stock-session.py"),root/"stock.py")
 reusecmd=[sys.executable,"-B","stock.py","once","retained.ndjson",spec,*rawcmd]
 reuse=subprocess.run(reusecmd,cwd=root,env=env,capture_output=True,timeout=30)
 assert reuse.returncode==0 and json.loads(reuse.stdout)==expected
 report={"binary_sha256":hashlib.sha256(a.exe.read_bytes()).hexdigest(),"unit":"o200k_base proxy incl argv" if enc else "UTF-8 bytes incl argv","small_exact_direct":cost(short,line),"large_raw":cost(rawcmd,raw),"query":cost(cmd,view),"stock_inline":cost(stockcmd,stock),"stock_reusable":cost(reusecmd,reuse.stdout),"events":len(native),"exact":True,"exact_snapshot_recovery":True,"note":"actual RG processes, not native DSH file/read replacement; timestamps differ between independent arms"}
a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf8");print(json.dumps(report))

"""Matched real public git history, plus structured edge cases, no model calls.
Actual Lodecut capture/recall vs raw and optimized stock compact column/dictionary projection.
"""
import argparse,hashlib,json,os,pathlib,re,shlex,shutil,subprocess,sys,tempfile
p=argparse.ArgumentParser();p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--repo",type=pathlib.Path);p.add_argument("--corpus",type=pathlib.Path);p.add_argument("--write-corpus",type=pathlib.Path);p.add_argument("--model-fixtures",type=pathlib.Path);p.add_argument("--report",type=pathlib.Path,required=True);a=p.parse_args()
exe=str(a.exe.resolve());repo=str(a.repo.resolve()) if a.repo else None;pin="fbe561acb84bd1fa76ad6e73ac177630a47ae729"
try:
 import tiktoken
 enc=tiktoken.get_encoding("o200k_base")
except (ImportError,OSError):enc=None
def size(b):return len(enc.encode(b.decode(),disallowed_special=())) if enc else len(b)
def cost(cmd,b):return size((subprocess.list2cmdline(cmd) if os.name=="nt" else shlex.join(cmd)).encode())+size(b)
def run(cmd,env,cwd):return subprocess.run(cmd,env=env,cwd=cwd,capture_output=True,timeout=50)
def ok(cmd,env,cwd):
 r=run(cmd,env,cwd);assert r.returncode==0,(cmd[:4],r.returncode,r.stderr[:300]);return r.stdout
# This exact public git corpus contains real commit and file stats; no invented repeated data.
if a.corpus:
 raw=a.corpus.read_bytes()
 rows=[json.loads(x) for x in raw.splitlines()]
 assert hashlib.sha256(raw).hexdigest()=="c999ae832078f7d4b9698672a69df2059d67a06627118f922b92e9803036d1a9"
else:
 assert repo
 data=subprocess.check_output(["git","-C",repo,"-c","core.quotepath=false","log","-n","90","--no-merges","--format=%x1e%H%x1f%ad%x1f%s","--date=short","--numstat",pin])
 rows=[]
 for block in data.decode().split("\x1e"):
  if not block.strip():continue
  lines=block.strip("\r\n").splitlines()
  commit,date,subject=lines[0].split("\x1f",2)
  for line in lines[1:]:
   if not line.strip():continue
   a0,d0,pathname=line.split("\t",2)
   rows.append(dict(commit=commit[:12],date=date,subject=subject,path=pathname,added=int(a0) if a0.isdigit() else a0,deleted=int(d0) if d0.isdigit() else d0))
 raw=b"".join((json.dumps(r,ensure_ascii=False,separators=(",",":"))+"\n").encode() for r in rows)
 if a.write_corpus:a.write_corpus.write_bytes(raw)
assert len(rows)>100 and len({r["commit"] for r in rows})>10
keys=list(rows[0])
def matrix(selected,dictionary):
 from collections import Counter
 d={}
 if dictionary:
  for col,key in enumerate(keys):
   vals=[r[key] for _,r in selected]
   if all(isinstance(v,str) for v in vals):
    repeat=[v for v,n in Counter(vals).items() if n>1 and len(v)>4]
    if repeat:d[col]=repeat
 out={"keys":keys,"rows":[[i,*[d[j].index(r[k]) if j in d and r[k] in d[j] else r[k] for j,k in enumerate(keys)]] for i,r in selected]}
 if d:out["dict"]=d
 encoded=json.dumps(out,ensure_ascii=False,separators=(",",":")).encode()
 m=json.loads(encoded);checked=[]
 for row in m["rows"]:
  checked.append((row[0],{k:m["dict"][str(j)][v] if "dict" in m and str(j) in m["dict"] and isinstance(v,int) else v for j,(k,v) in enumerate(zip(m["keys"],row[1:]))}))
 assert checked==selected
 return encoded
def decode_shown(b):
 # Independent parser of selected matrix grammar, not Lodecut implementation.
 lines=b.decode().splitlines()
 header=re.fullmatch(r"Selected (\d+)/(\d+) rows; hits=(\[.*?\]); keys=(\[.*?\]); '-'=missing",lines[0])
 assert header,b[:200]
 n,total=int(header[1]),int(header[2]);hits=json.loads(header[3]);ks=json.loads(header[4])
 dec=json.JSONDecoder();d={};out=[]
 for l in lines[1:]:
  if l.startswith("D"):
   m=re.fullmatch(r"D(\d+):(\[.*\])",l);assert m;d[int(m[1])]=json.loads(m[2]);continue
  if not re.match(r"^\d+:",l):continue
  pos=l.index(":")+1;ordinal=int(l[:pos-1]);assert l[pos]=="[";pos+=1;row={}
  for i,k in enumerate(ks):
   if l[pos]=="-" and l[pos+1] in ",]":pos+=1
   elif l[pos]=="@":
    m=re.match(r"@(\d+)",l[pos:]);assert m;row[k]=d[i][int(m[1])];pos+=len(m[0])
   else:row[k],pos=dec.raw_decode(l,pos)
   assert l[pos]==("]" if i==len(ks)-1 else ","),l[:150];pos+=1
  assert pos==len(l);out.append((ordinal,row))
 assert len(out)==n
 return total,hits,out
# Plain native stock query/formatter with actual command invocation.
stock_py="import json,sys;rows=[json.loads(x) for x in open(sys.argv[1],encoding='utf8') if x.strip()];keys=list(rows[0]);s=set(sys.argv[2:]);p=[(i+1,r) for i,r in enumerate(rows) if r['commit'] in s];print(json.dumps({'keys':keys,'ordinals':[i for i,r in p],'hits':[sum(r['commit']==k for r in rows) for k in sys.argv[2:]],'rows':[[r[k] for k in keys] for i,r in p]},ensure_ascii=False,separators=(',',':')))"
report={"pin":pin,"corpus_sha256":hashlib.sha256(raw).hexdigest(),"rows":len(rows),"unit":"o200k_base proxy tokens including argv" if enc else "UTF-8 bytes including argv","cases":[]}
with tempfile.TemporaryDirectory(prefix="lc-structured-real-") as d:
 root=pathlib.Path(d);state=root/"state";env={**os.environ,"LODECUT_STATE_DIR":str(state)}
 for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
 source=root/"actual.ndjson";source.write_bytes(raw)
 producer=[sys.executable,"-B","-c","import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())",source.name]
 initial_cmd=[exe,"run","--pages-preview","--",*producer]
 shown=ok(initial_cmd,env,root);hid=hashlib.sha256(raw).hexdigest()[:32]
 assert hid.encode() in shown and ok([exe,"recall",hid,"--full"],env,root)==raw
 # Use actual commit groups absent from preview; choose up to 4,8,16 groups.
 hidden=[k for k in dict.fromkeys(r["commit"] for r in rows) if k.encode() not in shown]
 assert len(hidden)>=16
 for n in (4,8,16):
  wanted=hidden[:n]+["absent000000"];expected=[(i+1,r) for i,r in enumerate(rows) if r["commit"] in wanted]
  hits=[sum(r["commit"]==k for r in rows) for k in wanted]
  cmd=[exe,"recall",hid,"--rows","commit",*wanted]
  view=ok(cmd,env,root)
  total,counts,selected=decode_shown(view)
  assert total==len(rows) and counts==hits and selected==expected,(len(selected),len(expected))
  regex="|".join(re.escape(k) for k in wanted);grep=[exe,"recall",hid,"--grep",regex]
  exact=ok(grep,env,root);assert [json.loads(x) for x in exact.splitlines()]==[r for _,r in expected]
  stock=[sys.executable,"-B","-c",stock_py,source.name,*wanted]
  stockraw=ok(stock,env,root);m=json.loads(stockraw);assert m["hits"]==hits and [(i,dict(zip(m["keys"],r))) for i,r in zip(m["ordinals"],m["rows"])]==expected
  if a.model_fixtures and n in (4,8):
   a.model_fixtures.mkdir(parents=True,exist_ok=True)
   sample=[expected[0][1],expected[len(expected)//2][1],expected[-1][1]]
   query={"records":[{"commit":r["commit"],"path":r["path"]} for r in sample],"count_commit":wanted[0],"absent_commit":wanted[-1]}
   oracle={"records":[{"added":r["added"],"deleted":r["deleted"]} for r in sample],"count":hits[0],"absent_count":0}
   (a.model_fixtures/f"case-{n}.json").write_text(json.dumps({"query":query,"oracle":oracle,"raw":exact.decode(),"stock":stockraw.decode(),"compact":view.decode()},ensure_ascii=False),encoding="utf8")
  stock_dict_cmd=[sys.executable,"-B",str(pathlib.Path(__file__).with_name("research-stock-dictionary.py")),source.name,"commit",*wanted]
  stock_dict=ok(stock_dict_cmd,env,root);md=json.loads(stock_dict)
  check=[(r[0],{k:md["dict"][str(j)][v] if str(j) in md["dict"] and isinstance(v,int) else v for j,(k,v) in enumerate(zip(md["keys"],r[1:]))}) for r in md["rows"]]
  assert md["hits"]==hits and check==expected
  report["cases"].append(dict(groups=n,selected_rows=len(expected),selector_counts=hits,exact=True,original_ordinals=True,
    lodecut_rows_cost=cost(cmd,view),lodecut_grep_cost=cost(grep,exact),stock_matrix_cost=cost(stock,stockraw),stock_dictionary_cost=cost(stock_dict_cmd,stock_dict),stock_dictionary_actual_payload=size(stock_dict),
    stock_dictionary_payload_only=size(matrix(expected,True)),stock_matrix_payload_only=size(matrix(expected,False)),initial_preview_cost=cost(initial_cmd,shown)))
 # Synthetic independent corner cases: exact missing/null/dash, duplicate selector, escaped string equality and array.
 synthetic=[{"id":"x","optional":None,"precise":9007199254740993},{"id":"x","precise":9007199254740994},{"id":"y","optional":"-","precise":9007199254740995},{"id":"é","optional":"@0","precise":9007199254740996}]*30
 encoded=json.dumps(synthetic,ensure_ascii=True,separators=(",",":")).encode();source.write_bytes(encoded)
 view=ok(initial_cmd,env,root);sid=hashlib.sha256(encoded).hexdigest()[:32];assert sid.encode() in view
 chosen=["x","é","x","absent"]
 query=ok([exe,"recall",sid,"--rows","id",*chosen],env,root)
 total,counts,records=decode_shown(query)
 assert total==len(synthetic) and counts==[60,30,60,0]
 assert records==[(i+1,r) for i,r in enumerate(synthetic) if r["id"] in chosen]
 assert ok([exe,"recall",sid,"--full"],env,root)==encoded
 absent=ok([exe,"recall",sid,"--rows","id","absent"],env,root);assert decode_shown(absent)==(120,[0],[])
 assert run([exe,"recall",sid,"--rows","unknown","x"],env,root).returncode!=0
 report["synthetic_edges"]="passed missing/null/literal dash/@0/large integer/escaped Unicode/duplicates/absent/unknown field/full recovery"
a.report.parent.mkdir(parents=True,exist_ok=True);a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf8");print(json.dumps(report))

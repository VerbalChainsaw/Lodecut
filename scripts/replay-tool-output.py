"""Local-only paired replay of command-output payloads; never executes corpus contents.
Requires Python >=3.10 and benchmark-only tiktoken. No product dependency. Input
manifest: {"cases":[{"name":"case","file":"log.txt","mode":"filter","keep":["..."]}]}.
Use de-identified captures. Do not publish the corpus or excerpts without approval.
"""
import argparse, hashlib, json, math, os, pathlib, re, statistics, subprocess, tempfile, time
import tiktoken
import sys
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent / "workload-audit"))
from audit import expand_view
P=pathlib.Path
def sha(b):return hashlib.sha256(b).hexdigest()
def percentile(samples,q):return sorted(samples)[math.ceil(len(samples)*q)-1]
def cmd(args,data,env):
 t=time.perf_counter_ns();p=subprocess.run(args,input=data,capture_output=True,env=env,timeout=35)
 if p.returncode:raise RuntimeError(f'{P(args[0]).name}: exit {p.returncode}')
 return p.stdout,(time.perf_counter_ns()-t)/1e6
def run():
 parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--corpus',type=P,required=True)
 parser.add_argument('--baseline',type=P,required=True);parser.add_argument('--candidate',type=P,required=True)
 parser.add_argument('--samples',type=int,default=7);parser.add_argument('--encoding',default='o200k_base');parser.add_argument('--output',type=P)
 a=parser.parse_args();assert a.samples>=3
 root=a.corpus.resolve();cases=json.loads((root/'manifest.json').read_text(encoding='utf-8-sig'))['cases'];assert cases
 enc=tiktoken.get_encoding(a.encoding);tokens=lambda b:len(enc.encode_ordinary(b.decode('utf-8')))
 exes=[p.resolve(strict=True) for p in (a.baseline,a.candidate)];results=[]
 with tempfile.TemporaryDirectory(prefix='rtk-corpus-') as tmp:
  for i,case in enumerate(cases):
   file=(root/case['file']).resolve(strict=True);assert root in file.parents
   data=file.read_bytes();mode=case.get('mode','filter');assert mode in ('filter','table','outline')
   before=tokens(data);times=[[],[]];out=[b'',b''];first=[None,None]
   marker=P(tmp)/('exit-'+str(i));marker.write_bytes(str(case.get('producer_exit',0)).encode())
   for trial in range(a.samples+1):
    for idx in (trial%2,1-trial%2):
     env=dict(os.environ,CODEX_RTK_DISABLE='0',CODEX_RTK_RECALL_DISABLE='0',RTK_RECALL='1',RTK_TEE='1',CODEX_RTK_STATE_DIR=str(P(tmp)/str(i)/str(idx)))
     out[idx],ms=cmd([exes[idx],'filter']+(['--'+mode] if idx==1 and mode!='filter' else ['--completed-status',marker] if idx==1 and 'producer_exit' in case else []),data,env)
     if trial:times[idx].append(round(ms,3))
     else:first[idx]=round(ms,3)
   views=[]
   for idx,b in enumerate(out):
    hint=re.search(rb'\[full output: (?:rtk |& [^\r\n]+? )recall ([a-f0-9]{16,64})(?: --full)?\]',b)
    ms=None
    if hint:
     env=dict(os.environ,CODEX_RTK_STATE_DIR=str(P(tmp)/str(i)/str(idx)))
     retrieved,ms=cmd([exes[idx],'recall',hint[1].decode(),'--full'],b'',env)
    else:retrieved=b
    same=retrieved==data
    checked=b
    if idx==1 and mode=='filter':
     visible,errors=expand_view(b)
     if errors:raise ValueError('invalid reversible view: '+case['name'])
     checked=visible.encode('utf-8')
    misses=[n for n,t in enumerate(case.get('keep',[])) if t.encode('utf-8') not in checked]
    if not same:raise RuntimeError(f"non-exact recovery: {case['name']}, binary #{idx}")
    if idx and misses:raise RuntimeError(f"lost evidence: {case['name']}, marker indexes {misses}")
    views.append(dict(tokens=tokens(b),saved_vs_raw=before-tokens(b),recall=bool(hint),recall_verified=same,raw_passthrough=(b==data),missing_marker_indexes=misses,first_ms=first[idx],p50_ms=statistics.median(times[idx]),p95_ms=percentile(times[idx],.95),warm_ms=times[idx],full_recall_ms=round(ms,3) if ms is not None else None))
   task=case.get('task');task_result=None
   if task:
    def answer(data):
     m=re.search(task['pattern'],data.decode(),re.S)
     return list(m.groups()) if m else None
    decoded_candidate=expand_view(out[1])[0].encode('utf-8') if mode=='filter' else out[1]
    versions=[answer(v)==task['expect'] for v in (data,out[0],decoded_candidate)]
    if not versions[0] or not versions[2]:raise ValueError('downstream task failed: '+case['name'])
    task_result=dict(name=task['name'],raw=versions[0],baseline=versions[1],candidate=versions[2])
   queries=[]
   for selector in case.get('queries',[]):
    hint=re.search(rb'\[full output: (?:rtk |& [^\r\n]+? )recall ([a-f0-9]{16,64})(?: --full)?\]',out[1]);assert hint
    args=[v for k,val in selector.items() for v in ('--'+k,str(val))]
    command='& '+chr(39)+str(exes[1])+chr(39)+' recall '+hint[1].decode()+' '+' '.join(args)
    if data.lstrip().startswith(b'['): source_rows=json.loads(data)
    else: source_rows=[json.loads(l) for l in data.splitlines() if l.strip()]
    wanted=[r for r in source_rows if all(type(r.get(k)) is type(v) and r[k]==v for k,v in selector.items())]
    reply,qms=cmd([exes[1],'recall',hint[1].decode(),*args],b'',dict(os.environ,CODEX_RTK_STATE_DIR=str(P(tmp)/str(i)/'1')))
    # A selected JSON record can span lines; parse sequential JSON values.
    decoder=json.JSONDecoder();remaining=reply.decode().strip();got=[]
    while remaining:
     value,end=decoder.raw_decode(remaining);got.append(value);remaining=remaining[end:].lstrip()
    if got!=wanted:raise ValueError('selection mismatch')
    ct=tokens(command.encode());rt=tokens(reply);total=views[1]['tokens']+ct+rt
    answer_field=case.get('answer_field')
    answer_checked=None
    if answer_field and len(wanted)==1:
     answer_checked=answer_field in wanted[0] and answer_field in got[0] and got[0][answer_field]==wanted[0][answer_field] and hint[0] in out[1] and wanted[0]['path'].encode() not in out[1]
     if not answer_checked:raise ValueError('hidden field answer failed')
    queries.append(dict(hidden_field_answer=answer_checked,fields=list(selector),matched=len(wanted),verified=True,call_text_tokens=ct,response_tokens=rt,total_including_outline=total,raw_single_response_tokens=before,net_vs_raw=before-total,query_ms=round(qms,3)))
   results.append(dict(case=case['name'],mode=mode,producer_exit=case.get('producer_exit'),bytes=len(data),sha256=sha(data),raw_tokens=before,baseline=views[0],candidate=views[1],task=task_result,queries=queries))
 report=dict(tokenizer=a.encoding,samples=a.samples,baseline_sha256=sha(exes[0].read_bytes()),candidate_sha256=sha(exes[1].read_bytes()),scope='Tool result text only; includes visible hints and summaries, excludes calls and their input tokens, session cache, billing and producer execution. If full recall is requested, add the original raw tokens plus that call overhead.',cases=results)
 defaults=[c for c in results if c['mode']=='filter'];totals={k:sum(c[k]['tokens'] for c in defaults) for k in ('baseline','candidate')};totals['raw']=sum(c['raw_tokens'] for c in defaults);report['default_totals_excluding_alternate_views']=totals
 s=json.dumps(report,indent=2)
 if a.output:a.output.write_text(s+'\n',encoding='utf-8')
 else:print(s)
if __name__=='__main__':run()

"""Third, independent upstream corpus: ripgrep v15.1.0. No provider calls.
Usage: python tests/retrieval-curve.py CANDIDATE STABLE RIPGREP_CHECKOUT
The checkout needs 260 commits and the pin below; only Git blobs are read.
Add --preview to exercise the explicit Dev.5 selective mode.
"""
from pathlib import Path
import json, hashlib, os, re, shlex, subprocess, sys, tempfile, random
try:
    import tiktoken
    enc=tiktoken.get_encoding("o200k_base")
except ImportError:
    enc=None
pin='af60c2de9d85e7f3d81c78601669468cf02dabab'
candidate,stable,repo=[str(Path(p).resolve()) for p in sys.argv[1:4]]
def tokens(b):return len(enc.encode(b.decode('utf8'))) if enc is not None else len(b)
def argv(a):return tokens((subprocess.list2cmdline(a) if os.name=='nt' else shlex.join(a)).encode())
def git(*a):return subprocess.check_output(['git','-C',repo,*a])
assert git('rev-parse','HEAD').decode().strip()==pin
assert int(git('rev-list','--count',pin))>=260
files=[x for x in git('ls-tree','-r','--name-only',pin,'crates').decode().splitlines() if x.endswith('.rs')]
assert len(files)>=40
rows=[]
for line in git('log','-n','260','--format=%H%x09%ad%x09%s','--date=short',pin).decode().splitlines():
    h,d,s=line.split('\t',2); rows.append(dict(commit=h[:12],date=d,subject=s))
assert len(rows)==260 and len({r['commit'] for r in rows})==260
def call(a,env,cwd):return subprocess.run(a,capture_output=True,env=env,cwd=cwd,timeout=45)
def good(r):assert r.returncode==0,(r.returncode,r.stderr[:200]);return r.stdout
def recover(exe,raw,shown,env,cwd):
    if shown==raw:return None
    m=re.search(rb'recall ([a-f0-9]{32}) --full',shown)
    assert m,shown[:200]
    h=m[1].decode(); assert h==hashlib.sha256(raw).hexdigest()[:32]
    assert good(call([exe,'recall',h,'--full'],env,cwd))==raw
    return h

def run_case(name,producer,options,needles,env,cwd):
    raw=good(call(producer,env,cwd)); rawcost=tokens(raw)+argv(producer)
    base=[stable,'run','--',*producer]; old=good(call(base,env,cwd)); oldh=recover(stable,raw,old,env,cwd)
    cmd=[candidate,'run',*options,'--',*producer]; view=good(call(cmd,env,cwd)); h=recover(candidate,raw,view,env,cwd)
    initial=tokens(view)+argv(cmd); oldinitial=tokens(old)+argv(base)
    out=dict(name=name,raw_bytes=len(raw),rows=len(raw.splitlines()),raw_proxy=rawcost,stable_initial_proxy=oldinitial,stable_reduced=oldh is not None,compact_initial_proxy=initial,compact_reduced=h is not None,curve=[])
    if not h:return out
    unseen=[(needle,line) for needle,line in needles(raw) if line not in view]
    rng=random.Random(149);rng.shuffle(unseen)
    out['nonliteral_original_rows']=len(unseen)
    # Search views factor paths; nonliteral does not mean withheld information.
    # Only a history ID absent from the initial view is a withheld record.
    if name.startswith("history-"):
        withheld=[(needle,line) for needle,line in unseen if needle.encode() not in view]
        out["withheld_ids"]=len(withheld)
        if withheld:unseen=withheld
    running=initial;point={0,1,4,16,32,64};out['curve'].append([0,running])
    for i,(needle,line) in enumerate(unseen[:64],1):
        q=[candidate,'recall',h,'--grep',re.escape(needle)]
        result=good(call(q,env,cwd));assert line in result,(name,needle,result[:160])
        running+=tokens(result)+argv(q)
        if i in point or i==min(64,len(unseen)):out['curve'].append([i,running])
    out['batch_curve']=[]
    for n in sorted({min(len(unseen),k) for k in (1,4,16,32,64)}-{0}):
        selected=unseen[:n]
        # One regex alternation, exact original records in source order.
        q=[candidate,'recall',h,'--grep','|'.join(re.escape(k) for k,_ in selected)]
        result=good(call(q,env,cwd));assert all(line in result for _,line in selected),(name,n)
        assert result.splitlines()==[line for line in raw.splitlines() if line in {v for _,v in selected}],(name,n,'extra or missing rows')
        out['batch_curve'].append([n,initial+tokens(result)+argv(q)])
    out['full_recovery_proxy']=initial+tokens(raw)+argv([candidate,'recall',h,'--full'])
    # Identical rerun is a real cache/store reuse, not a new copy of source.
    stored = {p.relative_to(Path(env['LODECUT_STATE_DIR'])):hashlib.sha256(p.read_bytes()).hexdigest() for p in Path(env['LODECUT_STATE_DIR']).rglob('*.gz')}
    assert stored
    assert good(call(cmd,env,cwd))==view
    assert good(call([candidate,'recall',h,'--full'],env,cwd))==raw
    assert stored=={p.relative_to(Path(env['LODECUT_STATE_DIR'])):hashlib.sha256(p.read_bytes()).hexdigest() for p in Path(env['LODECUT_STATE_DIR']).rglob('*.gz')}
    out['same_retained_objects']=len(stored)
    return out

def search_needles(raw):
    for line in raw.splitlines():
        # relative crate path, original line number; unique within rg output.
        p=line.split(b':',2);assert len(p)==3
        yield (p[0]+b':'+p[1]+b':').decode(),line

def history_needles(raw):
    for line in raw.splitlines():yield json.loads(line)['commit'],line

with tempfile.TemporaryDirectory(prefix='lc-ripgrep-curve-') as d:
    root=Path(d);env={**os.environ,'LODECUT_STATE_DIR':str(root/'state')}
    for k in ('LODECUT_DISABLE','LODECUT_RECALL_DISABLE','RTK_RECALL','RTK_TEE'):env.pop(k,None)
    for f in files[:40]:
        path=root/f;path.parent.mkdir(parents=True,exist_ok=True);path.write_bytes(git('show',pin+':'+f))
    report=[]
    for count,pattern in [(8,'fn '),(20,'fn |impl '),(40,'fn |impl |unwrap')]:
        # Explicit --with-filename handles single-file and multi-file consistently.
        p=['rg','--with-filename','--no-heading','--color','never','--sort','path','-n',pattern,*files[:count]]
        report.append(run_case(f'search-{count}',p,['--search'],search_needles,env,root))
        # Real unmodified machine output must never be silently grouped.
        machine=['rg','--json','--sort','path',pattern,*files[:count]]
        # rg emits a changing elapsed-time summary. Capture the actual producer
        # bytes in the same invocation so the assertion is byte-exact.
        tee=[sys.executable,'-c','import pathlib,subprocess,sys; b=subprocess.check_output(sys.argv[1:]);pathlib.Path("machine-exact.jsonl").write_bytes(b);sys.stdout.buffer.write(b)',*machine]
        observed=good(call([candidate,'run','--',*tee],env,root))
        assert observed==(root/'machine-exact.jsonl').read_bytes()
        assert all(isinstance(json.loads(line),dict) for line in observed.splitlines())
    for n in (40,130,260):
        path=root/f'history-{n}.ndjson';path.write_bytes(b''.join((json.dumps(r,ensure_ascii=False,separators=(',',':'))+'\n').encode() for r in rows[:n]))
        p=[sys.executable,'-c','import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())',path.name]
        report.append(run_case(f'history-{n}',p,['--pages'],history_needles,env,root))
        if '--preview' in sys.argv[4:]:
            report.append(run_case(f'history-{n}-selective',p,['--pages-preview'],history_needles,env,root))
        direct=good(call(p,env,root));assert good(call([candidate,'run','--',*p],env,root))==direct
    # Actual failed rg versus candidate preserves streams, code, and produces no handle.
    bad=['rg','--color','never','[',files[0]];x=call(bad,env,root);y=call([candidate,'run','--search','--',*bad],env,root)
    assert x.returncode!=0 and (x.returncode,x.stdout,x.stderr)==(y.returncode,y.stdout,y.stderr)
    if '--preview' in sys.argv[4:]:
        failed=[sys.executable,'-c','import pathlib,sys;sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes());sys.stderr.write("public benchmark refusal\\n");sys.exit(7)', 'history-260.ndjson']
        x=call(failed,env,root);y=call([candidate,'run','--pages-preview','--',*failed],env,root)
        assert x.returncode==7 and (x.returncode,x.stdout,x.stderr)==(y.returncode,y.stdout,y.stderr)
        opportunities=good(call([candidate,'savings','--opportunities'],env,root))
        assert b'explicit_pages_preview_reduced' in opportunities and b'explicit_pages_preview_raw' in opportunities and b'producer_failed' in opportunities
    print(json.dumps(dict(pin=pin,cost_unit="o200k_base proxy tokens" if enc is not None else "UTF-8 bytes including argv",candidate_sha=hashlib.sha256(Path(candidate).read_bytes()).hexdigest(),stable_sha=hashlib.sha256(Path(stable).read_bytes()).hexdigest(),cases=report,machine_controls=6,failed_control=True),indent=2))


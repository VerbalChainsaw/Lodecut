# Adapt producer evc4.py's Windows PowerShell-output replay to a selectable
# local executable, unique fixture roots, and Python o200k_base tokenizer.
import json,os,sys,glob,base64,subprocess,re,pathlib,tempfile,shutil,tiktoken
M=pathlib.Path(sys.argv[1]); candidate=pathlib.Path(sys.argv[2]); output=pathlib.Path(sys.argv[3])
ORDER=['p1','p2','f1','f2','g','x','c','p3']; tool='PowerShell'
with tempfile.TemporaryDirectory(prefix='rtk-matched-') as tmp:
    d=pathlib.Path(tmp); X=str(d/'rtk-codex.exe'); shutil.copyfile(candidate,X)
    shutil.copyfile(candidate.parent/'view.ps1',d/'view.ps1')
    (d/'claude').mkdir(); (d/'cwd').mkdir()
    env=dict(os.environ,CODEX_RTK_STATE_DIR=str(d/'state'),CLAUDE_CONFIG_DIR=str(d/'claude'))
    for k in ['CODEX_RTK_DISABLE','CODEX_RTK_RECALL_DISABLE','CODEX_RTK_RERUN_DISABLE','LODESTAR_DB']:
        env.pop(k,None)
    def hook(ev):
        p=subprocess.run([X,'claude-hook'],input=json.dumps(ev).encode(),capture_output=True,env=env,cwd=d/'cwd')
        if p.returncode: raise RuntimeError((ev.get('hook_event_name'),p.returncode,p.stderr.decode(errors='replace')))
        return json.loads(p.stdout)['hookSpecificOutput'] if p.stdout else {}
    enc=tiktoken.get_encoding('o200k_base')
    cut=lambda t:t if len(t)<=10000 else t[:5000]+f'\n\n... [{len(t)-10000} characters truncated] ...\n\n'+t[-5000:]
    KEY=re.compile(r'(?i)(\bFAIL|✗|✖|❌|×|not ok|error[: \[]|expected|received|actual|panicked|assert|got -?\d|want 5|:\d+:\d+|\.(go|py|ts|js|rs|java|cs|c):\d+|exit code|Traceback|undefined|incompatible)')
    ansi=re.compile(r'\x1b\[[0-9;?]*[A-Za-z]')
    norm=lambda l:re.sub(r'[\d.:]+ ?m?s\b|\d+|\s+','#',l)
    T={}; seen={}; problems=[]; hidden=[]; piped=0; k=0
    files=[json.loads(f.read_text(encoding='utf8')) for f in sorted((M/'corpus').glob('*.json'))]
    records={(r['cmd'],r['state']):r for r in files}
    assert len(records)==len(files)==376
    commands=sorted({r['cmd'] for r in files})
    for cmd in commands:
        for state in ORDER:
            k+=1
            rec=records[(cmd,state)]
            rb=b''.join(base64.b64decode(ch[1]) for ch in rec['chunks']); raw=rb.decode('utf8','replace').rstrip('\n'); code=rec['exit']
            base={'tool_name':tool,'session_id':'s-1','cwd':str(d/'cwd'),'permission_mode':'auto','tool_use_id':f't{k}','tool_input':{'command':cmd}}
            c=hook(dict(base,hook_event_name='PreToolUse')).get('updatedInput',{}).get('command'); view=raw
            if c:
                piped+=1
                mm=re.search(r'(k[0-9a-f]{16}) (r[0-9a-f]{8})(?:\s|$)',c)
                if not mm: raise RuntimeError('unexpected rewrite '+c)
                inp=rb+(b'' if rb.endswith(b'\n') or not rb else b'\n')+f'[RTK status {mm[2]} {code}]\n'.encode()
                p=subprocess.run([X,'claude-view',mm[1],mm[2],'--status-follows'],input=inp,capture_output=True,env=env,cwd=d/'cwd')
                if p.returncode or p.stderr: raise RuntimeError((cmd,state,p.returncode,p.stderr.decode(errors='replace')))
                view=p.stdout.decode('utf8','replace').rstrip('\n')
            if not code:
                r=hook(dict(base,hook_event_name='PostToolUse',tool_input={'command':c or cmd},tool_response={'stdout':view[:30000],'stderr':'','interrupted':False,'isImage':False}))
                if not c and len(raw)<=30000: view=r.get('updatedToolOutput',{}).get('stdout',raw)+r.get('additionalContext','')
            ids=re.findall(r'recall ([0-9a-f]{12,32})',view)
            if ids:
                got=subprocess.run([X,'recall',ids[-1],'--full'],capture_output=True,env=env,cwd=d/'cwd').stdout.decode('utf8','replace').rstrip('\n')
                if got!=raw: problems.append([cmd,state])
            if code:
                v=ansi.sub('',view); miss=[l for l in ansi.sub('',raw).split('\n') if KEY.search(l) and l.strip() not in v and norm(l) not in seen.get(cmd,set())]
                if miss: hidden.append([cmd,state,len(miss),miss[:3]])
            else: seen[cmd]={norm(l) for l in ansi.sub('',raw).split('\n')}
            a,b=(cut(raw),cut(view)) if code else (raw if len(raw)<=30000 else raw[:2000],view if len(view)<=30000 else view[:2000])
            n1,n2=len(enc.encode_ordinary(a)),len(enc.encode_ordinary(b))
            for g in ('all','failing' if code else 'passing',state,cmd):
                t=T.setdefault(g,[0,0]);t[0]+=n1;t[1]+=n2
        if k%40==0: print('completed',k,flush=True)
    if piped==0: raise RuntimeError('PowerShell pipe not exercised; verify adapter payload')
    report=dict(executable=str(candidate),total_runs=k,piped=piped,groups=T,recall_problems=problems,hidden_failure_line_candidates=hidden)
    output.write_text(json.dumps(report,indent=2),encoding='utf8')
    print(json.dumps({g:T[g] for g in ('all','passing','failing')}), 'piped',piped,'recall problems',len(problems),'failure line candidates',len(hidden),flush=True)

"""Dev.3 black-box matrix: execute the actual binary in disposable, isolated state.
No model/provider/network, no real profile or stored user evidence. Python stdlib.
Run: python tests/dev3-scenarios.py PATH_TO_LODECUT
"""
import concurrent.futures
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import time
from pathlib import Path

EXE = str(Path(sys.argv[1]).resolve())
WARNING = b"Diagnostic: signed remote manifest temporarily unavailable; installed package remains usable, local source identity unchanged, retry requires a successful remote read before publishing, local evidence cache remains authoritative, no remote update was applied. This line is repeated deliberately without altering the individual component results."
def interleaved(newline=b"\n", extra=b""):
    return b"".join(WARNING + extra + newline + f"Component {i:03}: unique-item-{i:03} status {'REVIEW' if i == 17 else 'READY'}".encode() + newline for i in range(72))

def run(env, *args, inp=None):
    return subprocess.run([EXE,*map(str,args)],input=inp,env=env,capture_output=True,timeout=45)

def ok(r):
    assert r.returncode==0,(r.returncode,r.stderr[:200])
    return r.stdout

def hash_of(raw):
    return hashlib.sha256(raw).hexdigest()[:32]

def check_view(env, raw, result, must_reduce=False):
    view=ok(result)
    if must_reduce: assert len(view)<len(raw)*0.5,(len(raw),len(view))
    if view!=raw:
        ids=re.findall(rb'recall ([a-f0-9]{32}) --full',view)
        assert ids and ids[-1].decode()==hash_of(raw),view[-350:]
        assert ok(run(env,'recall',ids[-1].decode(),'--full'))==raw
    return view

def compound_hook(env, cmd, raw, stderr='', response_extra=None):
    import uuid
    event={'session_id':str(uuid.uuid4()),'cwd':os.getcwd(),'permission_mode':'default','hook_event_name':'PostToolUse','tool_name':'Bash',
           'tool_input':{'command':cmd,'description':'inspect','timeout':60000},
           'tool_response':{'stdout':raw.decode(),'stderr':stderr,'exitCode':0,**(response_extra or {})},'tool_use_id':'toolu_'+uuid.uuid4().hex}
    reply=ok(run(env,'claude-hook',inp=json.dumps(event).encode()))
    return json.loads(reply).get('hookSpecificOutput',{}).get('updatedToolOutput') if reply else None

results=[]
def case(name, fn):
    started=time.monotonic()
    try:
        info=fn()
        results.append({'name':name,'status':'PASS','seconds':round(time.monotonic()-started,3),'detail':info})
        print('PASS',name,info,flush=True)
    except Exception as ex:
        results.append({'name':name,'status':'FAIL','error':str(ex)[:250]})
        print('FAIL',name,str(ex)[:250],flush=True)

with tempfile.TemporaryDirectory(prefix='lc-d3-matrix-') as tmp:
    root=Path(tmp)
    producer=root/'producer.py'
    producer.write_text("import sys,pathlib\nsys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())\nif len(sys.argv)>2: print('failed',file=sys.stderr);sys.exit(7)\n",encoding='utf8')
    def setup(name, raw, **overrides):
        folder=root/name;folder.mkdir()
        source=folder/'evidence.txt';source.write_bytes(raw)
        env={**os.environ,'LODECUT_STATE_DIR':str(folder/'state'),'LODECUT_HOOK_OBSERVE':'1',**overrides}
        for key in ('LODECUT_DISABLE','LODECUT_RECALL_DISABLE','RTK_RECALL','RTK_TEE'):
            if key not in overrides: env.pop(key,None)
        cmd=['run','--',sys.executable,producer,source]
        return env,cmd,source,folder/'state'/'lodecut-output-state'/'entries'

    def ordinary(name,raw,reduce=False,verbatim=False):
        env,cmd,_,_=setup(name,raw)
        view=check_view(env,raw,run(env,*cmd),reduce)
        if verbatim: assert view==raw
        return {'raw_bytes':len(raw),'view_bytes':len(view)}

    case('interleaved long repeats and distinct facts LF',lambda:ordinary('lf',interleaved(),True))
    case('interleaved Unicode CRLF',lambda:ordinary('unicode',interleaved(b"\r\n"," Ω Δ 雪".encode()),True))
    case('no final newline',lambda:ordinary('noeol',interleaved().rstrip(b"\n"),True))
    case('UTF-8 emoji and mixed line endings',lambda:ordinary('emoji',interleaved(extra=" 🎸".encode())+b"end\r\n",True))
    case('structured JSON preserved',lambda:ordinary('json',json.dumps([{'id':i,'message':WARNING.decode()} for i in range(100)]).encode(),False,True))
    case('JSON lines preserved',lambda:ordinary('jsonl',b"".join(json.dumps({'id':i,'message':WARNING.decode()}).encode()+b"\n" for i in range(100)),False,True))
    case('binary raw bytes',lambda:ordinary('binary',interleaved()+b"\x00\xff",False,True))
    case('large over-bound raw',lambda:ordinary('large',b"unique-content\n"+b"z"*9*1024*1024,False,True))
    case('short raw output',lambda:ordinary('short',b"hi\n",False,True))
    def marker():
        raw=b"@L1: literal producer data\n"+interleaved()
        env,cmd,_,_=setup('marker',raw)
        view=check_view(env,raw,run(env,*cmd))
        assert b"Lodecut exact repeated lines" not in view
    case('literal reference syntax collision',marker)
    def failed():
        raw=interleaved();env,cmd,_,_=setup('failed',raw)
        r=run(env,*cmd,'fail')
        assert r.returncode==7 and r.stdout==raw and b'failed' in r.stderr
    case('failed producer stdout stderr and exit exact',failed)
    def bypass(flag,key):
        raw=interleaved();env,cmd,_,_=setup(key,raw,**{flag:'1'})
        assert ok(run(env,*cmd))==raw
    case('global disable bypass',lambda:bypass('LODECUT_DISABLE','off'))
    case('recall disabled bypass',lambda:bypass('LODECUT_RECALL_DISABLE','norecall'))
    def explicit_raw():
        raw=interleaved();env,cmd,_,_=setup('raw',raw)
        assert ok(run(env,'run','--raw','--',*cmd[2:]))==raw
    case('explicit raw bypass',explicit_raw)
    def concurrency():
        raw=interleaved();env,cmd,_,entries=setup('concurrent',raw)
        expected=check_view(env,raw,run(env,*cmd),True)
        obj=entries/(hash_of(raw)+'.gz')
        inode=obj.stat().st_ino
        with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
            views=list(pool.map(lambda _:ok(run(env,*cmd)),range(24)))
        assert all(v==expected for v in views)
        assert list(entries.glob('*.gz'))==[obj] and obj.stat().st_ino==inode
        assert ok(run(env,'recall',hash_of(raw),'--full'))==raw
        return {'concurrent_runs':24,'distinct_objects':1,'inode_retained':True}
    case('24 concurrent repeated publications',concurrency)
    def damaged():
        raw=interleaved();env,cmd,_,entries=setup('corrupt',raw)
        check_view(env,raw,run(env,*cmd),True)
        obj=entries/(hash_of(raw)+'.gz');obj.write_bytes(b'not gzip')
        assert run(env,'storage','--verify').returncode==1
        assert run(env,'recall',hash_of(raw),'--full').returncode==1
        check_view(env,raw,run(env,*cmd),True)
        before=obj.stat().st_mtime_ns
        assert run(env,'storage','--verify').returncode==0
        assert obj.stat().st_mtime_ns == before
        return 'integrity failure detected; exact bytes republished'
    case('corrupt storage and safe repair',damaged)
    def retention():
        raw=interleaved();env,cmd,source,entries=setup('capacity',raw,LODECUT_RECALL_MAX_ENTRIES='1')
        check_view(env,raw,run(env,*cmd),True)
        one=entries/(hash_of(raw)+'.gz')
        other=interleaved(extra=b' second-run')
        source.write_bytes(other)
        assert ok(run(env,*cmd))==other
        assert one.exists() and ok(run(env,'recall',hash_of(raw),'--full'))==raw
        old=time.time()-60;os.utime(one,(old,old))
        check_view(env,other,run(env,*cmd),True)
        assert not one.exists()
        assert run(env,'recall',hash_of(raw),'--full').returncode==1
        return 'busy capacity raw; old exact result retained until real expiry from capacity'
    case('retention capacity fail-open and later eviction',retention)
    def unsafe():
        raw=interleaved();env,cmd,_,entries=setup('unsafe',raw)
        check_view(env,raw,run(env,*cmd),True)
        obj=entries/(hash_of(raw)+'.gz');obj.unlink();obj.mkdir()
        assert run(env,'storage','--verify').returncode==1
        assert ok(run(env,*cmd))==raw and obj.is_dir()
        return 'nonregular entry preserved, no substitution'
    case('nonregular object fail-open',unsafe)
    if os.name!='nt':
        def symlink():
            raw=interleaved();env,cmd,_,entries=setup('symlink',raw)
            check_view(env,raw,run(env,*cmd),True)
            obj=entries/(hash_of(raw)+'.gz');outside=root/'outside.gz'
            outside.write_bytes(obj.read_bytes());obj.unlink();obj.symlink_to(outside)
            assert run(env,'storage','--verify').returncode==1
            assert ok(run(env,*cmd))==raw and obj.is_symlink()
            return 'outside file unchanged'
        case('symlink object refusal',symlink)
    def hook_cases():
        raw=interleaved();env,_,_,_=setup('hook',raw)
        response=compound_hook(env,'ls; cat service.log',raw)
        assert response and b'Lodecut exact repeated lines' in response['stdout'].encode()
        assert ok(run(env,'recall',hash_of(raw),'--full'))==raw
        for cmd,err,extra in [('ls; cat private.env','',{}),('ls; Get-Content src/main.go','',{}),('ls; ConvertTo-Json','',{}),('ls; cat service.log','diagnostic',{}),('ls; cat service.log','',{'exitCode':7}),('ls; cat service.log # raw','',{}),('ls; cat service.log','',{'persistedOutputPath':'host-preview.log'}),('ls; cat service.log','',{'bashEditDiff':{'before':'a','after':'b'}})]:
            assert compound_hook(env,cmd,raw,err,extra) is None,cmd
        report=ok(run(env,'savings','--opportunities','--app','claude')).decode()
        for reason in ('already_reduced','private_command','compound_source','compound_machine','compound_stderr','producer_failed','raw_optout','compound_host_edit'):
            assert reason in report,reason
        return {'native_hook_events':9,'raw_boundaries_preserved':8,'decision_categories_verified':8}
    case('compound hook exact recovery plus eight protected boundaries',hook_cases)
print(json.dumps({'total':len(results),'passed':sum(r['status']=='PASS' for r in results),'failed':sum(r['status']=='FAIL' for r in results),'cases':results},ensure_ascii=True))
sys.exit(any(r['status']=='FAIL' for r in results))

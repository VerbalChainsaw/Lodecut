"""Compare unpacked or installed Windows adapter versions in alternating trials."""
import argparse, json, os, pathlib, statistics, subprocess, time, tempfile
p=argparse.ArgumentParser()
p.add_argument('baseline',type=pathlib.Path,help='older release src directory')
p.add_argument('candidate',type=pathlib.Path,help='candidate src or installed skill directory')
p.add_argument('--samples',type=int,default=25)
a=p.parse_args()
assert a.samples>=5
commands=[[str(d.resolve()/'rtk-codex.exe')] if (d/'rtk-codex.exe').is_file() else ['node',str(d.resolve()/'pre.cjs')] for d in (a.baseline,a.candidate)]
def hook(which,command):
    payload=json.dumps(dict(hook_event_name='PreToolUse',tool_name='Bash',tool_input=dict(command=command))).encode()
    start=time.perf_counter_ns()
    r=subprocess.run(commands[which],input=payload,capture_output=True,check=True)
    dt=(time.perf_counter_ns()-start)/1e6
    result=json.loads(r.stdout)['hookSpecificOutput']['updatedInput']['command'] if r.stdout else None
    return dt,result
for command in ('Get-Content README.md','npm test','git status'):
    values=[[],[]]
    cold=[]
    for n in range(a.samples+1):
        for k in (n%2,1-n%2):
            dt,out=hook(k,command)
            assert bool(out)==(command!='Get-Content README.md'),(command,out)
            if n:values[k].append(dt)
            else:cold.append(dt)
    v=[statistics.median(x) for x in values]
    print(json.dumps(dict(command=command,n=a.samples,first_ms=cold,median_ms=v,p95_ms=[sorted(x)[int(.95*len(x)+.999)-1] for x in values],reduction_percent=100*(1-v[1]/v[0]))),flush=True)
with tempfile.TemporaryDirectory() as temp:
    root=pathlib.Path(temp)
    (root/'slow.cjs').write_text("console.log('FIRST_PROGRESS');setTimeout(()=>{console.log('repeat line for streaming check\\n'.repeat(300));console.log('FINAL_PROGRESS')},3000)")
    for k in (0,1,1,0,0,1):
        _,cmd=hook(k,'node --test slow.cjs')
        env=dict(os.environ,CODEX_RTK_STATE_DIR=str(root/'state'),RTK_RECALL_DB=str(root/'old.db'),RTK_DB_PATH=str(root/'metrics.db'),RTK_TEE_DIR=str(root/'tee'))
        start=time.perf_counter()
        with subprocess.Popen(['pwsh','-NoProfile','-Command',cmd],cwd=temp,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,env=env) as proc:
            lines=[]
            for line in proc.stdout:
                if b'FIRST_PROGRESS' in line: first=time.perf_counter()-start
                lines.append(line)
            total=time.perf_counter()-start
            data=b''.join(lines)
            assert proc.wait()==0 and data.count(b'FIRST_PROGRESS')==1 and data.count(b'FINAL_PROGRESS')==1,data[:300]
            print(json.dumps(dict(version=k,first_ms=first*1000,total_ms=total*1000,lead_ms=(total-first)*1000,bytes=len(data),compressed=b'[x300]' in data)),flush=True)
            if k: assert total-first>1 and b'[x300]' in data

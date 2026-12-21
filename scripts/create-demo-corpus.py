"""Generate local, dependency-free microprojects and capture NORMAL and intentionally failing compiler/test output.
Writes only inside a fresh destination. Requires Go, Cargo/rustc, Ninja and C compiler.
No code, paths or data from actual user projects. Select --ninja and --cc for tools outside PATH.
"""
import argparse,json,pathlib,shutil,subprocess
from pathlib import Path
def main():
 p=argparse.ArgumentParser();p.add_argument('dest',type=Path);p.add_argument('--ninja',default='ninja');p.add_argument('--cc',default='cl');a=p.parse_args()
 r=a.dest.resolve();r.mkdir(exist_ok=False);cases=[]
 def store(name,data,keep=(),mode='filter'):
  (r/(name+'.txt')).write_bytes(data);cases.append(dict(name=name,file=name+'.txt',keep=keep,mode=mode))
 def capture(name,cmd,cwd,success,keep):
  proc=subprocess.run(cmd,cwd=cwd,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=240)
  if (proc.returncode==0)!=success or any(x.encode() not in proc.stdout for x in keep):raise RuntimeError(f'{name}: {proc.returncode}, fixture did not produce intended output: {proc.stdout[-900:]!r}')
  store(name,proc.stdout,keep);cases[-1]["producer_exit"]=proc.returncode;print(name,proc.returncode,len(proc.stdout),flush=True)
 g=r/'go-fixture';g.mkdir();(g/'go.mod').write_text('module example.org/demo\n\ngo 1.22\n')
 for i in range(36):
  d=g/f'pkg{i:02d}';d.mkdir();(d/'unit_test.go').write_text('package unit\nimport "testing"\nfunc TestQueue(t *testing.T){}\n')
 gc=['go','test','-p','2','-count=1','./...'];capture('go-pass',gc,g,True,['pkg00','pkg35'])
 (g/'pkg18/unit_test.go').write_text('package unit\nimport "testing"\nfunc TestQueue(t *testing.T){t.Fatal("expected QueueIndex=17, got 19")}\n')
 capture('go-fail',gc,g,False,['TestQueue','unit_test.go:3: expected QueueIndex=17, got 19','FAIL'])
 c=r/'cargo-fixture';(c/'src').mkdir(parents=True);(c/'Cargo.toml').write_text('[package]\nname="queue_fixture"\nversion="0.0.1"\nedition="2021"\n')
 tests=''.join('#[test]\nfn queue_%03d(){assert_eq!(1, 1);}\n'%i for i in range(96));f=c/'src/lib.rs';f.write_text(tests)
 cc=['cargo','test','--lib','--offline','--color','never','--','--test-threads=1'];capture('cargo-pass',cc,c,True,['96 passed','queue_000','queue_095'])
 f.write_text(tests.replace('queue_047(){assert_eq!(1, 1);}','queue_047(){assert_eq!(1, 2, "expected queue index");}'))
 capture('cargo-fail',cc,c,False,['queue_047','expected queue index','95 passed; 1 failed'])
 n=r/'ninja-fixture';n.mkdir()
 b='rule cc\n  command = "'+a.cc+'" /nologo /c /Fo$out $in\n  description = Building C object $out\n'
 for i in range(42):
  (n/f'item{i:02d}.c').write_text('int item%d(void){return %d;}\n'%(i,i));b+=f'build item{i:02d}.obj: cc item{i:02d}.c\n'
 (n/'build.ninja').write_text(b);nx=[a.ninja,'-j','1'];capture('ninja-pass',nx,n,True,['item00.obj','item41.obj'])
 for ob in n.glob('item*.obj'):ob.unlink()
 (n/'item24.c').write_text('#error BUILD_DIAGNOSTIC_24\n');capture('ninja-fail',nx,n,False,['item24.c','BUILD_DIAGNOSTIC_24','FAILED'])
 rows=[{'component':'queue','severity':'info','path':f'src/job{i%12:02d}.ts','line':i+2,'message':'accepted' if i%31 else None,**({'extra':False} if i%5 else {})} for i in range(180)]
 for typ in ['filter','table','outline']:
  store('typed-'+typ,('\n'.join(json.dumps(row,separators=(',',':')) for row in rows)+'\n').encode(),(),typ)
  if typ=='outline': cases[-1]['queries']=[{'path':'src/job05.ts','line':79},{'path':'src/job05.ts','severity':'info'},{'line':9999}]
 store('alternating-block',('worker started\nwaiting for worker\nworker finished\n'*150+'summary: 150 iterations\n').encode(),['worker started','summary: 150 iterations'])
 store('short-burst',('compile: idle\n'*55+'final marker\n').encode(),['final marker'])
 store('raw-structured',('{"build":true}\n'*360).encode())
 store('unicode',('確認済み: étape réussie\n'*180+'finished\n').encode(),['finished'])
 store('ordinary-diagnostics',('\n'.join(f'unclassified stage {i} processed' if i!=90 else 'src/queue.ts:104: warning W4242: possible truncation' for i in range(180))+'\n').encode(),['src/queue.ts:104: warning W4242: possible truncation'])
 tasks={'ninja-pass': {'name': 'identify terminal object and completed fraction', 'pattern': '\\[(\\d+)/(\\d+)\\] Building C object (item41\\.obj)', 'expect': ['42', '42', 'item41.obj']}, 'go-fail': {'name': 'identify failing test, file line, expected and actual index', 'pattern': '--- FAIL: (\\w+).*?\\s+(unit_test\\.go):(\\d+): expected QueueIndex=(\\d+), got (\\d+)', 'expect': ['TestQueue', 'unit_test.go', '3', '17', '19']}, 'cargo-fail': {'name': 'locate failing test and source and count passes/failures', 'pattern': "thread '(queue_047)'.*?panicked at src[\\\\/]lib.rs:(\\d+):\\d+:.*?left: (\\d+).*?right: (\\d+).*?(\\d+) passed; (\\d+) failed", 'expect': ['queue_047', '96', '1', '2', '95', '1']}, 'ninja-fail': {'name': 'identify failed object and file/line/diagnostic, not remaining work', 'pattern': 'FAILED: (item24\\.obj).*?(item24\\.c)\\((\\d+)\\): fatal error (C\\d+): #error:  (BUILD_DIAGNOSTIC_24).*?ninja: build stopped', 'expect': ['item24.obj', 'item24.c', '1', 'C1189', 'BUILD_DIAGNOSTIC_24']}}
 for case in cases:
  if case["name"] in tasks:case["task"]=tasks[case["name"]]
  if case["mode"]=="outline":case["answer_field"]="message"
 (r/'manifest.json').write_text(json.dumps({'cases':cases},indent=2))
if __name__=='__main__':main()

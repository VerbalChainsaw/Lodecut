"""Phase 3 real native CLI: compact selection grammar and exact fail-open contracts."""
import argparse,hashlib,json,os,pathlib,re,subprocess,sys,tempfile
p=argparse.ArgumentParser();p.add_argument("--exe",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);a=p.parse_args()
exe=str(a.exe.resolve())
report={"binary_sha256":hashlib.sha256(a.exe.read_bytes()).hexdigest(),"platform":os.name,"cases":[]}
def call(args,env,root,input=None):
 return subprocess.run(args,env=env,cwd=root,capture_output=True,input=input,timeout=40)
def result(name,fn):
 fn();report["cases"].append({"name":name,"passed":True})
with tempfile.TemporaryDirectory(prefix="lc-pick-controls-") as d:
 root=pathlib.Path(d);state=root/"state"
 env={**os.environ,"LODECUT_STATE_DIR":str(state)}
 for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","LODECUT_OBSERVE_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
 path=root/"data.txt";effect=root/"effect.txt"
 script="import pathlib; import sys; pathlib.Path('effect.txt').write_text('once');sys.stdout.buffer.write(pathlib.Path(sys.argv[1]).read_bytes())"
 producer=[sys.executable,"-B","-c",script,path.name]
 rows=[f"row-{i:04d} status=ordinary info=fixture payload=complete data".encode() for i in range(150)]
 rows[12]=b"row-0012 code=[A+B] marker=--needle"
 rows[13]=b"row-0013 code=[A+B] marker=other"
 raw=b"\r\n".join(rows)+b"\r\n"
 def reset(data):
  path.write_bytes(data)
  if effect.exists():effect.unlink()
 def pick(args):
  return call([exe,"run","--pick",*args,"--",*producer],env,root)
 def exact(view,data):
  digest=hashlib.sha256(data).hexdigest()[:32]
  assert digest.encode() in view
  r=call([exe,"recall",digest,"--full"],env,root)
  assert r.returncode==0 and r.stdout==data
 def mixed():
  reset(raw);r=pick(["row-0012","--grep","row-001[23]","--find","--needle","missing-key","--context","1"])
  assert r.returncode==0 and effect.read_text()=="once"
  assert b"Pick 2/150 matched" in r.stdout and b"omitted=146" in r.stdout
  assert b"ctx=1" in r.stdout and b"hits=1,2,1,0" in r.stdout
  selected=re.findall(rb"(?m)^(\d+): (.*?)(?:\r)?$",r.stdout)
  assert selected==[(str(i+1).encode(),rows[i]) for i in (11,12,13,14)],selected
  exact(r.stdout,raw)
 result("literal_regex_overlap_context",mixed)
 def full_absent():
  reset(raw);r=pick(["missing-key","other-absent"])
  assert r.returncode==0 and b"Pick 0/150 matched" in r.stdout and b"hits=0,0" in r.stdout
  assert not re.search(rb"(?m)^\d+: ",r.stdout);exact(r.stdout,raw)
 result("absent_counts_and_exact_recovery",full_absent)
 def no_lf():
  data=b"\n".join(rows);reset(data);r=pick(["row-0149"])
  assert r.returncode==0 and b"150: "+rows[-1] in r.stdout;exact(r.stdout,data)
 result("no_final_lf",no_lf)
 def literal_meta():
  reset(raw);r=pick(["[A+B]","--find","--needle"])
  assert r.returncode==0 and b"hits=2,1" in r.stdout;exact(r.stdout,raw)
 result("literal_not_regex_and_dash_value",literal_meta)
 def raw_guard(name,data,selector):
  def check():
   reset(data);r=pick([selector])
   assert r.returncode==0 and r.stdout==data and effect.read_text()=="once",(name,r.stdout[:150])
  result(name,check)
 raw_guard("small_raw",b"short output\n","short")
 raw_guard("all_selected_raw",raw,"row-")
 raw_guard("structured_machine_raw",json.dumps([{"name":f"item-{i:04d}","layer":"public fixture"} for i in range(200)]).encode(),"item-0001")
 raw_guard("binary_raw",raw+b"\x00\0","row-0012")
 raw_guard("invalid_utf8_raw",raw+b"\xff","row-0012")
 def invalid():
  for opts,separator in [(["row-0012"],False),(["--grep","["],True),(["--unknown"],True),(["row-0012","--context","21"],True),([],True),(["--find"],True)]:
   reset(raw)
   args=[exe,"run","--pick",*opts]+(["--",*producer] if separator else [])
   r=call(args,env,root)
   assert r.returncode==2 and not effect.exists(),(opts,r.returncode,r.stderr[:100])
 result("six_invalid_arguments_do_not_execute",invalid)
 def disabled():
  reset(raw);e={**env,"LODECUT_RECALL_DISABLE":"1"}
  r=call([exe,"run","--pick","row-0012","--",*producer],e,root)
  assert r.returncode==0 and r.stdout==raw and effect.read_text()=="once"
 result("disabled_recall_raw",disabled)
 def stdin():
  r=call([exe,"run","--pick","row-0012","--",sys.executable,"-B","-c","import sys;sys.stdout.buffer.write(sys.stdin.buffer.read())"],env,root,input=raw)
  assert r.returncode==0 and b"row-0012" in r.stdout;exact(r.stdout,raw)
 result("stdin_preserved",stdin)
 def unittest_failure():
  tests=root/"fixture_test.py"
  tests.write_text("import unittest,pathlib\nclass ActualTest(unittest.TestCase):\n def test_failure(self):\n  pathlib.Path('effect.txt').write_text('once')\n  for i in range(180): print('fixture result %04d status=complete'%i)\n  self.assertEqual(1,2,'controlled build/test failure')\n",encoding="ascii")
  reset(raw);cmd=[sys.executable,"-B","-m","unittest","-v","fixture_test"]
  stock=call(cmd,env,root);assert stock.returncode==1 and effect.read_text()=="once"
  effect.unlink();r=call([exe,"run","--pick","fixture result 0001","--",*cmd],env,root)
  scrub=lambda b:re.sub(rb"Ran (\d+) tests? in [0-9.]+s",rb"Ran \1 tests in <duration>",b)
  assert r.returncode==1 and r.stdout==stock.stdout and scrub(r.stderr)==scrub(stock.stderr) and effect.read_text()=="once"
  assert b"controlled build/test failure" in r.stderr
 result("actual_unittest_failure_preserves_everything_except_measured_time",unittest_failure)
 def printed_recovery(view,expected,actual,run_env):
  hint=re.search(rb"(?m)^\[full output: (.+)\]\r?$",view)
  assert hint and pathlib.Path(actual).name.encode() in hint[1],view[:400]
  cmd=hint[1].decode()
  if os.name=="nt":
   r=call(["pwsh","-NoProfile","-Command",cmd+" > verified-recovery.bin"],run_env,root)
   assert r.returncode==0 and (root/"verified-recovery.bin").read_bytes()==expected,r.stderr[:300]
  else:
   r=call(["bash","-c",cmd],run_env,root)
   assert r.returncode==0 and r.stdout==expected,r.stderr[:300]
 def alias_mismatch():
  reset(raw);r=pick(["row-0012"])
  assert r.returncode==0 and b"[full output: lodecut recall " not in r.stdout
  exact(r.stdout,raw)
  printed_recovery(r.stdout,raw,exe,env)
 result("side_by_side_recovery_keeps_exact_executable",alias_mismatch)
 def hardlink_mismatch():
  import shutil
  reset(raw)
  folder_a=root/"first-bin";folder_b=root/"second-bin"
  folder_a.mkdir();folder_b.mkdir()
  binary="lodecut.exe" if os.name=="nt" else "lodecut"
  original=folder_a/binary;alternate=folder_b/binary
  shutil.copy2(exe,original);os.link(original,alternate)
  assert original.samefile(alternate)
  e={**env,"PATH":str(folder_b)+os.pathsep+env["PATH"]}
  r=call([str(original),"run","--pick","row-0012","--",*producer],e,root)
  assert r.returncode==0 and b"[full output: lodecut recall " not in r.stdout
  digest=hashlib.sha256(raw).hexdigest()[:32]
  retrieved=call([str(original),"recall",digest,"--full"],e,root)
  assert retrieved.returncode==0 and retrieved.stdout==raw
  printed_recovery(r.stdout,raw,original,e)
 result("hardlink_different_profile_path_is_not_short_alias",hardlink_mismatch)
a.report.parent.mkdir(parents=True,exist_ok=True);a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf-8")
print(json.dumps(report))

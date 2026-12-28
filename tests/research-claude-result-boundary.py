"""Actual shell producer -> native Claude adapter entrypoint, no Claude inference.
Synthetic results and side-effect counters only, never a live hook or user profile.
"""
import argparse,hashlib,json,os,pathlib,re,shutil,subprocess,tempfile
p=argparse.ArgumentParser()
p.add_argument("--exe",required=True,type=pathlib.Path)
p.add_argument("--report",required=True,type=pathlib.Path)
p.add_argument("--detailed-reasons",action="store_true")
a=p.parse_args(); exe=str(a.exe.resolve())
report={"platform":os.name,"binary_sha256":hashlib.sha256(pathlib.Path(exe).read_bytes()).hexdigest(),"cases":[]}
with tempfile.TemporaryDirectory(prefix="lc-post-result-") as d:
 root=pathlib.Path(d)
 fixture="".join("warning: inspect component manually\n" if i==70 else f"inspected project component {i:04d} within the development inventory\n" for i in range(160))
 (root/"fixture.log").write_text(fixture,encoding="ascii")
 (root/"private.env").write_text("FAKE_SYNTHETIC_VALUE=demo\n"+fixture,encoding="ascii")
 (root/"named.log").write_text("token    SYNTHETIC_SAMPLE_ONLY\n"+fixture,encoding="ascii")
 (root/"sample.py").write_text("# synthetic source\n"+fixture.replace("inspected ","# inspected "),encoding="ascii")
 (root/"small.log").write_text("small inventory result\n",encoding="ascii")
 if os.name=="nt":
  shell=[shutil.which("powershell.exe"),"-NoProfile","-Command"]
  prefix="Add-Content -LiteralPath effects.txt 'once'; "
  end="; Write-Output 'inspection complete'"
  cat=lambda file:"Get-Content -LiteralPath "+file
  bad="; [Console]::Error.WriteLine('fixture failure'); exit 7"
  tool="PowerShell"
 else:
  shell=["bash","-c"];prefix="printf 'once\\n' >> effects.txt; "
  end="; printf 'inspection complete\\n'"
  cat=lambda file:"cat "+file
  bad="; printf 'fixture failure\\n' >&2; exit 7"
  tool="Bash"
 plan=[
 ("human",cat("fixture.log")+end,True,"shortened"),
 ("machine","rg --json inventory fixture.log"+end,False,"compound_machine"),
 ("private",cat("private.env")+end,False,"private_command"),
 ("named",cat("named.log")+end,False,"compound_protection_guard" if a.detailed_reasons else "compound_ineligible"),
 ("source",cat("sample.py")+end,False,"compound_source"),
 ("small",cat("small.log")+end,False,"compound_small"),
 ("failed",cat("fixture.log")+bad,False,"producer_failed")]
 for name,body,should_change,reason in plan:
  command=prefix+body
  effect=root/"effects.txt";effect.write_text("",encoding="ascii")
  r=subprocess.run(shell+[command],cwd=root,capture_output=True,timeout=30)
  assert r.returncode==(7 if name=="failed" else 0),(name,r.returncode,r.stderr[:300])
  assert effect.read_text()=="once\n"
  state=root/("state-"+name)
  env={**os.environ,"LODECUT_STATE_DIR":str(state)}
  for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","LODECUT_OBSERVE_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
  event={"session_id":"f99d2c4d-5c02-49c6-a75e-a64d5cbc2f47","cwd":str(root),"permission_mode":"default",
    "hook_event_name":"PostToolUse","tool_name":tool,"tool_input":{"command":command,"description":"synthetic fixture"},
    "tool_response":{"stdout":r.stdout.decode("ascii"),"stderr":r.stderr.decode("ascii"),"interrupted":False,"isImage":False,"exitCode":r.returncode,"extraHostField":{"preserve":True}},
    "tool_use_id":"toolu_fixture_"+name}
  # Verify the prehook does not rewrite/execute the compound command.
  pre={**event,"hook_event_name":"PreToolUse"}
  x=subprocess.run([exe,"claude-hook"],input=json.dumps(pre).encode(),cwd=root,env=env,capture_output=True,timeout=30)
  assert x.returncode==0 and not x.stdout and effect.read_text()=="once\n",(name,x.stdout[:200])
  x=subprocess.run([exe,"claude-hook"],input=json.dumps(event).encode(),cwd=root,env=env,capture_output=True,timeout=30)
  assert x.returncode==0,(name,x.stderr[:200])
  response=json.loads(x.stdout) if x.stdout else {}
  updated=response.get("hookSpecificOutput",{}).get("updatedToolOutput")
  if should_change:
   assert updated is not None,(name,response)
   shown=updated["stdout"].encode()
   assert len(shown)<len(r.stdout) and b"warning: inspect component manually" in shown
   for k,v in event["tool_response"].items():
    if k!="stdout":assert updated[k]==v,(name,k)
   h=hashlib.sha256(r.stdout).hexdigest()[:32]; assert h.encode() in shown
   full=subprocess.run([exe,"--host","claude","recall",h,"--full"],cwd=root,env=env,capture_output=True,timeout=30)
   assert full.returncode==0 and full.stdout==r.stdout
  else:
   assert updated is None,(name,response)
   shown=r.stdout
   assert not list(state.rglob("*.gz")),"protected or raw output was retained"
  assert effect.read_text()=="once\n"
  actual=[]
  for f in state.rglob("portable-observations/*.jsonl"):
   for line in f.read_text().splitlines():
    v=json.loads(line)
    if v.get("kind")=="result":actual.append(v.get("reason"))
  assert actual==[reason],(name,actual,reason)
  report["cases"].append({"case":name,"raw_bytes":len(r.stdout),"view_bytes":len(shown),"reason":reason,
    "once":True,"prehook_unchanged":True,"exact_original_or_raw":True,"exit":r.returncode,"envelope_preserved":True})
a.report.parent.mkdir(parents=True,exist_ok=True)
a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf-8")
print(json.dumps(report))

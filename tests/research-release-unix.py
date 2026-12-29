"""Qualify actual native Unix extracted stable -> candidate -> stable, isolated HOME."""
import argparse, hashlib, json, os, pathlib, shutil, subprocess, tempfile, sys, tarfile
p=argparse.ArgumentParser()
p.add_argument("--candidate",type=pathlib.Path,required=True)
p.add_argument("--stable",type=pathlib.Path,required=True)
p.add_argument("--report",type=pathlib.Path,required=True)
a=p.parse_args()
checks=[]
def check(ok,title):
    assert ok,title
    checks.append(title)
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
with tempfile.TemporaryDirectory(prefix="lodecut-rc-unix-") as d:
    root=pathlib.Path(d);home=root/"home";home.mkdir()
    for name in (".codex",".claude"): (home/name).mkdir()
    user_hooks={"hooks":{"PreToolUse":[{"matcher":"Other","hooks":[{"type":"command","command":"echo user-owned"}]}]}}
    user_settings={"permissions":{"allow":["Bash(npm test)"]},"model":"fixture"}
    hooks=home/".codex/hooks.json";settings=home/".claude/settings.json"
    hooks.write_text(json.dumps(user_hooks));settings.write_text(json.dumps(user_settings))
    def extract(archive,target):
        side=pathlib.Path(str(archive)+".sha256")
        check(sha(archive)==side.read_text().split()[0],f"checksum {archive.name}")
        target.mkdir()
        with tarfile.open(archive) as f:f.extractall(target,filter="data")
        return target/"lodecut"
    old=extract(a.stable,root/"stable");new=extract(a.candidate,root/"candidate")
    env={"HOME":str(home),"PATH":os.environ["PATH"],"LANG":"C.UTF-8","LODECUT_STATE_DIR":str(root/"state")}
    def run(exe,*args):
        r=subprocess.run([str(exe),*map(str,args)],cwd=root,env=env|{"PATH":str(exe.parent)+os.pathsep+env["PATH"]},capture_output=True,timeout=60)
        assert r.returncode==0,(args,r.returncode,r.stdout[-500:],r.stderr[-500:])
        return r.stdout
    cbin=home/".codex/skills/lodecut-output/lodecut";abin=home/".claude/lodecut-output/lodecut"
    run(old,"setup","install","codex","claude")
    check(sha(cbin)==sha(old)==sha(abin),"installed previous native host executables")
    old_hooks=hooks.read_bytes();old_settings=settings.read_bytes()
    run(new,"setup","install","codex","claude")
    check(sha(cbin)==sha(new)==sha(abin),"upgraded exact candidate native host bytes")
    check(old_hooks==hooks.read_bytes() and old_settings==settings.read_bytes(),"upgrade preserves existing hook/settings bytes")
    skill=cbin.parent/"SKILL.md"
    check("--catalog" in skill.read_text() and "--lookup" in skill.read_text(),"native installed Codex guidance contains query modes")
    for h in ("codex","claude"):run(new,"doctor","--host",h)
    checks.append("native targeted doctors pass")
    data=b"".join((json.dumps({"id":str(i),"value":i,"pad":"x"*100})+"\n").encode() for i in range(500))
    source=root/"fixture.ndjson";source.write_bytes(data);witness=root/"once"
    producer=root/"produce.py"
    producer.write_text("from pathlib import Path\nimport sys\nwith open(sys.argv[2],'ab') as f:f.write(b'x')\nsys.stdout.buffer.write(Path(sys.argv[1]).read_bytes())\n")
    spec=json.dumps([["select","id",["27","absent","499"],["value"]]],separators=(",",":"))
    result=run(cbin,"run","--query",spec,"--",sys.executable,"-B",producer,source,witness)
    h=hashlib.sha256(data).hexdigest()[:32]
    check(json.loads(result.splitlines()[0])==[{"fields":["value"],"matches_by_selector":[[[28,[27]]],[],[[500,[499]]]]}] and h.encode() in result and witness.read_bytes()==b"x","installed native host exact batch query and one producer")
    source.write_bytes(b"changed")
    check(run(cbin,"recall",h,"--full")==data,"installed native exact recovery after source changed")
    run(old,"setup","install","codex","claude")
    check(sha(cbin)==sha(old)==sha(abin) and old_hooks==hooks.read_bytes() and old_settings==settings.read_bytes(),"rollback exact stable executables and configuration")
    run(old,"setup","remove","codex","claude")
    check(not cbin.exists() and not abin.exists() and json.loads(hooks.read_text())==user_hooks and json.loads(settings.read_text())==user_settings,"remove preserves user configuration")
    receipt={"version":"1.6.4-dev.1","candidate_sha256":sha(new),"stable_sha256":sha(old),"checks":checks}
a.report.write_text(json.dumps(receipt,indent=2)+"\n")
print(f"PASS {len(checks)} native Unix package upgrade/rollback checks")

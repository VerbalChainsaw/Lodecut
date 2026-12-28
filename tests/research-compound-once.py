"""Research probe: explicitly run a real compound producer once; retain exact stdout.
Synthetic files only. No model calls. Windows uses PowerShell, Linux uses Bash.
Usage: python -B tests/research-compound-once.py --exe <lodecut> --report <json>
"""
import argparse, hashlib, json, os, pathlib, random, re, shlex, shutil, subprocess, tempfile, sys
# Stock comparison: ordinary Python exact stdout capture, no Lodecut.
if len(sys.argv)>3 and sys.argv[1]=="--stock-capture":
    with open(sys.argv[2],"wb") as dest:
        raise SystemExit(subprocess.run(sys.argv[3:],stdout=dest).returncode)
p=argparse.ArgumentParser()
p.add_argument("--exe", required=True)
p.add_argument("--report", type=pathlib.Path, required=True)
p.add_argument("--pick",action="store_true",help="use compact experimental literal selector route")
p.add_argument("--aliases",action="store_true",help="resolve both Lodecut and stock aliases against a disposable PATH")
a=p.parse_args()
exe=str(pathlib.Path(a.exe).resolve())
try:
    import tiktoken
    enc=tiktoken.get_encoding("o200k_base")
except (ImportError,OSError):
    enc=None
def size(x):
    return len(enc.encode(x.decode("utf-8"),disallowed_special=())) if enc else len(x)
def cost(argv,output):
    return size((subprocess.list2cmdline(argv) if os.name=="nt" else shlex.join(argv)).encode())+size(output)
def run(argv,env,root):
    resolved=shutil.which(argv[0],path=env["PATH"]) if not pathlib.Path(argv[0]).is_absolute() else argv[0]
    assert resolved,argv[0]
    return subprocess.run(argv,executable=resolved,cwd=root,env=env,capture_output=True,timeout=30)
def ok(argv,env,root):
    r=run(argv,env,root)
    assert r.returncode==0 and not r.stderr,(r.returncode,r.stderr[:300])
    return r.stdout
def sha(b):return hashlib.sha256(b).hexdigest()
report={"unit":"o200k_base proxy tokens including argv" if enc else "UTF-8 bytes including argv",
        "platform":os.name,"aliases":a.aliases,"mode":"pick" if a.pick else "focus","binary_sha256":sha(pathlib.Path(exe).read_bytes()),"cases":[]}
with tempfile.TemporaryDirectory(prefix="lc-research-once-") as d:
    root=pathlib.Path(d)
    env={**os.environ,"LODECUT_STATE_DIR":str(root/"state")}
    for k in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):env.pop(k,None)
    lc=exe
    python=sys.executable
    if a.aliases:
        bin_dir=root/"bin";bin_dir.mkdir()
        alias=bin_dir/("lodecut.exe" if os.name=="nt" else "lodecut")
        shutil.copy2(exe,alias)
        assert sha(alias.read_bytes())==sha(pathlib.Path(exe).read_bytes())
        env["PATH"]=str(bin_dir)+os.pathsep+env["PATH"]
        assert pathlib.Path(shutil.which("lodecut",path=env["PATH"])).samefile(alias)
        lc="lodecut"
        candidate_python="python" if os.name=="nt" else "python3"
        resolved_python=shutil.which(candidate_python,path=env["PATH"])
        if resolved_python and pathlib.Path(resolved_python).samefile(sys.executable):python=candidate_python
    effect=root/"effects.txt"; data=root/"rows.txt"
    if os.name=="nt":
        producer=root/"fixture.ps1"
        producer.write_text("""param([string]$mode)
$ErrorActionPreference='Stop'
[IO.File]::AppendAllText((Join-Path (Get-Location) 'effects.txt'), ("once" + [Environment]::NewLine))
Write-Output '== first complete source =='
Get-Content -LiteralPath rows.txt
Write-Output '== selected status =='
Get-Content -LiteralPath rows.txt | Select-String -SimpleMatch 'item-0003 ' | ForEach-Object { $_.Line }
if ($mode -eq 'fail') { [Console]::Error.WriteLine('fixture failure'); exit 7 }
""",encoding="ascii")
        base=[shutil.which("powershell.exe"),"-NoProfile","-File",str(producer)]
    else:
        producer=root/"fixture.sh"
        producer.write_text("""set -eu
printf 'once\\n' >> effects.txt
printf '== first complete source ==\\n'
cat rows.txt
printf '== selected status ==\\n'
grep -F 'item-0003 ' rows.txt
if [ "$1" = fail ]; then printf 'fixture failure\\n' >&2; exit 7; fi
""",encoding="ascii")
        base=["bash",str(producer)]
    if a.aliases:
        base=["powershell.exe","-NoProfile","-File","fixture.ps1"] if os.name=="nt" else ["bash","fixture.sh"]
    for n in (96,384,1024):
        rows=[f"item-{i:04d} status=ok count={i*17+4} component=worker-{i%17}" for i in range(n)]
        data.write_text("\n".join(rows)+"\n",encoding="ascii")
        effect.write_text("",encoding="ascii")
        raw=ok(base+["ok"],env,root)
        assert effect.read_text()=="once\n"
        effect.write_text("",encoding="ascii")
        selectors=["--pick","item-0000 ","item-9999 "] if a.pick else ["--focus","--find","item-0000 ","--find","item-9999 "]
        cmd=[lc,"run",*selectors,"--",*base,"ok"]
        view=ok(cmd,env,root)
        assert effect.read_text()=="once\n", "wrapped producer ran other than once"
        assert view!=raw and (b"hits=1,0" if a.pick else b"1=1 2=0") in view
        h=sha(raw)[:32]
        assert h.encode() in view
        if a.pick and a.aliases: assert b"[full output: lodecut recall " in view
        if a.pick and not a.aliases: assert b"[full output: lodecut recall " not in view
        hidden=[i for i in range(1,n) if i != 3 and f"item-{i:04d} ".encode() not in view]
        chosen=random.Random(431+n).sample(hidden,8)
        selectors=[f"item-{i:04d} " for i in chosen]+["item-9999 "]
        # Optimized stock: separate controlled arm captures exactly once to a
        # file, then uses ordinary rg for the same initial and later selectors.
        effect.write_text("",encoding="ascii")
        capture=root/"stock-capture.txt"
        capture_arg=capture.name if a.aliases else str(capture)
        stock=[python,"-B",str(pathlib.Path(__file__).resolve()),"--stock-capture",capture_arg,*base,"ok"]
        stock_stdout=ok(stock,env,root)
        assert not stock_stdout and capture.read_bytes()==raw
        assert effect.read_text()=="once\n"
        rg=["rg" if a.aliases else shutil.which("rg"),"--no-filename","--color","never","-e"]
        first_query=rg+["item-0000 |item-9999 ",capture_arg]
        first=ok(first_query,env,root)
        assert first.splitlines()==[line for line in raw.splitlines() if b"item-0000 " in line]
        late_query=rg+["|".join(re.escape(k) for k in selectors),capture_arg]
        stock_total=cost(stock,stock_stdout)+cost(first_query,first)
        # Stronger stock control: native byte-preserving redirection and initial
        # query in a *single* shell call, then ordinary rg on the captured file.
        native_cost=None; native_inner_cost=None
        if a.aliases:
            effect.write_text("",encoding="ascii")
            native_file=root/"native.txt"
            if os.name=="nt":
                statement="& powershell.exe -NoProfile -File fixture.ps1 ok > native.txt && rg --no-filename --color never -e 'item-0000 |item-9999 ' native.txt"
                native_cmd=["pwsh","-NoProfile","-Command",statement]
            else:
                statement="bash fixture.sh ok > native.txt && rg --no-filename --color never -e 'item-0000 |item-9999 ' native.txt"
                native_cmd=["bash","-c",statement]
            native_first=ok(native_cmd,env,root)
            assert native_file.read_bytes()==raw and native_first.splitlines()==first.splitlines()
            assert effect.read_text()=="once\n"
            native_cost=cost(native_cmd,native_first)
            native_inner_cost=size(statement.encode())+size(native_first)
            native_late_query=rg+["|".join(re.escape(k) for k in selectors),native_file.name]
        # Release late selectors only after first result. Mutate the disposable source
        # to establish that rerunning would retrieve different observations.
        updated=rows[:]
        for i in chosen: updated[i]=updated[i].replace("status=ok","status=changed")
        data.write_text("\n".join(updated)+"\n",encoding="ascii")
        recall=[lc,"recall",h,"--grep","|".join(re.escape(k) for k in selectors)]
        later=ok(recall,env,root)
        expected=[line for line in raw.splitlines() if any(k.encode() in line for k in selectors)]
        assert later.splitlines()==expected and len(expected)==8
        stock_later=ok(late_query,env,root)
        assert stock_later.splitlines()==expected and effect.read_text()=="once\n"
        stock_total+=cost(late_query,stock_later)
        if a.aliases:
            native_later=ok(native_late_query,env,root)
            assert native_later.splitlines()==expected and effect.read_text()=="once\n"
            native_cost+=cost(native_late_query,native_later)
            native_inner_cost+=cost(native_late_query,native_later)
        assert ok([lc,"recall",h,"--full"],env,root)==raw
        assert effect.read_text()=="once\n", "retrieval re-executed producer"
        changed=ok(base+["ok"],env,root)
        assert changed!=raw and effect.read_text()=="once\nonce\n"
        # Failure paths run native commands once and return stdout/stderr and exit exactly.
        effect.write_text("",encoding="ascii")
        fail=run(base+["fail"],env,root)
        assert effect.read_text()=="once\n"
        effect.write_text("",encoding="ascii")
        wrapped_fail=run([*cmd[:-1],"fail"],env,root)
        assert effect.read_text()=="once\n"
        assert fail.returncode==7 and (fail.returncode,fail.stdout,fail.stderr)==(wrapped_fail.returncode,wrapped_fail.stdout,wrapped_fail.stderr)
        report["cases"].append({"rows":n,"raw_sha256":sha(raw),"raw_cost":cost(base+["ok"],raw),
           "view_cost":cost(cmd,view),"batched_retrieval_cost":cost(recall,later),
           "stock_file_first_cost":stock_total,"stock_file_first_exact":True,
           "stock_native_capture_cost":native_cost,"stock_native_inner_command_cost":native_inner_cost,
           "known_facts":1,"late_facts":len(expected),"absent":1,"exact_original":True,
           "producer_once":True,"retrieval_no_reexecution":True,"changed_source_control":True,
           "failure_exact":True})
a.report.parent.mkdir(parents=True,exist_ok=True)
a.report.write_text(json.dumps(report,indent=2)+"\n",encoding="utf-8")
print(json.dumps(report))

"""Real-source standalone search and structured history benchmark, no provider call.
Run in a Lodecut checkout: python tests/standalone-targets.py BINARY
Requires native git and ripgrep. Optional tiktoken measures o200k_base proxies.
Frozen public producer ref is independent of candidate binary/checkout.
"""
import hashlib
import json
import os
import re
import shlex
import subprocess
import sys
import tempfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
exe = str(Path(sys.argv[1]).resolve())
producer_ref = "a1bcb43ccc1a2f0081e6d4227b9c1c24d105c674"
assert subprocess.check_output(["git","rev-parse",producer_ref],cwd=root).decode().strip()==producer_ref
try:
    import tiktoken
    enc = tiktoken.get_encoding("o200k_base")
    def cost(blob): return len(enc.encode(blob.decode("utf-8")))
except ImportError:
    def cost(blob): return None

def arg_cost(args):
    return cost((subprocess.list2cmdline(list(map(str,args))) if os.name=="nt" else shlex.join(list(map(str,args)))).encode("utf8"))

def command(env, *args):
    return subprocess.run([exe, *map(str, args)], cwd=root, env=env, capture_output=True, timeout=45)

def good(result):
    assert result.returncode == 0, (result.returncode, result.stderr[:200])
    return result.stdout

def decode_page(blob):
    # Pages of scalar JSON lexemes, with optional per-column dictionaries.
    lines = blob.decode("utf-8").splitlines()
    match = re.fullmatch(r"Paged records (\d+)-(\d+) of (\d+); keys (.+); '-' unquoted = missing", lines[0])
    assert match, lines[0]
    first, last, total = map(int, match.groups()[:3])
    keys = json.loads(match[4])
    dictionaries = {}
    decoder = json.JSONDecoder()
    rows = []
    for line in lines[1:]:
        found = re.fullmatch(r"D(\d+):(\[.*\])", line)
        if found:
            dictionaries[int(found[1])] = json.loads(found[2])
            continue
        if line.startswith("[full output:") or line.startswith("[next rows:"):
            continue
        if not line.startswith("["): continue
        row = {}
        at = 1
        for col, key in enumerate(keys):
            if line[at] == "@":
                ref = re.match(r"@(\d+)", line[at:])
                assert ref
                row[key] = dictionaries[col][int(ref[1])]
                at += len(ref[0])
            elif line[at] == "-" and line[at+1] in ",]":
                at += 1
            else:
                row[key], at = decoder.raw_decode(line, at)
            assert line[at] == ("]" if col == len(keys)-1 else ",")
            at += 1
        assert at == len(line)
        rows.append(row)
    assert len(rows) == last-first+1
    return first,last,total,rows

def check_exact(env, raw, view):
    key = re.search(rb"recall ([a-f0-9]{32}) --full", view)[1].decode()
    assert key == hashlib.sha256(raw).hexdigest()[:32]
    assert good(command(env,"recall",key,"--full")) == raw
    return key

with tempfile.TemporaryDirectory(prefix="lc-targets-") as temp:
    temp = Path(temp)
    env = {**os.environ,"LODECUT_STATE_DIR":str(temp/"state")}
    for key in ("LODECUT_DISABLE","LODECUT_RECALL_DISABLE","RTK_RECALL","RTK_TEE"):
        env.pop(key,None)
    # Materialize only the four public source blobs at the historical ref.
    # No checkout switching, repo writes, or dependence on a moving worktree.
    frozen = temp/"producer"/"Lodecut-public-source"
    frozen.mkdir(parents=True)
    names=("native_state.go","platform_windows.go","platform_unix.go","storage_report.go")
    for name in names:
        (frozen/name).write_bytes(subprocess.check_output(["git","show",producer_ref+":src/"+name],cwd=root))
    targets=[str(frozen/name) for name in names]
    args = ["rg","--no-heading","--color","never","--sort","path","-n","return",*targets]
    raw = subprocess.check_output(args,cwd=root)
    view = good(command(env,"run","--search","--",*args))
    assert len(view) < len(raw) and b"@LDC-RG-" in view
    key = check_exact(env,raw,view)
    gold = next(line for line in raw.splitlines() if b"return nativeFilesystem(resolved)" in line)
    recall = good(command(env,"recall",key,"--grep",r"return nativeFilesystem\(resolved\)"))
    assert gold in recall
    search = {"raw_bytes":len(raw),"view_bytes":len(view),"raw_tokens":cost(raw),"view_tokens":cost(view),"one_lookup_tokens":cost(recall),"exact":True}
    if cost(raw) is not None:
        search["raw_route_proxy"]=cost(raw)+arg_cost(args)
        search["compact_route_proxy"]=cost(view)+arg_cost([exe,"run","--search","--",*args])+cost(recall)+arg_cost([exe,"recall",key,"--grep",r"return nativeFilesystem\(resolved\)"])

    producer = temp/"history.py"
    producer.write_text("""import json,subprocess,sys
rows=[]
for line in subprocess.check_output(['git','log','-n','160','--format=%h%x09%ad%x09%s','--date=short','a1bcb43ccc1a2f0081e6d4227b9c1c24d105c674']).decode('utf-8').splitlines():
    commit,day,subject=line.split('\\t',2)
    rows.append({'commit_id':commit,'commit_date':day,'commit_subject':subject})
sys.stdout.buffer.write(('\\n'.join(json.dumps(row,ensure_ascii=False,separators=(',',':')) for row in rows)+'\\n').encode('utf-8'))
if len(sys.argv)>1: sys.exit(7)
""",encoding="utf-8")
    args = [sys.executable,str(producer)]
    raw = subprocess.check_output(args,cwd=root)
    rows = [json.loads(line) for line in raw.splitlines()]
    assert good(command(env,"run","--",*args)) == raw # machine-facing default
    view = good(command(env,"run","--pages","--",*args))
    key = check_exact(env,raw,view)
    reconstructed = []
    page = view
    page_count = 0
    aggregate_cost = arg_cost([exe,"run","--pages","--",*args]) if cost(view) is not None else None
    while True:
        first,last,total,decoded = decode_page(page)
        assert first == len(reconstructed)+1 and total == len(rows)
        reconstructed.extend(decoded)
        page_count += 1
        if aggregate_cost is not None: aggregate_cost += cost(page)
        next_page = re.search(rb"recall ([a-f0-9]{32}) (--table(?:-dict)?-page) (\d+)\]",page)
        if not next_page:
            assert last == total
            break
        args_page = [group.decode() for group in next_page.groups()]
        if aggregate_cost is not None: aggregate_cost += arg_cost([exe,"recall",*args_page])
        page = good(command(env,"recall",*args_page))
        assert page_count < 100
    assert reconstructed == rows and len(rows)==114
    # Only reveal the second fact after page one; choose a later unique row.
    later=rows[95]
    assert later["commit_id"].encode() not in view
    later_recall=good(command(env,"recall",key,"--grep",later["commit_id"]))
    assert raw.splitlines()[95] in later_recall
    failed = command(env,"run","--pages","--",*args,"fail")
    assert failed.returncode == 7 and failed.stdout == raw
    assert good(command(env,"run","--raw","--",*args)) == raw
    assert command(env,"run","--pages","--search","--",*args).returncode == 2
    opportunities=good(command(env,"savings","--opportunities")).decode()
    assert "explicit_search_reduced" in opportunities and "explicit_pages_reduced" in opportunities and "producer_failed" in opportunities
    history = {"records":len(rows),"raw_bytes":len(raw),"raw_tokens":cost(raw),"first_view_bytes":len(view),"first_view_tokens":cost(view),"all_pages_including_recall_args":aggregate_cost,"pages":page_count,"exact_all_fields_and_order":True,"failed_result_raw":True,"withheld_fact_recovered":True}
    if cost(raw) is not None:
        history["raw_route_proxy"]=cost(raw)+arg_cost(args)
        history["selective_route_proxy"]=cost(view)+arg_cost([exe,"run","--pages","--",*args])+cost(later_recall)+arg_cost([exe,"recall",key,"--grep",later["commit_id"]])
    # Real mixed inspection: frozen source grep plus pinned plain Git history.
    # Ask for the initial source fact; the historically last hash is revealed only later.
    compound=temp/"compound.py"
    compound.write_text("import sys,subprocess\nprint('=== source ===',flush=True)\nprint(subprocess.check_output(['rg','--no-heading','--color','never','--sort','path','-n','return',*sys.argv[1:]]).decode('utf8').expandtabs(4),end='',flush=True)\nprint('=== history ===',flush=True)\nsubprocess.run(['git','log','-n','114','--format=%h %s','"+producer_ref+"'],check=True)\n",encoding="utf8")
    args2=[sys.executable,str(compound),*targets]
    raw2=subprocess.check_output(args2,cwd=root)
    tail=raw2.splitlines()[-1]
    focus_args=[exe,"run","--focus","--find","return nativeFilesystem(resolved)","--",*args2]
    compact=good(command(env,*focus_args[1:]))
    handle=check_exact(env,raw2,compact)
    assert b"return nativeFilesystem(resolved)" in compact and tail not in compact
    tail_id=tail.split(b" ",1)[0].decode()
    follow=good(command(env,"recall",handle,"--grep",tail_id))
    assert tail in follow
    mixed={"raw_bytes":len(raw2),"view_bytes":len(compact),"raw_tokens":cost(raw2),"first_view_tokens":cost(compact),"withheld_tail_exact":True}
    if cost(raw2) is not None:
        mixed["raw_route_proxy"]=cost(raw2)+arg_cost(args2)
        mixed["compact_route_proxy"]=cost(compact)+arg_cost(focus_args)+cost(follow)+arg_cost([exe,"recall",handle,"--grep",tail_id])
    tiny=[sys.executable,"-c","print(123)"]
    tiny_raw=subprocess.check_output(tiny,cwd=root)
    assert good(command(env,"run","--",*tiny))==tiny_raw
    controls={"tiny_raw":True,"failed_raw":True}
    if cost(tiny_raw) is not None:
        controls["tiny_plain_proxy"]=cost(tiny_raw)+arg_cost(tiny)
        controls["tiny_wrapped_proxy"]=cost(tiny_raw)+arg_cost([exe,"run","--",*tiny])
    print(json.dumps({"producer_ref":producer_ref,"search":search,"history":history,"compound":mixed,"controls":controls},indent=2))

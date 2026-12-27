"""Real-source standalone search and structured history benchmark, no provider call.
Run in a Lodecut checkout: python tests/standalone-targets.py BINARY
Requires native git and ripgrep. Optional tiktoken measures o200k_base proxies.
"""
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
exe = str(Path(sys.argv[1]).resolve())
try:
    import tiktoken
    enc = tiktoken.get_encoding("o200k_base")
    def cost(blob): return len(enc.encode(blob.decode("utf-8")))
except ImportError:
    def cost(blob): return None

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
    targets = [str(root/"src"/name) for name in ("native_state.go","platform_windows.go","platform_unix.go","storage_report.go")]
    args = ["rg","--no-heading","--color","never","--sort","path","-n","return",*targets]
    raw = subprocess.check_output(args,cwd=root)
    view = good(command(env,"run","--search","--",*args))
    assert len(view) < len(raw) and b"@LDC-RG-" in view
    key = check_exact(env,raw,view)
    gold = next(line for line in raw.splitlines() if b"return nativeFilesystem(resolved)" in line)
    recall = good(command(env,"recall",key,"--grep",r"return nativeFilesystem\(resolved\)"))
    assert gold in recall
    search = {"raw_bytes":len(raw),"view_bytes":len(view),"raw_tokens":cost(raw),"view_tokens":cost(view),"one_lookup_tokens":cost(recall),"exact":True}

    producer = temp/"history.py"
    producer.write_text("""import json,subprocess,sys
rows=[]
for line in subprocess.check_output(['git','log','-n','160','--format=%h%x09%ad%x09%s','--date=short']).decode('utf-8').splitlines():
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
    aggregate_cost = 0 if cost(view) is not None else None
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
        if aggregate_cost is not None: aggregate_cost += cost(("recall "+" ".join(args_page)).encode())
        page = good(command(env,"recall",*args_page))
        assert page_count < 100
    assert reconstructed == rows
    failed = command(env,"run","--pages","--",*args,"fail")
    assert failed.returncode == 7 and failed.stdout == raw
    assert good(command(env,"run","--raw","--",*args)) == raw
    assert command(env,"run","--pages","--search","--",*args).returncode == 2
    opportunities=good(command(env,"savings","--opportunities")).decode()
    assert "explicit_search_reduced" in opportunities and "explicit_pages_reduced" in opportunities and "producer_failed" in opportunities
    history = {"records":len(rows),"raw_bytes":len(raw),"raw_tokens":cost(raw),"first_view_bytes":len(view),"first_view_tokens":cost(view),"all_pages_including_recall_args":aggregate_cost,"pages":page_count,"exact_all_fields_and_order":True,"failed_result_raw":True}
    print(json.dumps({"search":search,"history":history},indent=2))

"""Controlled evidence arm: actual producer outputs and exact retrieval, no model calls.
python tests/prepare-native-evidence.py FIXTURE ORACLE OUTPUT_DIR
"""
import json,re,subprocess,sys
from pathlib import Path
fixture=Path(sys.argv[1]);gold=json.loads(Path(sys.argv[2]).read_text(encoding="utf-8-sig"));out=Path(sys.argv[3])
cfg_path=fixture/"driver.json";cfg=json.loads(cfg_path.read_text());cfg["arms"].update({"D1":"raw","D2":"compact","E1":"compact","E2":"raw"});cfg_path.write_text(json.dumps(cfg))
for trial in ("D1","D2","E1","E2"):
    dest=out/f"{trial}-evidence.json"
    if dest.exists():raise SystemExit("Do not overwrite a fixed trial")
    def run(*args):
        result=subprocess.run([sys.executable,str(fixture/"run.py"),trial,*args],cwd=fixture,capture_output=True,timeout=45)
        assert result.returncode==0,(args,result.stderr[:200]);return result.stdout.decode("utf8")
    blocks={name:run(name) for name in ("search","history","compound","tiny")}
    selected=[];all_pages=[]
    if cfg["arms"][trial]=="compact":
        h=re.search(r"recall ([a-f0-9]{32}) --full",blocks["history"])[1]
        m=re.search(r"recall ([a-f0-9]{32}) --full",blocks["compound"])[1]
        for cid in (gold["follow"]["row96_id"],gold["follow"]["row114_id"]):
            data=run("recall",h,"--grep",cid);assert cid in data
            selected.append({"command":"recall "+h+" --grep "+cid,"text":data})
        # The user supplies the known ID for this specific line; targeted exact retrieval
        # is the controlled selective path, not a claim of model-driven query choice.
        cid=gold["follow"]["compound_tail"].split(" ",1)[0]
        tail=run("recall",m,"--grep",cid);assert gold["follow"]["compound_tail"] in tail
        selected.append({"command":"recall "+m+" --grep "+cid,"text":tail})
        page=blocks["history"]
        while True:
            n=re.search(r"recall ([a-f0-9]{32}) (--table(?:-dict)?-page) (\d+)\]",page)
            if not n:break
            argv=n.groups();page=run("recall",*argv)
            all_pages.append({"command":"recall "+" ".join(argv),"text":page})
            assert len(all_pages)<20
    dest.write_text(json.dumps({"trial":trial,"initial":blocks,"selective":selected,"exhaustive":all_pages},ensure_ascii=False),encoding="utf8")
    print(trial,cfg["arms"][trial],sum(len(v.encode()) for v in blocks.values()),sum(len(x["text"].encode()) for x in selected),sum(len(x["text"].encode()) for x in all_pages))

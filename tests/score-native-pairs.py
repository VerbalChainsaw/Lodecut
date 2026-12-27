"""Score exact answers and native journal counter coverage, without guessing.
python tests/score-native-pairs.py REPORT_DIRECTORY
Prints aggregate numeric results and mismatch keys only; no session IDs or paths.
"""
import json,re,sys
from pathlib import Path
root=Path(sys.argv[1])
gold=json.loads((root/"oracle.json").read_text(encoding="utf-8-sig"))
keys=("inputTokens","cacheReadTokens","cacheWriteTokens","outputTokens","totalTokens")
sel={k:v for k,v in gold["follow"].items() if k!="all_ids"}
expected={"initial":gold["initial"],"withheld-and-exhaustive":gold["follow"],"selective":sel,"exhaustive":{"all_ids":gold["follow"]["all_ids"]}}
modes={"A1":"raw","A2":"compact","B1":"compact","B2":"raw","C1":"raw","C2":"compact","D1":"raw","D2":"compact","E1":"compact","E2":"raw","F1":"raw","F2":"compact","G1":"compact","G2":"raw"}
holdout=json.loads((root/"holdout-oracle.json").read_text(encoding="utf-8-sig")) if (root/"holdout-oracle.json").exists() else {}
def parse(s):
    if not isinstance(s,str):return {}
    try:return json.loads(s)
    except ValueError:
        match=re.fullmatch(r"\s*```(?:json)?\s*(.*?)\s*```\s*",s,re.S)
        if match:
            try:return json.loads(match[1])
            except ValueError:pass
    return {}
def score(answer,g):
    right=0;total=0;wrong=[]
    for k,v in g.items():
        actual=answer.get(k) if isinstance(answer,dict) else None
        if isinstance(v,list):
            total+=len(v)+1
            if isinstance(actual,list):
                right+=int(len(actual)==len(v))
                n=sum(a==b for a,b in zip(actual,v));right+=n
                if n!=len(v) or len(actual)!=len(v):wrong.append(f"{k}: {n}/{len(v)} correct ordered positions; length {len(actual)}")
            else:wrong.append(f"{k}: missing array")
        else:
            total+=1;right+=int(isinstance(answer,dict) and k in answer and actual==v)
            if not isinstance(answer,dict) or k not in answer or actual!=v:wrong.append(k)
    return right,total,wrong
trials=[]
for t,arm in modes.items():
    path=root/f"{t}.json"
    if not path.exists():continue
    r=json.loads(path.read_text(encoding="utf-8-sig"));data=[];total={k:0 for k in keys};unknown=False
    for q in r["requests"]:
        usage=q.get("usage");valid=isinstance(usage,dict) and all(isinstance(usage.get(k),int) and usage[k]>=0 for k in keys) and usage["totalTokens"]==sum(usage[k] for k in keys[:-1])
        if valid:
            for k in keys: total[k]+=usage[k]
        else:unknown=True
        n,den,wrong=score(parse(q.get("answer")),(holdout if t.startswith(("F","G")) else expected)[q["label"]])
        # The controlled development selective prompt gives both IDs explicitly.
        # Keep historical full scores, but separately score the non-anchor fields.
        anchors={k:sel[k] for k in ("row96_id","row114_id")} if t.startswith(("D","E")) and q["label"]=="selective" else {}
        anchor_right,anchor_total,_=score(parse(q.get("answer")),anchors)
        data.append(dict(lookup_anchor_correct=anchor_right,lookup_anchor_total=anchor_total,non_anchor_correct=n-anchor_right,non_anchor_total=den-anchor_total,label=q["label"],reason=q.get("reason"),answers_correct=n,answers_total=den,mismatch=wrong,tool_calls=len(q.get("calls",[])),assistant_messages=q.get("assistantMessages"),usage=usage if valid else None))
    trials.append(dict(trial=t,arm=arm,mode=r.get("mode","autonomous-native"),turns=len(data),scored_correct=sum(q["answers_correct"] for q in data),scored_total=sum(q["answers_total"] for q in data),lookup_anchor_correct=sum(q["lookup_anchor_correct"] for q in data),lookup_anchor_total=sum(q["lookup_anchor_total"] for q in data),non_anchor_correct=sum(q["non_anchor_correct"] for q in data),non_anchor_total=sum(q["non_anchor_total"] for q in data),usage=None if unknown else total,estimated_usd_offpeak=None if unknown or total["cacheWriteTokens"] else (total["inputTokens"]*.15+total["cacheReadTokens"]*.003+total["outputTokens"]*.60)/1e6,details=data))
print(json.dumps({"trials":trials},indent=2))

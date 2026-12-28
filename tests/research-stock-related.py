"""Reference stock capture/query; no Lodecut, no AI, original stored once."""
import json, pathlib, sys
mode, source = sys.argv[1:3]
p=pathlib.Path(source)
if mode=="capture":
    # Store the single producer output, then show schema; never rerun the producer.
    import subprocess
    data=subprocess.check_output(sys.argv[3:])
    p.write_bytes(data)
    rows=[json.loads(l) for l in data.splitlines() if l.strip()]
    print(json.dumps({"records":len(rows),"fields":list(dict.fromkeys(k for r in rows for k in r))},separators=(",",":")))
elif mode=="query":
    rows=[json.loads(l) for l in p.read_bytes().splitlines() if l.strip()]
    ops=json.loads(sys.argv[3])
    out=[]
    for kind,pred,*extra in ops:
        seed=[(i,r) for i,r in enumerate(rows,1) if all(type(r.get(k)) is str and r[k]==v for k,v in pred)]
        matches=seed
        item={}
        if kind=="related":
            join,fields=extra
            assert all(type(r.get(join)) is str for _,r in seed)
            values={r[join] for _,r in seed}
            matches=[(i,r) for i,r in enumerate(rows,1) if type(r.get(join)) is str and r[join] in values]
            item["seed_hits"]=len(seed)
        elif kind=="get":fields=extra[0]
        item["hits"]=len(matches)
        if kind!="count":
            item["rows"]=[{"ordinal":i,"values":{k:r[k] for k in fields if k in r}} for i,r in matches]
        out.append(item)
    print(json.dumps(out,separators=(",",":"),sort_keys=True,ensure_ascii=False))
else:raise SystemExit("capture or query")

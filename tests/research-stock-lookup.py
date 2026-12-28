"""Optimized stock direct query of an existing captured NDJSON file."""
import json,sys
data=[json.loads(line) for line in open(sys.argv[1],encoding="utf8") if line.strip()]
ops=json.loads(sys.argv[2])
out=[]
for op in ops:
 kind,where=op[:2]
 matched=[(i+1,r) for i,r in enumerate(data) if all(isinstance(r.get(k),str) and r[k]==v for k,v in where)]
 result={"hits":len(matched)}
 if kind=="get":result["rows"]=[{"ordinal":i,"values":{k:r[k] for k in op[2] if k in r}} for i,r in matched]
 out.append(result)
# Same exact JSON equality as candidate lookup; no model needed.
print(json.dumps(out,ensure_ascii=False,separators=(",",":"),sort_keys=True))

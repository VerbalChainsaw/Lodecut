"""Plain Python stock control: exact compact dictionary projection of captured NDJSON."""
import json,sys
from collections import Counter
rows=[json.loads(x) for x in open(sys.argv[1],encoding="utf8") if x.strip()]
keys=list(rows[0]);field=sys.argv[2];selectors=sys.argv[3:]
assert field in keys and all(list(r)==keys for r in rows)
selected=[(i+1,r) for i,r in enumerate(rows) if r[field] in selectors]
d={}
for j,k in enumerate(keys):
 vals=[r[k] for _,r in selected]
 if vals and all(isinstance(v,str) for v in vals):
  repeat=[v for v,n in Counter(vals).items() if n>1 and len(v)>4]
  if repeat:d[j]=repeat
print(json.dumps({"keys":keys,"hits":[sum(r[field]==v for r in rows) for v in selectors],
 "rows":[[i,*[d[j].index(r[k]) if j in d and r[k] in d[j] else r[k] for j,k in enumerate(keys)]] for i,r in selected],"dict":d},ensure_ascii=False,separators=(",",":")))

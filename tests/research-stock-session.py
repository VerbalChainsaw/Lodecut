"""Optimized stock counterpart: deterministic one-shot and retained queries."""
import json, pathlib, sys, subprocess
from collections import Counter
def lookup(rows,ops):
 out=[]
 for kind,pred,*extra in ops:
  matches=[(i,r) for i,r in enumerate(rows,1) if all(type(r.get(k)) is str and r[k]==v for k,v in pred)]
  item={}
  if kind=="related":
   join,fields=extra
   if not all(type(r.get(join)) is str for _,r in matches):raise ValueError("invalid join")
   item["seed_hits"]=len(matches)
   keys={r[join] for _,r in matches}
   matches=[(i,r) for i,r in enumerate(rows,1) if type(r.get(join)) is str and r[join] in keys]
  elif kind=="get":fields=extra[0]
  item["hits"]=len(matches)
  if kind=="sum":
   fields=extra[0]
   if not all(type(r.get(k)) is int for _,r in matches for k in fields):raise ValueError("invalid integer")
   item["sums"]={k:sum(r[k] for _,r in matches) for k in fields}
  elif kind=="group":
   field=extra[0]
   if not all(type(r.get(field)) is str for _,r in matches):raise ValueError("invalid string")
   item["groups"]=[[k,v] for k,v in Counter(r[field] for _,r in matches).items()]
  elif kind!="count":
   item["rows"]=[{"ordinal":i,"values":{k:r[k] for k in fields if k in r}} for i,r in matches]
  out.append(item)
 return out
def parse(data):
 return json.loads(data) if data.lstrip().startswith(b"[") else [json.loads(l) for l in data.splitlines() if l.strip()]
def main():
 mode,source=sys.argv[1:3];p=pathlib.Path(source)
 if mode=="capture":
  data=subprocess.check_output(sys.argv[3:]);p.write_bytes(data);rows=parse(data)
  result={"records":len(rows),"fields":list(dict.fromkeys(k for r in rows for k in r))}
 elif mode=="once":
  ops=json.loads(sys.argv[3]);data=subprocess.check_output(sys.argv[4:]);p.write_bytes(data);result=lookup(parse(data),ops)
 elif mode=="query":result=lookup(parse(p.read_bytes()),json.loads(sys.argv[3]))
 else:raise ValueError(mode)
 print(json.dumps(result,separators=(",",":"),sort_keys=True,ensure_ascii=False))
if __name__=="__main__":main()

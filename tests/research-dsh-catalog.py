"""One historical synthetic native Flash session, without starting the stopped host.
Read only its exact settled request header. No full schemas, prompts, or IDs exported.
"""
import argparse,hashlib,json,pathlib,re
import zstandard
p=argparse.ArgumentParser();p.add_argument("--receipt",type=pathlib.Path,required=True);p.add_argument("--report",type=pathlib.Path,required=True);a=p.parse_args()
rec=json.loads(a.receipt.read_text(encoding="utf-8-sig"));req=rec["requests"][0];sid=rec["sessionId"]
assert re.fullmatch(r"session-maxwell-[A-Za-z0-9_-]+",sid)
root=pathlib.Path.home()/".dsh"/"sessions"
files=[d/sid/"session.v4.jsonl.zstd" for d in root.iterdir() if d.is_dir() and (d/sid/"session.v4.jsonl.zstd").is_file()]
assert len(files)==1,"historical session not uniquely located"
assert not files[0].is_symlink() and files[0].stat().st_size<4*1024*1024
with files[0].open("rb") as f,zstandard.ZstdDecompressor().stream_reader(f,read_across_frames=True) as z:
    raw=z.read(16*1024*1024+1);assert len(raw)<16*1024*1024
events=[json.loads(l) for l in raw.splitlines() if l.strip()]
events=[e for e in events if isinstance(e.get("seq"),int) and e["seq"]>=req["floor"]]
v=sorted(events,key=lambda e:e["seq"])
prompt=next(e for e in v if e["type"]=="user/message" and e.get("data",{}).get("source",{}).get("rpcId")==req["requestId"])
start=next(e for e in reversed(v) if e["type"]=="turn/start" and e["seq"]<prompt["seq"])
end=next(e for e in v if e["type"]=="turn/end" and e.get("data",{}).get("turn")==start.get("data",{}).get("turn") and e["seq"]>prompt["seq"])
header=next(e["data"]["header"] for e in v if e["type"]=="request/header" and start["seq"]<=e["seq"]<=end["seq"])
assert header["config"]["provider"]=="deepseek-official" and header["config"]["model"]=="deepseek-flash"
tools=header["tools"];assert len(tools)==222
name=lambda t:t.get("name",t.get("function",{}).get("name"))
assert len(set(map(name,tools)))==len(tools)
shell=[t for t in tools if name(t)=="pwsh"];assert len(shell)==1
def packed(t):return json.dumps(t,ensure_ascii=False,separators=(",",":")).encode()
full,single=packed(tools),packed(shell)
known={"addition-only","in-history","leading-only"}
mode=header.get("config",{}).get("toolUpdate") or header.get("modelInfo",{}).get("toolUpdate") or header.get("toolUpdate")
try:
 import tiktoken
 enc=tiktoken.get_encoding("o200k_base")
 proxy=[len(enc.encode(b.decode(),disallowed_special=())) for b in (full,single)]
except (ImportError,OSError):proxy=None;enc=None
# Only generic source categories and measured sizes, never message text.
text_stats={}
for e in v:
 if not start["seq"]<=e["seq"]<=end["seq"] or e["type"] not in ("system/message","user/message"):continue
 d=e["data"].get("message",e["data"]); kind=d.get("source",{}).get("kind","unknown")
 if kind not in {"system-prompt","agent-instructions","runtime-context","skill-catalog","system","user","rpc","unknown"}:kind="other"
 key=e["type"]+"/"+kind
 totals=text_stats.setdefault(key,{"utf8_bytes":0,"o200k_proxy_tokens":0 if enc else None})
 for block in d.get("content",[]):
  text=block.get("text")
  if isinstance(text,str):
   totals["utf8_bytes"]+=len(text.encode())
   if enc:totals["o200k_proxy_tokens"]+=len(enc.encode(text,disallowed_special=()))
out={"text_source_sizes":text_stats,"source":"already-settled A1 native synthetic benchmark, Dec 27",
     "provider":"deepseek-official","model":"deepseek-flash","full_tools":len(tools),
     "full_schema_bytes":len(full),"shell_schema_bytes":len(single),"shell_tools":len(shell),
     "schema_proxy_tokens_o200k_full_shell":proxy,
     "deferred_flags_in_historical_header":sum(bool(t.get("deferLoading") or t.get("defer_loading") or t.get("function",{}).get("defer_loading")) for t in tools),
     "recorded_tool_update":mode if mode in known else None,
     "native_route_metadata_verified":mode in known,
     "subset_counterfactual_not_loaded":True,"new_inference":False,
     "original_header_sha256":hashlib.sha256(full).hexdigest()}
a.report.write_text(json.dumps(out,indent=2)+"\n",encoding="utf-8");print(json.dumps(out))

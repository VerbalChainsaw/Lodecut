"""Paired workload audit for a native RTK-Codex executable. No live profile writes."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import shutil
import statistics
import subprocess
import tempfile
import time
from pathlib import Path

import tiktoken
from fixtures import BUILD_CASES, BUILD_FILES, AUTO_FILES, ROUTINE_FILES, write_fixtures, run_stress, run_auto_stress

REPO = Path(__file__).resolve().parents[2]
SAVED = REPO / "outputs/reports/fidelity-audit-2026-12-21/evidence"
PS = shutil.which("pwsh.exe") or shutil.which("pwsh")
ENC = tiktoken.get_encoding("o200k_base")
HINT = re.compile(rb"\[full output: (.*?)\brecall ([a-f0-9]{16,64})(?: --full)?\]", re.I)
DIAGNOSTIC = re.compile(r"(?i)\b(?:fail(?:ed|ure|ures)?|warn(?:ing|ings)?|errors?|fatal|panic|traceback|exception|caused by|assertion)\b")
TEE_CASES = {
    "Node verbose pass", "Node verbose fail", "Node noisy fail Tee", "pytest verbose pass",
    "pytest verbose fail", "Go test pass", "Go test fail", "TypeScript failure",
    "npm build failure", "TypeScript success"
}

def decode(data):
    return data.decode("utf-8", "replace")

def normalized(data):
    return decode(data).replace("\r\n", "\n").replace("\ufeff", "")

def canonical(data):
    text = normalized(data)
    text = re.sub(r"(?i)\b\d+(?:\.\d+)?\s*(?:ms|seconds?|s)(?=\)|\s|$)", "<TIME>", text)
    return re.sub(r"\(cached\)", "(<TIME>)", text).strip()

def tokens(data):
    return len(ENC.encode_ordinary(decode(data)))

def sha(data):
    return hashlib.sha256(data).hexdigest()

def expand_view(data):
    """Independent decoder of the documented visible formats, never reads recall."""
    text = normalized(data)
    supplement = "[Original terminal output]\n"
    compact = "[Compact terminal output]\n"
    headline = "[Large terminal output: exact original retained for narrow recovery]"
    if headline in text:
        prefix=text.split(headline,1)[0].removesuffix("\n")
        if supplement in text:
            return prefix+text.split(supplement,1)[1], []
        if compact in text:
            text=prefix+text.split(compact,1)[1]
    # Hints are metadata; remove the extra separator introduced by the renderer.
    text = re.sub(r"\n\[full output: .*?\brecall [a-f0-9]{16,64}(?: --full)?\]\n?\Z", "", text)
    lines = text.splitlines(keepends=True)
    out = []
    errors = []
    refs = {}
    if lines and lines[0].startswith("[Git log:"):
        i = 1
        while i < len(lines) and lines[i].strip():
            m = re.fullmatch(r"(@A\d+) = (Author: .+)\n?", lines[i])
            if not m:
                errors.append("Invalid Git dictionary")
                break
            refs[m[1]] = m[2]
            i += 1
        lines = lines[i+1:]
    i = 0
    while i < len(lines):
        line = lines[i]
        clean = line.rstrip("\n")
        m = re.fullmatch(r"\[x(\d+)\]", clean)
        block = re.fullmatch(r"\[previous (\d+) lines x(\d+) total\]", clean)
        numeric = re.fullmatch(r"\[(\d+) ordered progress records; template uses numbered fields, substitute exact values below\]", clean)
        go = re.match(r"\[Go package PASS: (\d+) rows", clean)
        cargo = re.match(r"\[Cargo PASS: (\d+) rows", clean)
        author = re.fullmatch(r"Author: (@A\d+)", clean)
        if m or block:
            width = int(block[1]) if block else 1
            count = int(block[2]) if block else int(m[1])
            if width <= 0 or width > len(out) or count < 2 or count > 65536 or width*count > 65536:
                errors.append("Invalid repeat marker")
                break
            out.extend(out[-width:] * (count-1))
        elif numeric:
            count = int(numeric[1])
            if i+3 >= len(lines):
                errors.append("Truncated numeric header")
                break
            template, shape = lines[i+1].rstrip("\n"), lines[i+2]
            placeholders = [int(x) for x in re.findall(r"\{(\d+)\}", template)]
            col = max(placeholders or [0])
            i += 3
            vals = []
            while i < len(lines) and lines[i].strip() != "[end progress records]":
                if col == 1:
                    vals.extend([[x] for x in lines[i].split()])
                else:
                    vals.append(lines[i].split())
                i += 1
            if i == len(lines) or len(vals) != count or col < 1 or any(len(r) != col or not all(x.isascii() and x.isdigit() for x in r) for r in vals):
                errors.append("Numeric field count, content or terminator mismatch")
                break
            for row in vals:
                out.append(re.sub(r"\{(\d+)\}", lambda a: row[int(a[1])-1], template)+"\n")
        elif go or cargo:
            n = int((go or cargo)[1])
            if i+n >= len(lines):
                errors.append("Missing pass records")
                break
            for member in lines[i+1:i+1+n]:
                out.append("ok "+member if go else "test "+member.rstrip("\n")+" ... ok\n")
            i += n
        elif author and refs:
            if author[1] not in refs:
                errors.append("Invalid author reference")
                break
            out.append(refs[author[1]]+"\n")
        else:
            out.append(line)
        i += 1
    return "".join(out), errors

class Audit:
    def __init__(self, exe, out, scratch):
        self.exe, self.out, self.scratch = exe, out, scratch
        self.env = dict(os.environ, CODEX_RTK_STATE_DIR=str(scratch/"state"),
                        PYTEST_DISABLE_PLUGIN_AUTOLOAD="1", NO_COLOR="1", CI="1",
                        FORCE_COLOR="0", GO111MODULE="on", GOTOOLCHAIN="local",
                        GIT_OPTIONAL_LOCKS="0", GIT_TERMINAL_PROMPT="0",
                        GIT_PAGER="cat", GIT_CONFIG_COUNT="1",
                        GIT_CONFIG_KEY_0="core.quotepath", GIT_CONFIG_VALUE_0="false")
        for k in ("NODE_TEST_CONTEXT", "CODEX_RTK_DISABLE", "CODEX_RTK_RECALL_DISABLE", "CODEX_RTK_UPSTREAM_FILTER"):
            self.env.pop(k, None)
        self.results = {}
        for group in ("git","build","same-run-tee","stress","routine-fixture"):
            saved=out/(group+".json")
            if saved.exists():self.results[group]=json.loads(saved.read_text(encoding="utf8"))
        self.hint_verified = any(row.get("printed_recovery_verified",False) for items in self.results.values() for row in items)

    def call(self, argv, cwd=None, data=None, env=None, limit=90):
        start = time.perf_counter()
        p = subprocess.run([str(a) for a in argv], cwd=cwd or self.scratch, env=env or self.env,
                           input=data, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=limit)
        return p.returncode, p.stdout, round((time.perf_counter()-start)*1000, 2)

    def shell(self, command, cwd, env):
        return self.call([PS,"-NoProfile","-NonInteractive","-Command",command], cwd, env=env)

    def hook(self, cmd, cwd, env):
        event = json.dumps(dict(hook_event_name="PreToolUse",tool_name="Bash",
                                tool_input=dict(command=cmd))).encode()
        rc,out,ms = self.call([self.exe],cwd,event,env,limit=10)
        assert rc == 0, f"Hook exit {rc}"
        return (json.loads(out)["hookSpecificOutput"]["updatedInput"]["command"] if out.strip() else None,ms)

    def seen(self,group,case):
        return any(row["case"]==case for row in self.results.get(group,[]))

    def record(self, group, row):
        self.results.setdefault(group, []).append(row)
        (self.out/(group+".json")).write_text(json.dumps(self.results[group],indent=2),encoding="utf8")
        print(group, row.get("case"), row.get("raw_tokens"), "->", row.get("rtk_tokens"),
              "facts", row.get("missing_after_expansion"), "recall", row.get("recall_exact"),
              "exit", row.get("exit_match"), flush=True)

    def assess(self, case, raw, view, expected, rc, vc, raw_ms, view_ms, cwd=None, env=None,
               regex=None, exact_raw=False, same_run=False, uncertain_timing=False):
        env = env or self.env
        rt, vt = tokens(raw), tokens(view)
        direct = normalized(view)
        expanded, errors = expand_view(view)
        source = normalized(raw)
        facts = set(expected)
        if regex:
            facts.update(re.findall(regex,source))
        literal = {fact for fact in facts if fact not in direct}
        missing = {fact for fact in facts if fact not in expanded}
        source_diag = {x.strip() for x in source.splitlines() if DIAGNOSTIC.search(x)}
        view_diag = {x.strip() for x in direct.splitlines() if DIAGNOSTIC.search(x)}
        hint = HINT.search(view)
        recovery_exact = None
        rec_tokens = 0
        rec_ms = 0
        recovered_facts = 0
        recoverable = raw == view or source == expanded
        if hint:
            rr, recovered, rec_ms = self.call([self.exe,"recall",hint[2].decode(),"--full"],cwd,env=env,limit=20)
            recovery_exact = rr==0 and recovered==raw
            recoverable = rr == 0 and (recovery_exact or (not same_run and (
                canonical(recovered)==canonical(raw) if uncertain_timing else normalized(recovered)==source)))
            rec_tokens = tokens(recovered)
            recovered_facts = sum(v in normalized(recovered) for v in facts) if rr==0 else 0
            if not self.hint_verified and hint[1].startswith(b"& "):
                # Execute one actual printed command through the same PS shell.
                command = hint[0].decode()[len("[full output: "):-1]
                ps_rc, ps_out, _ = self.shell(command, cwd or self.scratch, env)
                if ps_rc != 0 or normalized(ps_out) != normalized(recovered):
                    errors.append("Printed recovery command failed")
                else:
                    self.hint_verified = True
        if not hint and (same_run or not uncertain_timing):
            recoverable = raw==view or source==expanded or normalized(view)==source
        modeled_need = rec_tokens if missing else 0
        # Full verification reads are benchmark overhead, not an agent's task; report both scenarios.
        return dict(case=case,raw_tokens=rt,rtk_tokens=vt,net_tokens_no_recall=rt-vt,
                    full_recall_tokens=rec_tokens,modeled_recovery_tokens=modeled_need,
                    net_tokens_after_modeled_recovery=rt-vt-modeled_need,
                    net_tokens_if_all_full_recall=rt-vt-rec_tokens,
                    raw_bytes=len(raw),rtk_bytes=len(view),raw_sha256=sha(raw),view_sha256=sha(view),
                    raw_exact=raw==view,normalized_exact=source==normalized(view),
                    reconstructed_exact_normalized=expanded==source,
                    reconstructed_equal_ignoring_run_times=canonical(expanded.encode())==canonical(raw),
                    expected_exact_raw=exact_raw,expected_exact_met=(raw==view if same_run else source==normalized(view)) if exact_raw else None,
                    exit_raw=rc,exit_rtk=vc,exit_match=rc==vc,raw_ms=raw_ms,rtk_ms=view_ms,recall_ms=rec_ms,
                    recall_hint=bool(hint),recall_exact=recovery_exact,raw_recoverable=recoverable,
                    total_facts=len(facts),missing_literal_count=len(literal),missing_after_expansion=len(missing),
                    facts_recovered=recovered_facts,diagnostic_lines=len(source_diag),
                    diagnostic_lines_visible=len(source_diag & view_diag),decoder_errors=errors, printed_recovery_verified=self.hint_verified)

    def pair(self, case, cmd, cwd, exact=False, extra=None, pattern=None, expected=(), same_run=False):
        env = dict(self.env, **(extra or {}))
        hook, hm = self.hook(cmd,cwd,env)
        rawcmd = cmd + "; $status=$LASTEXITCODE; if ($null -eq $status) {exit 0}; exit $status"
        if same_run:
            rc, view, vm = self.shell(hook or rawcmd,cwd,env)
            capture = cwd/"audit-raw.txt"
            if capture.exists():
                raw = capture.read_bytes()
            elif rc==0 and not view:
                raw = b"" # Tee-Object sees no records on a silent successful command.
            else:
                raise RuntimeError("Same-run Tee capture missing")
            prior=next((x for x in self.results.get("build",[]) if x["case"]==case),None)
            if prior is None:raise RuntimeError("Same-run Tee requires paired raw exit measurement")
            rr, rm = prior["exit_raw"], None
        else:
            rr, raw, rm = self.shell(rawcmd,cwd,env)
            rc, view, vm = self.shell(hook or rawcmd,cwd,env)
            # The named noisy case always contains a Tee capture of candidate's actual stream.
            if "Tee-Object -FilePath raw.txt" in cmd:
                raw_same_run = (cwd/"raw.txt").read_bytes()
            else:
                raw_same_run = None
        row = self.assess(case,raw,view,expected,rr,rc,rm,vm,cwd,env,pattern,exact,same_run,
                          uncertain_timing=not same_run and not exact)
        if not same_run and raw_same_run is not None:
            h=HINT.search(view)
            if h:
                recall_rc, recall, _ = self.call([self.exe,"recall",h[2].decode(),"--full"],cwd,env=env)
                row["recall_exact_tee"]=recall_rc==0 and recall==raw_same_run
                row["raw_recoverable"] = row["recall_exact_tee"]
            else:
                row["normalized_exact_tee"]=normalized(view)==normalized(raw_same_run)
                row["raw_recoverable"] = row["normalized_exact_tee"]
        row.update(command=cmd,hook_ms=hm,rewritten=bool(hook),same_run=same_run)
        return row

    def builds(self):
        folder=self.scratch/"build"
        write_fixtures(folder,BUILD_FILES)
        # Use immutable v1.1 source for the same repository-suite comparison. Runtime under audit is v1.2.
        source=folder/"repo"
        source.mkdir()
        pkg=REPO/"outputs/builds/RTK-Codex-v1.1.0-win-x64.zip"
        import zipfile
        with zipfile.ZipFile(pkg) as z:
            for member in z.namelist():
                if member.startswith("src/") or member=="go.mod":
                    z.extract(member,source)
        assert (source/"src/main.go").exists()
        cases=BUILD_CASES+[("RTK repository actual Go suite","repo","go test -v ./src",{},r"--- PASS: Test[A-Za-z0-9_]+|--- FAIL: Test[A-Za-z0-9_]+")]
        for title,sub,cmd,extra,pat in cases:
            if not self.seen("build",title):
                self.record("build",self.pair(title,cmd,folder/sub,extra=extra,pattern=pat))
        for title,sub,cmd,extra,pat in BUILD_CASES:
            if title not in TEE_CASES or self.seen("same-run-tee",title):continue
            c=cmd.split(" 2>&1 | Tee-Object")[0]+" 2>&1 | Tee-Object -FilePath audit-raw.txt"
            self.record("same-run-tee",self.pair(title,c,folder/sub,extra=extra,pattern=pat,same_run=True))

    def routine(self):
        folder=self.scratch/"routine"
        write_fixtures(folder,ROUTINE_FILES)
        case="Noisy npm assertion failure with warning and retry budget"
        if not self.seen("routine-fixture",case):
            expected=["WARNING: lease owner alpha held stale generation 27","RETRY budget was exactly 3","QUEUE-482: expected 4 recovered jobs but received 3","job recovery","read side works"]
            self.record("routine-fixture",self.pair(case,"npm test",folder,expected=expected))

    def stress(self):
        def direct(title,data,facts=(),category="manual filter",expected=None):
            if self.seen("stress",title):return
            raw=data.encode() if isinstance(data,str) else data
            vc, view, vm=self.call([self.exe,"filter"],data=raw)
            self.record("stress",self.assess(title,raw,view,facts,0,vc,None,vm,
                                            exact_raw=bool(expected),same_run=True))
        run_stress(direct)
        folder=self.scratch/"automatic"
        write_fixtures(folder,AUTO_FILES)
        def auto(title,cmd,facts):
            if not self.seen("stress",title):
                self.record("stress",self.pair(title,cmd,folder,expected=facts,exact="CSV" in title))
        run_auto_stress(auto)

    def git(self):
        def git(cwd,*args,check=True):
            rc,out,_=self.call(["git",*args],cwd)
            if check and rc:raise RuntimeError(f"Git {args[:1]} exit {rc}")
            return out
        def init(name, rich):
            p=self.scratch/name
            p.mkdir()
            git(p,"init","-b","main")
            git(p,"config","user.name","Audit Author" if rich else "Audit Tester")
            git(p,"config","user.email","audit@example.test")
            if rich:
                (p/"file.txt").write_text("base")
                git(p,"add",".");git(p,"commit","-m","initial")
                git(p,"checkout","-b","upstream-test")
                (p/"file.txt").write_text("upstream");git(p,"commit","-am","upstream change")
                git(p,"checkout","main");git(p,"branch","--set-upstream-to","upstream-test","main")
                subject="Subject start "+"very long subject marker "*24+"FINAL-SUBJECT-SENTINEL"
                body="\n".join("Unique body line %02d REASON-SENTINEL-%02d"%(i,i) for i in range(1,40))
                (p/"file.txt").write_text("local");git(p,"commit","-am",subject,"-m",body)
            else:
                for name in ("change_staged.txt","change_unstaged.txt","rename before.txt","conflict.txt","deleted.txt","space name.txt","a-b.txt"):
                    (p/name).write_text("base\n",encoding="utf8")
                git(p,"add",".")
                git(p,"commit","-m","Audit baseline: complete subject","-m","Body line one: exact sentinel 7419.","-m","Body paragraph two: reason for baseline.")
                git(p,"checkout","-b","branch")
                (p/"conflict.txt").write_text("branch\n");git(p,"commit","-am","Branch conflict change")
                git(p,"checkout","main")
                (p/"conflict.txt").write_text("main\n");git(p,"commit","-am","Main change for conflict")
                git(p,"merge","branch",check=False)
                (p/"change_staged.txt").write_text("changed staged\n");git(p,"add","change_staged.txt")
                (p/"change_unstaged.txt").write_text("changed unstaged\n")
                git(p,"mv","rename before.txt","rename after.txt")
                (p/"new untracked.txt").write_text("new")
                (p/"deleted.txt").unlink()
                (p/"unicode café.txt").write_text("unicode")
            return p
        dev=Path.home()/"Development"
        repos=[(dev/n,["log -10","log -20","log -50","status"]) for n in ("RTK-Codex","TheBean","projects-registry")]
        repos.extend([(init("fixture",False),["log -10","log -20","log -50","status"]),
                      (init("rich-fixture",True),["log -1","status"]),
                      (self.scratch/"non-repository",["log -10","status"])])
        (self.scratch/"non-repository").mkdir()
        for cwd,commands in repos:
            for c in commands:
                cmd="git "+c
                if self.seen("git",cwd.name+" "+cmd):continue
                args=c.split()
                # Same native output boundaries as original audit. Use actual hook routing,
                # with PowerShell wrapper when the hook elects to rewrite.
                rc,raw,rm=self.call(["git",*args],cwd)
                hook,hm=self.hook(cmd,cwd,self.env)
                if hook:
                    vc,view,vm=self.shell(hook,cwd,self.env)
                else:
                    vc,view,vm=self.call(["git",*args],cwd)
                after=git(cwd,*args,check=False)
                stable=after==raw
                source=normalized(raw)
                # Every nonblank original Git line is an expected fact, including
                # dates, long subjects, full commit IDs, author associations and body.
                facts=[line for line in source.splitlines() if line.strip()]
                row=self.assess(cwd.name+" "+cmd,raw,view,facts,rc,vc,rm,vm,cwd,
                                exact_raw=(c=="status" or rc!=0))
                row.update(repo=cwd.name,command=cmd,rewritten=bool(hook),hook_ms=hm,stable_source=stable,
                           original_line_count=len(source.splitlines()))
                self.record("git",row)

    def summary(self, baseline):
        rows=[]
        baseline_names={"git":"git-v1.1","build":"build-v1.1","same-run-tee":"same-run-tee-v1.1","stress":"stress-v1.1"}
        for name, items in self.results.items():
            def total(key):return sum(x[key] for x in items)
            r=dict(group=name,cases=len(items),raw_tokens=total("raw_tokens"),candidate_tokens=total("rtk_tokens"),
                   modeled_net_tokens_saved=total("net_tokens_after_modeled_recovery"),
                   net_tokens_if_all_full_recall=total("net_tokens_if_all_full_recall"),
                   exit_matches=sum(x["exit_match"] for x in items),
                   exact_raw_cases=sum(x["raw_exact"] for x in items),
                   decoded_fact_misses=total("missing_after_expansion"),
                   decoder_errors=sum(bool(x["decoder_errors"]) for x in items),
                   raw_recoverable_cases=sum(x["raw_recoverable"] for x in items),
                   normalized_reconstructible=sum(x["reconstructed_exact_normalized"] for x in items),
                   exact_same_run_tee_recalls=sum(x.get("recall_exact_tee") is True or (bool(x.get("same_run")) and x["recall_exact"] is True) for x in items),
                   recoveries=sum(x["recall_hint"] for x in items),
                   recovery_exact=sum(x["recall_exact"] is True for x in items),
                   independent_capture_recovered_or_timed_equivalent=sum(x["raw_recoverable"] or x.get("recall_exact_tee") is True for x in items),
                   expected_raw_misses=sum(x["expected_exact_met"] is False for x in items))
            f=baseline/(baseline_names[name]+".json") if baseline and name in baseline_names else None
            if f and f.exists():
                old=json.loads(f.read_text(encoding="utf8"))
                r["historical_v11"]={"cases":len(old),"raw_tokens":sum(x["raw_tokens"] for x in old),
                                     "candidate_tokens":sum(x.get("rtk_tokens",x.get("output_tokens",x.get("compact_tokens",0))) for x in old)}
            rows.append(r)
        return rows

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--candidate",type=Path,required=True)
    p.add_argument("--output",type=Path,required=True)
    p.add_argument("--baseline-evidence",type=Path,default=SAVED)
    p.add_argument("--resume",action="store_true",help="Resume incomplete matrix against the same binary snapshot")
    p.add_argument("--group",choices=["all","git","build","stress"],default="all")
    args=p.parse_args()
    exe=args.candidate.resolve()
    out=args.output.resolve()
    if out.exists() and any(out.iterdir()) and not args.resume:raise RuntimeError("Choose an empty output directory")
    out.mkdir(parents=True,exist_ok=True)
    assert exe.is_file() and PS
    with tempfile.TemporaryDirectory(prefix="rtk-workload-v12-") as ident:
        audit=Audit(exe,out,Path(ident))
        version=audit.call([exe,"version"])
        assert version[0]==0
        manifest=out/"candidate.json"
        candidate=dict(version=decode(version[1]).strip(),sha256=sha(exe.read_bytes()))
        if manifest.exists() and json.loads(manifest.read_text())!=candidate:raise RuntimeError("Resume requires same candidate")
        manifest.write_text(json.dumps(candidate,indent=2))
        for name,fn in (("git",audit.git),("build",audit.builds),("stress",audit.stress),("build",audit.routine)):
            if args.group in ("all",name):fn()
        summary=dict(candidate_version=decode(version[1]).strip(),candidate_sha256=sha(exe.read_bytes()),
                     tokenizer="tiktoken "+tiktoken.__version__+" o200k_base",groups=audit.summary(args.baseline_evidence),
                     printed_recovery_verified=audit.hint_verified,
                     accounting="Candidate vs freshly captured raw. Historical v1.1 counts are saved evidence, subject to source drift. Recovery verification not forced into normal-task costs; modeled full recall if decoded facts missing and full recall all are listed separately.")
        (out/"summary.json").write_text(json.dumps(summary,indent=2),encoding="utf8")
        print(json.dumps(summary,indent=2),flush=True)
if __name__=="__main__":
    main()

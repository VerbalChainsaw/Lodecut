import datetime as dt
from contextlib import closing
import gzip
import hashlib
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path
from collect import one_scan
from scan_test import ev, call, result

class CollectorTests(unittest.TestCase):
    def test_resume_partial_record_and_metadata_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)
            home=root/'codex'
            sessions=home/'sessions'
            sessions.mkdir(parents=True)
            store=home/'rtk-output-state'/'entries'
            store.mkdir(parents=True)
            sid='aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa'
            f=sessions/f'rollout-2026-12-21T12-00-00-{sid}.jsonl'
            raw=('private example repeat text 4812\n'*500+'ERROR secret-free fixture sentinel\n').encode()
            h=hashlib.sha256(raw).hexdigest()[:32]
            (store/(h+'.gz')).write_bytes(gzip.compress(raw))
            hint=f"[full output: & 'C:/Example/.codex/skills/rtk-output/rtk-codex.exe' recall {h} --full]"
            first=[ev('session_meta',{'id':sid,'cwd':'C:/Example/ActualProject','source':'vscode'}),
                   call('call1','npm test'),result('call1','repeated line\n[x500]\nERROR fixture\n'+hint)]
            next_call=call('call2',f"& 'C:/Example/.codex/skills/rtk-output/rtk-codex.exe' recall {h} --grep fixture")
            next_result=result('call2','ERROR fixture')
            f.write_text(''.join(json.dumps(e)+'\n' for e in first)+json.dumps(next_call)[:27],encoding='utf8')
            now=dt.datetime(2026,12,21,12,10,tzinfo=dt.timezone.utc)
            # Match fixture file timestamp to the report interval.
            import os
            os.utime(f,(now.timestamp(),now.timestamp()))
            state=root/'state'; report=root/'reports'
            a=one_scan(home,state,report,None,7,24,16,now=now)
            self.assertEqual(a['new_metadata_records'],1)
            with f.open('a',encoding='utf8') as stream:
                stream.write(json.dumps(next_call)[27:]+'\n'+json.dumps(next_result)+'\n')
            os.utime(f,(now.timestamp(),now.timestamp()))
            b=one_scan(home,state,report,None,7,24,16,now=now)
            self.assertEqual(b['new_metadata_records'],1)
            c=one_scan(home,state,report,None,7,24,16,now=now)
            self.assertEqual(c['new_metadata_records'],0)
            with closing(sqlite3.connect(state/'metrics-v2.sqlite3')) as db:
                records=[json.loads(r[0]) for r in db.execute('select record from events')]
                self.assertEqual(len(records),2)
                self.assertGreater(records[0]['savings_tokens'],0)
                self.assertGreater(records[1]['recovery_tokens'],0)
                text=''.join(r[0] for r in db.execute('select record from events'))
                self.assertNotIn('private example repeat text 4812',text)
                self.assertNotIn('C:/Example',text)
            self.assertTrue((report/'latest.md').is_file())

if __name__=='__main__':
    unittest.main()

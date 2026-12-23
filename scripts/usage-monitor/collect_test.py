import datetime as dt
from contextlib import closing
import gzip
import hashlib
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path
from collect import one_scan, connect, recall_coverage, read_deployment
from scan_test import ev, call, result

class CollectorTests(unittest.TestCase):
    def test_resume_partial_record_and_metadata_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)
            home=root/'codex'
            sessions=home/'sessions'
            sessions.mkdir(parents=True)
            store=home/'lodecut-output-state'/'entries'
            store.mkdir(parents=True)
            sid='aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa'
            f=sessions/f'rollout-2026-12-21T12-00-00-{sid}.jsonl'
            raw=('private example repeat text 4812\n'*500+'ERROR secret-free fixture sentinel\n').encode()
            h=hashlib.sha256(raw).hexdigest()[:32]
            (store/(h+'.gz')).write_bytes(gzip.compress(raw))
            hint=f"[full output: & 'C:/Example/.codex/skills/lodecut-output/lodecut.exe' recall {h} --full]"
            first=[ev('session_meta',{'id':sid,'cwd':'C:/Example/ActualProject','source':'vscode'}),
                   call('call1','npm test'),result('call1','repeated line\n[x500]\nERROR fixture\n'+hint)]
            next_call=call('call2',f"& 'C:/Example/.codex/skills/lodecut-output/lodecut.exe' recall {h} --grep fixture")
            next_result=result('call2','ERROR fixture')
            f.write_text(''.join(json.dumps(e)+'\n' for e in first)+json.dumps(next_call)[:27],encoding='utf8')
            now=dt.datetime(2026,12,21,12,10,tzinfo=dt.timezone.utc)
            # Match fixture file timestamp to the report interval.
            import os
            os.utime(f,(now.timestamp(),now.timestamp()))
            state=root/'state'; report=root/'reports'
            a=one_scan(home,state,report,None,7,24,16,now=now)
            self.assertEqual(a['new_metadata_records'],1)
            # Adding deployment metadata does not reset an existing cursor
            # or erase earlier derived records.
            marker={"deployed_at":"2026-12-21T11:59:00Z", "accounting_started_at":"2026-12-21T12:01:00Z", "version":"1.2.1-rc.2", "sha256":"a"*64}
            (state/'deployment.json').write_text(json.dumps(marker),encoding='utf8')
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
            observed=json.loads((report/'latest.json').read_text(encoding='utf8'))
            self.assertEqual(observed['since_deployment']['day_to_day']['tool_calls'],2)
            self.assertEqual(observed['since_accounting_start']['day_to_day']['tool_calls'],0)
            self.assertTrue(c['deployment_manifest_valid'])

    def test_hook_observations_are_separate_from_transcripts(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp);home=root/'codex';state=root/'state';report=root/'reports'
            directory=home/'lodecut-output-state'/'hook-observations';directory.mkdir(parents=True)
            state.mkdir()
            marker={"deployed_at":"2026-12-21T11:59:00Z","version":"1.2.1-rc.3","sha256":"a"*64}
            (state/'deployment.json').write_text(json.dumps(marker),encoding='utf8')
            ident="b"*32
            decision={"kind":"decision","id":ident,"at":"2026-12-21T12:00:00Z",
                      "session":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","scope":"day_to_day",
                      "family":"search","mode":"Search","decision":"rewrite","reason":"rewritten"}
            complete={"kind":"completion","id":ident,"at":"2026-12-21T12:00:01Z","mode":"Search",
                      "status":0,"raw_out_bytes":1000,"view_out_bytes":250,
                      "raw_err_bytes":0,"view_err_bytes":0,"complete":True}
            (directory/'2026-12-21.jsonl').write_text(json.dumps(decision)+'\n'+json.dumps(complete)+'\n',encoding='utf8')
            now=dt.datetime(2026,12,21,12,10,tzinfo=dt.timezone.utc)
            receipt=one_scan(home,state,report,None,7,24,16,now=now)
            self.assertEqual(receipt['new_metadata_records'],0)
            observed=json.loads((report/'latest.json').read_text(encoding='utf8'))
            self.assertEqual(observed['hook_observations']['since_deployment']['net_byte_reduction'],750)
            self.assertEqual(observed['since_deployment']['day_to_day']['rtk']['compared_outputs'],0)
            self.assertIsNone(observed['since_deployment']['day_to_day']['rtk']['net_measured_tokens'])
            self.assertIn("Native hook observations",(report/'latest.md').read_text(encoding='utf8'))
            self.assertNotIn(ident,json.dumps(observed))

    def test_inventory_matches_all_retained_hashes_and_epoch_beyond_week(self):
        with tempfile.TemporaryDirectory() as tmp:
            import os
            root=Path(tmp); home=root/'codex'; state=root/'state'; state.mkdir()
            (home/'sessions').mkdir(parents=True)
            store=home/'lodecut-output-state'/'entries'; store.mkdir(parents=True)
            hashes=['a'*32,'b'*32,'c'*32]
            now=dt.datetime(2026,12,21,12,10,tzinfo=dt.timezone.utc)
            for h in hashes:
                p=store/(h+'.gz'); p.write_bytes(b'fixture inventory only')
                os.utime(p,(now.timestamp(),now.timestamp()))
            marker={"deployed_at":"2026-12-13T12:00:00Z","version":"1.2.1-rc.2","sha256":"b"*64}
            (state/'deployment.json').write_text(json.dumps(marker),encoding='utf8')
            validated,present=read_deployment(state)
            self.assertTrue(present); self.assertEqual(validated['version'],marker['version'])
            with closing(connect(state/'metrics-v2.sqlite3')) as db:
                ts='2026-12-14T12:00:00.000000+00:00'
                row=dict(kind='tool',event_id='old',session_id='fixture',timestamp=ts,scope='day_to_day',
                         recall_hashes=[hashes[0],hashes[1],hashes[1]],recall_hash=hashes[0],rtk_mode='stderr',
                         raw_tokens=200,view_tokens=20,savings_tokens=180,output_tokens=20)
                with db:
                    db.execute('INSERT INTO events VALUES(?,?,?,?,?,?)',('old','fixture','fixture',ts,'tool',json.dumps(row)))
                    db.execute('INSERT INTO settings VALUES(?,?)',('started_at',ts))
                counts=recall_coverage(home,db,now-dt.timedelta(days=7))
                self.assertEqual(counts['entries_with_measured_view'],2)
                self.assertEqual(counts['entries_without_measured_view'],1)
            receipt=one_scan(home,state,root/'reports',None,7,24,16,now=now)
            report=json.loads((root/'reports'/'latest.json').read_text(encoding='utf8'))
            self.assertEqual(receipt['total_metadata_records'],1)
            self.assertEqual(report['since_deployment']['day_to_day']['rtk']['net_measured_tokens'],180)
            self.assertIsNone(report['last_7_days']['day_to_day']['rtk']['net_measured_tokens'])
            (state/'deployment.json').write_text('invalid manifest',encoding='utf8')
            self.assertEqual(read_deployment(state),(None,True))

if __name__=='__main__':
    unittest.main()

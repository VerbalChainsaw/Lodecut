import datetime as dt
import unittest
import json
from report import build_report, render_markdown

Z=dt.timezone.utc
NOW=dt.datetime(2026,12,21,8,0,tzinfo=Z)
SINCE=NOW.replace(hour=0)-dt.timedelta(days=6)

def row(event, *, session="one", day=21, hour=5, kind="tool", **kw):
    return dict(kind=kind,event_id=event,session_id=session,project="Fixture",
                scope="day_to_day",timestamp=dt.datetime(2026,12,day,hour,tzinfo=Z).isoformat(),
                **kw)

class ReportTest(unittest.TestCase):
    def test_costs_scope_and_repeat(self):
        raw=[
            row("a",input_tokens=20,output_tokens=100,raw_tokens=1000,view_tokens=100,
                savings_tokens=900,recall_hash="abcd",flags=["confirmed_native_view"],group="terminal"),
            row("b",group="recovery",recovery_hash="abcd",recovery_tokens=80,input_tokens=30,output_tokens=50,
                flags=["confirmed_recovery"]),
            row("c",group="recovery",recovery_hash="orphan",recovery_tokens=25,flags=["failed_recovery"]),
            row("d",group="terminal",output_tokens=70,recall_hash="late",flags=["missing_raw"]),
            row("e",group="read",output_tokens=6000,output_hash="digest",command_hash="command",input_tokens=22),
            row("f",group="read",output_tokens=6000,output_hash="digest",command_hash="command",input_tokens=22),
            row("g",group="terminal",input_tokens=30,output_tokens=100,raw_tokens=100,view_tokens=100,
                savings_tokens=0,flags=["legacy_store_verified"]),
            dict(row("h",session="benchmark",raw_tokens=9999,view_tokens=1,savings_tokens=9998,
                     output_tokens=1),scope="rtk_audit"),
        ]
        report=build_report(raw+[raw[0]],NOW,SINCE,{"private_path":r"C:\secret","files":1})
        d=report["last_7_days"]["day_to_day"]
        self.assertEqual(d["rtk"]["net_measured_tokens"],795)
        self.assertEqual(d["rtk"]["unlinked_recovery_cost_tokens"],25)
        self.assertEqual(d["rtk"]["zero_savings_outputs"],1)
        self.assertEqual(d["rtk"]["unmeasured_hint_outputs"],1)
        self.assertEqual(d["rtk"]["legacy_compared_outputs"],1)
        self.assertEqual(d["waste"]["repeat_output_tokens"],6000)
        self.assertEqual(d["waste"]["repeat_command_input_tokens"],22)
        self.assertEqual(report["last_7_days"]["rtk_audit"]["rtk"]["net_measured_tokens"],9998)
        self.assertEqual(report["duplicate_events_ignored"],1)
        self.assertNotIn("secret",json.dumps(report))
        self.assertIn("795",render_markdown(report))
    def test_unknown_distinct_from_zero_and_recalls(self):
        report=build_report([row("a",recall_hash="unknown",flags=["missing_raw"],output_tokens=100),
                             row("b",recovery_hash="unknown",flags=["failed_recovery"],recovery_tokens=75)],NOW,SINCE)
        r=report["today"]["day_to_day"]["rtk"]
        self.assertIsNone(r["net_measured_tokens"])
        self.assertEqual(r["observed_recovery_cost_tokens"],75)
        self.assertEqual(r["failed_recovery_attempts"],1)
    def test_usage_delta_no_double_count(self):
        def usage(event, day, hour, stream, total, last):
            return row(event, day=day,hour=hour,kind="usage",usage=total,last_usage=last,usage_stream=stream)
        records=[
            usage("before",14,5,"a",{"input_tokens":1000,"cached_input_tokens":100},{"input_tokens":50}),
            usage("first",15,5,"a",{"input_tokens":1200,"cached_input_tokens":120,"output_tokens":8},{"input_tokens":200,"cached_input_tokens":20}),
            usage("child",15,5,"b",{"input_tokens":10},{"input_tokens":10}),
            usage("equal",15,6,"a",{"input_tokens":1200,"cached_input_tokens":120,"output_tokens":8},{"input_tokens":200,"cached_input_tokens":20}),
            usage("today",21,5,"a",{"input_tokens":1300,"cached_input_tokens":160,"output_tokens":18},{"input_tokens":100,"cached_input_tokens":40,"output_tokens":10}),
            usage("child-inc",21,5,"b",{"input_tokens":13},{"input_tokens":3}),
            usage("reset",21,6,"a",{"input_tokens":10,"output_tokens":2},{"input_tokens":7}),
            usage("after-reset",21,7,"a",{"input_tokens":15,"output_tokens":5},{"input_tokens":5,"output_tokens":3}),
            usage("gap",21,7,"b",{"input_tokens":90000},{"input_tokens":20}),
            usage("unobserved",21,7,"c",{"input_tokens":500},{"input_tokens":100}),
            row("no-stream",kind="usage",usage={"input_tokens":999999},last_usage={"input_tokens":999}),
        ]
        r=build_report(records,NOW,SINCE)
        week=r["last_7_days"]["day_to_day"]["model_usage"]
        self.assertEqual(week["increments"]["input_tokens"],308)
        self.assertEqual(week["increments"]["output_tokens"],13)
        self.assertEqual(week["counter_resets"],1)
        self.assertEqual(week["initial_baselines"],2)
        self.assertEqual(week["unverified_increments"],1)
        self.assertEqual(week["missing_stream_snapshots"],1)
        self.assertEqual(week["duplicate_snapshots"],1)
        self.assertEqual(week["non_cached_input_tokens"],240)
        self.assertEqual(r["today"]["day_to_day"]["model_usage"]["increments"]["input_tokens"],108)
        self.assertIsNone(week["increments"]["cache_write_input_tokens"])
    def test_privacy_project_and_tool(self):
        raw=row("sensitive",session="native-id",group="C:/secret/file",tool="read")
        raw["output"]="private raw log"
        result=build_report([raw],NOW,SINCE)
        dumped=json.dumps(result)+render_markdown(result)
        for text in ["native-id","secret/file","private raw log"]:
            self.assertNotIn(text,dumped)

if __name__=="__main__":
    unittest.main()

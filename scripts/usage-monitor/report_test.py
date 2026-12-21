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

    def test_deployment_and_conservative_mode_attribution(self):
        def view(event, hour, mode, hashes, raw, visible, flags=()):
            return row(event, hour=hour, rtk_mode=mode, recall_hashes=hashes,
                       recall_hash=hashes[0], raw_tokens=raw, view_tokens=visible,
                       savings_tokens=raw-visible, output_tokens=visible,
                       accounting_schema=2 if hour >= 6 else 1,
                       flags=["eligible_producer", "lower_bound", *flags])
        def recall(event, hour, key, cost, flags=()):
            return row(event, hour=hour, recovery_hash=key, recovery_tokens=cost,
                       flags=["confirmed_recovery", *flags], accounting_schema=2 if hour >= 6 else 1)
        records = [
            view("pre", 3, "general", ["old"], 500, 100),
            view("stderr", 4, "stderr", ["a", "b", "b"], 1000, 100, ["multiple_streams"]),
            view("pages", 5, "pages", ["c"], 500, 200),
            recall("stderr-find", 5, "b", 50),
            view("snapshot-1", 6, "snapshot", ["a"], 700, 200, ["partial_baseline"]),
            view("snapshot-2", 6, "snapshot", ["a"], 700, 200),
            view("repeat-1", 6, "snapshot", ["d"], 1000, 100),
            view("repeat-2", 6, "snapshot", ["d"], 1000, 100),
            recall("pages-next", 7, "c", 70),
            recall("ambiguous-mode", 7, "a", 90),
            recall("same-mode", 7, "d", 40),
            recall("predeploy-lookup", 7, "old", 30),
            recall("failed", 7, "orphan", 10, ["failed_recovery"]),
            recall("earlier-than-producer", 7, "future", 20),
            view("future-view", 7, "pages", ["future"], 200, 100),
            row("clipped", hour=7, rtk_mode="stderr", recall_hashes=["z"], flags=["truncated"], accounting_schema=2),
            row("ambiguous", hour=7, rtk_mode="stderr", flags=["ambiguous_hint"]),
            row("partial", hour=7, rtk_mode="pages", recall_hashes=["x"], flags=["partial_output"]),
            dict(view("validation", 7, "stderr", ["val"], 20000, 100), scope="rtk_audit"),
        ]
        meta = {"deployment": {"deployed_at": "2026-12-21T04:00:00Z", "accounting_started_at": "2026-12-21T06:00:00Z", "version": "1.2.1-rc.2", "sha256": "a"*64, "private_path": "should-not-leak"}}
        report = build_report(records, NOW, SINCE, meta)
        epoch = report["since_deployment"]
        data = epoch["day_to_day"]["rtk"]
        modes = data["by_mode"]
        self.assertEqual(epoch["excluded_validation_tool_calls"], 1)
        self.assertEqual(epoch["day_to_day_tool_calls_before_accounting_start"], 3)
        self.assertEqual(data["gross_savings_tokens"], 4100)
        self.assertEqual(data["observed_recovery_cost_tokens"], 310)
        self.assertEqual(data["net_measured_tokens"], 3790)
        self.assertEqual(data["unlinked_recovery_cost_tokens"], 30)
        self.assertEqual(data["unattributed_recovery_cost_tokens"], 120)
        self.assertEqual(data["compared_outputs"], 7)
        self.assertEqual(data["unmeasured_hint_outputs"], 3)
        self.assertEqual(data["comparison_coverage"]["partial_baseline_compared_outputs"], 1)
        self.assertEqual(data["comparison_coverage"]["multiple_stream_compared_outputs"], 1)
        self.assertEqual(data["comparison_coverage"]["truncated_hint_outputs"], 1)
        self.assertEqual(data["comparison_coverage"]["partial_result_hint_outputs"], 1)
        self.assertEqual(data["comparison_coverage"]["ambiguous_hint_outputs"], 1)
        self.assertEqual(data["eligible_producer_outputs"], 7)
        self.assertEqual(modes["stderr"]["observed_recovery_cost_tokens"], 50)
        self.assertEqual(modes["pages"]["observed_recovery_cost_tokens"], 70)
        self.assertEqual(modes["snapshot"]["observed_recovery_cost_tokens"], 40)
        self.assertEqual(modes["general"]["observed_recovery_cost_tokens"], 30)
        self.assertEqual(modes["unattributed_recovery"]["observed_recovery_cost_tokens"], 120)
        self.assertEqual(sum(m["observed_recovery_cost_tokens"] for m in modes.values()), 310)
        post = report["since_accounting_start"]["day_to_day"]["rtk"]
        self.assertEqual(post["net_measured_tokens"], 2640)
        self.assertEqual(report["last_7_days"]["day_to_day"]["rtk"]["net_measured_tokens"], 4190)
        md = render_markdown(report)
        self.assertIn("Since accounting upgrade", md)
        self.assertIn("unattributed recovery", md)
        self.assertIn("3,790", md)
        self.assertNotIn("should-not-leak", json.dumps(report))

    def test_deployment_outside_rolling_window_and_retention(self):
        marker = {"deployed_at": "2026-12-14T00:00:00Z", "version": "1.2.1-rc.2", "sha256": "b"*64}
        records = [row("older", day=14, raw_tokens=200, view_tokens=100, savings_tokens=100),
                   row("new", day=21, raw_tokens=400, view_tokens=100, savings_tokens=300)]
        report = build_report(records, NOW, SINCE, {"deployment": marker})
        self.assertEqual(report["since_deployment"]["day_to_day"]["rtk"]["net_measured_tokens"], 400)
        self.assertEqual(report["last_7_days"]["day_to_day"]["rtk"]["net_measured_tokens"], 300)
        bounded = build_report(records, NOW, SINCE, {"deployment": marker, "retention_start": "2026-12-15T00:00:00Z"})
        self.assertTrue(bounded["since_deployment"]["retention_limited"])
        self.assertEqual(bounded["since_deployment"]["day_to_day"]["rtk"]["net_measured_tokens"], 300)
        empty = build_report([], NOW, SINCE, {"deployment": marker})
        self.assertEqual(empty["since_deployment"]["day_to_day"]["tool_calls"], 0)
        self.assertIsNone(empty["since_deployment"]["day_to_day"]["rtk"]["net_measured_tokens"])
        invalid = build_report([], NOW, SINCE, {"deployment": {**marker, "sha256": "not-a-digest"}})
        self.assertIsNone(invalid["since_deployment"])

    def test_incomplete_recovery_known_fragment_charged_once(self):
        records = [
            row("view", rtk_mode="stderr", recall_hashes=["a"], raw_tokens=1000, view_tokens=100, savings_tokens=900),
            row("partial-recall", recovery_hash="a", recovery_tokens=50, flags=["confirmed_recovery", "partial_output", "incomplete_recovery_cost"]),
            row("unresolved-group", flags=["recovery_mention"], input_tokens=30, output_tokens=100),
            row("unobserved", recovery_hash="a", flags=["confirmed_recovery"]),
        ]
        report = build_report(records, NOW, SINCE, {"deployment": {"version": "1.2.1-rc.2", "sha256": "a"*64, "deployed_at": "2026-12-21T00:00:00Z"}})
        rtk = report["since_deployment"]["day_to_day"]["rtk"]
        self.assertEqual(rtk["recovery_attempts"],2)
        self.assertEqual(rtk["unresolved_recovery_mentions"],1)
        self.assertEqual(rtk["unknown_recovery_attempts"],1)
        self.assertEqual(rtk["incomplete_recovery_attempts"],1)
        self.assertEqual(rtk["incomplete_recovery_observed_cost_tokens"],50)
        self.assertEqual(rtk["observed_recovery_cost_tokens"],50)
        self.assertEqual(rtk["net_after_known_recovery_tokens"],850)
        self.assertIn("known costs only",rtk["recovery_cost_coverage"])
        mode=rtk["by_mode"]["stderr"]
        self.assertEqual(mode["incomplete_recovery_attempts"],1)
        self.assertEqual(mode["unknown_recovery_attempts"],1)
        self.assertEqual(mode["net_after_known_attributed_recovery_tokens"],850)
        self.assertIn("incomplete attempts",render_markdown(report))

if __name__=="__main__":
    unittest.main()

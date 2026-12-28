package main

import (
	"bytes"
	"testing"
)

// These are categorical diagnostics only: all refused data must stay raw.
func TestResearchCompoundIneligibleReasons(t *testing.T) {
	snapshotTestEnv(t)
	command := "cat fixture.log; ls"
	ordinary := bytes.Repeat([]byte("ordinary inventory row\n"), 200)
	cases := []struct {
		name, reason string
		data         []byte
	}{
		{"limit", "compound_over_limit", bytes.Repeat([]byte{'x'}, filterLimit+1)},
		{"binary", "compound_nontext", append(bytes.Clone(ordinary), 0)},
		{"invalid_utf8", "compound_nontext", append(bytes.Clone(ordinary), 0xff)},
		{"protected", "compound_protection_guard", append([]byte("token    SYNTHETIC_SAMPLE_ONLY\n"), ordinary...)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := compoundBlockReason(command, c.data)
			if got != c.reason || claudeCompoundEligible(command, c.data) {
				t.Fatalf("reason=%q; expected %q with raw refusal", got, c.reason)
			}
			totals := &metricTotals{}
			recordOpportunity(totals, got, int64(len(c.data)), int64(len(c.data)), true)
			v := totals.opportunities[got]
			if v == nil || v.completed != 1 || v.raw != 1 || v.original != int64(len(c.data)) || v.shown != v.original {
				t.Fatal("bounded category not retained with equal bytes")
			}
		})
	}
	if !claudeCompoundEligible(command, ordinary) {
		t.Fatal("ordinary text no longer eligible")
	}
	t.Setenv("LODECUT_RECALL_DISABLE", "1")
	if got := compoundBlockReason(command, bytes.Clone(ordinary)); got != "compound_recovery_unavailable" {
		t.Fatalf("reason=%q", got)
	}
}

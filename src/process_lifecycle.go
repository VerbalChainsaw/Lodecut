package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

const processLedger = "runtime-observations"
const defaultDrainSeconds = 300

type processObservation struct {
	ID    string `json:"id"`
	At    string `json:"at"`
	Event string `json:"event"`
	App   string `json:"app,omitempty"`
}

// Only Lodecut-owned drain helpers have a deadline. Never terminate an
// original producer or an intentionally detached user process. A persistent
// producer should redirect its own output instead of inheriting our pipe.
func drainSeconds() int {
	if raw := os.Getenv("LODECUT_DRAIN_MAX_SECONDS"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 3600 {
			return n
		}
	}
	return defaultDrainSeconds
}

func recordDrainEvent(id, event string) bool { return recordRuntimeEvent(id, "", event) }
func recordRuntimeEvent(id, app, event string) bool {
	if hookObservationDisabled() || !hookObservationID.MatchString(id) || validateNativeStatePath(recallDir()) != nil {
		return false
	}
	now := time.Now().UTC()
	return appendLocalObservation(storeDir(), processLedger, now, processObservation{ID: id, At: now.Format(time.RFC3339Nano), Event: event, App: app})
}

// Hook diagnostics preserve the original producer contract. A malformed or
// inaccessible hook cannot safely emit a replacement; make the failure
// observable in the bounded ledger without storing any input or output text.
func recordHookDiagnostic(app, event string) {
	if !validMetricsApp(app) {
		app = metricsAppOf(appDir())
	}
	recordRuntimeEvent(portableIdentity("standalone", "", ""), app, event)
}
func boundedHookInput(in io.Reader, app string) []byte {
	data, err := io.ReadAll(io.LimitReader(in, 2*filterLimit+1))
	if err != nil {
		recordHookDiagnostic(app, "hook_input_read_failed")
		return nil
	}
	if len(data) > 2*filterLimit {
		recordHookDiagnostic(app, "hook_input_oversize")
		return nil
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	return data
}

// Invoked only in a dedicated subprocess: main exits at the deadline even
// when the inherited OS pipe read is still blocked. Closing the read handle
// is an unavoidable boundary; never kill the writer to compensate.
func runDrain(in io.Reader) int {
	id := portableIdentity("standalone", "", "")
	recordDrainEvent(id, "started")
	done := make(chan error, 1)
	go func() { _, err := io.Copy(io.Discard, in); done <- err }()
	timer := time.NewTimer(time.Duration(drainSeconds()) * time.Second)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			recordDrainEvent(id, "read_failed")
			return 1
		}
		recordDrainEvent(id, "eof")
		return 0
	case <-timer.C:
		recordDrainEvent(id, "deadline")
		return 124
	}
}

// Report durable transitions separately from savings. An unmatched start is
// not proof of a running or leaked PID; a process may have been terminated
// or its final receipt may have been lost. Never kill a PID from stale logs.
func processLifecycleReport(out io.Writer) int {
	counts := map[string]int{}
	seen := map[string]bool{}
	coverage := metricsCoverage{}
	for _, root := range metricsRoots() {
		readMetricsRows(root.path, processLedger, observationDays, &coverage, func(line []byte, day string) {
			var row processObservation
			if json.Unmarshal(line, &row) != nil || !hookObservationID.MatchString(row.ID) || !validMetricTime(row.At, day) {
				coverage.rejected++
				return
			}
			switch row.Event {
			case "started", "eof", "deadline", "read_failed", "launch_failed":
				if row.App != "" {
					coverage.rejected++
					return
				}
			case "hook_input_read_failed", "hook_input_oversize", "hook_input_invalid", "hook_reply_failed":
				if !validMetricsApp(row.App) {
					coverage.rejected++
					return
				}
			default:
				coverage.rejected++
				return
			}
			key := row.ID + ":" + row.Event
			if !seen[key] {
				counts[row.Event]++
				seen[key] = true
			}
		})
	}
	fmt.Fprintf(out, "Process lifecycle receipts (last %d UTC days): %d starts, %d EOF, %d deadline, %d read failures, %d launch failures; %d rejected/inaccessible, %d near cap. Drain maximum %ds.\n", observationDays, counts["started"], counts["eof"], counts["deadline"], counts["read_failed"], counts["launch_failed"], coverage.rejected, coverage.clipped, drainSeconds())
	if counts["started"] == 0 {
		fmt.Fprintln(out, "No drain starts recorded; this does not establish whether external helpers are running.")
	}
	hookIssues := counts["hook_input_read_failed"] + counts["hook_input_oversize"] + counts["hook_input_invalid"] + counts["hook_reply_failed"]
	fmt.Fprintf(out, "Adapter diagnostic receipts: %d invalid inputs, %d oversized inputs, %d read failures, %d reply failures. Fail-open; original producer unchanged.\n", counts["hook_input_invalid"], counts["hook_input_oversize"], counts["hook_input_read_failed"], counts["hook_reply_failed"])
	if hookIssues > 0 {
		fmt.Fprintln(out, "Adapter warnings: check host hook protocol and native executable; failures are historical, not proof of current misconfiguration.")
	}
	if counts["deadline"]+counts["read_failed"]+counts["launch_failed"]+coverage.rejected+coverage.clipped > 0 {
		fmt.Fprintln(out, "Process lifecycle warnings: redirect persistent helpers to their own logs; inspect native state coverage. Prior events are historical, not live process status.")
		return 1
	}
	if hookIssues > 0 {
		return 1
	}
	return 0
}

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const displayModeFile = "display-mode"

func displayMode() string {
	root := recallDir()
	if validateNativeStatePath(root) != nil {
		return "off"
	}
	path := filepath.Join(root, displayModeFile)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8 {
		return "off"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "off"
	}
	switch strings.TrimSpace(string(b)) {
	case "on":
		return "on"
	case "all":
		return "all"
	}
	return "off"
}

func runDisplay(args []string, out, errOut io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(errOut, "usage: lodecut display on|all|off|status")
		return 2
	}
	mode := args[0]
	switch mode {
	case "status":
		fmt.Fprintf(out, "Lodecut in-client display: %s (adapter output bytes, not billing)\n", displayMode())
		return 0
	case "on", "all", "off":
	default:
		fmt.Fprintln(errOut, "usage: lodecut display on|all|off|status")
		return 2
	}
	root := recallDir()
	path := filepath.Join(root, displayModeFile)
	if err := validateNativeStatePath(root); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !privateFolder(info) {
		fmt.Fprintln(errOut, "display requires the private local adapter state directory")
		return 1
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() || err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(errOut, "display mode is not a regular local file")
		return 1
	}
	if err := replaceFile(path, []byte(mode+"\n"), 0600); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if displayMode() != mode {
		fmt.Fprintln(errOut, "display mode readback did not match")
		return 1
	}
	fmt.Fprintf(out, "Lodecut in-client display: %s\n", mode)
	return 0
}

// A synchronous systemMessage is a host-facing informational/warning message.
// It is not additionalContext, a tool response replacement or a privilege decision.
// Default off; mode on reports only savings, all also reports unchanged results.
// Unknown measurements never masquerade as zero and no command text is included.
func resultDisplay(raw, view int64, known bool) string {
	return resultDisplayMode(displayMode(), raw, view, known)
}
func resultDisplayMode(mode string, raw, view int64, known bool) string {
	if mode == "off" || hookObservationDisabled() {
		return ""
	}
	if !known || raw < 0 || view < 0 {
		if mode == "all" {
			return "Lodecut | output savings unmeasured"
		}
		return ""
	}
	if raw == view {
		if mode == "all" {
			return fmt.Sprintf("Lodecut | unchanged %d B (0 saved)", raw)
		}
		return ""
	}
	if raw < view {
		if mode == "all" {
			return fmt.Sprintf("Lodecut | %d B extra output; no savings", view-raw)
		}
		return ""
	}
	return fmt.Sprintf("Lodecut | saved %d B (%.1f%%), %d -> %d B; before retrieval, not billing", raw-view, 100*float64(raw-view)/float64(raw), raw, view)
}

func writeDisplayReply(out io.Writer, reply map[string]any, message string) {
	if reply == nil {
		reply = map[string]any{}
	}
	if message != "" {
		reply["systemMessage"] = message
	}
	if len(reply) != 0 {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(reply); err != nil {
			recordHookDiagnostic(metricsCallerApp, "hook_reply_failed")
		}
	}
}

func claudeDisplayAnswer(out io.Writer, specific map[string]any, raw, view int64, known bool) {
	var reply map[string]any
	if specific != nil {
		reply = map[string]any{"hookSpecificOutput": specific}
	}
	writeDisplayReply(out, reply, resultDisplay(raw, view, known))
}

// Query only the recent bounded native receipt files for this exact opaque
// completion ID. The original producer is never rerun; no output is read.
// Conflicting, incomplete or unavailable receipts cannot claim savings.
func displayReceiptRoots() []string {
	roots := []string{recallDir()}
	temp := temporaryStore()
	if info, err := os.Lstat(temp); err == nil && info.IsDir() && privateFolder(info) && info.Mode()&os.ModeSymlink == 0 {
		roots = append(roots, temp)
	}
	return roots
}

func nativeResultDisplay(session, tool string) string {
	mode := displayMode()
	if mode == "off" || hookObservationDisabled() {
		return ""
	}
	id, _, stable := hookObservationIdentity(session, tool)
	if !stable {
		return resultDisplayMode(mode, 0, 0, false)
	}
	var match *hookCompletionObservation
	bad := false
	for _, root := range displayReceiptRoots() {
		coverage := metricsCoverage{}
		readMetricsRows(root, "hook-observations", 2, &coverage, func(line []byte, day string) {
			var r hookCompletionObservation
			if json.Unmarshal(line, &r) != nil || r.ID != id || r.Kind != "completion" {
				return
			}
			if !validMetricTime(r.At, day) || !validHookObservationMode(r.Mode) ||
				min(r.RawOut, r.RawErr, r.ViewOut, r.ViewErr) < 0 || max(r.RawOut, r.RawErr, r.ViewOut, r.ViewErr) > 1<<40 {
				bad = true
				return
			}
			r.At = ""
			if match != nil && *match != r {
				bad = true
			}
			match = &r
		})
	}
	if bad || match == nil || !match.Complete {
		return resultDisplayMode(mode, 0, 0, false)
	}
	return resultDisplayMode(mode, match.RawOut+match.RawErr, match.ViewOut+match.ViewErr, true)
}

func pipeResultDisplay(session, run string) string {
	mode := displayMode()
	if mode == "off" || hookObservationDisabled() {
		return ""
	}
	id := portableIdentity("claude", sessionHash(session), run)
	var match *portableObservation
	bad := false
	for _, root := range displayReceiptRoots() {
		coverage := metricsCoverage{}
		readMetricsRows(root, portableLedger, 2, &coverage, func(line []byte, day string) {
			var r portableObservation
			if json.Unmarshal(line, &r) != nil || r.ID != id || r.Kind != "result" || r.App != "claude" || r.Source != "pipe" {
				return
			}
			if !validMetricTime(r.At, day) || min(r.Raw, r.View) < 0 || max(r.Raw, r.View) > 1<<40 {
				bad = true
				return
			}
			r.At = ""
			if match != nil && *match != r {
				bad = true
			}
			match = &r
		})
	}
	if bad || match == nil || !match.Complete {
		return resultDisplayMode(mode, 0, 0, false)
	}
	return resultDisplayMode(mode, match.Raw, match.View, true)
}

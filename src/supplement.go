package main

import (
	"bytes"
	"fmt"
	"regexp"
)

const supplementMinimum = 24 * 1024

// Recognized diagnostic lines are a bounded excerpt of the original. The
// complete raw stream remains recoverable, including all unrecognized text.
var supplementDiagnostic = regexp.MustCompile("(?i)\\b(?:warnings?|warn|errors?|fail(?:ed|ure|ures)?|assert(?:ion)?|fatal|panic|exception|traceback|expected|actual|retry budget|selected[- ]test|summary)\\b|^\\s*at\\s+[^\\r\\n]+\\(")

// A successful producer can legitimately print a warning, but a commit
// subject or source line merely containing "failed", "expected" or "error"
// is not itself a diagnostic. Restrict supplemental copies (not the original
// output) to conventional severity/stack/compiler records when exit is zero.
// Failure and unknown outcomes keep the original broad diagnostic selection.
var successfulDiagnostic = regexp.MustCompile(`(?i)^\s*(?:(?:(?:\d{4}-\d{2}-\d{2}[T ][0-9:.+-]+Z?\s+)?(?:\[[^\]\r\n]{1,48}\]\s+){0,2}(?:\[(?:warn(?:ing)?|error|fatal|panic|exception|fail(?:ed|ure)?)\]|(?:warn(?:ing)?|error|fatal|panic|exception|fail(?:ed|ure)?|assert(?:ion)?)(?:\s+|\s*[:!]|$))|traceback\s*\(|at\s+[^\r\n]+\()|.{1,240}:\d+(?::\d+)?:\s*(?:warning|error|fatal error)\s*:)`)

func successDiagnosticLine(line []byte) bool {
	if bytes.IndexByte(line, 27) >= 0 {
		line = ansiCode.ReplaceAll(line, nil)
	}
	line = bytes.TrimSpace(line)
	// The common dated Git history shape is unambiguously a record, not
	// a current warning. Avoid running the compiler/log matcher over every
	// subject in a large successful history.
	hash, rest, ok := bytes.Cut(line, []byte(" "))
	if ok && len(hash) >= 7 && len(hash) <= 64 && len(rest) >= 10 && rest[4] == '-' && rest[7] == '-' {
		hex := true
		for _, c := range hash {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				hex = false
				break
			}
		}
		if hex {
			return false
		}
	}
	return successfulDiagnostic.Match(line)
}

func diagnosticExcerpt(raw []byte) []byte {
	return diagnosticExcerptMatching(raw, false)
}

func diagnosticExcerptMatching(raw []byte, successful bool) []byte {
	var excerpts bytes.Buffer
	count := 0
	for i, remaining := 1, raw; len(remaining) > 0; i++ {
		line, rest, _ := bytes.Cut(remaining, []byte("\n"))
		remaining = rest
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(line) == 0 || len(line) > 500 {
			continue
		}
		if successful {
			if !successDiagnosticLine(line) {
				continue
			}
		} else if !supplementDiagnostic.Match(line) {
			continue
		}
		entry := fmt.Sprintf("%d: %s\n", i, line)
		if count >= 12 || excerpts.Len()+len(entry) > 1200 {
			break
		}
		excerpts.WriteString(entry)
		count++
	}
	return excerpts.Bytes()
}

func largeRecoveryHeader(raw []byte, id string, excerpt bool, original bool) []byte {
	return largeRecoveryHeaderForOutcome(raw, id, excerpt, original, false)
}

func largeRecoveryHeaderForOutcome(raw []byte, id string, excerpt, original, successful bool) []byte {
	var header bytes.Buffer
	header.WriteString("\n[Large terminal output: exact original retained for narrow recovery]\n")
	header.WriteString(recoveryHint(id))
	header.WriteString("\nUse --grep REGEX --context 2, or --from N --lines N on the same recall command for a small excerpt.\n")
	if excerpt {
		if lines := diagnosticExcerptMatching(raw, successful); len(lines) > 0 {
			header.WriteString("[Selected matching original diagnostic lines]\n")
			header.Write(lines)
		}
	}
	if original {
		header.WriteString("[Original terminal output]\n")
	} else {
		header.WriteString("[Compact terminal output]\n")
	}
	return header.Bytes()
}

func insertAfterPreview(prefix, header, suffix []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(prefix) + len(header) + len(suffix))
	out.Write(prefix)
	out.Write(header)
	out.Write(suffix)
	return out.Bytes()
}

// Supplement only automatic terminal text whose full raw output may exceed the
// host's model-facing output budget. The unchanged raw stream follows a small
// exact diagnostic excerpt and a usable local recovery command. Machine
// consumers and sensitive material bypass this path.
func supplementLong(raw []byte, previewed int) []byte {
	return supplementLongForOutcome(raw, previewed, false)
}

func supplementLongForOutcome(raw []byte, previewed int, successful bool) []byte {
	if len(raw) < supplementMinimum || previewed < 0 || previewed > len(raw) || !eligibleNative(raw) || hasFoldMarkers(raw) {
		return raw
	}
	id := nativeID(raw)
	if publishNative(raw, id) != nil {
		return raw
	}
	return insertAfterPreview(raw[:previewed], largeRecoveryHeaderForOutcome(raw, id, true, true, successful), raw[previewed:])
}

// Even a beneficial compact view can exceed the host output budget. Move its
// existing verified recovery command near the start and add a small diagnostic
// excerpt when the estimated net reduction remains substantial. Do not store a
// second copy or repeat the recovery command.
func frontloadRecovery(raw, view []byte, previewed int) []byte {
	if len(view) < supplementMinimum || len(view) >= len(raw) || previewed < 0 || previewed > len(view) || previewed > len(raw) {
		return view
	}
	if !bytes.HasPrefix(view, raw[:previewed]) {
		return view
	}
	id := nativeID(raw)
	tailHint := []byte("\n" + recoveryHint(id) + "\n")
	if !bytes.HasSuffix(view, tailHint) || len(view)-len(tailHint) < previewed {
		return view
	}
	tail := view[previewed : len(view)-len(tailHint)]
	more := insertAfterPreview(raw[:previewed], largeRecoveryHeader(raw, id, true, false), tail)
	before, after := estimatedTokens(raw), estimatedTokens(more)
	if len(more) < len(raw) && before-after >= 24 && after*100 <= before*85 {
		return more
	}
	justHint := insertAfterPreview(raw[:previewed], tailHint, tail)
	return justHint
}

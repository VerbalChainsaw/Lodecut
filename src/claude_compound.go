package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The producer has already finished. This classifies only its final tool
// result: it must never be used to split, rewrite, replay or change permissions
// on a compound shell input. A former single "cd DIR && COMMAND" keeps its
// existing native route.
func claudeCompound(command string) bool {
	line := strings.TrimSpace(command)
	line = line[len(claudeDirectory.FindString(line)):]
	return strings.ContainsAny(line, "|&<>;\r\n")
}

var (
	compoundInspection = regexp.MustCompile(`(?i)(?:^|[\s;|&])(?:git(?:\.exe)?\s+(?:status|log|branch|ls-files|ls-tree|show|diff|rev-parse|remote)|rg(?:\.exe)?|grep|find|ls|dir|cat|head|tail|sed|Get-Content|Get-ChildItem|Get-Item|Select-String|Format-Table|Format-List|Measure-Object)(?:\s|$)`)
	// Explicitly requested machine formats, lookup/recovery, masked test
	// statuses and sensitive commands remain original.
	compoundMachineIntent = regexp.MustCompile(`(?i)(?:\b(?:jq|yq|ConvertTo-Json|ConvertFrom-Json|ConvertTo-Csv|Import-Csv|Export-Csv|Format-Hex)\b|--(?:json|xml|csv|porcelain|raw|null|format|output|stat=)|(?:^|\s)-z(?:\s|$)|\|\|\s*(?:true|:)(?:\s|$)|\bnpm\s+test\b|\b(?:pytest|unittest|jest|vitest|cargo\s+test|go\s+test|dotnet\s+test)\b)`)
	compoundSource        = regexp.MustCompile(`(?i)(?:^|[\s;|&])(?:cat|head|tail|sed|Get-Content)(?:\s+[^;|&\r\n]*?)\.(?:go|tsx?|jsx?|py|rs|java|cs|c|cpp|h|ps1|sh|sql|html|css|vue|svelte|ya?ml|toml)(?:[\s"';|&]|$)`)
	compoundDiff          = regexp.MustCompile(`(?m)^(?:diff --git |@@ -[0-9]+(?:,[0-9]+)? \+[0-9]+|--- a/|\+\+\+ b/)`)
	compoundHeading       = regexp.MustCompile(`^(?:==+[^=].*|--+[^-].*--+|#{1,3} \S.*)$`)
)

// A bounded category identifies the actual reason a compound result stayed
// raw. No command, path, output or secret enters receipt accounting.
func compoundBlockReason(command string, raw []byte) string {
	switch {
	case strings.HasSuffix(strings.ToLower(strings.TrimSpace(command)), "# raw"):
		return "raw_optout"
	case everydayPrivate.MatchString(command) || hasSecret([]byte(command)):
		return "private_command"
	case ownCommand.MatchString(command):
		return "compound_recovery"
	case compoundMachineIntent.MatchString(command):
		return "compound_machine"
	case privateCommand.MatchString(command):
		return "private_command"
	case compoundSource.MatchString(command):
		return "compound_source"
	case len(raw) < everydayMinimum:
		return "compound_small"
	case !everydayEligible(command, raw):
		return compoundIneligibleReason(raw)
	case structuredOutput(raw):
		return "compound_machine"
	case compoundDiff.Match(raw):
		return "compound_source"
	case hasFoldMarkers(raw):
		return "compound_already_viewed"
	default:
		return ""
	}
}

// Called only after the existing eligibility guard refused the output. These
// coarse categories explain the boundary without exposing any matching secret,
// byte, command or path. They cannot authorize a transformation.
func compoundIneligibleReason(raw []byte) string {
	switch {
	case len(raw) > filterLimit:
		return "compound_over_limit"
	case recallDisabled():
		return "compound_recovery_unavailable"
	case bytes.ContainsRune(raw, 0) || !utf8.Valid(raw):
		return "compound_nontext"
	default:
		return "compound_protection_guard"
	}
}
func claudeCompoundEligible(command string, raw []byte) bool {
	return compoundBlockReason(command, raw) == ""
}

const compoundExcerptMinimum = 6 * 1024

// Keep complete lines in original order, including every recognized diagnostic
// and section heading. Omitted ranges are explicit. Unlike a semantic
// summary, every selected line is original text, and the entire host stdout
// must be stored successfully before the view can replace it.
func compoundExcerpt(raw []byte) []byte {
	if len(raw) < compoundExcerptMinimum {
		return nil
	}
	lines := bytes.SplitAfter(raw, []byte("\n"))
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	if len(lines) < 40 {
		return nil
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "[Lodecut: completed terminal stdout, %d lines; selected original lines below; omitted ranges are recoverable. This view does not establish the status of individual commands in a compound shell call.]\n", len(lines))
	// Keep the recall instruction next to the omission information; the exact
	// executable/hash is appended by publishIfUseful.
	out.WriteString("Use the recall command below with --grep REGEX --context 2 or --from N --lines N for exact omitted lines.\n")
	start := -1
	for i, line := range lines {
		plain := bytes.TrimRight(line, "\r\n")
		show := i < 12 || i >= len(lines)-8 || supplementDiagnostic.Match(plain) || compoundHeading.Match(plain) ||
			(i > 0 && supplementDiagnostic.Match(lines[i-1])) || (i+1 < len(lines) && supplementDiagnostic.Match(lines[i+1]))
		if !show {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			fmt.Fprintf(&out, "[Lodecut: omitted lines %d-%d]\n", start+1, i)
			start = -1
		}
		out.Write(line)
		if !bytes.HasSuffix(line, []byte("\n")) {
			out.WriteByte('\n')
		}
		// If unusually long or diagnostic-dense, preserve everything raw.
		if out.Len() >= len(raw)*3/4 || out.Len() > oversizedView-512 {
			return nil
		}
	}
	return out.Bytes()
}

func claudeCompoundView(session, key, command string, raw []byte) []byte {
	view, _ := compoundViewReason(session, key, command, raw)
	return view
}

func compoundViewReason(session, key, command string, raw []byte) ([]byte, string) {
	if reason := compoundBlockReason(command, raw); reason != "" {
		return raw, reason
	}
	if deliveredBefore() {
		return raw, "compound_already_viewed"
	}
	if view := everyday(session, key, command, raw); !bytes.Equal(view, raw) {
		return view, ""
	}
	if !compoundInspection.MatchString(command) {
		return raw, "compound_unclassified"
	}
	// Prefer repetition/framing reduction that keeps the facts before choosing
	// an excerpt. The compound inspection and all existing exclusions still apply.
	if view := compactLive(raw, 0); !bytes.Equal(view, raw) {
		return view, ""
	}
	if excerpt := compoundExcerpt(raw); excerpt != nil {
		if view := publishIfUseful(raw, 0, excerpt); !bytes.Equal(view, raw) {
			return view, ""
		}
	}
	return raw, "compound_no_profitable_view"
}

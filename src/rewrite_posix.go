package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Shell syntax, environment assignments, substitutions, redirection, globs
// and quoted words remain untouched. Wrap only simple recognized executable argv.
var posixPlain = regexp.MustCompile(`^[A-Za-z0-9_./:-]+(?: [A-Za-z0-9_./:-]+)*$`)

func posixQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }

func rewritePOSIX(input, session string) string {
	if len(input) > 2048 || input != strings.TrimSpace(input) || privateCommand.MatchString(input) {
		return ""
	}
	mode := ""
	for _, choice := range []struct{ marker, mode string }{{"evidence", "View"}, {"stderr", "Stderr"}, {"pages", "Pages"}, {"repeat", "Repeat"}} {
		for _, name := range []string{"lodecut", "rtk"} {
			if rest, ok := strings.CutSuffix(input, " # "+name+"-"+choice.marker); ok {
				input, mode = rest, choice.mode
				break
			}
		}
		if mode != "" {
			break
		}
	}
	search := strings.HasPrefix(input, "rg ") && searchCommand(input)
	literal := input
	if search {
		// One prevalidated rg flag contains a literal equals sign. Match
		// the remaining simple argv grammar without relaxing shell syntax.
		literal = strings.ReplaceAll(literal, " --color=never", " --color-never")
	}
	if !posixPlain.MatchString(literal) {
		return ""
	}
	args := strings.Fields(input)
	if len(args) < 2 || strings.Contains(args[0], "/") {
		return ""
	}
	git := matches("git (?:status(?: --short| -s| --porcelain)?|log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}))?)", input)
	covered, check := targetedCommand(input)
	literalScript := mode != "" && mode != "View" && matches("(?:node|python3?) [a-zA-Z0-9_.][a-zA-Z0-9_./-]*\\.(?:js|cjs|mjs|py)", input)
	if !covered && !job(input) && !search && !git && !literalScript {
		return ""
	}
	exe := posixQuote(filepath.Join(appDir(), programName()))
	if mode == "Repeat" {
		if !validSnapshotSession(session) {
			return ""
		}
		return exe + " snapshot " + posixQuote(session) + " -- " + input
	}
	if mode != "" {
		return exe + " terminal " + mode + " -- " + input
	}
	if search {
		return exe + " terminal Search -- " + input
	}
	if git {
		return ""
	} // preserve native git output; post-hook may present a view.
	if !validSnapshotSession(session) || os.Getenv("LODECUT_RERUN_DISABLE") == "1" {
		return exe + " terminal Store -- " + input
	}
	if check || !testCommand(input) {
		session = rerunCheck + session
	}
	return exe + " rerun " + posixQuote(session) + " -- " + input
}

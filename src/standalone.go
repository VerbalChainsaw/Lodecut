package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Standalone is the portable route even when a host has no safe result
// replacement API. Preserve argument boundaries, input, stderr and the
// original exit. Raw mode directly inherits all terminal descriptors.
func runStandalone(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	raw := false
	presentation := ""
	var focus *focusQuery
	if len(args) > 0 && (args[0] == "--focus" || args[0] == "--pick") {
		var err error
		if args[0] == "--pick" {
			focus, args, err = parsePick(args[1:])
		} else {
			focus, args, err = parseFocus(args[1:])
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if focus == nil {
		if len(args) > 0 {
			switch args[0] {
			case "--raw":
				raw, args = true, args[1:]
			case "--search":
				presentation, args = "search", args[1:]
			case "--pages":
				presentation, args = "pages", args[1:]
			case "--pages-preview":
				presentation, args = "pages_preview", args[1:]
			case "--catalog":
				presentation, args = "catalog", args[1:]
			case "--query":
				if len(args) < 4 || args[2] != "--" {
					fmt.Fprintln(stderr, "usage: lodecut run --query JSON_OPERATIONS -- EXECUTABLE [ARGS...]")
					return 2
				}
				if _, err := parseLookupOps(args[1]); err != nil {
					fmt.Fprintln(stderr, err)
					return 2
				}
				presentation, args = "query:"+args[1], args[2:]
			}
		}
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
	}
	if len(args) == 0 || args[0] == "--raw" || args[0] == "--focus" || args[0] == "--pick" || args[0] == "--search" || args[0] == "--pages" || args[0] == "--pages-preview" || args[0] == "--catalog" || args[0] == "--query" {
		fmt.Fprintln(stderr, "usage: lodecut run [--raw|--search|--pages|--pages-preview|--catalog] [--] EXECUTABLE [ARGS...] or lodecut run --focus --find TEXT [--grep REGEX] [--context N] -- EXECUTABLE [ARGS...] or lodecut run --pick TEXT [TEXT | --grep REGEX] [--context N] -- EXECUTABLE [ARGS...] or lodecut run --query JSON_OPS -- EXECUTABLE [ARGS...]")
		return 2
	}
	command := typedCommand(args)
	if raw || focus != nil && focus.private || os.Getenv("LODECUT_DISABLE") == "1" || recallDisabled() ||
		hasSecret([]byte(presentation)) || hasSecret([]byte(command)) || hookObservationFamily(command) == "private" || everydayPrivate.MatchString(command) || ownCommand.MatchString(command) {
		c := exec.Command(args[0], args[1:]...)
		c.Stdin, c.Stdout, c.Stderr = stdin, stdout, stderr
		if err := c.Run(); err != nil {
			if child, ok := err.(*exec.ExitError); ok {
				return child.ExitCode()
			}
			fmt.Fprintln(stderr, err)
			return 127
		}
		if strings.HasPrefix(presentation, "query:") {
			fmt.Fprintln(stderr, "[Lodecut: query not applied; original stdout shown.]")
		}
		return 0
	}
	producing = labelFor("", "Standalone", "", command)
	return runTerminalTapped("Run", "Run", "", args, stdin, stdout, stderr, nil, focus, presentation)
}

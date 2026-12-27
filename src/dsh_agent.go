package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed dsh_plugin.mjs
var dshPlugin []byte

type dshEvent struct {
	Event, Session, Call, Folder, Command, Shell, Output, Shown string
	Exit                                                        *int
	Complete, Failed                                            bool
}

func dshFinished(data []byte, out io.Writer) {
	var e dshEvent
	if json.Unmarshal(data, &e) != nil {
		recordHookDiagnostic("dsh", "hook_input_invalid")
		return
	}
	if e.Session == "" || e.Call == "" ||
		!filepath.IsAbs(e.Folder) || e.Command == "" || ownCommand.MatchString(e.Command) ||
		(e.Shell != "Bash" && e.Shell != "PowerShell") {
		return
	}
	session := "dsh:" + e.Session
	code := 0
	if e.Exit != nil {
		code = *e.Exit
	}
	switch e.Event {
	case "view":
		if !e.Complete || e.Failed || e.Exit == nil || code != 0 {
			return
		}
		handledCall = callID(session, e.Call)
		view := (agentRun{forgets: true, completeStdout: true, shell: e.Shell, session: session, folder: e.Folder, command: e.Command, output: e.Output, known: true}).view()
		if view != "" && len(view) < len(e.Output) && strings.Contains(view, "--full") {
			if err := json.NewEncoder(out).Encode(map[string]string{"output": view}); err != nil {
				recordHookDiagnostic("dsh", "hook_reply_failed")
			}
		}
	case "finished":
		if !e.Complete || e.Failed || e.Exit == nil || code != 0 {
			observePortableResult("dsh", session, e.Call, e.Folder, e.Command, "host", 0, 0, false, code, e.Exit != nil, e.Failed)
			return
		}
		raw, shown := []byte(e.Output), []byte(e.Shown)
		reason := ""
		if len(shown) == len(raw) && claudeCompound(e.Command) {
			reason = compoundBlockReason(e.Command, raw)
		}
		observeAgentViewPolicy("dsh", session, e.Call, e.Folder, e.Command, raw, shown, code, true, reason)
	}
}

// Prepare but never enable an explicit startup overlay in the user's selected
// native DSH profile. The normal DSH loader alone mounts the optional plugin.
func prepareDSH(path string, out, errOut io.Writer) int {
	dir, err := filepath.Abs(path)
	if err == nil {
		err = validateNativeStatePath(dir)
	}
	if err == nil {
		err = checkConfigDirs(dir, dir)
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	plugin := filepath.Join(dir, "lodecut-dsh.mjs")
	patch := filepath.Join(dir, "lodecut-dsh.patch.yml")
	// JSON scalar strings are valid YAML and preserve Windows backslashes.
	pluginName, _ := json.Marshal(plugin)
	executable, _ := json.Marshal(exe)
	data := []byte(fmt.Sprintf("- insert:\n    - id: lodecut-native\n      name: %s\n      config:\n        enabled: true\n        executable: %s\n", pluginName, executable))
	files := []struct {
		path string
		data []byte
	}{{plugin, dshPlugin}, {patch, data}}
	for _, f := range files {
		before, err := readRegular(f.path)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if before != nil && !sameConfig(before, f.data) {
			fmt.Fprintf(errOut, "%s already exists with different content; choose a new output directory. No profile updated.\n", f.path)
			return 1
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	for _, f := range files {
		before, err := readRegular(f.path)
		if err == nil && before == nil {
			var file *os.File
			file, err = os.OpenFile(f.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err == nil {
				_, err = file.Write(f.data)
				if closeErr := file.Close(); err == nil {
					err = closeErr
				}
			}
		} else if err == nil && !sameConfig(before, f.data) {
			err = fmt.Errorf("%s changed before preparation; choose a new output directory", f.path)
		}
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	fmt.Fprintf(out, "Prepared explicit DSH overlay: %s\nNo profile enabled or changed. First disable any RTK Workbench in the selected DSH profile using its normal controls, then launch: dsh --profile PROFILE --patch \"%s\"\nWithout this patch the adapter is not loaded.\n", patch, patch)
	return 0
}

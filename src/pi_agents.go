package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
)

//go:embed pi_extension.ts
var piExtension string

func init() {
	for name, label := range map[string]string{"pi": "Pi", "omp": "Oh My Pi"} {
		name, label := name, label
		agentTargets[name] = &agentTarget{
			label: label,
			// Keep Pi and OMP default profiles independent. An explicit custom
			// agent directory can be selected by the user's native installer
			// only after confirming which host owns that directory.
			home: func(user string) string { return filepath.Join(user, "."+name, "agent") },
			file: "extensions/lodecut.ts",
			text: func(exe string) []byte {
				src := strings.Replace(piExtension, "__LODECUT__", string(encodeRaw(exe)), 1)
				return []byte(strings.Replace(src, "__HOST__", string(encodeRaw(name)), 1))
			},
		}
	}
}

func piFinished(name string, data []byte, out io.Writer) {
	var event struct {
		Event   string `json:"event"`
		Session string `json:"session"`
		Folder  string `json:"folder"`
		Command string `json:"command"`
		Output  string `json:"output"`
		Shell   string `json:"shell"`
		Call    string `json:"call"`
		Exit    *int   `json:"exit"`
		Failed  bool   `json:"failed"`
	}
	if json.Unmarshal(data, &event) != nil {
		return
	}
	if event.Event == "compact" && event.Session != "" {
		forgetShown(name + ":" + event.Session)
		return
	}
	if (event.Event != "after" && event.Event != "raw") || (event.Shell != "Bash" && (event.Shell != "PowerShell" || name != "pi")) {
		return
	}
	// Prefix the session to isolate repeat state even if two hosts emit the same ID.
	session := name + ":" + event.Session
	if event.Session == "" || event.Call == "" || !filepath.IsAbs(event.Folder) {
		return
	}
	handledCall = callID(session, event.Call)
	if event.Event == "raw" || event.Exit == nil || *event.Exit != 0 {
		var code int
		if event.Exit != nil {
			code = *event.Exit
		}
		observeAgentView(name, session, event.Call, event.Folder, event.Command, []byte(event.Output), nil, code, event.Exit != nil, event.Failed)
		return
	}
	view := (agentRun{shell: event.Shell, session: session, folder: event.Folder, command: event.Command, output: event.Output, known: true, code: 0}).view()
	observeAgentView(name, session, event.Call, event.Folder, event.Command, []byte(event.Output), []byte(view), 0, true)
	if view != "" {
		_ = json.NewEncoder(out).Encode(map[string]string{"output": view})
	}
}

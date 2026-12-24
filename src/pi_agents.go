package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed pi_extension.ts
var piExtension string

// Exactly the generated dev.5 extension. Only this complete prior template is
// owned for migration; agentTarget.edit still rejects arbitrary user edits.
//
//go:embed pi_extension_dev5.ts.txt
var piExtensionDev5 string

// Exact generated dev.6 adapter, preserving upgrade ownership across the
// local transport hardening.
//
//go:embed pi_extension_dev6.ts.txt
var piExtensionDev6 string

func piConfig(template, exe, name string) []byte {
	src := strings.Replace(template, "__LODECUT__", string(encodeRaw(exe)), 1)
	return []byte(strings.Replace(src, "__HOST__", string(encodeRaw(name)), 1))
}

func init() {
	for name, label := range map[string]string{"pi": "Pi", "omp": "Oh My Pi"} {
		name, label := name, label
		agentTargets[name] = &agentTarget{
			label: label,
			// Pi documents its own custom agent directory. Do not let Pi's
			// override change the independent OMP profile.
			home: func(user string) string {
				if name == "pi" {
					if custom := os.Getenv("PI_CODING_AGENT_DIR"); custom != "" {
						if custom == "~" {
							return user
						}
						if strings.HasPrefix(custom, "~/") || strings.HasPrefix(custom, `~\`) {
							return filepath.Join(user, custom[2:])
						}
						return custom
					}
				}
				return filepath.Join(user, "."+name, "agent")
			},
			file: "extensions/lodecut.ts",
			text: func(exe string) []byte {
				return piConfig(piExtension, exe, name)
			},
			priorText: func(exe string) [][]byte {
				return [][]byte{piConfig(piExtensionDev5, exe, name), piConfig(piExtensionDev6, exe, name)}
			},
		}
	}
}

func piFinished(name string, data []byte, out io.Writer) {
	var event struct {
		Event     string `json:"event"`
		Session   string `json:"session"`
		Folder    string `json:"folder"`
		Command   string `json:"command"`
		Output    string `json:"output"`
		Shell     string `json:"shell"`
		Call      string `json:"call"`
		Exit      *int   `json:"exit"`
		Failed    bool   `json:"failed"`
		Complete  bool   `json:"complete"`
		RawBytes  int64  `json:"rawBytes"`
		ViewBytes int64  `json:"viewBytes"`
	}
	if json.Unmarshal(data, &event) != nil {
		recordHookDiagnostic(name, "hook_input_invalid")
		return
	}
	if event.Event == "compact" && event.Session != "" {
		forgetShown(name + ":" + event.Session)
		return
	}
	if (event.Event != "after" && event.Event != "raw" && !(name == "pi" && (event.Event == "view" || event.Event == "finished"))) || (event.Shell != "Bash" && (event.Shell != "PowerShell" || name != "pi")) {
		return
	}
	// Prefix the session to isolate repeat state even if two hosts emit the same ID.
	session := name + ":" + event.Session
	if event.Session == "" || event.Call == "" || !filepath.IsAbs(event.Folder) {
		return
	}
	if ownCommand.MatchString(event.Command) {
		return
	}
	// The current Pi extension reports only the final tool_execution_end
	// result as measured. Candidate generation itself never claims savings.
	if event.Event == "finished" {
		code := 0
		if event.Exit != nil {
			code = *event.Exit
		}
		complete := event.Complete && !event.Failed && event.Exit != nil && code == 0 &&
			event.RawBytes >= 0 && event.RawBytes <= filterLimit && event.ViewBytes >= 0 && event.ViewBytes <= filterLimit
		if !complete {
			event.RawBytes, event.ViewBytes = 0, 0
		}
		observePortableResult(name, session, event.Call, event.Folder, event.Command, "host", event.RawBytes, event.ViewBytes, complete, code, event.Exit != nil, event.Failed)
		writeDisplayReply(out, nil, resultDisplay(event.RawBytes, event.ViewBytes, complete))
		return
	}
	handledCall = callID(session, event.Call)
	if event.Event == "view" {
		if event.Exit == nil || *event.Exit != 0 || event.Failed {
			return
		}
		view := (agentRun{shell: event.Shell, session: session, folder: event.Folder, command: event.Command, output: event.Output, known: true}).view()
		if view != "" {
			writeDisplayReply(out, map[string]any{"output": view}, "")
		}
		return
	}
	if event.Event == "raw" || event.Exit == nil || *event.Exit != 0 {
		var code int
		if event.Exit != nil {
			code = *event.Exit
		}
		// The raw extension event deliberately covers clipped, cancelled,
		// nontext/structured and ordinary small outputs; it does not convey
		// complete-stream provenance. Do not count an ambiguous preview as
		// a full raw producer. The original host result is untouched.
		observePortableResult(name, session, event.Call, event.Folder, event.Command, "host", 0, 0, false, code, event.Exit != nil, event.Failed)
		if name == "pi" {
			writeDisplayReply(out, nil, resultDisplay(0, 0, false))
		}
		return
	}
	view := (agentRun{shell: event.Shell, session: session, folder: event.Folder, command: event.Command, output: event.Output, known: true, code: 0}).view()
	observeAgentView(name, session, event.Call, event.Folder, event.Command, []byte(event.Output), []byte(view), 0, true)
	if name == "pi" {
		var reply map[string]any
		shown := len(event.Output)
		if view != "" {
			reply = map[string]any{"output": view}
			shown = len(view)
		}
		writeDisplayReply(out, reply, resultDisplay(int64(len(event.Output)), int64(shown), true))
		return
	}
	if view != "" {
		if err := json.NewEncoder(out).Encode(map[string]string{"output": view}); err != nil {
			recordHookDiagnostic(name, "hook_reply_failed")
		}
	}
}

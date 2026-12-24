package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentSetup(t *testing.T) {
	t.Setenv("GEMINI_CLI_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("COPILOT_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	user := t.TempDir()
	folders := map[string]string{"gemini": ".gemini", "qwen": ".qwen", "copilot": ".copilot", "opencode": ".config/opencode"}
	for name, folder := range folders {
		if _, err := agentSetupIn(user, name, true); err == nil || !strings.Contains(err.Error(), "was not found") {
			t.Fatalf("%s is not on this computer: %v", name, err)
		}
		if err := os.MkdirAll(filepath.Join(user, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	own := "{\n  \"theme\": \"mine\",\n  \"hooks\": {\n    \"AfterTool\": [\n      {\n        \"hooks\": [\n          {\n            \"type\": \"command\",\n            \"command\": \"other\"\n          }\n        ]\n      }\n    ]\n  }\n}\n"
	settings := filepath.Join(user, ".gemini", "settings.json")
	if err := os.WriteFile(settings, []byte(own), 0600); err != nil {
		t.Fatal(err)
	}
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(data)
	}
	files := map[string]string{}
	program := filepath.Join(user, ".lodecut", programName())
	for name, folder := range folders {
		path := filepath.Join(user, folder, filepath.FromSlash(agentTargets[name].file))
		for range 2 {
			if _, err := agentSetupIn(user, name, true); err != nil {
				t.Fatal(err)
			}
			if files[name] != "" && files[name] != read(path) {
				t.Fatalf("a second install of %s changed its file", name)
			}
			if files[name] = read(path); strings.Count(files[name], agentFileMark) == 0 || !strings.Contains(files[name], "agent-hook") {
				t.Fatalf("%s:\n%s", name, files[name])
			}
		}
	}
	if !strings.Contains(files["gemini"], `"command": "other"`) || !strings.Contains(files["gemini"], `"theme": "mine"`) {
		t.Fatalf("the user's settings:\n%s", files["gemini"])
	}
	left := len(folders)
	for name, folder := range folders {
		if read(program) == "" {
			t.Fatal("the program went before its last user")
		}
		if _, err := agentSetupIn(user, name, false); err != nil {
			t.Fatal(err)
		}
		if left--; name != "gemini" && strings.Contains(read(filepath.Join(user, folder, filepath.FromSlash(agentTargets[name].file))), agentFileMark) {
			t.Fatalf("%s still has the hook", name)
		}
	}
	if read(settings) != own || read(program) != "" {
		t.Fatalf("after the last uninstall:\n%s", read(settings))
	}
	// Files that are not ours, or that this program cannot rewrite, stay.
	foreign := filepath.Join(user, ".copilot", "hooks", "lodecut.json")
	for path, name := range map[string]string{foreign: "copilot", settings: "gemini"} {
		if err := os.WriteFile(path, []byte("// mine\n{}"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := agentSetupIn(user, name, true); err == nil || read(path) != "// mine\n{}" {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

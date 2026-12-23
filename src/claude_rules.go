package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// The user's permission rules decide on the line that runs. A rule such as
// Bash(*.exe*) or Bash(*|*) could match only what Lodecut adds, and then block a
// command it never meant. Where a rule in a settings file touches the added
// part, the command stays as it is. Claude Code still decides in every case:
// this check can only take the pipe away.

type claudeSettings struct {
	Permissions struct {
		Allow []string `json:"allow"`
		Ask   []string `json:"ask"`
		Deny  []string `json:"deny"`
	} `json:"permissions"`
	ManagedOnly bool `json:"allowManagedPermissionRulesOnly"`
}

const claudeSettingsMax = 4 << 20

var claudePathStart = regexp.MustCompile(`^'?[^']*/`)

func claudeConfigDir() string {
	if home := os.Getenv("CLAUDE_CONFIG_DIR"); home != "" {
		return home
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".claude")
	}
	return ""
}

func claudeSettingsFiles(cwd string) []string {
	files := []string{filepath.Join(claudeConfigDir(), "settings.json")}
	folders := []string{os.Getenv("CLAUDE_PROJECT_DIR")}
	for folder := cwd; ; folder = filepath.Dir(folder) {
		folders = append(folders, folder)
		if folder == filepath.Dir(folder) {
			break
		}
	}
	for _, folder := range folders {
		if folder != "" {
			files = append(files, filepath.Join(folder, ".claude", "settings.json"), filepath.Join(folder, ".claude", "settings.local.json"))
		}
	}
	managed := "/etc/claude-code"
	switch runtime.GOOS {
	case "windows":
		managed = `C:\Program Files\ClaudeCode`
	case "darwin":
		managed = "/Library/Application Support/ClaudeCode"
	}
	files = append(files, filepath.Join(managed, "managed-settings.json"))
	more, _ := filepath.Glob(filepath.Join(managed, "managed-settings.d", "*.json"))
	return append(files, more...)
}

// Whether the pipe may be added as far as the rules in the settings files say.
func claudeRulesAgree(event claudeEventInput, command, piped string) bool {
	added := append(claudePartsOf(piped), piped)
	for _, path := range claudeSettingsFiles(event.Cwd) {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(file, claudeSettingsMax))
		file.Close()
		var settings claudeSettings
		if err != nil || json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &settings) != nil {
			return false // unknown rules
		}
		if settings.ManagedOnly {
			return false // Lodecut's own allow rules do not count, so it would ask
		}
		for _, rule := range append(settings.Permissions.Deny, settings.Permissions.Ask...) {
			for _, part := range added {
				if claudeRuleMatches(rule, event.Tool, part) {
					return false
				}
			}
		}
		if event.Tool == "PowerShell" {
			// An allow rule for exactly "npm test" does not cover
			// "npm test 2>&1", which would then need another decision.
			for _, rule := range settings.Permissions.Allow {
				if claudeRuleMatches(rule, event.Tool, command) && !claudeRuleMatches(rule, event.Tool, command+" 2>&1") {
					return false
				}
			}
		}
	}
	return true
}

func claudePartsOf(piped string) []string {
	var parts []string
	for _, part := range regexp.MustCompile(`; | \| `).Split(piped, -1) {
		parts = append(parts, part, strings.TrimSuffix(part, " 2>&1"), strings.ReplaceAll(part, "'", ""), claudePathStart.ReplaceAllString(part, ""))
	}
	return parts
}

// A generous reading of a rule: when in doubt it matches.
func claudeRuleMatches(rule, tool, command string) bool {
	name, pattern, scoped := strings.Cut(rule, "(")
	if !strings.EqualFold(strings.TrimSpace(name), tool) {
		return false
	}
	pattern = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(pattern), ")"))
	if !scoped || pattern == "" {
		return true
	}
	if prefix, ok := strings.CutSuffix(pattern, ":*"); ok {
		pattern = prefix + " *"
	}
	end := "$"
	if prefix, ok := strings.CutSuffix(pattern, " *"); ok {
		pattern, end = prefix, `(?:\s.*)?$`
	}
	expression, err := regexp.Compile(`(?is)^` + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + end)
	return err != nil || expression.MatchString(command)
}

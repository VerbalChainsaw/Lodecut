package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	hookObservationMaxBytes = 2 * 1024 * 1024
)

var (
	hookObservationUUID    = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	hookObservationToolID  = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,140}$`)
	hookObservationID      = regexp.MustCompile(`^[a-f0-9]{32}$`)
	hookObservationPrivate = regexp.MustCompile(`(?i)secret|passwd|password|token|credential|auth|api[-_]?key|\.env|\.pem`)
)

type hookDecisionObservation struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	At       string `json:"at"`
	Session  string `json:"session"`
	Scope    string `json:"scope"`
	Family   string `json:"family"`
	Mode     string `json:"mode"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type hookCompletionObservation struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	At       string `json:"at"`
	Mode     string `json:"mode"`
	Status   int    `json:"status"`
	RawOut   int64  `json:"raw_out_bytes"`
	RawErr   int64  `json:"raw_err_bytes"`
	ViewOut  int64  `json:"view_out_bytes"`
	ViewErr  int64  `json:"view_err_bytes"`
	Complete bool   `json:"complete"`
}

func hookObservationDisabled() bool {
	return os.Getenv("LODECUT_OBSERVE_DISABLE") == "1" || os.Getenv("LODECUT_DISABLE") == "1"
}

func hookObservationScope(session, cwd string) string {
	if session == "" || !filepath.IsAbs(cwd) {
		return "unknown"
	}
	// Native tool workdirs can be nested inside a test project; match only
	// allowlisted components and persist neither the basename nor the path.
	for _, part := range strings.FieldsFunc(strings.ToLower(cwd), func(r rune) bool { return r == '/' || r == '\\' }) {
		switch part {
		case "lodecut", "rtk-codex", "go-ex", "session-audit", "session-stress", "v12-final-live",
			"rc2-worktree", "rc2-runtime", "rc2-validation", "rtk-performance", "architecture-audit", "live-acceptance":
			return "rtk_audit"
		}
	}
	return "day_to_day"
}

func hookObservationFamily(command string) string {
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(command)), " # raw") || hookObservationPrivate.MatchString(command) {
		return "private"
	}
	first, _, _ := strings.Cut(strings.TrimSpace(command), " ")
	switch strings.ToLower(first) {
	case "rg", "rg.exe", "grep", "findstr", "select-string":
		return "search"
	case "get-content", "get-childitem", "get-item", "cat", "type", "ls", "dir", "head", "tail":
		return "read"
	case "git", "git.exe":
		return "git"
	case "npm", "pnpm", "yarn", "bun", "mvn", "gradle", "gradlew", "ninja", "make", "node", "python", "python3", "pytest", "unittest", "cargo", "go", "dotnet", "npx", "tsc", "eslint", "vitest", "jest", "ruff", "cmake", "msbuild":
		return "build-test"
	default:
		return "other"
	}
}

func validHookObservationMode(mode string) bool {
	switch mode {
	case "Search", "Stderr", "Pages", "Repeat", "Rerun", "Store", "View", "Git", "Legacy", "raw":
		return true
	default:
		return false
	}
}

func hookObservationMode(rewritten string) string {
	if rewritten == "" {
		return "raw"
	}
	// Examine only the generated wrapper prefix, never its embedded command.
	prefix, _, wrapper := strings.Cut(rewritten, " -Command {")
	if wrapper {
		if _, args, found := strings.Cut(prefix, " -Structured "); found {
			mode, _, _ := strings.Cut(args, " ")
			if validHookObservationMode(mode) {
				return mode
			}
		}
		return "Legacy"
	}
	if runtime.GOOS != "windows" {
		prefix, _, _ := strings.Cut(rewritten, " -- ")
		if _, mode, ok := strings.Cut(prefix, "' terminal "); ok && validHookObservationMode(mode) {
			return mode
		}
		if strings.Contains(prefix, "' rerun ") {
			return "Rerun"
		}
		if strings.Contains(prefix, "' snapshot ") {
			return "Repeat"
		}
	}
	if strings.Contains(rewritten, "lodecut.exe' git ") {
		return "Git"
	}
	return "Legacy"
}

func hookObservationReason(command, session, rewritten string) string {
	if rewritten != "" {
		return "rewritten"
	}
	s := strings.TrimSpace(command)
	if strings.HasSuffix(strings.ToLower(s), " # raw") {
		return "raw_optout"
	}
	if (strings.HasSuffix(s, " # lodecut-repeat") || strings.HasSuffix(s, " # rtk-repeat")) && !validSnapshotSession(session) {
		return "missing_scope"
	}
	if strings.ContainsAny(s, "|&<>;\r\n") {
		return "compound"
	}
	if hookObservationFamily(s) == "private" || len(s) == 0 || len(s) > 2048 {
		return "other"
	}
	return "unsupported"
}

// Stable across hook retries when the actual identities are present. A random
// fallback is deliberately unscoped. Never hash command or workdir text.
func hookObservationIdentity(session, toolUse string) (id, safeSession string, stable bool) {
	if hookObservationUUID.MatchString(session) {
		safeSession = strings.ToLower(session)
	}
	if safeSession != "" && hookObservationToolID.MatchString(toolUse) {
		h := sha256.Sum256([]byte(safeSession + "\x00" + toolUse))
		return hex.EncodeToString(h[:16]), safeSession, true
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", safeSession, false
	}
	return hex.EncodeToString(random[:]), safeSession, false
}

// Observe actual hook invocations without changing any command semantics.
// Runtime completion may use only the returned opaque ID, never the original
// command, turn, tool use ID, path, or output.
func observeHook(session, turn, toolUse, cwd, command, rewritten string) string {
	if hookObservationDisabled() {
		return ""
	}
	id, safeSession, stable := hookObservationIdentity(session, toolUse)
	if id == "" {
		return ""
	}
	now := time.Now().UTC()
	scope := "unknown"
	if stable {
		scope = hookObservationScope(safeSession, cwd)
	}
	decision := "bypass"
	if rewritten != "" {
		decision = "rewrite"
	}
	record := hookDecisionObservation{
		Kind: "decision", ID: id, At: now.Format(time.RFC3339Nano),
		Session: safeSession, Scope: scope, Family: hookObservationFamily(command),
		Mode: hookObservationMode(rewritten), Decision: decision,
		Reason: hookObservationReason(command, session, rewritten),
	}
	if !appendHookObservation(now, record) {
		return ""
	}
	_ = appendPortable(now, portableObservation{Kind: "project", ID: id, At: now.Format(time.RFC3339Nano), App: "codex", Project: projectIdentity(cwd)})
	return id
}

func observeCompletion(id, mode string, status int, rawOut, rawErr, viewOut, viewErr int64, complete bool) {
	if hookObservationDisabled() || !hookObservationID.MatchString(id) ||
		!validHookObservationMode(mode) || rawOut < 0 || rawErr < 0 || viewOut < 0 || viewErr < 0 {
		return
	}
	now := time.Now().UTC()
	row := hookCompletionObservation{
		Kind: "completion", ID: id, At: now.Format(time.RFC3339Nano), Mode: mode,
		Status: status, RawOut: rawOut, RawErr: rawErr, ViewOut: viewOut, ViewErr: viewErr, Complete: complete,
	}
	if !appendHookObservation(now, row) && validateNativeStatePath(recallDir()) == nil {
		if other := storeDir(); other != recallDir() {
			_ = appendLocalObservation(other, "hook-observations", now, row)
		}
	}
}

func appendHookObservation(now time.Time, record any) bool {
	return appendLocalObservation(recallDir(), "hook-observations", now, record)
}

func appendLocalObservation(root, ledger string, now time.Time, record any) bool {
	if validateNativeStatePath(root) != nil {
		return false
	}
	data, err := json.Marshal(record)
	if err != nil || len(data) > 1024 {
		return false
	}
	data = append(data, '\n')
	dir := filepath.Join(root, ledger)
	for _, path := range []string{root, dir} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return false
		}
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	// A separate short-wait kernel mutex keeps each record and the file cap
	// coherent across hook processes without blocking the recall pipeline.
	// Failure/contended writes give incomplete coverage, not command failures.
	release, err := acquirePlatformLock(filepath.Clean(dir), "Observation", time.Millisecond)
	if err != nil {
		return false
	}
	defer release()
	path := filepath.Join(dir, now.UTC().Format("2006-01-02")+".jsonl")
	before, err := os.Lstat(path)
	flags := os.O_APPEND | os.O_RDWR
	if os.IsNotExist(err) {
		pruneLocalObservations(dir, now)
		flags |= os.O_CREATE | os.O_EXCL
	} else if err != nil || !before.Mode().IsRegular() {
		return false
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || (before != nil && !os.SameFile(before, info)) ||
		info.Size() > hookObservationMaxBytes-int64(len(data)) {
		return false
	}
	// A process can die before the newline reaches disk. Keep that tail as
	// evidence, but don't concatenate and lose the next valid receipt.
	if info.Size() > 0 {
		var tail [1]byte
		if _, err := f.ReadAt(tail[:], info.Size()-1); err != nil {
			return false
		}
		if tail[0] != '\n' {
			if info.Size() >= hookObservationMaxBytes-int64(len(data)) {
				return false
			}
			data = append([]byte{'\n'}, data...)
		}
	}
	n, err := f.Write(data)
	if err != nil || n != len(data) {
		// A partially written observation is unusable. Roll back only this
		// append under its own lock so later records aren't concatenated.
		_ = f.Truncate(info.Size())
		return false
	}
	return true
}

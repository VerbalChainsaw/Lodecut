package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func gitFixture(t *testing.T) (string, func(...string) []byte) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "missing-global-config"))
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv("GIT_OPTIONAL_LOCKS", "0")
	// Only a disposable path may be used for storage in this test.
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	git := func(args ...string) []byte {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, data)
		}
		return data
	}
	git("init", "-b", "main")
	git("config", "user.name", "Example author with a deliberately long name")
	git("config", "user.email", "engineering.actual.fidelity@example.test")
	git("config", "commit.gpgsign", "false")
	git("config", "core.quotepath", "false")
	git("config", "color.ui", "false")
	git("config", "format.pretty", "medium")
	return dir, git
}

func gitWrite(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

// Independently expand dictionary references and compare original bytes.
func expandGitView(t *testing.T, view []byte) []byte {
	t.Helper()
	if !bytes.HasPrefix(view, []byte("[Git log:")) {
		t.Fatalf("missing author dictionary: %q", view[:min(len(view), 100)])
	}
	head, records, ok := bytes.Cut(view, []byte("\n\n"))
	if !ok {
		t.Fatal("dictionary missing separator")
	}
	refs := map[string][]byte{}
	for _, line := range bytes.Split(head, []byte("\n"))[1:] {
		key, value, ok := bytes.Cut(line, []byte(" = "))
		if !ok || !bytes.HasPrefix(key, []byte("@A")) || !bytes.HasPrefix(value, []byte("Author: ")) {
			t.Fatalf("bad author dictionary entry %q", line)
		}
		if refs[string(key)] != nil {
			t.Fatal("duplicate dictionary key")
		}
		refs[string(key)] = append(append([]byte{}, value...), '\n')
	}
	var expanded bytes.Buffer
	for _, line := range bytes.SplitAfter(records, []byte("\n")) {
		ref, ok := bytes.CutPrefix(bytes.TrimRight(line, "\r\n"), []byte("Author: @"))
		if ok {
			value, found := refs["@"+string(ref)]
			if !found {
				t.Fatalf("unknown author reference %q", ref)
			}
			expanded.Write(value)
			continue
		}
		expanded.Write(line)
	}
	return expanded.Bytes()
}

func TestGitHistoryAuthorDictionaryAndRecovery(t *testing.T) {
	dir, git := gitFixture(t)
	for i := 0; i < 32; i++ {
		if i == 16 {
			git("config", "user.name", "Second example author carrying another full identity")
			git("config", "user.email", "another.full.author.identity@example.test")
		}
		subject := fmt.Sprintf("Change %02d with its complete recorded subject", i)
		if i == 8 {
			subject = strings.Repeat("distinct and deliberately long subject ", 9) + "UNTRUNCATED_SUBJECT"
		}
		if i == 12 {
			var lines []string
			for n := 0; n < 39; n++ {
				lines = append(lines, fmt.Sprintf("Complete body line %02d with relevant facts and Unicode café 日本語", n))
			}
			git("commit", "--allow-empty", "-m", subject, "-m", strings.Join(lines, "\n"))
		} else {
			git("commit", "--allow-empty", "-m", subject)
		}
	}
	raw := git("log", "-32")
	view := gitLogView(raw)
	if len(view) >= len(raw) {
		t.Fatalf("author dictionary grew from %d to %d bytes", len(raw), len(view))
	}
	if !bytes.Equal(expandGitView(t, view), raw) {
		t.Fatal("author reference expansion changed commit data")
	}
	var out, errs bytes.Buffer
	if err := runNativeGit([]string{"log", "-32"}, dir, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if errs.Len() != 0 {
		t.Fatalf("unexpected stderr %q", errs.String())
	}
	match := regexp.MustCompile(`recall ([0-9a-f]{32})\b`).FindSubmatch(out.Bytes())
	if len(match) != 2 {
		t.Fatalf("expected recoverable author dictionary: raw=%d output=%d", len(raw), out.Len())
	}
	full, err := runRecall([]string{"recall", string(match[1]), "--full"})
	if err != nil || !bytes.Equal(full, raw) {
		t.Fatalf("native recall did not recover exact raw history: %v", err)
	}
	if !bytes.Contains(out.Bytes(), []byte("UNTRUNCATED_SUBJECT")) ||
		!bytes.Contains(out.Bytes(), []byte("Complete body line 38")) {
		t.Fatal("long subject or body omitted")
	}
	for _, id := range bytes.Fields(git("log", "-32", "--format=%H")) {
		if !bytes.Contains(out.Bytes(), id) {
			t.Fatal("full SHA omitted")
		}
	}
	out.Reset()
	if err := runNativeGit([]string{"log", "--oneline", "-32"}, dir, &out, &errs); err != nil ||
		!bytes.Equal(out.Bytes(), git("log", "--oneline", "-32")) {
		t.Fatal("explicit custom history changed")
	}
}

func TestGitStatusDiffAndExitFidelity(t *testing.T) {
	dir, git := gitFixture(t)
	for _, file := range []string{"conflict.txt", "rename before.txt", "modified.txt"} {
		gitWrite(t, dir, file, "original\n")
	}
	git("add", ".")
	git("commit", "-m", "baseline")
	git("checkout", "-b", "other")
	gitWrite(t, dir, "conflict.txt", "other\n")
	git("commit", "-am", "side")
	git("checkout", "main")
	gitWrite(t, dir, "conflict.txt", "main\n")
	git("commit", "-am", "conflicting")
	merge := exec.Command("git", "merge", "other")
	merge.Dir = dir
	if err := merge.Run(); err == nil {
		t.Fatal("expected conflict")
	}
	git("mv", "rename before.txt", "rename after.txt")
	gitWrite(t, dir, "modified.txt", "different\n")
	gitWrite(t, dir, "café_日本語.txt", "new\n")
	for _, args := range [][]string{{"status"}, {"diff"}, {"log", "-1"}} {
		raw := git(args...)
		var out, errs bytes.Buffer
		if err := runNativeGit(args, dir, &out, &errs); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(raw, out.Bytes()) {
			t.Fatalf("git %v changed output", args)
		}
	}
	nonRepo := t.TempDir()
	for _, args := range [][]string{{"status"}, {"log", "-10"}} {
		var out, errs bytes.Buffer
		err := runNativeGit(args, nonRepo, &out, &errs)
		exitErr, ok := err.(*exec.ExitError)
		if !ok || exitErr.ExitCode() != 128 || !bytes.Contains(errs.Bytes(), []byte("not a git repository")) {
			t.Fatalf("git %v failed with wrong status or diagnostics: %v, %q", args, err, errs.String())
		}
	}
}

func TestGitHistoryUnknownFormatRaw(t *testing.T) {
	for _, raw := range [][]byte{[]byte("data\n"), []byte("commit abcd\nAuthor: example <e@e>\nDate: Monday\n\n    Body\n")} {
		if !bytes.Equal(gitLogView(raw), raw) {
			t.Fatal("changed unsupported Git output")
		}
	}
}

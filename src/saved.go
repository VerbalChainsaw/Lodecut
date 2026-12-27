package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// What each stored output came from. The store itself names outputs only by
// their hash, which says nothing in a list, in a search over all of them or in
// the reminder after a conversation was compacted.
type savedLabel struct {
	Command string `json:"command"`
	Folder  string `json:"folder"`
	Session string `json:"session"` // a hash, only ever compared
	Tool    string `json:"tool"`    // the shell whose syntax a recall command needs
}

type savedOutput struct {
	savedLabel
	Run   string `json:"run,omitempty"`
	Exit  *int   `json:"exit,omitempty"`
	Lines int    `json:"lines"`
	Time  int64  `json:"time"`
}

type savedIndex struct {
	// Two folders or sessions can print exactly the same.
	Outputs map[string][]savedOutput `json:"origins"`
	Runs    map[string]savedRun      `json:"runs"` // announced by a hook, printed by another process
	// What the model has on screen: by command, forgotten when it is compacted.
	Shown map[string]savedShow `json:"shown,omitempty"`
	// Results that were handled, by a hash of the agent's id for the call.
	Calls map[string]int64 `json:"calls,omitempty"`
}

type savedShow struct {
	Session string `json:"session"`
	ID      string `json:"id"`
	Time    int64  `json:"time"`
}

type savedRun struct {
	savedLabel
	Time int64 `json:"time"`
	Held bool  `json:"held,omitempty"` // left something running that held the pipe
}

const (
	savedIndexName  = "saved-outputs-v1.json"
	savedIndexBytes = 512 * 1024
	savedRunsMax    = 64
	savedShowsMax   = 200
	savedCallsMax   = 50
	savedCommandMax = 160
	savedFolderMax  = 60
	savedOriginsMax = 4
	savedShown      = 40 // matching lines per search
	savedLineMax    = 240
	savedListed     = 30
	savedReminded   = 8
	savedSearchTime = 10 * time.Second
)

// The command whose output this process stores. Empty: stored without a label.
var (
	producing    savedLabel
	producingRun string
)

func labelFor(session, tool, folder, command string) savedLabel {
	if folder == "" {
		folder, _ = os.Getwd()
	}
	if hasSecret([]byte(command)) || privateCommand.MatchString(command) {
		command = "a command"
	}
	return savedLabel{plainText(command, savedCommandMax), folder, sessionHash(session), tool}
}

// Labels are read by an agent. A folder can have any name, so keep each one on
// its line, free of control characters, and short.
func plainText(text string, most int) string {
	text = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, text)
	if r := []rune(text); len(r) > most {
		text = string(r[:most]) + "..."
	}
	return text
}

func sessionHash(session string) string {
	session = strings.TrimPrefix(session, rerunCheck)
	if session == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(session)))[:16]
}

// "C:\...\pwsh.exe -File C:\...\npm.ps1 test" was typed as "npm test".
func typedCommand(argv []string) string {
	for i, arg := range argv {
		if i > 0 && strings.EqualFold(arg, "-File") && i+1 < len(argv) && strings.EqualFold(filepath.Ext(argv[i+1]), ".ps1") {
			argv = argv[i+1:]
			break
		}
	}
	words := make([]string, len(argv))
	for i, arg := range argv {
		if i == 0 {
			arg = arg[strings.LastIndexAny(arg, `/\`)+1:]
			switch strings.ToLower(filepath.Ext(arg)) {
			case ".exe", ".cmd", ".bat", ".ps1":
				arg = arg[:len(arg)-4]
			}
		} else if strings.ContainsAny(arg, " \t") {
			arg = `"` + arg + `"`
		}
		words[i] = arg
	}
	return strings.Join(words, " ")
}

func readSaved(dir string) savedIndex {
	var index savedIndex
	path := filepath.Join(dir, savedIndexName)
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() <= savedIndexBytes {
		if data, err := os.ReadFile(path); err != nil || json.Unmarshal(data, &index) != nil {
			index = savedIndex{} // only labels are lost
		}
	}
	if index.Outputs == nil {
		index.Outputs = map[string][]savedOutput{}
	}
	if index.Runs == nil {
		index.Runs = map[string]savedRun{}
	}
	if index.Shown == nil {
		index.Shown = map[string]savedShow{}
	}
	if index.Calls == nil {
		index.Calls = map[string]int64{}
	}
	return index
}

// The call whose result this process handles, if the agent names it.
var handledCall string

func callID(session, call string) string {
	if session == "" || call == "" {
		return ""
	}
	return sessionHash(session + "\n" + call)
}

// deliveredBefore reports whether this very result was handled already: the
// hook is registered twice, or the agent sent the event again. The model did
// not see it twice, so nothing may be hidden for being the same.
func deliveredBefore() (before bool) {
	call := handledCall
	if call == "" {
		return false
	}
	handledCall = ""
	dir, err := entriesDir()
	if err != nil {
		return false
	}
	_ = withRecallLock(dir, func() error {
		editSaved(dir, func(index savedIndex) {
			_, before = index.Calls[call]
			index.Calls[call] = time.Now().UnixNano()
			for len(index.Calls) > savedCallsMax {
				oldest := ""
				for key, at := range index.Calls {
					if oldest == "" || at < index.Calls[oldest] {
						oldest = key
					}
				}
				delete(index.Calls, oldest)
			}
		})
		return nil
	})
	return before
}

// Change the labels. The caller holds the store's lock. A label is never worth
// an error: without one the output is still stored and can be recalled.
func editSaved(dir string, edit func(savedIndex)) {
	index := readSaved(dir)
	edit(index)
	for id := range index.Outputs {
		if _, err := os.Lstat(filepath.Join(dir, id+".gz")); errors.Is(err, fs.ErrNotExist) {
			delete(index.Outputs, id)
		}
	}
	for len(index.Runs) > savedRunsMax {
		oldest := ""
		for key, run := range index.Runs {
			if oldest == "" || run.Time < index.Runs[oldest].Time {
				oldest = key
			}
		}
		delete(index.Runs, oldest)
	}
	for len(index.Shown) > savedShowsMax {
		oldest := ""
		for key, show := range index.Shown {
			if oldest == "" || show.Time < index.Shown[oldest].Time {
				oldest = key
			}
		}
		delete(index.Shown, oldest)
	}
	data, err := json.Marshal(index)
	path := filepath.Join(dir, savedIndexName)
	if info, statErr := os.Lstat(path); err != nil || len(data) > savedIndexBytes || statErr == nil && !info.Mode().IsRegular() {
		return
	}
	pending, err := os.MkdirTemp(dir, "pending-")
	if err != nil {
		return
	}
	defer os.RemoveAll(pending)
	temp := filepath.Join(pending, "saved.json")
	if os.WriteFile(temp, data, 0600) == nil {
		_ = os.Rename(temp, path)
	}
}

// Called with the store's lock held, right after an output was stored.
func labelSaved(dir, id string, raw []byte) {
	if producing.Command == "" {
		return
	}
	lines := bytes.Count(raw, []byte("\n"))
	if !bytes.HasSuffix(raw, []byte("\n")) {
		lines++
	}
	editSaved(dir, func(index savedIndex) {
		origins := slices.DeleteFunc(index.Outputs[id], func(old savedOutput) bool { return old.savedLabel == producing })
		origins = append(origins, savedOutput{savedLabel: producing, Run: producingRun, Lines: lines, Time: time.Now().UnixNano()})
		index.Outputs[id] = origins[max(0, len(origins)-savedOriginsMax):]
	})
}

func labelExit(dir, id string, code int) {
	if producing.Command == "" || code < 0 {
		return
	}
	editSaved(dir, func(index savedIndex) {
		for i := range index.Outputs[id] {
			if output := &index.Outputs[id][i]; output.savedLabel == producing {
				output.Exit = &code
			}
		}
	})
}

func (output savedOutput) describe(now time.Time) string {
	command := output.Command
	if command == "" {
		command = "output"
	}
	if here, err := os.Getwd(); output.Folder != "" && (err != nil || !strings.EqualFold(filepath.Clean(here), filepath.Clean(output.Folder))) {
		command += " in " + plainText(filepath.Base(output.Folder), savedFolderMax)
	}
	parts := []string{command, age(now.Sub(time.Unix(0, output.Time)))}
	if output.Exit != nil {
		parts = append(parts, fmt.Sprintf("exit %d", *output.Exit))
	}
	if output.Lines > 0 {
		parts = append(parts, fmt.Sprintf("%d lines", output.Lines))
	}
	return strings.Join(parts, ", ")
}

func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < 2*time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours())/24)
}

type savedFile struct {
	id     string
	output savedOutput
	dir    string
}

// Whether a folder belongs to the one this program was started in: the same,
// inside it, or around it.
func savedNear(folder string) bool {
	here, err := os.Getwd()
	if err != nil || folder == "" {
		return false
	}
	inside := func(outer, inner string) bool {
		way, err := filepath.Rel(outer, inner)
		return err == nil && way != ".." && !strings.HasPrefix(way, ".."+string(filepath.Separator))
	}
	return inside(here, folder) || inside(folder, here)
}

// The stored outputs that one of the wanted origins produced, the newest
// first. The rest are only counted.
func savedFiles(wanted func(savedOutput) bool) (files []savedFile, other int, err error) {
	known := map[string]bool{}
	read := func(dir string) error {
		entries, err := listEntries(dir)
		if err != nil {
			return err
		}
		index := readSaved(dir)
		for i := len(entries) - 1; i >= 0; i-- {
			id, native := strings.CutSuffix(entries[i].name, ".gz")
			if !native {
				other++
				continue
			}
			if known[id] {
				continue // in both stores
			}
			known[id] = true
			origins := index.Outputs[id]
			if len(origins) == 0 {
				origins = []savedOutput{{Time: entries[i].mtime.UnixNano()}}
			}
			found := false
			for at := len(origins) - 1; at >= 0 && !found; at-- {
				if found = wanted(origins[at]); found {
					files = append(files, savedFile{id, origins[at], dir})
				}
			}
			if !found {
				other++
			}
		}
		return nil
	}
	dir, err := entriesDir()
	if err != nil {
		return nil, 0, err
	}
	err = withRecallLock(dir, func() error {
		if err := makeRoom(dir, "", 0, 0); err != nil {
			return err
		}
		return read(dir)
	})
	// The other store may be read-only here, and its files never change.
	if elsewhere := otherStore(); elsewhere != "" && err == nil {
		_ = read(elsewhere)
	}
	slices.SortStableFunc(files, func(a, b savedFile) int {
		return -int(min(1, max(-1, a.output.Time-b.output.Time)))
	})
	return files, other, err
}

// recall --all [--grep REGEX [--context N] | --find TEXT]
//
// This searches the outputs of the current folder. The same search over every
// folder is a command of its own, recall-everywhere, so that a permission rule
// for recall in one project does not open the outputs of all others.
func recallAll(args []string, everywhere bool) ([]byte, error) {
	const usage = "use recall --all, recall --all --grep REGEX [--context N], recall --all --find TEXT, or recall --all --about WORDS; recall-everywhere may replace recall --all"
	if len(args) == 2 && args[0] == "--about" {
		if len(args[1]) == 0 || len(args[1]) > 256 || len(aboutTerms(args[1])) == 0 {
			return nil, errors.New(usage)
		}
		files, other, err := savedFiles(func(output savedOutput) bool { return everywhere || savedNear(output.Folder) })
		if err != nil {
			return nil, err
		}
		out := aboutSaved(files, args[1], time.Now())
		if other > 0 {
			out = fmt.Appendf(out, "[%d other or unsupported outputs not searched]\n", other)
		}
		return out, nil
	}
	var match func([]byte) bool
	var locate func([]byte) []int
	context, contextSet := 0, false
	for i := 0; i < len(args); i += 2 {
		if i+1 >= len(args) {
			return nil, errors.New(usage)
		}
		value := args[i+1]
		switch {
		case args[i] == "--grep" && match == nil:
			pattern, err := regexp.Compile(value)
			if err != nil {
				return nil, err
			}
			match, locate = pattern.Match, pattern.FindIndex
		case args[i] == "--find" && match == nil && value != "" && len(value) <= 256:
			match = func(line []byte) bool { return bytes.Contains(line, []byte(value)) }
			locate = func(line []byte) []int {
				at := bytes.Index(line, []byte(value))
				if at < 0 {
					return nil
				}
				return []int{at, at + len(value)}
			}
		case args[i] == "--context" && !contextSet && matches("[0-9]|1[0-9]|20", value):
			_, _ = fmt.Sscan(value, &context)
			contextSet = true
		default:
			return nil, errors.New(usage)
		}
	}
	if contextSet && match == nil {
		return nil, errors.New(usage)
	}
	files, other, err := savedFiles(func(output savedOutput) bool { return everywhere || savedNear(output.Folder) })
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var out bytes.Buffer
	rest := func(verb string) {
		if other > 0 && everywhere {
			fmt.Fprintf(&out, "[%d outputs of the optional engine are not %s: see recall --list]\n", other, verb)
		} else if other > 0 {
			fmt.Fprintf(&out, "[%d outputs from other or unknown folders are not %s: use recall-everywhere]\n", other, verb)
		}
	}
	if match == nil {
		for i, file := range files {
			if i == savedListed {
				fmt.Fprintf(&out, "[%d older outputs are not listed]\n", len(files)-i)
				break
			}
			fmt.Fprintf(&out, "%s  %s\n", file.id[:12], file.output.describe(now))
		}
		if out.Len() == 0 {
			out.WriteString("(no recall entries)\n")
		}
		rest("listed")
		return out.Bytes(), nil
	}
	shown, found, attempted, completed, partial, failed, older := 0, 0, 0, 0, 0, 0, 0
	seen := map[string]bool{}
	for _, file := range files {
		// Lock for one entry at a time, so that running commands can still
		// store their output. An entry that is gone was pruned.
		if shown >= savedShown || time.Since(now) > savedSearchTime {
			break
		}
		attempted++
		var raw []byte
		if err := withRecallLock(file.dir, func() (err error) {
			raw, err = readNative(filepath.Join(file.dir, file.id+".gz"), file.id)
			return err
		}); err != nil {
			failed++
			continue
		}
		lines := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
		var hits []int
		repeated := 0
		finished := true
		for n, line := range lines {
			if n%128 == 0 && time.Since(now) > savedSearchTime {
				finished = false
				break
			}
			if match(line) {
				// Runs of one command repeat most lines. Show the newest.
				text := string(ansiCode.ReplaceAll(line, nil))
				if kind, short := classifyRerun(line, false); kind == rerunPass {
					text = short // without its time
				}
				if seen[text] {
					repeated++
				} else {
					seen[text] = true
					hits = append(hits, n)
				}
			}
		}
		if finished {
			completed++
		} else {
			partial++
		}
		if len(hits)+repeated == 0 {
			continue
		}
		found++
		if len(hits) == 0 {
			older++
			continue
		}
		fmt.Fprintf(&out, "[%s  %s: %d matching lines", file.id[:12], file.output.describe(now), len(hits))
		if repeated > 0 {
			fmt.Fprintf(&out, ", %d more as above", repeated)
		}
		out.WriteString("]\n")
		last := -1
		for i, n := range hits {
			if shown == savedShown {
				fmt.Fprintf(&out, "[%d more matching lines here]\n", len(hits)-i)
				break
			}
			shown++
			for at := max(last+1, n-context); at <= min(len(lines)-1, n+context); at++ {
				if last >= 0 && at > last+1 && context > 0 {
					out.WriteString("--\n")
				}
				clean := ansiCode.ReplaceAll(lines[at], nil)
				pos, length := -1, 0
				if span := locate(clean); span != nil {
					pos, length = span[0], span[1]-span[0]
				}
				fmt.Fprintf(&out, "%d: %s\n", at+1, clipEvidenceLine(clean, savedLineMax, pos, length))
				last = at
			}
		}
	}
	if found == 0 {
		if completed == len(files) {
			fmt.Fprintf(&out, "No match in %d stored outputs.\n", completed)
		} else {
			fmt.Fprintf(&out, "No match in %d fully searched stored outputs.\n", completed)
		}
	}
	if older > 0 {
		fmt.Fprintf(&out, "[%d more outputs have only lines that are shown above]\n", older)
	}
	if failed > 0 {
		fmt.Fprintf(&out, "[%d entries were unavailable]\n", failed)
	}
	if partial > 0 {
		fmt.Fprintf(&out, "[%d partially searched outputs; results incomplete within the time bound]\n", partial)
	}
	if attempted < len(files) {
		fmt.Fprintf(&out, "[%d older outputs were not searched. Use a narrower pattern.]\n", len(files)-attempted)
	}
	rest("searched")
	if found > 0 {
		out.WriteString("[Read around a line: recall ID --from N --lines N]\n")
	}
	return out.Bytes(), nil
}

// Keep the actual matched bytes in a bounded line excerpt when possible.
// Omitted prefix/suffix counts are explicit; the recall ID and line number
// still refer to the complete original, not the rendered snippet.
func clipEvidenceLine(line []byte, limit, at, length int) []byte {
	line = bytes.TrimSuffix(line, []byte("\r"))
	if len(line) <= limit {
		return line
	}
	start := 0
	if at >= 0 && at < len(line) {
		start = max(0, min(at-limit/3, len(line)-limit))
		if length <= limit {
			start = max(start, at+length-limit)
		}
		start = min(start, at)
	}
	// Round forward where possible so the end of the match stays inside
	// the byte budget; an invalid byte offset must never split a rune.
	for start < at && !utf8.RuneStart(line[start]) {
		start++
	}
	for start > 0 && !utf8.RuneStart(line[start]) {
		start--
	}
	end := min(len(line), start+limit)
	for end < len(line) && end > start && !utf8.RuneStart(line[end]) {
		end--
	}
	var out []byte
	if start > 0 {
		out = fmt.Appendf(out, "[... %d earlier bytes] ", start)
	}
	out = append(out, line[start:end]...)
	if end < len(line) {
		out = fmt.Appendf(out, "[... %d more bytes]", len(line)-end)
	}
	return out
}

// Compaction drops the outputs from the conversation but not from the store.
// Name what this session can still read, once per command.
func savedReminder(session string) string {
	hash := sessionHash(session)
	if hash == "" || recallDisabled() {
		return ""
	}
	// Nothing to remind of: do not create a store for that.
	if _, err := os.Lstat(filepath.Join(recallDir(), "entries", savedIndexName)); err != nil && otherStore() == "" {
		return ""
	}
	files, _, err := savedFiles(func(output savedOutput) bool { return output.Session == hash })
	if err != nil {
		return ""
	}
	now := time.Now()
	var list strings.Builder
	listed := 0
	seen := map[string]bool{}
	for _, file := range files {
		key := file.output.Folder + "\n" + file.output.Command
		if seen[key] {
			continue
		}
		seen[key] = true
		if listed++; listed > savedReminded {
			continue
		}
		// Other tools may add their own text at this point, so stay brief.
		file.output.Command = plainText(file.output.Command, 80)
		if listed == 1 && file.output.Tool != "Codex" {
			recallProgram = agentRecallProgram(file.output.Tool) // the shell this session uses
		}
		fmt.Fprintf(&list, "- %s  %s\n", file.id[:12], file.output.describe(now))
	}
	if listed == 0 {
		return ""
	}
	if listed > savedReminded {
		fmt.Fprintf(&list, "- %d more commands\n", listed-savedReminded)
	}
	program := recallProgram()
	return "Lodecut still has complete outputs from before this conversation was compacted (the newest of each command):\n" + list.String() +
		"To see one again, do not rerun the command. Use: " + program + " recall ID --grep REGEX --context 2\n" +
		"Search all of them: " + program + " recall --all --grep REGEX\n" +
		"They show the state at that time. Rerun a command to check later changes."
}

func remindSaved(session string, out io.Writer) {
	forgetShown(session)
	if text := savedReminder(session); text != "" {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "SessionStart", "additionalContext": text}})
	}
}

const (
	shownMinimum = 1200
	shownFor     = 30 * time.Minute
)

// Whether the model already has exactly this output of this command on
// screen. The answer is given once: whoever asks again right after being told
// so wants to see it, and gets it.
func alreadyShown(session, key string, raw []byte) (ago string, same bool) {
	dir, err := entriesDir()
	if err != nil || session == "" || len(raw) < shownMinimum || !eligibleNative(raw) {
		return "", false
	}
	id, now := nativeID(raw), time.Now().UnixNano()
	if withRecallLock(dir, func() error {
		editSaved(dir, func(index savedIndex) {
			before, found := index.Shown[key]
			same = found && before.ID == id && now >= before.Time && now-before.Time < int64(shownFor)
			if same {
				ago = age(time.Duration(now - before.Time))
				delete(index.Shown, key)
			} else {
				index.Shown[key] = savedShow{sessionHash(session), id, now}
			}
		})
		return nil
	}) != nil {
		return "", false
	}
	return ago, same
}

func forgetShown(session string) {
	if session == "" || recallDisabled() {
		return
	}
	dir, err := entriesDir()
	if err != nil {
		return
	}
	_ = withRecallLock(dir, func() error {
		editSaved(dir, func(index savedIndex) {
			for key, show := range index.Shown {
				if show.Session == sessionHash(session) {
					delete(index.Shown, key)
				}
			}
		})
		return nil
	})
}

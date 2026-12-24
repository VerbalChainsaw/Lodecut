package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"
	"unicode"
)

const (
	snapshotIndexName  = "snapshot-index-v1.json"
	snapshotIndexBytes = 128 * 1024
	snapshotIndexMax   = 256
	snapshotAge        = 24 * time.Hour
	snapshotMinBytes   = 2 * 1024
)

// Only explicit session scopes are accepted. Hash the scope with the actual
// command and directory; never share an index key across sessions by default.
func validSnapshotSession(scope string) bool {
	if len(scope) == 0 || len(scope) > 128 {
		return false
	}
	for _, r := range scope {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '.' || r == '_' || r == ':' || r == '-') {
			return false
		}
	}
	return true
}

func snapshotKey(scope string, cmd *exec.Cmd) (string, error) {
	if !validSnapshotSession(scope) {
		return "", errors.New("invalid snapshot scope")
	}
	cwd := cmd.Dir
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return "", err
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", err
	}
	// Arguments and the resolved executable are both part of the key. The
	// producer still executes on every observation, even if the key matches.
	identity, err := json.Marshal(struct {
		Scope, Directory, Executable string
		Args                         []string
	}{scope, cwd, cmd.Path, cmd.Args})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(identity)), nil
}

// Explicit snapshot comparisons need a complete result to determine equality.
// Until completion capture both channels separately with a shared memory cap.
// On overflow switch to raw writes, including the entire buffered prefix.
type snapshotBudget struct {
	used     atomic.Int64
	overflow atomic.Bool
	limit    int
}

type snapshotCapture struct {
	buffer bytes.Buffer
	target io.Writer
	budget *snapshotBudget
}

func (s *snapshotCapture) Write(data []byte) (int, error) {
	if !s.budget.overflow.Load() && s.budget.used.Add(int64(len(data))) <= int64(s.budget.limit) {
		return s.buffer.Write(data)
	}
	s.budget.overflow.Store(true)
	if err := s.flush(); err != nil {
		return 0, err
	}
	return s.target.Write(data)
}

func (s *snapshotCapture) flush() error {
	_, err := s.buffer.WriteTo(s.target)
	return err
}

type snapshotEntry struct {
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Exit   int    `json:"exit"`
	Time   int64  `json:"time"`
	// A later run began and has not been recorded: it is still running, was
	// stopped, or could not be written.
	Open bool `json:"open,omitempty"`
}

type snapshotIndex map[string]snapshotEntry

func snapshotReadIndex(dir string) (snapshotIndex, error) {
	result := make(snapshotIndex)
	path := filepath.Join(dir, snapshotIndexName)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("Lodecut snapshot index is not a regular file")
	}
	// A corrupted or oversized owned index supplies no usable prior state.
	// Rebuild only from newly verified observations.
	if info.Size() > snapshotIndexBytes {
		return result, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, snapshotIndexBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > snapshotIndexBytes || json.Unmarshal(data, &result) != nil || result == nil {
		return make(snapshotIndex), nil
	}
	return result, nil
}

func snapshotTrim(index snapshotIndex, now time.Time, keep string) {
	age := retentionPolicy().age
	if age > snapshotAge {
		age = snapshotAge
	}
	cutoff := now.Add(-age).UnixNano()
	for key, entry := range index {
		if entry.Time < cutoff || entry.Time > now.UnixNano() {
			delete(index, key)
		}
	}
	limit := retentionPolicy().entries
	if limit > snapshotIndexMax {
		limit = snapshotIndexMax
	}
	if len(index) <= limit {
		return
	}
	keys := make([]string, 0, len(index))
	for key := range index {
		if key != keep {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if index[keys[i]].Time == index[keys[j]].Time {
			return keys[i] < keys[j]
		}
		return index[keys[i]].Time < index[keys[j]].Time
	})
	for _, key := range keys {
		if len(index) <= limit {
			break
		}
		delete(index, key)
	}
}

func snapshotWriteIndex(dir string, index snapshotIndex) error {
	data, err := json.Marshal(index)
	if err != nil || len(data) > snapshotIndexBytes {
		return errors.New("Lodecut snapshot index exceeds size limit")
	}
	// The normal recall pending-directory cleanup handles a crash between
	// creating and renaming this file. Never accumulate unbounded sidecars.
	pending, err := os.MkdirTemp(dir, "pending-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(pending)
	temp := filepath.Join(pending, "snapshot-index.json")
	if err := os.WriteFile(temp, data, 0600); err != nil {
		return err
	}
	return os.Rename(temp, filepath.Join(dir, snapshotIndexName))
}

func snapshotID(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	return nativeID(data)
}

func snapshotExact(dir, id string, original []byte, now time.Time) bool {
	if id == "" {
		return len(original) == 0
	}
	if snapshotID(original) != id {
		return false
	}
	path := filepath.Join(dir, id+".gz")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || now.Sub(info.ModTime()) > retentionPolicy().age {
		return false
	}
	actual, err := readNative(path, id)
	return err == nil && bytes.Equal(actual, original)
}

// Used in the human-only changed and unchanged views. A nonempty small
// companion stream keeps its original bytes. The status comparison covers
// both even when just one stream has enough content to benefit.
func snapshotHint(stream string, id string, code int, unchanged bool) []byte {
	state := "retained"
	if unchanged {
		state = "UNCHANGED against prior verified snapshot (stdout, stderr and exit match)"
	}
	return []byte(fmt.Sprintf("[Lodecut snapshot %s; %s; exit %d]\n%s\nUse --find TEXT or --grep REGEX --context 2 on this recall command for narrow recovery.\n",
		state, stream, code, recoveryHint(id)))
}

func snapshotWorthwhile(data []byte, stream string, id string, code int) bool {
	if len(data) < 512 {
		return false
	}
	before := estimatedTokens(data)
	after := estimatedTokens(snapshotHint(stream, id, code, true))
	if stream == "stderr" {
		after += estimatedTokens(snapshotStderrFooter(id))
	}
	return before-after >= 64 && after*100 <= before*85
}

func snapshotStderrFooter(id string) []byte {
	return []byte("\n[Lodecut snapshot stderr recovery] " + recoveryHint(id) + "\n")
}

func snapshotEligible(data []byte) bool {
	if !eligibleNative(data) || hasFoldMarkers(data) || bytes.Contains(data, []byte("@LDC-")) || bytes.Contains(data, []byte("@RTK-")) {
		return false
	}
	for _, r := range string(data) {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
	}
	return true
}

// Use the existing gzip store and its exact read-back and retention lock.
// Check prior intact entries before publishing the current bytes so an
// evicted or damaged prior record can never masquerade as unchanged. Publish
// both streams under this one lock on every OS. Commit the bounded metadata
// only after both native entries are verified.
func snapshotRemember(key string, stdout, stderr []byte, code int) (bool, error) {
	dir, err := entriesDir()
	if err != nil {
		return false, err
	}
	next := snapshotEntry{Stdout: snapshotID(stdout), Stderr: snapshotID(stderr), Exit: code}
	unchanged := false
	err = withRecallLock(dir, func() error {
		now := time.Now()
		if err := makeRoom(dir, "", 0, 0); err != nil {
			return err
		}
		index, err := snapshotReadIndex(dir)
		if err != nil {
			return err
		}
		snapshotTrim(index, now, key)
		prior, found := index[key]
		unchanged = found && prior.Stdout == next.Stdout && prior.Stderr == next.Stderr &&
			prior.Exit == next.Exit && snapshotExact(dir, prior.Stdout, stdout, now) &&
			snapshotExact(dir, prior.Stderr, stderr, now)
		if !unchanged {
			for _, stream := range []struct {
				id   string
				data []byte
			}{{next.Stdout, stdout}, {next.Stderr, stderr}} {
				if stream.id == "" || snapshotExact(dir, stream.id, stream.data, now) {
					continue
				}
				if info, err := os.Lstat(filepath.Join(dir, stream.id+".gz")); err == nil && !info.Mode().IsRegular() {
					return errors.New("Lodecut snapshot entry is not a regular file")
				}
				if err := keepNativeIn(dir, stream.data, stream.id, true); err != nil {
					return err
				}
			}
		}
		now = time.Now()
		if !snapshotExact(dir, next.Stdout, stdout, now) || !snapshotExact(dir, next.Stderr, stderr, now) {
			return errors.New("Lodecut snapshot recovery verification failed")
		}
		for _, id := range []string{next.Stdout, next.Stderr} {
			if id != "" {
				if err := os.Chtimes(filepath.Join(dir, id+".gz"), now, now); err != nil {
					return err
				}
			}
		}
		next.Time = now.UnixNano()
		index[key] = next
		snapshotTrim(index, now, key)
		return snapshotWriteIndex(dir, index)
	})
	return unchanged && err == nil, err
}

// Clear the previous comparison when an observation had to pass through.
// Don't create any directories or metadata for a first small/ineligible call.
func snapshotForget(key string) {
	path := filepath.Join(storeDir(), "entries")
	info, err := os.Lstat(filepath.Join(path, snapshotIndexName))
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	dir, err := entriesDir()
	if err != nil {
		return
	}
	_ = withRecallLock(dir, func() error {
		index, err := snapshotReadIndex(dir)
		if err != nil {
			return err
		}
		if _, exists := index[key]; !exists {
			return nil
		}
		delete(index, key)
		snapshotTrim(index, time.Now(), "")
		return snapshotWriteIndex(dir, index)
	})
}

func snapshotPresent(key string, stdout, stderr []byte, code int) ([]byte, []byte) {
	total := len(stdout) + len(stderr)
	if total < snapshotMinBytes || total > filterLimit || !snapshotEligible(stdout) || !snapshotEligible(stderr) {
		if !recallDisabled() {
			snapshotForget(key)
		}
		return stdout, stderr
	}
	stdoutID, stderrID := snapshotID(stdout), snapshotID(stderr)
	outProfitable := snapshotWorthwhile(stdout, "stdout", stdoutID, code)
	errProfitable := snapshotWorthwhile(stderr, "stderr", stderrID, code)
	if !outProfitable && !errProfitable {
		snapshotForget(key)
		return stdout, stderr
	}
	unchanged, err := snapshotRemember(key, stdout, stderr, code)
	if err != nil {
		snapshotForget(key)
		return stdout, stderr
	}
	render := func(raw []byte, profitable bool, stream, id string) []byte {
		if !profitable {
			return raw
		}
		hint := snapshotHint(stream, id, code, unchanged)
		if unchanged {
			return hint
		}
		view := insertAfterPreview(nil, hint, raw)
		if stream == "stderr" {
			// Combined host output can clip the beginning of stderr while
			// preserving the beginning of stdout and the tail of stderr.
			view = append(view, snapshotStderrFooter(id)...)
		}
		return view
	}
	return render(stdout, outProfitable, "stdout", stdoutID), render(stderr, errProfitable, "stderr", stderrID)
}

// Run the already resolved native invocation once. No snapshot result acts
// as a command cache: only the presentation of proven equal bytes changes.
func runSnapshotCommand(scope string, cmd *exec.Cmd, out, errOut io.Writer) int {
	return runSnapshotCommandObserved(scope, "", cmd, out, errOut)
}

func runSnapshotCommandObserved(scope, receipt string, cmd *exec.Cmd, out, errOut io.Writer) int {
	key, err := snapshotKey(scope, cmd)
	if err != nil || recallDisabled() || os.Getenv("LODECUT_DISABLE") == "1" {
		cmd.Stdout, cmd.Stderr = out, errOut
		code := status(cmd.Run())
		observeCompletion(receipt, "Repeat", code, 0, 0, 0, 0, false)
		return code
	}
	measure := receipt != "" && !hookObservationDisabled()
	out, viewOut := countObserved(out, measure)
	errOut, viewErr := countObserved(errOut, measure)
	budget := &snapshotBudget{limit: filterLimit}
	stdout := &snapshotCapture{target: out, budget: budget}
	stderr := &snapshotCapture{target: errOut, budget: budget}
	childOut, rawOut := countObserved(stdout, measure)
	childErr, rawErr := countObserved(stderr, measure)
	cmd.Stdout, cmd.Stderr = childOut, childErr
	leftRunning, producerErr := runChild(cmd)
	code := status(producerErr)
	_, exited := producerErr.(*exec.ExitError)
	finish := func(code int, complete bool) int {
		observeCompletion(receipt, "Repeat", code, rawOut.bytes(), rawErr.bytes(), viewOut.bytes(), viewErr.bytes(),
			complete && completeCounts(rawOut, rawErr, viewOut, viewErr))
		return code
	}
	if leftRunning || budget.overflow.Load() || (producerErr != nil && !exited) {
		snapshotForget(key)
		outErr, errErr := stdout.flush(), stderr.flush()
		if leftRunning && outErr == nil {
			_, outErr = io.WriteString(out, childWaitNotice)
		}
		if producerErr == nil && (outErr != nil || errErr != nil) {
			return finish(1, false)
		}
		return finish(code, !leftRunning && (producerErr == nil || exited) && outErr == nil && errErr == nil)
	}
	outView, errView := snapshotPresent(key, stdout.buffer.Bytes(), stderr.buffer.Bytes(), code)
	_, outErr := out.Write(outView)
	_, errErr := errOut.Write(errView)
	if producerErr == nil && (outErr != nil || errErr != nil) {
		return finish(1, false)
	}
	return finish(code, outErr == nil && errErr == nil)
}

func runSnapshot(scope string, argv []string) int {
	return runSnapshotObserved(scope, "", argv)
}

func runSnapshotObserved(scope, receipt string, argv []string) int {
	if len(argv) == 0 {
		return 2
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = os.Stdin
	return runSnapshotCommandObserved(scope, receipt, cmd, os.Stdout, os.Stderr)
}

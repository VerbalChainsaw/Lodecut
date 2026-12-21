package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	filterLimit   = 8 * 1024 * 1024
	filterMinimum = 2048
	previewLimit  = 4096
	firstPreview  = 750 * time.Millisecond
	nextPreview   = 5 * time.Second
)

type compressionEngine func([]string, []byte) ([]byte, error)

// Compile the expressions only when filtering. Native hook dispatch never
// needs to initialize the terminal filter.
func compactUsing(buf []byte, run compressionEngine) []byte {
	if len(buf) < filterMinimum || len(buf) > filterLimit || bytes.ContainsRune(buf, 0) || !utf8.Valid(buf) {
		return buf
	}
	sensitive := regexp.MustCompile("(?i)-----BEGIN [\\w ]*PRIVATE KEY-----|(?:authorization|cookie|password|passwd|secret|access[_-]?key|api[_-]?key|token)\\s*[\"']?\\s*[:=]|(?:gh[pousr]_|github_pat_|sk-|Bearer )[a-zA-Z0-9_-]{16,}")
	if sensitive.Match(buf) || structuredOutput(buf) {
		return buf
	}

	payload, err := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse",
		"tool_name":       "Bash",
		"tool_input":      map[string]string{"command": "codex-terminal"},
		"tool_response":   map[string]any{"stdout": string(buf), "stderr": "", "interrupted": false},
	})
	if err != nil {
		return buf
	}

	raw, err := run([]string{"hook", "claude"}, payload)
	if err != nil || !utf8.Valid(raw) {
		return buf
	}
	var response struct {
		Hook struct {
			Name    string `json:"hookEventName"`
			Context string `json:"additionalContext"`
			Output  struct {
				Stdout      string `json:"stdout"`
				Stderr      string `json:"stderr"`
				Interrupted bool   `json:"interrupted"`
			} `json:"updatedToolOutput"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal(raw, &response) != nil ||
		response.Hook.Name != "PostToolUse" ||
		strings.TrimSpace(response.Hook.Output.Stdout) == "" ||
		response.Hook.Output.Stderr != "" || response.Hook.Output.Interrupted {
		return buf
	}
	text := response.Hook.Output.Stdout
	if response.Hook.Context != "" {
		text += "\n" + response.Hook.Context
	}
	text += "\n"
	if len(text) >= len(buf) {
		return buf
	}

	hint := regexp.MustCompile(`\[full output: rtk recall ([a-f0-9]{16,64})\]\s*$`).FindStringSubmatch(text)
	if len(hint) != 2 {
		return buf
	}
	// A filter must retain distinct failures, even if its normal cap drops them.
	failure := regexp.MustCompile(`(?i)\b(?:failed|failure|error|fatal|panic|exception|assertionerror)\b`)
	kept := make(map[string]bool)
	for _, line := range strings.Split(text, "\n") {
		kept[strings.TrimSpace(line)] = true
	}
	for _, line := range strings.Split(string(buf), "\n") {
		if failure.MatchString(line) && !kept[strings.TrimSpace(line)] {
			return buf
		}
	}
	original, err := run([]string{"recall", hint[1], "--full"}, nil)
	if err != nil || !bytes.Equal(original, buf) {
		return buf
	}
	return []byte(text)
}

// RTK may normalize CRLF to LF. A preview already displayed the original
// newline, so compare complete line text and consume the equivalent newline
// without redisplaying a line.
func previewSuffix(output, prefix []byte) ([]byte, bool) {
	if bytes.HasPrefix(output, prefix) {
		return output[len(prefix):], true
	}
	for len(prefix) > 0 {
		pn, on := bytes.IndexByte(prefix, '\n'), bytes.IndexByte(output, '\n')
		if pn < 0 || on < 0 ||
			!bytes.Equal(bytes.TrimSuffix(prefix[:pn], []byte("\r")), bytes.TrimSuffix(output[:on], []byte("\r"))) {
			return nil, false
		}
		prefix, output = prefix[pn+1:], output[on+1:]
	}
	return output, true
}

func structuredOutput(buf []byte) bool {
	trimmed := bytes.TrimSpace(buf)
	if len(trimmed) == 0 || (trimmed[0] != '{' && trimmed[0] != '[') {
		return false
	}
	return json.Valid(trimmed) || regexp.MustCompile(`^\s*\{.*\}\s*\n\s*\{`).Match(trimmed)
}

type filterRead struct {
	data []byte
	err  error
}

func filter(in io.Reader, out io.Writer) error {
	return filterUsing(in, out, engine, pruneRecall, firstPreview, nextPreview)
}

// The producer can supply data while the preview timer fires. An unbuffered
// channel preserves order and keeps queued data bounded by a single read.
func filterUsing(in io.Reader, out io.Writer, run compressionEngine, prune func(), initial, interval time.Duration) error {
	reads := make(chan filterRead)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			data := make([]byte, 32*1024)
			n, err := in.Read(data)
			select {
			case reads <- filterRead{data: data[:n], err: err}:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()

	timer := time.NewTimer(initial)
	defer timer.Stop()
	timerTick := timer.C
	previewDue := false
	previewed := 0
	passthrough := false
	var buf []byte

	write := func(data []byte) error {
		if len(data) == 0 {
			return nil
		}
		n, err := out.Write(data)
		if err == nil && n != len(data) {
			err = io.ErrShortWrite
		}
		return err
	}

	preview := func() error {
		if !previewDue || passthrough || previewed >= previewLimit {
			return nil
		}
		end := min(len(buf), previewLimit)
		window := buf[previewed:end]
		// Print complete lines only. Partial UTF-8 and long/binary lines remain
		// buffered for the normal exact-output path.
		newline := bytes.IndexByte(window, '\n')
		if newline < 0 {
			return nil
		}
		line := window[:newline+1]
		// Include leading blank lines with the first visible progress line.
		for len(bytes.TrimSpace(line)) == 0 {
			next := bytes.IndexByte(window[len(line):], '\n')
			if next < 0 {
				return nil
			}
			line = window[:len(line)+next+1]
		}
		if !utf8.Valid(line) || bytes.ContainsRune(line, 0) {
			return nil
		}
		if previewed > 0 {
			// Consecutive repeated lines will be deduplicated at EOF. Leave
			// the extra copies for the filter so a slow repetitive build
			// keeps the compression benefit.
			previous := bytes.TrimSuffix(buf[:previewed], []byte("\n"))
			previous = previous[bytes.LastIndexByte(previous, '\n')+1:]
			if bytes.Equal(previous, bytes.TrimSuffix(line, []byte("\n"))) {
				return nil
			}
		}
		if err := write(line); err != nil {
			return err
		}
		previewed += len(line)
		previewDue = false
		timer.Reset(interval)
		timerTick = timer.C
		return nil
	}

	for {
		select {
		case <-timerTick:
			timerTick = nil
			previewDue = true
			if err := preview(); err != nil {
				return err
			}
		case read := <-reads:
			if !passthrough && len(buf)+len(read.data) > filterLimit {
				if err := write(buf[previewed:]); err != nil {
					return err
				}
				buf = nil
				passthrough = true
				timer.Stop()
				timerTick = nil
			}
			if passthrough {
				if err := write(read.data); err != nil {
					return err
				}
			} else {
				buf = append(buf, read.data...)
			}
			if read.err == nil {
				if err := preview(); err != nil {
					return err
				}
				continue
			}
			if !passthrough {
				result := buf[previewed:]
				compressed := false
				if errors.Is(read.err, io.EOF) {
					compacted := compactUsing(buf, run)
					// Only emit a compressed result if the early prefix still
					// matches the original line text. Recovery always restores
					// the whole input, including the preview.
					if len(compacted) < len(buf) {
						if tail, ok := previewSuffix(compacted, buf[:previewed]); ok && len(tail) < len(result) {
							result, compressed = tail, true
						}
					}
				}
				if err := write(result); err != nil {
					return err
				}
				if compressed {
					prune()
				}
			}
			if errors.Is(read.err, io.EOF) {
				return nil
			}
			return read.err
		}
	}
}

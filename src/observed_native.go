package main

import (
	"io"
	"sync/atomic"
)

// Native command arguments keep their original boundaries. A receipt is
// optional metadata, never inserted in the resolved child's argument list.
func observedNativeArgs(args []string) (string, []string, bool) {
	receipt := ""
	if len(args) >= 2 && args[0] == "--receipt" {
		receipt = args[1]
		if !hookObservationID.MatchString(receipt) {
			return "", nil, false
		}
		args = args[2:]
	}
	if len(args) < 2 || args[0] != "--" {
		return "", nil, false
	}
	return receipt, args[1:], true
}

type observedWriter struct {
	target io.Writer
	n      atomic.Int64
	bad    atomic.Bool
}

func (w *observedWriter) Write(p []byte) (int, error) {
	n, err := w.target.Write(p)
	w.n.Add(int64(n))
	if err != nil || n != len(p) {
		w.bad.Store(true)
	}
	return n, err
}

// Directly inherited file handles must remain inherited, not be converted
// into a pipe solely for accounting. Wrap only existing writer/pipe paths.
func countObserved(w io.Writer, enabled bool) (io.Writer, *observedWriter) {
	if !enabled {
		return w, nil
	}
	counter := &observedWriter{target: w}
	return counter, counter
}

func (w *observedWriter) bytes() int64 {
	if w == nil {
		return 0
	}
	return w.n.Load()
}

func completeCounts(counters ...*observedWriter) bool {
	for _, w := range counters {
		if w != nil && w.bad.Load() {
			return false
		}
	}
	return true
}

// Counts the actual pipe input without retaining bytes; an EOF is required
// before claiming that the full stream was measured.
type observedReader struct {
	source io.Reader
	n      int64
	eof    bool
	bad    bool
}

func (r *observedReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	r.n += int64(n)
	if err == io.EOF {
		r.eof = true
	} else if err != nil {
		r.bad = true
	}
	return n, err
}

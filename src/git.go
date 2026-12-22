package main

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// The author dictionary is used only for Git's recognizable long-history
// format. All commit lines, dates, merge parents, subject and body lines are
// kept verbatim. Repeated author metadata is the only dictionary field.
func gitLogView(raw []byte) []byte {
	lines := bytes.SplitAfter(raw, []byte("\n"))
	if len(lines) < 4 || len(lines) > 65536 {
		return raw
	}
	authors := make(map[string]int)
	var indices []int
	var authorOrder []string
	for i := 0; i < len(lines); {
		if len(lines[i]) == 0 && i == len(lines)-1 {
			break
		}
		if !gitCommitLine(lines[i]) {
			return raw
		}
		i++
		if i < len(lines) && bytes.HasPrefix(lines[i], []byte("Merge: ")) {
			i++
		}
		if i+2 >= len(lines) || !bytes.HasPrefix(lines[i], []byte("Author: ")) ||
			!bytes.HasSuffix(bytes.TrimRight(lines[i], "\r\n"), []byte(">")) ||
			!bytes.HasPrefix(lines[i+1], []byte("Date:")) || !gitBlank(lines[i+2]) {
			return raw
		}
		key := string(lines[i])
		if authors[key] == 0 {
			authorOrder = append(authorOrder, key)
		}
		authors[key]++
		indices = append(indices, i)
		i += 3
		// Standard pretty=medium commits indent the entire message. Unknown
		// signature, notes or custom-format lines disable the dictionary.
		for i < len(lines) && !gitCommitLine(lines[i]) {
			if !gitBlank(lines[i]) && !bytes.HasPrefix(lines[i], []byte("    ")) {
				return raw
			}
			i++
		}
	}
	if len(indices) < 3 {
		return raw
	}
	var view bytes.Buffer
	refs := make(map[string]string)
	for _, author := range authorOrder {
		if authors[author] < 3 {
			continue
		}
		if len(refs) == 0 {
			view.WriteString("[Git log: each Author: @A entry expands to the exact Author line in this dictionary.]\n")
		}
		ref := fmt.Sprintf("@A%d", len(refs)+1)
		refs[author] = ref
		fmt.Fprintf(&view, "%s = %s", ref, author)
	}
	if len(refs) == 0 {
		return raw
	}
	view.WriteByte('\n')
	next := 0
	for i, line := range lines {
		if next < len(indices) && i == indices[next] {
			next++
			if ref := refs[string(line)]; ref != "" {
				fmt.Fprintf(&view, "Author: %s\n", ref)
				continue
			}
		}
		view.Write(line)
	}
	if view.Len() >= len(raw) {
		return raw
	}
	return view.Bytes()
}

func gitBlank(line []byte) bool {
	return len(bytes.Trim(line, "\r\n")) == 0
}

func gitCommitLine(line []byte) bool {
	if !bytes.HasPrefix(line, []byte("commit ")) {
		return false
	}
	id, _, _ := strings.Cut(string(bytes.TrimRight(line[7:], "\r\n")), " ")
	if len(id) != 40 && len(id) != 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Run Git exactly once, leaving stdout and stderr separate. Status and diff
// are exact views because all path context and change categories matter.
// Failed logs likewise pass through. Successful history can use a reversible
// author dictionary and a native full-output recovery hint. Large output is
// streamed unchanged if it exceeds the filter's bounded memory budget.
func runNativeGit(args []string, dir string, out, errOut io.Writer) error {
	return runResolvedGit("git", args, dir, out, errOut)
}
func runResolvedGit(exe string, args []string, dir string, out, errOut io.Writer) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	cmd.Stderr = errOut
	if !matches("git log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}))?", "git "+strings.Join(args, " ")) {
		cmd.Stdout = out
		return cmd.Run()
	}
	reader, writer := io.Pipe()
	cmd.Stdout = writer
	result := make(chan error, 1)
	success := make(chan bool, 1)
	go func() {
		err := filterCoreWithExpansion(reader, out, func(raw []byte, _ int) []byte {
			if !<-success || !eligibleNative(raw) || hasFoldMarkers(raw) {
				return raw
			}
			view := gitLogView(raw)
			if compressed := publishIfUseful(raw, 0, view); len(compressed) < len(raw) {
				return frontloadRecovery(raw, compressed, 0)
			}
			return supplementLong(raw, 0)
		}, pruneRecall, 0, 0, true)
		reader.CloseWithError(err)
		result <- err
	}()
	err := cmd.Run()
	success <- err == nil
	writer.Close()
	if filterErr := <-result; err == nil {
		return filterErr
	}
	return err
}

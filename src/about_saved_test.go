package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAboutSavedRanksProjectAndKeepsExactRecovery(t *testing.T) {
	snapshotTestEnv(t)
	root := t.TempDir()
	project, other := filepath.Join(root, "project"), filepath.Join(root, "other")
	for _, dir := range []string{project, other} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)
	prior := producing
	t.Cleanup(func() { producing = prior })
	add := func(dir, text string) string {
		t.Helper()
		raw := []byte(text)
		producing = labelFor("session", "Bash", dir, "npm test")
		id := nativeID(raw)
		if err := keepNative(raw, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exact := add(project, "normal output\ncheckoutError handler retries an order twice\nfinished\n")
	_ = add(project, "checkout completed successfully\n")
	foreign := add(other, "checkoutError for confidential foreign order\n")
	got, err := recallAll([]string{"--about", "errors in checkouts of orders"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "recall "+exact[:12]+" --from 2 --lines 1: checkoutError handler retries an order twice") || strings.Contains(string(got), foreign[:12]) {
		t.Fatal(string(got))
	}
	first := strings.Index(string(got), exact[:12])
	second := strings.Index(string(got), "checkout completed")
	if second < 0 || first > second {
		t.Fatal("expected multi-term match ranked first", string(got))
	}
	all, err := recallAll([]string{"--about", "errors in checkouts of orders"}, true)
	if err != nil || !strings.Contains(string(all), foreign[:12]) {
		t.Fatal(string(all), err)
	}
}

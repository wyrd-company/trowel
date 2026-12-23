package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareDetectsDriftMissingAndObsolete(t *testing.T) {
	dir := t.TempDir()
	want := map[string][]byte{
		"a.md": []byte("hello\nworld\n"),
		"b.md": []byte("second\n"),
	}
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("hello\ndrift\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stale.md"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, err := compareDir(dir, want)
	if err != nil {
		t.Fatalf("compareDir: %v", err)
	}
	joined := strings.Join(problems, "\n")
	for _, substr := range []string{"changed: docs/user/reference/a.md", "missing: docs/user/reference/b.md", "obsolete: docs/user/reference/stale.md"} {
		if !strings.Contains(joined, substr) {
			t.Fatalf("expected %q in problems:\n%s", substr, joined)
		}
	}
}

func TestRunCheckPassesAgainstCommittedDocs(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(root, true, &out); err != nil {
		t.Fatalf("docgen -check failed:\n%s\nerr: %v", out.String(), err)
	}
}

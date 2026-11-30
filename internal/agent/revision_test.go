package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSourceRevisionChangesWithFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.js")
	if err := os.WriteFile(path, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := SourceRevision(dir)
	if err := os.WriteFile(path, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := SourceRevision(dir)
	if first == "" || first == second {
		t.Fatalf("expected revision to change: %s %s", first, second)
	}
}

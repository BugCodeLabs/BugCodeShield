package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApplyUnifiedDiff(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.js")
	if err := os.WriteFile(path, []byte("eval(q);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diff := "--- a/app.js\n+++ b/app.js\n@@ -1,1 +1,1 @@\n-eval(q);\n+JSON.parse(q);\n"
	if err := applyUnifiedDiff(dir, diff); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "JSON.parse(q);\n" {
		t.Fatalf("got %q", raw)
	}
}

func TestCopyTreeSkipsDestination(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "app.go"), []byte("package app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(src, "data", "agent", "job", "workspace")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "inside.txt"), []byte("loop"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "app.go")); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(dst, "data", "agent", "job", "workspace", "inside.txt")
	if _, err := os.Stat(nested); !os.IsNotExist(err) {
		t.Fatalf("destination tree should not copy itself: %v", err)
	}
}

func TestApplyUnifiedDiffRejectsEscape(t *testing.T) {
	dir := t.TempDir()
	diff := "--- a/../secret\n+++ b/../secret\n@@ -1 +1 @@\n-a\n+b\n"
	if err := applyUnifiedDiff(dir, diff); err == nil {
		t.Fatal("expected path rejection")
	}
}

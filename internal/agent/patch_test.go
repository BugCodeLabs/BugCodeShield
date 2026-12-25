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

func TestApplyUnifiedDiffIsAllOrNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.js")
	if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := "--- a/a.js\n+++ b/a.js\n@@ -1 +1 @@\n-one\n+two\n"
	for name, bad := range map[string]string{
		"missing file": "--- a/b.js\n+++ b/b.js\n@@ -1 +1 @@\n-nope\n+x\n",
		"overlap":      "--- a/a.js\n+++ b/a.js\n@@ -1 +1 @@\n-one\n+x\n@@ -1 +1 @@\n-one\n+y\n",
		"past end":     "--- a/a.js\n+++ b/a.js\n@@ -90 +90 @@\n-one\n+x\n",
	} {
		if err := applyUnifiedDiff(dir, good+bad); err == nil {
			t.Errorf("%s: diff was applied", name)
		}
		if raw, _ := os.ReadFile(path); string(raw) != "one\n" {
			t.Errorf("%s: file changed to %q", name, raw)
		}
	}
	if err := applyUnifiedDiff(dir, good); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("file mode changed to %v", info.Mode().Perm())
	}
}

func TestApplyUnifiedDiffRejectsSymlinkEscape(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := applyUnifiedDiff(dir, "--- a/link/x\n+++ b/link/x\n@@ -0,0 +1 @@\n+owned\n"); err == nil {
		t.Fatal("expected the symlink to be rejected")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatal("patch wrote outside the folder")
	}
}

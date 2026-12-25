package source

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveAcceptsFolderUnderHome(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "Projects", "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := Paths{HostHome: home, ContainerHome: home}
	host, view, err := p.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	if host != dir || view != dir {
		t.Fatalf("host=%s view=%s", host, view)
	}
}

func TestResolveRejectsEtc(t *testing.T) {
	p := Paths{HostHome: t.TempDir(), ContainerHome: t.TempDir()}
	if _, _, err := p.Resolve("/etc/passwd"); err == nil {
		t.Fatal("expected /etc to be rejected")
	}
}

func TestResolveRejectsRelative(t *testing.T) {
	p := Paths{HostHome: t.TempDir(), ContainerHome: t.TempDir()}
	if _, _, err := p.Resolve("Projects/app"); err == nil {
		t.Fatal("expected relative path to be rejected")
	}
}

func TestFindByNameScoresChildren(t *testing.T) {
	home := t.TempDir()
	one := filepath.Join(home, "Desktop", "apply-goal-backend")
	two := filepath.Join(home, "Desktop", "other", "apply-goal-backend")
	if err := os.MkdirAll(filepath.Join(one, "apps"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(two, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(one, "package.json"), []byte("{}"), 0o644)
	p := Paths{HostHome: home, ContainerHome: home}
	picked, matches, err := p.PickFolder("apply-goal-backend", []string{"apps", "package.json"})
	if err != nil {
		t.Fatal(err)
	}
	if picked != one {
		t.Fatalf("picked %s want %s (matches=%+v)", picked, one, matches)
	}
}

func TestPickFolderAsksWhenTied(t *testing.T) {
	home := t.TempDir()
	one := filepath.Join(home, "a", "demo")
	two := filepath.Join(home, "b", "demo")
	if err := os.MkdirAll(one, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(two, 0o755); err != nil {
		t.Fatal(err)
	}
	p := Paths{HostHome: home, ContainerHome: home}
	picked, matches, err := p.PickFolder("demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if picked != "" {
		t.Fatalf("expected user choice, picked %s", picked)
	}
	if len(matches) != 2 {
		t.Fatalf("matches %d", len(matches))
	}
}

func TestCountScanFilesSkipsNodeModules(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "app.js"), []byte("ok"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "node_modules", "x"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "node_modules", "x", "index.js"), []byte("skip"), 0o644)
	n, _, err := CountScanFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("counted %d, want 1", n)
	}
}

func TestResolveRejectsPrivateFolders(t *testing.T) {
	home := t.TempDir()
	for _, dir := range []string{".ssh", ".config/app", "Projects/app", "Projects/a:b"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(home, ".ssh"), filepath.Join(home, "Projects", "keys")); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(home, "Projects", "outside")); err != nil {
		t.Fatal(err)
	}
	p := Paths{HostHome: home, ContainerHome: home}
	for _, dir := range []string{"", ".ssh", ".SSH", ".config/app", "Projects/keys", "Projects/outside", "Projects/a:b", "Projects/../.ssh"} {
		if _, _, err := p.Resolve(filepath.Join(home, dir)); err == nil {
			t.Errorf("%q was accepted", dir)
		}
	}
	if _, _, err := p.Resolve(filepath.Join(home, "Projects", "app")); err != nil {
		t.Errorf("normal project was rejected: %v", err)
	}
}

func TestToViewMapsHostPaths(t *testing.T) {
	p := Paths{HostHome: "/home/u", ContainerHome: "/host-home", HostSources: "/home/u/bcs/data/sources", SourcesDir: "/srv/sources"}
	for host, view := range map[string]string{
		"/home/u/app":                    "/host-home/app",
		"/home/u/bcs/data/sources/1/src": "/srv/sources/1/src",
		"/home/user2/app":                "/home/user2/app",
	} {
		if got := p.ToView(host); got != view {
			t.Errorf("ToView(%s) = %s, want %s", host, got, view)
		}
	}
	if got := p.toHost("/srv/sources/1/src"); got != "/home/u/bcs/data/sources/1/src" {
		t.Errorf("toHost = %s", got)
	}
}

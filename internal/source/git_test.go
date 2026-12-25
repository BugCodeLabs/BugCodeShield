package source

import (
	"strings"
	"testing"
)

func TestValidGitHubRepo(t *testing.T) {
	for _, ok := range []string{"owner/name", "https://github.com/owner/na.me_1", "https://github.com/owner/name.git", "https://github.com/owner/name/", "git@github.com:owner/name.git"} {
		if !validGitHubRepo(ok) {
			t.Errorf("%q was rejected", ok)
		}
	}
	for _, bad := range []string{"", "owner", "owner/..", "../name", "owner/name?x=1", "owner/name#x", "-owner/name", "owner/name/extra", "evil@host/name", "owner/na me"} {
		if validGitHubRepo(bad) {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestValidGitRef(t *testing.T) {
	for _, ok := range []string{"main", "release/1.2", "feature_x", "v1.0.0+build"} {
		if !validGitRef(ok) {
			t.Errorf("%q was rejected", ok)
		}
	}
	for _, bad := range []string{"", "--upload-pack=x", "a..b", "a b", "a@{1}", "a;b"} {
		if validGitRef(bad) {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestCloneEnvKeepsTokenOutOfPlainText(t *testing.T) {
	env := strings.Join(cloneEnv(nil, "ghp_secret"), "\n")
	if !strings.Contains(env, "GIT_CONFIG_COUNT=2") || !strings.Contains(env, "Authorization: Basic ") {
		t.Fatalf("missing auth header: %s", env)
	}
	if strings.Contains(strings.Join(cloneEnv(nil, ""), "\n"), "Authorization") {
		t.Fatal("anonymous clone sent an auth header")
	}
}

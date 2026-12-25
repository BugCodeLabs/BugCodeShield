package source

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+$`)
	refPattern  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/+#@-]*$`)
)

func validGitRef(ref string) bool {
	return len(ref) <= 255 && refPattern.MatchString(ref) && !strings.Contains(ref, "..") && !strings.Contains(ref, "@{")
}

// CloneGitHub makes a shallow clone into dst and returns the commit SHA.
//
// The clone is untrusted and is later mounted into containers, so:
//   - the token travels in the git process environment, never in the URL, where
//     it would show up in `ps` and be saved to .git/config;
//   - symlinks are checked out as plain files, so they cannot point at files
//     outside the workspace;
//   - .git is removed, so later git commands cannot pick up its configuration.
func CloneGitHub(ctx context.Context, repo, ref, token, dst string) (string, error) {
	repo = NormalizeGitHubRepo(repo)
	if !validGitHubRepo(repo) || !validGitRef(ref) {
		return "", fmt.Errorf("invalid github repository or ref")
	}
	cmd := exec.CommandContext(ctx, "git", "clone", "--quiet", "--depth", "1", "--branch", ref, "--", "https://github.com/"+repo+".git", dst)
	cmd.Env = cloneEnv(os.Environ(), token)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("github clone failed")
	}
	sha, _ := exec.CommandContext(ctx, "git", "-C", dst, "rev-parse", "HEAD").Output()
	if err := os.RemoveAll(filepath.Join(dst, ".git")); err != nil {
		return "", fmt.Errorf("github clone cleanup failed")
	}
	return strings.TrimSpace(string(sha)), nil
}

func cloneEnv(base []string, token string) []string {
	config := [][2]string{{"core.symlinks", "false"}}
	if token = strings.TrimSpace(token); token != "" {
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
		config = append(config, [2]string{"http.https://github.com/.extraHeader", "Authorization: Basic " + basic})
	}
	env := append([]string{}, base...)
	env = append(env, "GIT_TERMINAL_PROMPT=0", fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(config)))
	for i, kv := range config {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	return env
}

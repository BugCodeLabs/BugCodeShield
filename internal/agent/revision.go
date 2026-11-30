package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func SourceRevision(originPath string) string {
	if originPath == "" {
		return ""
	}
	cmd := exec.Command("git", "-C", originPath, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err == nil {
		sha := strings.TrimSpace(string(out))
		if sha != "" {
			return "git:" + sha
		}
	}
	sum := sha256.New()
	_ = filepath.Walk(originPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(originPath, path)
		fmt.Fprintf(sum, "%s:%d:%d\n", rel, info.Size(), info.ModTime().UnixNano())
		return nil
	})
	return "tree:" + hex.EncodeToString(sum.Sum(nil))[:16]
}

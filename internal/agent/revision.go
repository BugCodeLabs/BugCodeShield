package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"bugcode-shield/internal/source"
)

// SourceRevision identifies the scanned contents of a folder. It hashes file
// contents, not the git HEAD or modification times: HEAD misses uncommitted
// edits, and two quick writes can share a timestamp. It returns "" when the
// folder cannot be read in full.
func SourceRevision(root string) string {
	if root == "" {
		return ""
	}
	sum := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel != "." && source.ShouldSkipPath(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		// An unreadable file is recorded as such; copyTree skips it too.
		digest := "unreadable"
		if h, err := hashFile(path); err == nil {
			digest = h
		}
		fmt.Fprintf(sum, "%q %s\n", filepath.ToSlash(rel), digest)
		return nil
	})
	if err != nil {
		return ""
	}
	return "sha256:" + hex.EncodeToString(sum.Sum(nil))
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

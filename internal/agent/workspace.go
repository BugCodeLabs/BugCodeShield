package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"bugcode-shield/internal/crypto"
	"bugcode-shield/internal/source"

	"github.com/minio/minio-go/v7"
)

type materialized struct {
	HostWorkspace string
	OriginKind    string
	OriginPath    string
	Revision      string
	Scanners      []string
}

func (s *Service) materialize(ctx context.Context, scanID, jobID string) (materialized, error) {
	var sourceID, kind, projectID string
	var scanners []string
	var storageKey, githubRepo, githubRef, localPath *string
	var token []byte
	err := s.pool.QueryRow(ctx, `
		SELECT s.project_id::text, s.scanners, src.id::text, src.kind, src.storage_key, src.github_repo, src.github_ref, src.local_path, src.token_ciphertext
		FROM scans s JOIN project_sources src ON src.id = s.source_id
		WHERE s.id=$1
	`, scanID).Scan(&projectID, &scanners, &sourceID, &kind, &storageKey, &githubRepo, &githubRef, &localPath, &token)
	if err != nil {
		return materialized{}, err
	}

	dst := filepath.Join(s.workspace, jobID, "workspace")
	if err := os.MkdirAll(dst, 0o777); err != nil {
		return materialized{}, err
	}
	host := filepath.Join(s.hostWorkspace, jobID, "workspace")
	out := materialized{HostWorkspace: host, OriginKind: kind, Scanners: scanners}

	switch {
	case localPath != nil && strings.TrimSpace(*localPath) != "":
		out.OriginPath = *localPath
		out.Revision = SourceRevision(*localPath)
		view := *localPath
		if s.paths.HostHome != "" && s.paths.ContainerHome != "" && strings.HasPrefix(*localPath, s.paths.HostHome) {
			rel, _ := filepath.Rel(s.paths.HostHome, *localPath)
			candidate := filepath.Join(s.paths.ContainerHome, rel)
			if _, err := os.Stat(candidate); err == nil {
				view = candidate
			}
		}
		if err := copyTree(view, dst); err != nil {
			return materialized{}, err
		}
	case kind == "zip" || kind == "files":
		if storageKey == nil {
			return materialized{}, fmt.Errorf("source archive missing")
		}
		obj, err := s.minio.GetObject(ctx, s.bucket, *storageKey, minio.GetObjectOptions{})
		if err != nil {
			return materialized{}, err
		}
		defer obj.Close()
		raw, err := io.ReadAll(obj)
		if err != nil {
			return materialized{}, err
		}
		if _, err := source.SafeExtractZip(bytes.NewReader(raw), int64(len(raw)), dst); err != nil {
			return materialized{}, err
		}
		out.Revision = "archive:" + *storageKey
	case kind == "github":
		if githubRepo == nil {
			return materialized{}, fmt.Errorf("github repository missing")
		}
		ref := "main"
		if githubRef != nil && *githubRef != "" {
			ref = *githubRef
		}
		repo := source.NormalizeGitHubRepo(*githubRepo)
		url := "https://github.com/" + repo + ".git"
		if len(token) > 0 {
			plain, decErr := crypto.Decrypt(s.encKey, token)
			if decErr != nil {
				return materialized{}, fmt.Errorf("github token decrypt failed")
			}
			url = "https://x-access-token:" + string(plain) + "@github.com/" + repo + ".git"
		}
		cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", "--branch", ref, url, dst)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if outb, err := cmd.CombinedOutput(); err != nil {
			_ = outb
			return materialized{}, fmt.Errorf("github clone failed")
		}
		sha, _ := exec.CommandContext(ctx, "git", "-C", dst, "rev-parse", "HEAD").Output()
		out.Revision = "git:" + strings.TrimSpace(string(sha))
		out.OriginPath = "github.com/" + repo
	default:
		return materialized{}, fmt.Errorf("unknown source kind")
	}
	_ = chmodTree(dst)
	return out, nil
}

func sameFile(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	if err1 != nil || err2 != nil {
		return false
	}
	return os.SameFile(ia, ib)
}

func copyTree(src, dst string) error {
	absDst, err := filepath.Abs(dst)
	if err != nil {
		absDst = dst
	}
	agentRoot := filepath.Dir(filepath.Dir(absDst))
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info != nil && info.IsDir() && (sameFile(path, absDst) || sameFile(path, agentRoot)) {
			return filepath.SkipDir
		}
		rel, relErr := filepath.Rel(src, path)
		if relErr != nil {
			return nil
		}
		if rel != "." && source.ShouldSkipPath(rel) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

func chmodTree(root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			_ = os.Chmod(path, 0o777)
		} else {
			_ = os.Chmod(path, 0o666)
		}
		return nil
	})
}

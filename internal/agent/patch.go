package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// applyUnifiedDiff applies diff below root. Every file is checked and patched in
// memory first, so a diff that does not fit leaves the folder untouched. os.Root
// refuses paths and symlinks that lead out of the folder.
func applyUnifiedDiff(root, diff string) error {
	files, err := parseDiffFiles(diff)
	if err != nil {
		return err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()

	type pending struct {
		path, content string
		mode          fs.FileMode
	}
	writes := make([]pending, 0, len(files))
	for _, file := range files {
		name := filepath.FromSlash(file.path)
		if !filepath.IsLocal(name) || file.path == "/dev/null" {
			return fmt.Errorf("patch path is not allowed")
		}
		out := pending{path: name, mode: 0o644}
		original := ""
		info, err := dir.Stat(name)
		switch {
		case err == nil && !info.Mode().IsRegular():
			return fmt.Errorf("%s: not a regular file", file.path)
		case err == nil:
			raw, err := dir.ReadFile(name)
			if err != nil {
				return err
			}
			original, out.mode = string(raw), info.Mode().Perm()
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
		out.content, err = applyHunks(original, file.hunks)
		if err != nil {
			return fmt.Errorf("%s: %w", file.path, err)
		}
		writes = append(writes, out)
	}
	for _, w := range writes {
		if parent := filepath.Dir(w.path); parent != "." {
			if err := dir.MkdirAll(parent, 0o755); err != nil {
				return err
			}
		}
		if err := dir.WriteFile(w.path, []byte(w.content), w.mode); err != nil {
			return err
		}
	}
	return nil
}

type diffFile struct {
	path  string
	hunks []diffHunk
}

type diffHunk struct {
	oldStart int
	lines    []string
}

func parseDiffFiles(diff string) ([]diffFile, error) {
	lines := strings.Split(diff, "\n")
	var files []diffFile
	var current *diffFile
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "+++ ") {
			path := strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
			path = strings.TrimPrefix(path, "b/")
			path = strings.TrimPrefix(path, "a/")
			files = append(files, diffFile{path: path})
			current = &files[len(files)-1]
			continue
		}
		if strings.HasPrefix(line, "@@ ") && current != nil {
			var oldStart int
			fmt.Sscanf(line, "@@ -%d", &oldStart)
			var body []string
			i++
			for i < len(lines) && len(lines[i]) > 0 && (lines[i][0] == ' ' || lines[i][0] == '+' || lines[i][0] == '-' || strings.HasPrefix(lines[i], "\\")) {
				if strings.HasPrefix(lines[i], "diff ") || strings.HasPrefix(lines[i], "@@ ") {
					break
				}
				body = append(body, lines[i])
				i++
			}
			i--
			current.hunks = append(current.hunks, diffHunk{oldStart: oldStart, lines: body})
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("diff contained no files")
	}
	return files, nil
}

func applyHunks(original string, hunks []diffHunk) (string, error) {
	src := strings.Split(original, "\n")
	var out []string
	cursor := 0
	for _, hunk := range hunks {
		start := hunk.oldStart - 1
		if start < 0 {
			start = 0
		}
		if start > len(src) {
			return "", fmt.Errorf("hunk starts past end of file")
		}
		if start < cursor {
			return "", fmt.Errorf("hunks overlap or are out of order")
		}
		out = append(out, src[cursor:start]...)
		cursor = start
		for _, line := range hunk.lines {
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "-") {
				if cursor >= len(src) || src[cursor] != line[1:] {
					return "", fmt.Errorf("patch does not match the file at line %d", cursor+1)
				}
				if line[0] == ' ' {
					out = append(out, line[1:])
				}
				cursor++
			} else if strings.HasPrefix(line, "+") {
				out = append(out, line[1:])
			}
		}
	}
	out = append(out, src[cursor:]...)
	return strings.Join(out, "\n"), nil
}

package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func applyUnifiedDiff(root, diff string) error {
	files, err := parseDiffFiles(diff)
	if err != nil {
		return err
	}
	for _, file := range files {
		if strings.Contains(file.path, "..") || filepath.IsAbs(file.path) {
			return fmt.Errorf("patch path is not allowed")
		}
		abs := filepath.Join(root, filepath.FromSlash(file.path))
		if !strings.HasPrefix(abs, filepath.Clean(root)+string(os.PathSeparator)) && abs != filepath.Clean(root) {
			return fmt.Errorf("patch path escapes the repository")
		}
		original := ""
		if raw, err := os.ReadFile(abs); err == nil {
			original = string(raw)
		}
		patched, err := applyHunks(original, file.hunks)
		if err != nil {
			return fmt.Errorf("%s: %w", file.path, err)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(abs, []byte(patched), 0o644); err != nil {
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
		out = append(out, src[cursor:start]...)
		cursor = start
		for _, line := range hunk.lines {
			if strings.HasPrefix(line, " ") {
				out = append(out, line[1:])
				cursor++
			} else if strings.HasPrefix(line, "-") {
				cursor++
			} else if strings.HasPrefix(line, "+") {
				out = append(out, line[1:])
			}
		}
	}
	out = append(out, src[cursor:]...)
	return strings.Join(out, "\n"), nil
}

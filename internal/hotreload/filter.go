package hotreload

import (
	"bufio"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"
)

var ignoredDirNames = map[string]struct{}{
	".git":         {},
	".idea":        {},
	".vscode":      {},
	"node_modules": {},
	"vendor":       {},
	"bin":          {},
	"dist":         {},
	"out":          {},
}

// userIgnoredDirNames is populated from .hotreloadignore at startup.
var userIgnoredDirNames = map[string]struct{}{}

// LoadIgnoreFile loads ignore patterns from a .hotreloadignore file.
// Each non-empty, non-comment line is treated as a directory name to ignore.
func LoadIgnoreFile(path string, logger *slog.Logger) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	count := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name := filepath.Base(line)
		if name == "" || name == "." || name == ".." {
			continue
		}
		userIgnoredDirNames[name] = struct{}{}
		count++
	}
	if err := scanner.Err(); err != nil {
		return err
	}

	if logger != nil && count > 0 {
		logger.Info("[HOTRELOAD] loaded ignore file", "path", path, "entries", count)
	}

	return nil
}

func shouldIgnoreDir(path string) bool {
	base := filepath.Base(path)
	if base == "" || base == "." || base == ".." {
		return false
	}
	if _, ok := ignoredDirNames[base]; ok {
		return true
	}
	if _, ok := userIgnoredDirNames[base]; ok {
		return true
	}
	// Ignore hidden directories like .cache, .tmp
	return strings.HasPrefix(base, ".")
}

func isTemporaryFile(name string) bool {
	base := filepath.Base(name)
	if base == "" {
		return false
	}
	if strings.HasPrefix(base, ".") {
		return true
	}
	if strings.HasPrefix(base, "#") && strings.HasSuffix(base, "#") {
		return true
	}
	if strings.HasSuffix(base, "~") {
		return true
	}
	if strings.HasSuffix(base, ".swp") || strings.HasSuffix(base, ".tmp") {
		return true
	}
	return false
}

func isInterestingFileEvent(ev fsnotify.Event) bool {
	if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename|fsnotify.Remove) == 0 {
		return false
	}

	if isTemporaryFile(ev.Name) {
		return false
	}

	ext := strings.ToLower(filepath.Ext(ev.Name))
	// Only react to Go source and common config/templates.
	switch ext {
	case ".go", ".tmpl", ".tpl", ".html", ".json", ".yaml", ".yml":
		return true
	default:
		return false
	}
}


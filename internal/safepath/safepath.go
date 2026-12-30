package safepath

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// HasParentTraversal reports whether rawPath contains any ".." path segment before cleaning.
func HasParentTraversal(rawPath string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(rawPath), "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// HasPrefixDir reports whether cleanPath equals dir or sits strictly inside dir.
func HasPrefixDir(cleanPath, dir string) bool {
	if cleanPath == "" || dir == "" {
		return false
	}
	if dir == "/" {
		return strings.HasPrefix(cleanPath, "/")
	}
	return cleanPath == dir || strings.HasPrefix(cleanPath, dir+"/")
}

// IsStrictDescendant reports whether target sits strictly beneath root (not equal, not escaping).
func IsStrictDescendant(target, root string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." {
		return false
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

// PathsOverlap reports whether a and b are equal or one is a strict descendant of the other.
func PathsOverlap(a, b string) bool {
	cleanA := filepath.Clean(a)
	cleanB := filepath.Clean(b)
	return cleanA == cleanB || IsStrictDescendant(cleanA, cleanB) || IsStrictDescendant(cleanB, cleanA)
}

// ExpandHome resolves "~", "~/", "$HOME", and "${HOME}" prefixes against homeDir.
func ExpandHome(raw, homeDir string) string {
	p := strings.TrimSpace(raw)
	cleanHome := strings.TrimSpace(homeDir)
	if p == "" || cleanHome == "" {
		return p
	}
	cleanHome = filepath.Clean(cleanHome)
	switch {
	case p == "~":
		p = cleanHome
	case strings.HasPrefix(p, "~/"):
		p = filepath.Join(cleanHome, p[2:])
	}
	p = strings.ReplaceAll(p, "${HOME}", cleanHome)
	p = strings.ReplaceAll(p, "$HOME", cleanHome)
	return filepath.Clean(p)
}

// IsMacOSRootSymlink reports whether path is one of the standard macOS OS-level root
// symlinks (/var, /tmp, /etc -> private/*).
func IsMacOSRootSymlink(path string) bool {
	if path != "/var" && path != "/tmp" && path != "/etc" {
		return false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	expected := "private" + path // e.g. "private/var"
	return target == expected || target == "/"+expected
}

// HasSymlinkedAncestor walks every prefix of dir using os.Lstat, permitting only
// standard macOS OS-level root symlinks (/var, /tmp, /etc -> private/*).
func HasSymlinkedAncestor(dir string) (bool, error) {
	cleanDir := filepath.Clean(dir)
	if cleanDir == "/" || cleanDir == "." {
		return false, nil
	}

	trimmed := strings.TrimPrefix(filepath.ToSlash(cleanDir), "/")
	if trimmed == "" {
		return false, nil
	}
	cur := ""
	for _, part := range strings.Split(trimmed, "/") {
		cur += "/" + part
		info, err := os.Lstat(cur)
		if err != nil {
			return false, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if IsMacOSRootSymlink(cur) {
				continue
			}
			return true, nil
		}
	}
	return false, nil
}

// ResolveNonExistent resolves symlinks on the nearest existing ancestor of cleanTarget
// and rejoins the non-existent tail without touching disk.
func ResolveNonExistent(cleanTarget string) (string, error) {
	var tail []string
	cur := filepath.Clean(cleanTarget)
	for {
		if _, err := os.Lstat(cur); err == nil {
			resolvedBase, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", err
			}
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, filepath.Clean(resolvedBase))
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...)), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			return "", os.ErrNotExist
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// WriteFileAtomic writes data to destPath via a same-directory temporary file,
// syncs it to disk, applies perm, and atomically renames it into place.
func WriteFileAtomic(destPath string, data []byte, perm fs.FileMode, tempPattern string) error {
	if strings.TrimSpace(destPath) == "" {
		return errors.New("destination path must not be empty")
	}
	if tempPattern == "" {
		tempPattern = ".diskledger-*.tmp"
	}
	dir := filepath.Dir(destPath)
	tmpFile, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanup = false
	return nil
}

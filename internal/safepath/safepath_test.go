package safepath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathPredicates(t *testing.T) {
	if !HasParentTraversal("/a/../b") || !HasParentTraversal("../b") || HasParentTraversal("/a/b..c/d") {
		t.Fatalf("HasParentTraversal unexpected result")
	}

	if !HasPrefixDir("/a/b/c", "/a/b") || !HasPrefixDir("/a/b", "/a/b") || HasPrefixDir("/a/bc", "/a/b") {
		t.Fatalf("HasPrefixDir unexpected result")
	}
	if !HasPrefixDir("/a", "/") || HasPrefixDir("", "/a") || HasPrefixDir("/a", "") {
		t.Fatalf("HasPrefixDir edge cases failed")
	}

	if !IsStrictDescendant("/root/child", "/root") || IsStrictDescendant("/root", "/root") || IsStrictDescendant("/other", "/root") {
		t.Fatalf("IsStrictDescendant unexpected result")
	}

	if !PathsOverlap("/a/b", "/a/b/c") || !PathsOverlap("/a/b/c", "/a/b") || !PathsOverlap("/a/b", "/a/b") || PathsOverlap("/a/b", "/a/bc") {
		t.Fatalf("PathsOverlap unexpected result")
	}

	home := "/Users/tester"
	if got := ExpandHome("~", home); got != home {
		t.Fatalf("ExpandHome(~) = %q", got)
	}
	if got := ExpandHome("~/Library/Caches", home); got != filepath.Join(home, "Library", "Caches") {
		t.Fatalf("ExpandHome(~/...) = %q", got)
	}
	if got := ExpandHome("${HOME}/sub", home); got != filepath.Join(home, "sub") {
		t.Fatalf("ExpandHome(${HOME}) = %q", got)
	}
	if got := ExpandHome("$HOME/sub", home); got != filepath.Join(home, "sub") {
		t.Fatalf("ExpandHome($HOME) = %q", got)
	}
	if got := ExpandHome("/abs/path", ""); got != "/abs/path" {
		t.Fatalf("ExpandHome(empty home) = %q", got)
	}
}

func TestHasSymlinkedAncestorAndResolveNonExistent(t *testing.T) {
	tmp := t.TempDir()
	realDir := filepath.Join(tmp, "real", "nested")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}

	hasLink, err := HasSymlinkedAncestor(realDir)
	if err != nil || hasLink {
		t.Fatalf("expected no symlinked ancestor for %q, got (%v, %v)", realDir, hasLink, err)
	}
	if hasLink, err := HasSymlinkedAncestor("/"); err != nil || hasLink {
		t.Fatalf("expected false for /, got (%v, %v)", hasLink, err)
	}

	link := filepath.Join(tmp, "link")
	if err := os.Symlink(filepath.Join(tmp, "real"), link); err != nil {
		t.Fatal(err)
	}
	hasLink, err = HasSymlinkedAncestor(filepath.Join(link, "nested"))
	if err != nil || !hasLink {
		t.Fatalf("expected symlinked ancestor for %q, got (%v, %v)", link, hasLink, err)
	}

	if _, err := HasSymlinkedAncestor(filepath.Join(tmp, "does-not-exist")); err == nil {
		t.Fatalf("expected error for non-existent path")
	}

	if IsMacOSRootSymlink(link) {
		t.Fatalf("non-root symlink must not match IsMacOSRootSymlink")
	}

	resolved, err := ResolveNonExistent(filepath.Join(link, "future", "file.txt"))
	if err != nil {
		t.Fatalf("ResolveNonExistent failed: %v", err)
	}
	wantBase, err := filepath.EvalSymlinks(filepath.Join(tmp, "real"))
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wantBase, "future", "file.txt")
	if resolved != want {
		t.Fatalf("ResolveNonExistent = %q, want %q", resolved, want)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	if err := WriteFileAtomic("   ", []byte("x"), 0o600, ""); err == nil {
		t.Fatalf("expected error for empty destPath")
	}

	tmp := t.TempDir()
	dest := filepath.Join(tmp, "out.json")
	if err := WriteFileAtomic(dest, []byte("hello\n"), 0o600, ""); err != nil {
		t.Fatalf("WriteFileAtomic failed: %v", err)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "hello\n" {
		t.Fatalf("unexpected content %q", string(raw))
	}
	info, err := os.Lstat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 perms, got %o", info.Mode().Perm())
	}

	if err := WriteFileAtomic(filepath.Join(tmp, "missing-dir", "out.json"), []byte("x"), 0o644, ".tmp-*"); err == nil {
		t.Fatalf("expected error when parent dir is missing")
	}
}

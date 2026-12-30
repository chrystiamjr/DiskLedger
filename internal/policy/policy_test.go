package policy

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
)

func TestEvaluateBlocklistAndTopLevelRoots(t *testing.T) {
	home := "/Users/alice"

	tests := []struct {
		name           string
		path           string
		kind           string
		wantMode       ActionMode
		wantGuidedCmd  string
		wantNonEmptyGC bool
	}{
		{
			name:          "filesystem root",
			path:          "/",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "home directory",
			path:          home,
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "home directory with trailing slash",
			path:          home + "/",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "system prefix",
			path:          "/System/Foo",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "system vm sleepimage",
			path:          "/private/var/vm/sleepimage",
			kind:          "file",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "system var vm symlink alias sleepimage",
			path:          "/var/vm/sleepimage",
			kind:          "file",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "system library caches",
			path:          "/Library/Caches",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "system library child file",
			path:          "/Library/Caches/com.apple.example/data.bin",
			kind:          "file",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:           "applications root",
			path:           "/Applications",
			kind:           "directory",
			wantMode:       ModeGuided,
			wantNonEmptyGC: true,
		},
		{
			name:          "top-level Downloads directory",
			path:          home + "/Downloads",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level Documents directory",
			path:          home + "/Documents",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level Desktop directory",
			path:          home + "/Desktop",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level Movies directory",
			path:          home + "/Movies",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level Pictures directory",
			path:          home + "/Pictures",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level Music directory",
			path:          home + "/Music",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level Workspace directory",
			path:          home + "/Workspace",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level user Library directory",
			path:          home + "/Library",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level user Library Caches directory",
			path:          home + "/Library/Caches",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "top-level user .local directory",
			path:          home + "/.local",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:           "Docker container directory",
			path:           home + "/Library/Containers/com.docker.docker",
			kind:           "directory",
			wantMode:       ModeGuided,
			wantGuidedCmd:  "docker system df",
			wantNonEmptyGC: true,
		},
		{
			name:           "Docker .app path does not leak open /Applications",
			path:           home + "/Downloads/com.docker.docker-cache/Helper.app",
			kind:           "directory",
			wantMode:       ModeGuided,
			wantGuidedCmd:  "docker system df",
			wantNonEmptyGC: true,
		},
		{
			name:           "Docker raw disk image",
			path:           home + "/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw",
			kind:           "file",
			wantMode:       ModeGuided,
			wantGuidedCmd:  "docker system df",
			wantNonEmptyGC: true,
		},
		{
			name:           "Docker raw file anywhere",
			path:           home + "/Downloads/Docker.raw",
			kind:           "file",
			wantMode:       ModeGuided,
			wantGuidedCmd:  "docker system df",
			wantNonEmptyGC: true,
		},
		{
			name:          "qcow2 virtual disk",
			path:          home + "/VMs/disk.qcow2",
			kind:          "file",
			wantMode:      ModeGuided,
			wantGuidedCmd: "",
		},
		{
			name:           "user CoreSimulator",
			path:           home + "/Library/Developer/CoreSimulator",
			kind:           "directory",
			wantMode:       ModeGuided,
			wantGuidedCmd:  "xcrun simctl list devices unavailable",
			wantNonEmptyGC: true,
		},
		{
			name:           "CoreSimulator .app path does not leak open /Applications",
			path:           home + "/Downloads/CoreSimulator-old/SimHost.app",
			kind:           "directory",
			wantMode:       ModeGuided,
			wantGuidedCmd:  "xcrun simctl list devices unavailable",
			wantNonEmptyGC: true,
		},
		{
			name:           "system CoreSimulator",
			path:           "/Library/Developer/CoreSimulator",
			kind:           "directory",
			wantMode:       ModeGuided,
			wantGuidedCmd:  "xcrun simctl runtime list",
			wantNonEmptyGC: true,
		},
		{
			name:           "system CoreSimulator .app path uses runtime list",
			path:           "/Library/Developer/CoreSimulator/Runtimes/iOS.app",
			kind:           "directory",
			wantMode:       ModeGuided,
			wantGuidedCmd:  "xcrun simctl runtime list",
			wantNonEmptyGC: true,
		},
		{
			name:          "repository .git directory",
			path:          home + "/repo/.git",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "repository .git descendant file",
			path:          home + "/repo/.git/HEAD",
			kind:          "file",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "Backups directory",
			path:          home + "/Backups/2026-01",
			kind:          "directory",
			wantMode:      ModeGuided,
			wantGuidedCmd: "",
		},
		{
			name:          "uppercase BACKUPS directory",
			path:          home + "/BACKUPS/2026-02",
			kind:          "directory",
			wantMode:      ModeGuided,
			wantGuidedCmd: "",
		},
		{
			name:          "backupbundle",
			path:          home + "/Archive.backupbundle",
			kind:          "directory",
			wantMode:      ModeGuided,
			wantGuidedCmd: "",
		},
		{
			name:          "sparsebundle",
			path:          home + "/Data.sparsebundle",
			kind:          "directory",
			wantMode:      ModeGuided,
			wantGuidedCmd: "",
		},
		{
			name:          "parent traversal",
			path:          home + "/Downloads/../Documents/secret.txt",
			kind:          "file",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "empty path",
			path:          "",
			kind:          "file",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "relative path",
			path:          "Downloads/installer.dmg",
			kind:          "file",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "volume mount root",
			path:          "/Volumes/Macintosh HD",
			kind:          "directory",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "symlink in Downloads",
			path:          home + "/Downloads/link",
			kind:          "symlink",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "symlink at guided path gets no guided command",
			path:          home + "/Library/Containers/com.docker.docker",
			kind:          "symlink",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "unknown kind fails closed",
			path:          home + "/Downloads/installer.dmg",
			kind:          "socket",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
		{
			name:          "empty kind fails closed",
			path:          home + "/Downloads/installer.dmg",
			kind:          "",
			wantMode:      ModeReadOnly,
			wantGuidedCmd: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dec := Evaluate(tc.path, tc.kind, home)
			if dec.Eligible {
				t.Fatalf("Evaluate(%q, %q) Eligible = true, want false (decision: %+v)", tc.path, tc.kind, dec)
			}
			if dec.Mode != tc.wantMode {
				t.Errorf("Evaluate(%q, %q) Mode = %q, want %q", tc.path, tc.kind, dec.Mode, tc.wantMode)
			}
			if dec.Reason == "" {
				t.Errorf("Evaluate(%q, %q) Reason is empty, want explanation", tc.path, tc.kind)
			}
			if tc.wantNonEmptyGC {
				if dec.GuidedCommand == "" {
					t.Errorf("Evaluate(%q, %q) GuidedCommand is empty, want non-empty read-only command", tc.path, tc.kind)
				}
				if tc.wantGuidedCmd != "" && dec.GuidedCommand != tc.wantGuidedCmd {
					t.Errorf("Evaluate(%q, %q) GuidedCommand = %q, want %q", tc.path, tc.kind, dec.GuidedCommand, tc.wantGuidedCmd)
				}
			} else if dec.GuidedCommand != tc.wantGuidedCmd {
				t.Errorf("Evaluate(%q, %q) GuidedCommand = %q, want %q", tc.path, tc.kind, dec.GuidedCommand, tc.wantGuidedCmd)
			}
		})
	}
}

func TestEvaluateAllowsEligibleCachesDumpsAndDrilledFiles(t *testing.T) {
	home := "/Users/alice"

	tests := []struct {
		name string
		path string
		kind string
	}{
		{
			name: "gradle caches modules-2",
			path: home + "/.gradle/caches/modules-2",
			kind: "directory",
		},
		{
			name: "workspace app node_modules",
			path: home + "/Workspace/app/node_modules",
			kind: "directory",
		},
		{
			name: "user Library Caches subdirectory",
			path: home + "/Library/Caches/com.jetbrains.cache",
			kind: "directory",
		},
		{
			name: "drilled Downloads dmg file",
			path: home + "/Downloads/installer.dmg",
			kind: "file",
		},
		{
			name: "drilled Downloads photo.raw (not Docker.raw)",
			path: home + "/Downloads/photo.raw",
			kind: "file",
		},
		{
			name: "JetBrains hprof dump",
			path: home + "/Library/Logs/JetBrains/java_error_in_idea.hprof",
			kind: "file",
		},
		{
			name: "drilled child inside .local",
			path: home + "/.local/share/old-tool",
			kind: "directory",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dec := Evaluate(tc.path, tc.kind, home)
			if !dec.Eligible {
				t.Fatalf("Evaluate(%q, %q) Eligible = false (reason: %q), want true", tc.path, tc.kind, dec.Reason)
			}
			if dec.Mode != ModeQuarantine {
				t.Errorf("Evaluate(%q, %q) Mode = %q, want %q", tc.path, tc.kind, dec.Mode, ModeQuarantine)
			}
			if dec.GuidedCommand != "" {
				t.Errorf("Evaluate(%q, %q) GuidedCommand = %q, want empty for ModeQuarantine", tc.path, tc.kind, dec.GuidedCommand)
			}
		})
	}
}

func TestEvaluateForStageRejectsSymlinkAndNestedGit(t *testing.T) {
	home := t.TempDir()

	// Helper to create files with parents.
	writeTestFile := func(t *testing.T, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	t.Run("direct symlink pointing to protected path is rejected without following", func(t *testing.T) {
		downloads := filepath.Join(home, "Downloads")
		if err := os.MkdirAll(downloads, 0o755); err != nil {
			t.Fatalf("mkdir downloads: %v", err)
		}
		link := filepath.Join(downloads, "link")
		if err := os.Symlink("/System", link); err != nil {
			t.Fatalf("symlink: %v", err)
		}

		dec, err := EvaluateForStage(link, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", link, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", link)
		}
		if dec.Mode != ModeReadOnly {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeReadOnly)
		}
		if dec.GuidedCommand != "" {
			t.Errorf("GuidedCommand = %q, want empty", dec.GuidedCommand)
		}
		if !strings.Contains(strings.ToLower(dec.Reason), "symlink") {
			t.Errorf("Reason = %q, want mention of symlink", dec.Reason)
		}

		// Trailing slash on a symlink to a directory must still be caught without following.
		decSlash, err := EvaluateForStage(link+"/", home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", link+"/", err)
		}
		if decSlash.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", link+"/")
		}
		if !strings.Contains(strings.ToLower(decSlash.Reason), "symlink") {
			t.Errorf("Reason for trailing-slash symlink = %q, want mention of symlink", decSlash.Reason)
		}
	})

	t.Run("symlinked ancestor is rejected without following", func(t *testing.T) {
		realDir := filepath.Join(home, "real-data")
		realFile := filepath.Join(realDir, "artifact.bin")
		writeTestFile(t, realFile)

		symAncestor := filepath.Join(home, "Downloads", "sym-dir")
		if err := os.MkdirAll(filepath.Dir(symAncestor), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.Symlink(realDir, symAncestor); err != nil {
			t.Fatalf("symlink: %v", err)
		}

		targetThroughSymlink := filepath.Join(symAncestor, "artifact.bin")
		dec, err := EvaluateForStage(targetThroughSymlink, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", targetThroughSymlink, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", targetThroughSymlink)
		}
		if dec.Mode != ModeReadOnly {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeReadOnly)
		}
		if !strings.Contains(strings.ToLower(dec.Reason), "symlink") {
			t.Errorf("Reason = %q, want mention of symlink", dec.Reason)
		}
	})

	t.Run("directory containing nested .git is rejected", func(t *testing.T) {
		repoDir := filepath.Join(home, "Workspace", "my-repo")
		writeTestFile(t, filepath.Join(repoDir, ".git", "HEAD"))
		writeTestFile(t, filepath.Join(repoDir, "README.md"))

		dec, err := EvaluateForStage(repoDir, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", repoDir, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", repoDir)
		}
		if dec.Mode != ModeReadOnly {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeReadOnly)
		}
		if dec.GuidedCommand != "" {
			t.Errorf("GuidedCommand = %q, want empty", dec.GuidedCommand)
		}
		if !strings.Contains(dec.Reason, ".git") {
			t.Errorf("Reason = %q, want mention of .git", dec.Reason)
		}
	})

	t.Run("directory containing nested Docker.raw is rejected", func(t *testing.T) {
		dir := filepath.Join(home, "Workspace", "vm-docker")
		writeTestFile(t, filepath.Join(dir, "sub", "Docker.raw"))

		dec, err := EvaluateForStage(dir, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", dir, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", dir)
		}
		if dec.Mode != ModeGuided {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeGuided)
		}
		if dec.GuidedCommand != "docker system df" {
			t.Errorf("GuidedCommand = %q, want %q", dec.GuidedCommand, "docker system df")
		}
		if !strings.Contains(dec.Reason, "Docker.raw") {
			t.Errorf("Reason = %q, want mention of Docker.raw", dec.Reason)
		}
	})

	t.Run("directory containing nested qcow2 is rejected", func(t *testing.T) {
		dir := filepath.Join(home, "Workspace", "vm-qemu")
		writeTestFile(t, filepath.Join(dir, "images", "ubuntu.qcow2"))

		dec, err := EvaluateForStage(dir, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", dir, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", dir)
		}
		if dec.Mode != ModeGuided {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeGuided)
		}
		if !strings.Contains(strings.ToLower(dec.Reason), "qcow2") {
			t.Errorf("Reason = %q, want mention of qcow2", dec.Reason)
		}
	})

	t.Run("directory containing nested CoreSimulator is rejected", func(t *testing.T) {
		dir := filepath.Join(home, "Workspace", "sim-cache")
		writeTestFile(t, filepath.Join(dir, "nested", "CoreSimulator", "Devices", "device.plist"))

		dec, err := EvaluateForStage(dir, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", dir, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", dir)
		}
		if dec.Mode != ModeGuided {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeGuided)
		}
		if dec.GuidedCommand == "" {
			t.Errorf("GuidedCommand is empty, want read-only simctl command")
		}
		if !strings.Contains(dec.Reason, "CoreSimulator") {
			t.Errorf("Reason = %q, want mention of CoreSimulator", dec.Reason)
		}
	})

	t.Run("eligible cache directory with normal files is allowed", func(t *testing.T) {
		cacheDir := filepath.Join(home, ".gradle", "caches", "modules-2")
		writeTestFile(t, filepath.Join(cacheDir, "files-2.1", "artifact.jar"))

		dec, err := EvaluateForStage(cacheDir, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", cacheDir, err)
		}
		if !dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = false (reason: %q), want true", cacheDir, dec.Reason)
		}
		if dec.Mode != ModeQuarantine {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeQuarantine)
		}
		if dec.GuidedCommand != "" {
			t.Errorf("GuidedCommand = %q, want empty", dec.GuidedCommand)
		}
	})

	t.Run("directory with nested .git at depth 4 is rejected", func(t *testing.T) {
		dir := filepath.Join(home, "Workspace", "deep-group")
		writeTestFile(t, filepath.Join(dir, "a", "b", "c", ".git", "HEAD"))

		dec, err := EvaluateForStage(dir, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", dir, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", dir)
		}
		if !strings.Contains(dec.Reason, ".git") {
			t.Errorf("Reason = %q, want mention of .git", dec.Reason)
		}
	})

	t.Run("node_modules with internal benign symlink is allowed without following", func(t *testing.T) {
		nm := filepath.Join(home, "Workspace", "app", "node_modules")
		tool := filepath.Join(nm, "pkg", "cli.js")
		writeTestFile(t, tool)
		binDir := filepath.Join(nm, ".bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatalf("mkdir .bin: %v", err)
		}
		if err := os.Symlink("../pkg/cli.js", filepath.Join(binDir, "cli")); err != nil {
			t.Fatalf("symlink .bin/cli: %v", err)
		}

		dec, err := EvaluateForStage(nm, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", nm, err)
		}
		if !dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = false (reason: %q), want true", nm, dec.Reason)
		}
	})

	t.Run("top-level root directory is rejected by EvaluateForStage", func(t *testing.T) {
		downloads := filepath.Join(home, "Downloads")
		if err := os.MkdirAll(downloads, 0o755); err != nil {
			t.Fatalf("mkdir downloads: %v", err)
		}
		dec, err := EvaluateForStage(downloads, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", downloads, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", downloads)
		}
		if dec.Mode != ModeReadOnly {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeReadOnly)
		}
	})

	t.Run("eligible drilled file is allowed", func(t *testing.T) {
		dmg := filepath.Join(home, "Downloads", "installer.dmg")
		writeTestFile(t, dmg)

		dec, err := EvaluateForStage(dmg, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", dmg, err)
		}
		if !dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = false (reason: %q), want true", dmg, dec.Reason)
		}
		if dec.Mode != ModeQuarantine {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeQuarantine)
		}
	})

	t.Run("directory with unreadable descendant is rejected", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("skipping permission test when running as root")
		}
		dir := filepath.Join(home, "Workspace", "has-unreadable")
		locked := filepath.Join(dir, "locked")
		if err := os.MkdirAll(locked, 0o755); err != nil {
			t.Fatalf("mkdir locked: %v", err)
		}
		if err := os.Chmod(locked, 0o000); err != nil {
			t.Fatalf("chmod locked: %v", err)
		}
		t.Cleanup(func() {
			_ = os.Chmod(locked, 0o755)
		})

		dec, err := EvaluateForStage(dir, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) unexpected error: %v", dir, err)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true, want false", dir)
		}
		if dec.Mode != ModeReadOnly {
			t.Errorf("Mode = %q, want %q", dec.Mode, ModeReadOnly)
		}
	})

	t.Run("nonexistent path returns error and Eligible false", func(t *testing.T) {
		missing := filepath.Join(home, "Downloads", "does-not-exist.dmg")
		dec, err := EvaluateForStage(missing, home)
		if err == nil {
			t.Fatalf("EvaluateForStage(%q) expected error, got nil (dec: %+v)", missing, dec)
		}
		if dec.Eligible {
			t.Fatalf("EvaluateForStage(%q) Eligible = true on error, want false", missing)
		}
	})
}

func TestEvaluateAIModelsAndHuggingFaceNoPartialQuarantine(t *testing.T) {
	home := "/Users/alice"
	env := classify.AIEnvConfig{
		OllamaLaunchctlModels: "/Volumes/AI/ollama-models",
		HFHubCache:            "/Volumes/AI/hf-hub",
		TorchHome:             "/Volumes/AI/torch",
	}

	cases := []struct {
		name         string
		path         string
		kind         string
		wantPrimary  string
		wantCommands []string
	}{
		{
			name:         "default HF hub root",
			path:         home + "/.cache/huggingface/hub",
			kind:         "directory",
			wantPrimary:  "hf cache ls",
			wantCommands: []string{"hf cache ls", "hf cache rm --dry-run"},
		},
		{
			name:         "HF hub nested model directory (never partial quarantine)",
			path:         home + "/.cache/huggingface/hub/models--Qwen--Qwen2.5-7B",
			kind:         "directory",
			wantPrimary:  "hf cache ls",
			wantCommands: []string{"hf cache ls", "hf cache rm --dry-run"},
		},
		{
			name:         "HF hub nested blob file (never partial quarantine)",
			path:         home + "/.cache/huggingface/hub/models--Qwen--Qwen2.5-7B/blobs/deadbeef",
			kind:         "file",
			wantPrimary:  "hf cache ls",
			wantCommands: []string{"hf cache ls", "hf cache rm --dry-run"},
		},
		{
			name:         "custom HF_HUB_CACHE nested file",
			path:         "/Volumes/AI/hf-hub/models--demo/snapshots/rev/weights.safetensors",
			kind:         "file",
			wantPrimary:  "hf cache ls",
			wantCommands: []string{"hf cache ls", "hf cache rm --dry-run"},
		},
		{
			name:         "Ollama launchctl override directory",
			path:         "/Volumes/AI/ollama-models",
			kind:         "directory",
			wantPrimary:  "ollama list",
			wantCommands: []string{"ollama list", "ollama rm <model>", "launchctl getenv OLLAMA_MODELS"},
		},
		{
			name:         "LM Studio modern models directory",
			path:         home + "/.lmstudio/models/org/model.gguf",
			kind:         "file",
			wantPrimary:  "lms ls",
			wantCommands: []string{"lms ls"},
		},
		{
			name:         "LM Studio legacy cache directory",
			path:         home + "/.cache/lm-studio",
			kind:         "directory",
			wantPrimary:  "lms ls",
			wantCommands: []string{"lms ls"},
		},
		{
			name:         "TORCH_HOME override directory",
			path:         "/Volumes/AI/torch/hub/checkpoints/model.pt",
			kind:         "file",
			wantPrimary:  `du -sh "${TORCH_HOME:-$HOME/.cache/torch}"`,
			wantCommands: []string{`du -sh "${TORCH_HOME:-$HOME/.cache/torch}"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dec := EvaluateWithEnvConfig(tc.path, tc.kind, home, classify.EnvConfig{AI: env})
			if dec.Eligible {
				t.Fatalf("EvaluateWithEnvConfig(%q) Eligible = true, want false", tc.path)
			}
			if dec.Mode != ModeGuided {
				t.Fatalf("EvaluateWithEnvConfig(%q) Mode = %q, want %q", tc.path, dec.Mode, ModeGuided)
			}
			if dec.GuidedCommand != tc.wantPrimary {
				t.Fatalf("GuidedCommand = %q, want %q", dec.GuidedCommand, tc.wantPrimary)
			}
			if !reflect.DeepEqual(dec.GuidedCommands, tc.wantCommands) {
				t.Fatalf("GuidedCommands = %v, want %v", dec.GuidedCommands, tc.wantCommands)
			}
		})
	}
}

func TestEvaluateForStageBlocksAIModelsAndParentContainers(t *testing.T) {
	home := t.TempDir()

	hfBlob := filepath.Join(home, ".cache", "huggingface", "hub", "models--org--model", "blobs", "blob1")
	if err := os.MkdirAll(filepath.Dir(hfBlob), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hfBlob, []byte("weights"), 0o600); err != nil {
		t.Fatal(err)
	}

	safeSibling := filepath.Join(home, ".cache", "safe-tool")
	if err := os.MkdirAll(safeSibling, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(safeSibling, "entry.bin"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	customParent := filepath.Join(home, "ai-parent")
	customOllama := filepath.Join(customParent, "ollama-override")
	if err := os.MkdirAll(customOllama, 0o755); err != nil {
		t.Fatal(err)
	}
	env := classify.EnvConfig{AI: classify.AIEnvConfig{OllamaLaunchctlModels: customOllama}}

	t.Run("rejects partial blob file inside huggingface hub", func(t *testing.T) {
		dec, err := EvaluateForStageWithEnvConfig(hfBlob, home, env)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if dec.Eligible || dec.Mode != ModeGuided {
			t.Fatalf("got %+v, want Eligible=false Mode=guided", dec)
		}
	})

	t.Run("rejects parent .cache directory containing huggingface hub", func(t *testing.T) {
		dec, err := EvaluateForStageWithEnvConfig(filepath.Join(home, ".cache"), home, env)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if dec.Eligible || dec.Mode != ModeGuided {
			t.Fatalf("got %+v, want Eligible=false Mode=guided", dec)
		}
	})

	t.Run("rejects parent directory containing launchctl Ollama override", func(t *testing.T) {
		dec, err := EvaluateForStageWithEnvConfig(customParent, home, env)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if dec.Eligible || dec.Mode != ModeGuided {
			t.Fatalf("got %+v, want Eligible=false Mode=guided", dec)
		}
	})

	t.Run("still allows unrelated safe sibling cache directory", func(t *testing.T) {
		dec, err := EvaluateForStageWithEnvConfig(safeSibling, home, env)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !dec.Eligible || dec.Mode != ModeQuarantine {
			t.Fatalf("got %+v, want Eligible=true Mode=quarantine", dec)
		}
	})
}

func TestEvaluateContainerRuntimesAndXcodeGuardrails(t *testing.T) {
	home := "/Users/dev"

	guidedCases := []struct {
		name         string
		path         string
		kind         string
		wantPrimary  string
		wantCommands []string
	}{
		{
			name:         "docker raw image",
			path:         home + "/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw",
			kind:         "file",
			wantPrimary:  "docker system df",
			wantCommands: []string{"docker system df", "docker builder prune", "docker system prune"},
		},
		{
			name:         "orbstack data.img",
			path:         home + "/Library/Group Containers/HUAQ24HBR6.dev.orbstack/data/data.img",
			kind:         "file",
			wantPrimary:  "docker system df",
			wantCommands: []string{"docker system df", "orb status", "docker builder prune", "docker system prune"},
		},
		{
			name:         "orbstack group container dir",
			path:         home + "/Library/Group Containers/group.dev.orbstack",
			kind:         "directory",
			wantPrimary:  "docker system df",
			wantCommands: []string{"docker system df", "orb status", "docker builder prune", "docker system prune"},
		},
		{
			name:         "colima diffdisk",
			path:         home + "/.colima/_lima/default/diffdisk",
			kind:         "file",
			wantPrimary:  "colima status",
			wantCommands: []string{"colima status", "docker system df", "docker system prune", "colima delete"},
		},
		{
			name:         "lima diffdisk",
			path:         home + "/.lima/ubuntu/diffdisk",
			kind:         "file",
			wantPrimary:  "limactl list",
			wantCommands: []string{"limactl list", "limactl disk list"},
		},
		{
			name:         "user CoreSimulator with simctl delete unavailable",
			path:         home + "/Library/Developer/CoreSimulator",
			kind:         "directory",
			wantPrimary:  "xcrun simctl list devices unavailable",
			wantCommands: []string{"xcrun simctl list devices unavailable", "xcrun simctl delete unavailable"},
		},
		{
			name:         "system CoreSimulator runtimes",
			path:         "/Library/Developer/CoreSimulator",
			kind:         "directory",
			wantPrimary:  "xcrun simctl runtime list",
			wantCommands: []string{"xcrun simctl runtime list", "xcrun simctl runtime delete notUsed", "xcrun simctl delete unavailable"},
		},
		{
			name:         "xcode DerivedData root is guided read-only",
			path:         home + "/Library/Developer/Xcode/DerivedData",
			kind:         "directory",
			wantPrimary:  "du -sh ~/Library/Developer/Xcode/DerivedData/*",
			wantCommands: []string{"du -sh ~/Library/Developer/Xcode/DerivedData/*", "rm -rf ~/Library/Developer/Xcode/DerivedData"},
		},
		{
			name:         "xcode DerivedData nested project is guided read-only",
			path:         home + "/Library/Developer/Xcode/DerivedData/SampleApp-xyz",
			kind:         "directory",
			wantPrimary:  "du -sh ~/Library/Developer/Xcode/DerivedData/*",
			wantCommands: []string{"du -sh ~/Library/Developer/Xcode/DerivedData/*", "rm -rf ~/Library/Developer/Xcode/DerivedData"},
		},
	}

	for _, tc := range guidedCases {
		t.Run(tc.name, func(t *testing.T) {
			dec := Evaluate(tc.path, tc.kind, home)
			if dec.Eligible {
				t.Fatalf("Evaluate(%q) Eligible = true, want false", tc.path)
			}
			if dec.Mode != ModeGuided {
				t.Fatalf("Evaluate(%q) Mode = %q, want %q", tc.path, dec.Mode, ModeGuided)
			}
			if dec.GuidedCommand != tc.wantPrimary {
				t.Fatalf("GuidedCommand = %q, want %q", dec.GuidedCommand, tc.wantPrimary)
			}
			if !reflect.DeepEqual(dec.GuidedCommands, tc.wantCommands) {
				t.Fatalf("GuidedCommands = %v, want %v", dec.GuidedCommands, tc.wantCommands)
			}
			for _, cmd := range append([]string{dec.GuidedCommand}, dec.GuidedCommands...) {
				if strings.Contains(strings.ToLower(cmd), "--privileged") {
					t.Fatalf("policy emitted forbidden privileged command %q", cmd)
				}
			}
		})
	}

	t.Run("orbstack ~/OrbStack virtual mount is strictly readonly", func(t *testing.T) {
		for _, kind := range []string{"mount", "directory"} {
			dec := Evaluate(home+"/OrbStack", kind, home)
			if dec.Eligible || dec.Mode != ModeReadOnly {
				t.Fatalf("Evaluate(~/OrbStack, %q) = %+v, want ModeReadOnly Eligible=false", kind, dec)
			}
			if dec.GuidedCommand != "" || len(dec.GuidedCommands) != 0 {
				t.Fatalf("readonly decision leaked guided commands: %+v", dec)
			}
		}
	})
}

func TestEvaluateForStageBlocksContainerVMDisksAndXcodeDerivedData(t *testing.T) {
	home := t.TempDir()

	orbDataImg := filepath.Join(home, "Library", "Group Containers", "HUAQ24HBR6.dev.orbstack", "data", "data.img")
	orbMount := filepath.Join(home, "OrbStack")
	colimaDiff := filepath.Join(home, ".colima", "_lima", "default", "diffdisk")
	limaDiff := filepath.Join(home, ".lima", "ubuntu", "diffdisk")
	derivedProj := filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData", "App-123")
	parentWithDiff := filepath.Join(home, "vm-holder")
	nestedDiff := filepath.Join(parentWithDiff, "sub", "diffdisk")
	parentWithOrb := filepath.Join(home, "orb-holder")
	nestedOrb := filepath.Join(parentWithOrb, "HUAQ24HBR6.dev.orbstack", "data", "data.img")
	parentWithColima := filepath.Join(home, "colima-holder")
	nestedColima := filepath.Join(parentWithColima, ".colima", "config.yaml")

	for _, filePath := range []string{orbDataImg, colimaDiff, limaDiff, nestedDiff, nestedOrb, nestedColima} {
		if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filePath, []byte("disk"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dirPath := range []string{orbMount, derivedProj} {
		if err := os.MkdirAll(dirPath, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	guidedTargets := []string{
		orbDataImg,
		colimaDiff,
		limaDiff,
		derivedProj,
		parentWithDiff,
		parentWithOrb,
		parentWithColima,
	}
	for _, target := range guidedTargets {
		dec, err := EvaluateForStage(target, home)
		if err != nil {
			t.Fatalf("EvaluateForStage(%q) err: %v", target, err)
		}
		if dec.Eligible || dec.Mode != ModeGuided {
			t.Fatalf("EvaluateForStage(%q) = %+v, want Eligible=false Mode=guided", target, dec)
		}
	}

	decMount, err := EvaluateForStage(orbMount, home)
	if err != nil {
		t.Fatalf("EvaluateForStage(~/OrbStack) err: %v", err)
	}
	if decMount.Eligible || decMount.Mode != ModeReadOnly {
		t.Fatalf("EvaluateForStage(~/OrbStack) = %+v, want Eligible=false Mode=readonly", decMount)
	}
}

func TestEvaluatePackageStoresAndAgentWorktreesGuardrails(t *testing.T) {
	home := "/Users/dev"

	guidedPaths := []struct {
		name        string
		path        string
		wantPrimary string
	}{
		{"uv cache", home + "/Library/Caches/uv", "uv cache size --human"},
		{"pnpm store", home + "/Library/pnpm/store", "pnpm store path"},
		{"bun cache", home + "/.bun/install/cache", "bun pm cache prune --dry-run"},
		{"cargo registry", home + "/.cargo/registry", `du -sh "${CARGO_HOME:-$HOME/.cargo}"/{registry,git}`},
		{"go build cache", home + "/Library/Caches/go-build", "go clean -n -cache"},
		{"go mod cache", home + "/go/pkg/mod", "go clean -n -modcache"},
		{"playwright browsers", home + "/Library/Caches/ms-playwright", `ls -lh "${PLAYWRIGHT_BROWSERS_PATH:-$HOME/Library/Caches/ms-playwright}"`},
		{"homebrew cache", home + "/Library/Caches/Homebrew", "brew cleanup --dry-run"},
	}

	for _, tc := range guidedPaths {
		t.Run(tc.name, func(t *testing.T) {
			dec := Evaluate(tc.path, "directory", home)
			if dec.Eligible || dec.Mode != ModeGuided {
				t.Fatalf("Evaluate(%q) = %+v, want Eligible=false Mode=guided", tc.path, dec)
			}
			if dec.GuidedCommand != tc.wantPrimary {
				t.Fatalf("GuidedCommand = %q, want %q", dec.GuidedCommand, tc.wantPrimary)
			}
			for _, cmd := range append([]string{dec.GuidedCommand}, dec.GuidedCommands...) {
				if strings.Contains(strings.ToLower(cmd), "bun pm cache rm") {
					t.Fatalf("policy leaked forbidden bun pm cache rm: %q", cmd)
				}
			}
		})
	}

	t.Run("agent worktree path defaults fail-closed readonly", func(t *testing.T) {
		for _, p := range []string{
			home + "/.codex/worktrees/id1/repo",
			home + "/.cursor/worktrees/repo/w1",
			home + "/Workspace/app/.claude/worktrees/wt-1",
		} {
			dec := Evaluate(p, "directory", home)
			if dec.Eligible || dec.Mode != ModeReadOnly {
				t.Fatalf("Evaluate(%q) = %+v, want ModeReadOnly Eligible=false", p, dec)
			}
			if dec.GuidedCommand != "" || len(dec.GuidedCommands) != 0 {
				t.Fatalf("unverified worktree leaked commands: %+v", dec)
			}
		}
	})

	t.Run("EvaluateWorktree enforces clean vs dirty vs unknown guardrails", func(t *testing.T) {
		wt := home + "/.codex/worktrees/id1/repo"

		dirty := EvaluateWorktree(wt, classify.WorktreeDirty)
		if dirty.Eligible || dirty.Mode != ModeReadOnly || dirty.GuidedCommand != "" || len(dirty.GuidedCommands) != 0 {
			t.Fatalf("dirty worktree must be readonly with zero commands: %+v", dirty)
		}

		unknown := EvaluateWorktree(wt, classify.WorktreeUnknown)
		if unknown.Eligible || unknown.Mode != ModeReadOnly || unknown.GuidedCommand != "" || len(unknown.GuidedCommands) != 0 {
			t.Fatalf("unknown worktree must fail closed readonly: %+v", unknown)
		}

		clean := EvaluateWorktree(wt, classify.WorktreeClean)
		if clean.Eligible || clean.Mode != ModeGuided || len(clean.GuidedCommands) != 3 {
			t.Fatalf("clean worktree expected guided with 3 copy-only commands: %+v", clean)
		}
	})

	t.Run("EvaluateForStage blocks direct and parent staging of bun cache and agent worktrees", func(t *testing.T) {
		tmpHome := t.TempDir()
		bunCache := filepath.Join(tmpHome, ".bun", "install", "cache")
		wtDir := filepath.Join(tmpHome, ".codex", "worktrees", "id1", "repo")
		rustTarget := filepath.Join(tmpHome, "Workspace", "crate", "target")
		for _, d := range []string{bunCache, wtDir, rustTarget} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(tmpHome, "Workspace", "crate", "Cargo.toml"), []byte("[package]\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		for _, target := range []string{bunCache, filepath.Join(tmpHome, ".bun"), rustTarget} {
			dec, err := EvaluateForStage(target, tmpHome)
			if err != nil {
				t.Fatalf("EvaluateForStage(%q) err: %v", target, err)
			}
			if dec.Eligible || dec.Mode != ModeGuided {
				t.Fatalf("EvaluateForStage(%q) = %+v, want Eligible=false Mode=guided", target, dec)
			}
		}

		decWT, err := EvaluateForStage(wtDir, tmpHome)
		if err != nil {
			t.Fatalf("EvaluateForStage(wtDir) err: %v", err)
		}
		if decWT.Eligible || decWT.Mode != ModeReadOnly {
			t.Fatalf("EvaluateForStage(wtDir) = %+v, want Eligible=false Mode=readonly", decWT)
		}
	})
}

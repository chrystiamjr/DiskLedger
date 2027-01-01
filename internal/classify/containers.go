package classify

import (
	"path/filepath"
	"strings"
)

// GuidedRuntime identifies a container, VM disk, or Xcode storage area with
// runtime-specific read-only inspection and copy-only cleanup guidance.
type GuidedRuntime string

const (
	RuntimeNone                GuidedRuntime = ""
	RuntimeDocker              GuidedRuntime = "docker"
	RuntimeOrbStack            GuidedRuntime = "orbstack"
	RuntimeOrbStackMount       GuidedRuntime = "orbstack_mount"
	RuntimeColima              GuidedRuntime = "colima"
	RuntimeLima                GuidedRuntime = "lima"
	RuntimeCoreSimulatorUser   GuidedRuntime = "core_simulator_user"
	RuntimeCoreSimulatorSystem GuidedRuntime = "core_simulator_system"
	RuntimeXcodeDerivedData    GuidedRuntime = "xcode_derived_data"
)

// GuidedMatch describes a matched container runtime or Xcode storage area.
type GuidedMatch struct {
	Runtime        GuidedRuntime
	Category       Category
	IsVirtualMount bool
	IsVMDisk       bool
	Hint           string
	HintKey        string
	GuidedCommand  string
	GuidedCommands []string
}

// ResolveContainerRoots returns ordered candidate storage roots for macOS
// container runtimes (Docker Desktop, OrbStack, Colima, and Lima).
func ResolveContainerRoots(homeDir string) []string {
	cleanHome := cleanHomePath(homeDir)
	if cleanHome == "" {
		return nil
	}
	return []string{
		filepath.Join(cleanHome, "Library", "Containers", "com.docker.docker"),
		filepath.Join(cleanHome, "Library", "Group Containers", "HUAQ24HBR6.dev.orbstack"),
		filepath.Join(cleanHome, "Library", "Group Containers", "group.dev.orbstack"),
		filepath.Join(cleanHome, "OrbStack"),
		filepath.Join(cleanHome, ".colima"),
		filepath.Join(cleanHome, ".lima"),
	}
}

// ResolveXcodeRoots returns ordered candidate storage roots for Xcode
// CoreSimulator (user + system) and Xcode DerivedData.
func ResolveXcodeRoots(homeDir string) []string {
	cleanHome := cleanHomePath(homeDir)
	roots := make([]string, 0, 3)
	if cleanHome != "" {
		roots = append(roots,
			filepath.Join(cleanHome, "Library", "Developer", "CoreSimulator"),
			filepath.Join(cleanHome, "Library", "Developer", "Xcode", "DerivedData"),
		)
	}
	roots = append(roots, "/Library/Developer/CoreSimulator")
	return roots
}

// IsOrbStackMountPath reports whether path is ~/OrbStack or inside it.
// On macOS, ~/OrbStack is a live virtual filesystem mount (0 B local disk usage)
// that must never be traversed or quarantined.
func IsOrbStackMountPath(path, homeDir string) bool {
	cleanHome := cleanHomePath(homeDir)
	if cleanHome == "" {
		return false
	}
	cleanPath := filepath.Clean(path)
	return hasPrefixDir(cleanPath, filepath.Join(cleanHome, "OrbStack"))
}

// MatchContainerOrXcodePath matches Docker Desktop, OrbStack (virtual disk and
// ~/OrbStack 0-byte mount), Colima/Lima (diffdisk), CoreSimulator, and Xcode DerivedData.
// All returned commands are copy-only; no command ever invokes `docker run --privileged`.
func MatchContainerOrXcodePath(path, homeDir string) (GuidedMatch, bool) {
	cleanPath := filepath.Clean(path)
	cleanHome := cleanHomePath(homeDir)
	segments := splitCleanSegments(cleanPath)

	// 1. Docker Desktop (com.docker.docker container or Docker.raw anywhere).
	if hasSegmentPrefix(segments, "com.docker.docker") || hasExactSegmentFold(segments, "Docker.raw") {
		return GuidedMatch{
			Runtime:        RuntimeDocker,
			Category:       VirtualDisk,
			IsVMDisk:       true,
			Hint:           "Inspect Docker images and build cache with docker system df; never delete Docker.raw manually",
			HintKey:        "hint.docker_disk",
			GuidedCommand:  "docker system df",
			GuidedCommands: []string{"docker system df", "docker builder prune", "docker system prune"},
		}, true
	}

	// 2. OrbStack virtual filesystem mount (~/OrbStack -> 0 bytes virtual mount).
	if IsOrbStackMountPath(cleanPath, cleanHome) {
		return GuidedMatch{
			Runtime:        RuntimeOrbStackMount,
			Category:       VirtualDisk,
			IsVirtualMount: true,
			Hint:           "~/OrbStack is a 0-byte virtual mount (not local disk usage); actual usage lives in OrbStack data.img",
			HintKey:        "hint.orbstack_mount",
		}, true
	}

	// 3. OrbStack virtual disk and container state (data.img ~8 TB logical limit).
	if hasOrbStackDataMarker(segments) {
		return GuidedMatch{
			Runtime:        RuntimeOrbStack,
			Category:       VirtualDisk,
			IsVMDisk:       true,
			Hint:           "OrbStack sparse virtual disk (data.img): apparent ~8 TB logical limit is not physical usage; inspect allocated blocks",
			HintKey:        "hint.orbstack_disk",
			GuidedCommand:  "docker system df",
			GuidedCommands: []string{"docker system df", "orb status", "docker builder prune", "docker system prune"},
		}, true
	}

	// 4. Colima (including nested _lima/<profile>/diffdisk and datadisk).
	if hasExactSegment(segments, ".colima") {
		return GuidedMatch{
			Runtime:        RuntimeColima,
			Category:       VirtualDisk,
			IsVMDisk:       true,
			Hint:           "Colima/Lima VM disk (diffdisk): sparse images do not auto-shrink; prune inside the VM or recreate via colima delete",
			HintKey:        "hint.colima_disk",
			GuidedCommand:  "colima status",
			GuidedCommands: []string{"colima status", "docker system df", "docker system prune", "colima delete"},
		}, true
	}

	// 5. Standalone Lima (~/.lima) or diffdisk virtual disk image anywhere.
	if hasExactSegment(segments, ".lima") || hasExactSegmentFold(segments, "diffdisk") {
		return GuidedMatch{
			Runtime:        RuntimeLima,
			Category:       VirtualDisk,
			IsVMDisk:       true,
			Hint:           "Lima VM virtual disk (diffdisk): manage or delete the VM via limactl instead of removing disk files directly",
			HintKey:        "hint.lima_disk",
			GuidedCommand:  "limactl list",
			GuidedCommands: []string{"limactl list", "limactl disk list"},
		}, true
	}

	// 6. Xcode CoreSimulator (system runtimes vs user devices).
	if hasSegmentPrefix(segments, "CoreSimulator") {
		if hasPrefixDir(cleanPath, "/Library/Developer/CoreSimulator") {
			return GuidedMatch{
				Runtime:       RuntimeCoreSimulatorSystem,
				Category:      Simulators,
				Hint:          "Review unused Xcode simulator runtimes via xcrun simctl",
				HintKey:       "hint.simulators_runtimes",
				GuidedCommand: "xcrun simctl runtime list",
				GuidedCommands: []string{
					"xcrun simctl runtime list",
					"xcrun simctl runtime delete notUsed",
					"xcrun simctl delete unavailable",
				},
			}, true
		}
		return GuidedMatch{
			Runtime:       RuntimeCoreSimulatorUser,
			Category:      Simulators,
			Hint:          "Review unavailable Xcode simulator devices via xcrun simctl",
			HintKey:       "hint.simulators",
			GuidedCommand: "xcrun simctl list devices unavailable",
			GuidedCommands: []string{
				"xcrun simctl list devices unavailable",
				"xcrun simctl delete unavailable",
			},
		}, true
	}

	// 7. Xcode DerivedData (guided read-only inspection + copy-only cleanup).
	if hasSegment(cleanPath, "Library/Developer/Xcode/DerivedData") {
		return GuidedMatch{
			Runtime:       RuntimeXcodeDerivedData,
			Category:      DeveloperTools,
			Hint:          "Xcode DerivedData build cache; inspect project sizes or clean via copy-only command",
			HintKey:       "hint.xcode_derived_data",
			GuidedCommand: "du -sh ~/Library/Developer/Xcode/DerivedData/*",
			GuidedCommands: []string{
				"du -sh ~/Library/Developer/Xcode/DerivedData/*",
				"rm -rf ~/Library/Developer/Xcode/DerivedData",
			},
		}, true
	}

	return GuidedMatch{}, false
}

func hasOrbStackDataMarker(segments []string) bool {
	for _, seg := range segments {
		lower := strings.ToLower(seg)
		if strings.HasPrefix(lower, "huaq24hbr6.dev.orbstack") ||
			strings.HasPrefix(lower, "group.dev.orbstack") ||
			lower == ".orbstack" ||
			lower == "orbstack.img" ||
			lower == "data.img.raw" {
			return true
		}
	}
	return false
}

func splitCleanSegments(cleanPath string) []string {
	trimmed := strings.TrimPrefix(filepath.ToSlash(cleanPath), "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func hasExactSegment(segments []string, target string) bool {
	for _, seg := range segments {
		if seg == target {
			return true
		}
	}
	return false
}

func hasExactSegmentFold(segments []string, target string) bool {
	for _, seg := range segments {
		if strings.EqualFold(seg, target) {
			return true
		}
	}
	return false
}

func hasSegmentPrefix(segments []string, prefix string) bool {
	for _, seg := range segments {
		if strings.HasPrefix(seg, prefix) {
			return true
		}
	}
	return false
}

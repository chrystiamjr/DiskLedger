package classify

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveContainerAndXcodeRoots(t *testing.T) {
	home := "/Users/dev"

	containerRoots := ResolveContainerRoots(home)
	wantContainer := []string{
		filepath.Join(home, "Library", "Containers", "com.docker.docker"),
		filepath.Join(home, "Library", "Group Containers", "HUAQ24HBR6.dev.orbstack"),
		filepath.Join(home, "Library", "Group Containers", "group.dev.orbstack"),
		filepath.Join(home, "OrbStack"),
		filepath.Join(home, ".colima"),
		filepath.Join(home, ".lima"),
	}
	if !reflect.DeepEqual(containerRoots, wantContainer) {
		t.Fatalf("ResolveContainerRoots = %v, want %v", containerRoots, wantContainer)
	}
	if got := ResolveContainerRoots(""); got != nil {
		t.Fatalf("ResolveContainerRoots(\"\") = %v, want nil", got)
	}

	xcodeRoots := ResolveXcodeRoots(home)
	wantXcode := []string{
		filepath.Join(home, "Library", "Developer", "CoreSimulator"),
		filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData"),
		"/Library/Developer/CoreSimulator",
	}
	if !reflect.DeepEqual(xcodeRoots, wantXcode) {
		t.Fatalf("ResolveXcodeRoots = %v, want %v", xcodeRoots, wantXcode)
	}
	if got := ResolveXcodeRoots(""); !reflect.DeepEqual(got, []string{"/Library/Developer/CoreSimulator"}) {
		t.Fatalf("ResolveXcodeRoots(\"\") = %v", got)
	}
}

func TestIsOrbStackMountPath(t *testing.T) {
	home := "/Users/dev"
	if !IsOrbStackMountPath("/Users/dev/OrbStack", home) {
		t.Fatalf("expected ~/OrbStack to match")
	}
	if !IsOrbStackMountPath("/Users/dev/OrbStack/docker/volumes", home) {
		t.Fatalf("expected ~/OrbStack child to match")
	}
	if IsOrbStackMountPath("/Users/dev/Projects/OrbStack", home) {
		t.Fatalf("unexpected match for unrelated ~/Projects/OrbStack")
	}
	if IsOrbStackMountPath("/Users/dev/OrbStack", "") {
		t.Fatalf("unexpected match when homeDir is empty")
	}
}

func TestMatchContainerOrXcodePath(t *testing.T) {
	home := "/Users/dev"

	tests := []struct {
		name         string
		path         string
		wantRuntime  GuidedRuntime
		wantCategory Category
		wantHintKey  string
		wantPrimary  string
		wantCommands []string
		wantMount    bool
		wantVMDisk   bool
	}{
		{
			name:         "docker desktop raw disk",
			path:         "/Users/dev/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw",
			wantRuntime:  RuntimeDocker,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.docker_disk",
			wantPrimary:  "docker system df",
			wantCommands: []string{"docker system df", "docker builder prune", "docker system prune"},
			wantVMDisk:   true,
		},
		{
			name:         "orbstack group container data.img",
			path:         "/Users/dev/Library/Group Containers/HUAQ24HBR6.dev.orbstack/data/data.img",
			wantRuntime:  RuntimeOrbStack,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.orbstack_disk",
			wantPrimary:  "docker system df",
			wantCommands: []string{"docker system df", "orb status", "docker builder prune", "docker system prune"},
			wantVMDisk:   true,
		},
		{
			name:         "orbstack standalone data.img.raw",
			path:         "/Users/dev/vms/data.img.raw",
			wantRuntime:  RuntimeOrbStack,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.orbstack_disk",
			wantPrimary:  "docker system df",
			wantCommands: []string{"docker system df", "orb status", "docker builder prune", "docker system prune"},
			wantVMDisk:   true,
		},
		{
			name:         "orbstack legacy group container",
			path:         "/Users/dev/Library/Group Containers/group.dev.orbstack/data/data.img",
			wantRuntime:  RuntimeOrbStack,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.orbstack_disk",
			wantPrimary:  "docker system df",
			wantCommands: []string{"docker system df", "orb status", "docker builder prune", "docker system prune"},
			wantVMDisk:   true,
		},
		{
			name:         "orbstack dotdir orbstack.img",
			path:         "/Users/dev/.orbstack/data/orbstack.img",
			wantRuntime:  RuntimeOrbStack,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.orbstack_disk",
			wantPrimary:  "docker system df",
			wantCommands: []string{"docker system df", "orb status", "docker builder prune", "docker system prune"},
			wantVMDisk:   true,
		},
		{
			name:         "orbstack live virtual mount",
			path:         "/Users/dev/OrbStack",
			wantRuntime:  RuntimeOrbStackMount,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.orbstack_mount",
			wantPrimary:  "",
			wantCommands: nil,
			wantMount:    true,
		},
		{
			name:         "colima diffdisk",
			path:         "/Users/dev/.colima/_lima/default/diffdisk",
			wantRuntime:  RuntimeColima,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.colima_disk",
			wantPrimary:  "colima status",
			wantCommands: []string{"colima status", "docker system df", "docker system prune", "colima delete"},
			wantVMDisk:   true,
		},
		{
			name:         "standalone lima diffdisk",
			path:         "/Users/dev/.lima/ubuntu/diffdisk",
			wantRuntime:  RuntimeLima,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.lima_disk",
			wantPrimary:  "limactl list",
			wantCommands: []string{"limactl list", "limactl disk list"},
			wantVMDisk:   true,
		},
		{
			name:         "standalone diffdisk elsewhere",
			path:         "/Users/dev/vms/custom/diffdisk",
			wantRuntime:  RuntimeLima,
			wantCategory: VirtualDisk,
			wantHintKey:  "hint.lima_disk",
			wantPrimary:  "limactl list",
			wantCommands: []string{"limactl list", "limactl disk list"},
			wantVMDisk:   true,
		},
		{
			name:         "user CoreSimulator",
			path:         "/Users/dev/Library/Developer/CoreSimulator/Devices",
			wantRuntime:  RuntimeCoreSimulatorUser,
			wantCategory: Simulators,
			wantHintKey:  "hint.simulators",
			wantPrimary:  "xcrun simctl list devices unavailable",
			wantCommands: []string{"xcrun simctl list devices unavailable", "xcrun simctl delete unavailable"},
		},
		{
			name:         "system CoreSimulator runtimes",
			path:         "/Library/Developer/CoreSimulator/Runtimes",
			wantRuntime:  RuntimeCoreSimulatorSystem,
			wantCategory: Simulators,
			wantHintKey:  "hint.simulators_runtimes",
			wantPrimary:  "xcrun simctl runtime list",
			wantCommands: []string{"xcrun simctl runtime list", "xcrun simctl runtime delete notUsed", "xcrun simctl delete unavailable"},
		},
		{
			name:         "xcode derived data project",
			path:         "/Users/dev/Library/Developer/Xcode/DerivedData/MyApp-abc",
			wantRuntime:  RuntimeXcodeDerivedData,
			wantCategory: DeveloperTools,
			wantHintKey:  "hint.xcode_derived_data",
			wantPrimary:  "du -sh ~/Library/Developer/Xcode/DerivedData/*",
			wantCommands: []string{"du -sh ~/Library/Developer/Xcode/DerivedData/*", "rm -rf ~/Library/Developer/Xcode/DerivedData"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gm, ok := MatchContainerOrXcodePath(tc.path, home)
			if !ok {
				t.Fatalf("MatchContainerOrXcodePath(%q) = false, want true", tc.path)
			}
			if gm.Runtime != tc.wantRuntime {
				t.Errorf("Runtime = %q, want %q", gm.Runtime, tc.wantRuntime)
			}
			if gm.Category != tc.wantCategory {
				t.Errorf("Category = %q, want %q", gm.Category, tc.wantCategory)
			}
			if gm.HintKey != tc.wantHintKey {
				t.Errorf("HintKey = %q, want %q", gm.HintKey, tc.wantHintKey)
			}
			if gm.GuidedCommand != tc.wantPrimary {
				t.Errorf("GuidedCommand = %q, want %q", gm.GuidedCommand, tc.wantPrimary)
			}
			if !reflect.DeepEqual(gm.GuidedCommands, tc.wantCommands) {
				t.Errorf("GuidedCommands = %v, want %v", gm.GuidedCommands, tc.wantCommands)
			}
			if gm.IsVirtualMount != tc.wantMount {
				t.Errorf("IsVirtualMount = %v, want %v", gm.IsVirtualMount, tc.wantMount)
			}
			if gm.IsVMDisk != tc.wantVMDisk {
				t.Errorf("IsVMDisk = %v, want %v", gm.IsVMDisk, tc.wantVMDisk)
			}

			// Security guardrail: never recommend or emit `docker run --privileged`.
			for _, cmd := range append([]string{gm.GuidedCommand}, gm.GuidedCommands...) {
				lower := strings.ToLower(cmd)
				if strings.Contains(lower, "docker run") && strings.Contains(lower, "--privileged") {
					t.Fatalf("unsafe privileged docker command emitted: %q", cmd)
				}
			}

			// Verify classify.Path propagates the same metadata.
			cls := Path(tc.path, home)
			if cls.Category != tc.wantCategory || cls.HintKey != tc.wantHintKey || cls.GuidedCommand != tc.wantPrimary {
				t.Errorf("Path(%q) = %+v, want cat=%q hintKey=%q cmd=%q", tc.path, cls, tc.wantCategory, tc.wantHintKey, tc.wantPrimary)
			}
		})
	}
}

func TestMatchContainerOrXcodePathNoFalsePositives(t *testing.T) {
	home := "/Users/dev"
	nonMatches := []string{
		"/Users/dev/Downloads/data.img",
		"/Users/dev/Downloads/photo.raw",
		"/Users/dev/Projects/OrbStack",
		"/Users/dev/Library/Developer/Xcode/Archives",
		"/",
	}
	for _, p := range nonMatches {
		if gm, ok := MatchContainerOrXcodePath(p, home); ok {
			t.Errorf("MatchContainerOrXcodePath(%q) unexpectedly matched %+v", p, gm)
		}
	}
}

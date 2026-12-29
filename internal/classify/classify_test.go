package classify

import "testing"

func TestClassifyKnownPaths(t *testing.T) {
	home := "/Users/a"

	tests := []struct {
		name         string
		path         string
		wantCat      Category
		wantRisk     Risk
		wantPriority int
		wantGuided   string
	}{
		{
			name:         "docker container root",
			path:         "/Users/a/Library/Containers/com.docker.docker",
			wantCat:      VirtualDisk,
			wantRisk:     RiskHigh,
			wantPriority: 0,
			wantGuided:   "docker system df",
		},
		{
			name:         "docker raw image inside container",
			path:         "/Users/a/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw",
			wantCat:      VirtualDisk,
			wantRisk:     RiskHigh,
			wantPriority: 0,
			wantGuided:   "docker system df",
		},
		{
			name:         "qcow2 virtual disk",
			path:         "/Users/a/vms/disk.qcow2",
			wantCat:      VirtualDisk,
			wantRisk:     RiskHigh,
			wantPriority: 0,
			wantGuided:   "",
		},
		{
			name:         "user core simulator",
			path:         "/Users/a/Library/Developer/CoreSimulator",
			wantCat:      Simulators,
			wantRisk:     RiskHigh,
			wantPriority: 0,
			wantGuided:   "xcrun simctl list devices unavailable",
		},
		{
			name:         "system core simulator runtimes",
			path:         "/Library/Developer/CoreSimulator",
			wantCat:      Simulators,
			wantRisk:     RiskHigh,
			wantPriority: 0,
			wantGuided:   "xcrun simctl runtime list",
		},
		{
			name:         "developer tools xcode derived data",
			path:         "/Users/a/Library/Developer/Xcode/DerivedData",
			wantCat:      DeveloperTools,
			wantRisk:     RiskHigh,
			wantPriority: 0,
			wantGuided:   "du -sh ~/Library/Developer/Xcode/DerivedData/*",
		},
		{
			name:         "developer tools xcode archives",
			path:         "/Users/a/Library/Developer/Xcode/Archives",
			wantCat:      DeveloperTools,
			wantRisk:     RiskHigh,
			wantPriority: 0,
			wantGuided:   "",
		},
		{
			name:         "npm cache",
			path:         "/Users/a/.npm/_cacache",
			wantCat:      CacheLocation,
			wantRisk:     RiskMedium,
			wantPriority: 0,
			wantGuided:   "",
		},
		{
			name:         "gradle caches",
			path:         "/Users/a/.gradle/caches",
			wantCat:      DevelopmentArtifacts,
			wantRisk:     RiskMedium,
			wantPriority: 0,
			wantGuided:   "",
		},
		{
			name:         "raw photo in downloads is personal file not virtual disk",
			path:         "/Users/a/Downloads/photo.raw",
			wantCat:      PersonalFiles,
			wantRisk:     RiskHigh,
			wantPriority: 1,
			wantGuided:   "",
		},
		{
			name:         "hprof dump",
			path:         "/tmp/java_pid123.hprof",
			wantCat:      PossibleDump,
			wantRisk:     RiskMedium,
			wantPriority: 0,
			wantGuided:   "",
		},
		{
			name:         "backups directory",
			path:         "/Users/a/Backups/2026",
			wantCat:      Backups,
			wantRisk:     RiskHigh,
			wantPriority: 2,
			wantGuided:   "",
		},
		{
			name:         "system library",
			path:         "/System/Library",
			wantCat:      System,
			wantRisk:     RiskHigh,
			wantPriority: 2,
			wantGuided:   "",
		},
		{
			name:         "system var vm alias",
			path:         "/var/vm/sleepimage",
			wantCat:      System,
			wantRisk:     RiskHigh,
			wantPriority: 2,
			wantGuided:   "",
		},
		{
			name:         "git metadata",
			path:         "/Users/a/proj/.git",
			wantCat:      RepositoryMetadata,
			wantRisk:     RiskHigh,
			wantPriority: 2,
			wantGuided:   "",
		},
		{
			name:         "applications dir",
			path:         "/Applications/Xcode.app",
			wantCat:      Applications,
			wantRisk:     RiskHigh,
			wantPriority: 0,
			wantGuided:   "open /Applications",
		},
		{
			name:         "unknown path",
			path:         "/opt/custom/data",
			wantCat:      Unknown,
			wantRisk:     RiskHigh,
			wantPriority: 2,
			wantGuided:   "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Path(tc.path, home)
			if got.Category != tc.wantCat {
				t.Errorf("Category = %q, want %q", got.Category, tc.wantCat)
			}
			if got.Risk != tc.wantRisk {
				t.Errorf("Risk = %q, want %q", got.Risk, tc.wantRisk)
			}
			if got.ReviewPriority != tc.wantPriority {
				t.Errorf("ReviewPriority = %d, want %d", got.ReviewPriority, tc.wantPriority)
			}
			if got.GuidedCommand != tc.wantGuided {
				t.Errorf("GuidedCommand = %q, want %q", got.GuidedCommand, tc.wantGuided)
			}
			if got.Hint == "" {
				t.Errorf("Hint should not be empty")
			}
			if got.HintKey == "" {
				t.Errorf("HintKey should not be empty")
			}
		})
	}
}

func TestClassifyHintsSpecificVsCategory(t *testing.T) {
	home := "/Users/a"
	if got := Path("/Users/a/.gradle/wrapper/dists", home); got.Hint != "Review downloaded Gradle versions" || got.HintKey != "hint.gradle_wrapper" {
		t.Errorf("gradle wrapper hint = (%q, %q)", got.Hint, got.HintKey)
	}
	if got := Path("/Users/a/.gradle/caches", home); got.Hint != "Inspect build and dependency caches" || got.HintKey != "hint.gradle_caches" {
		t.Errorf("gradle caches hint = (%q, %q)", got.Hint, got.HintKey)
	}
	if got := Path("/Users/a/.npm/_npx", home); got.Hint != "Review npx package installs" || got.HintKey != "hint.npm_npx" {
		t.Errorf("npx hint = (%q, %q)", got.Hint, got.HintKey)
	}
	if got := Path("/Users/a/.local/share", home); got.Hint != "Inspect local tools and environments" || got.HintKey != "hint.local_tools" {
		t.Errorf("local hint = (%q, %q)", got.Hint, got.HintKey)
	}
	if got := Path("/System/Library", home); got.Hint != "Keep; not a cleanup candidate" || got.HintKey != "hint.keep_protected" {
		t.Errorf("system hint = (%q, %q)", got.Hint, got.HintKey)
	}
}

func TestDetectHprofApp(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		enabled bool
		want    string
	}{
		{
			name:    "disabled returns em dash",
			path:    "/tmp/java_error_in_studio_12.hprof",
			enabled: false,
			want:    "—",
		},
		{
			name:    "filename layer Android Studio",
			path:    "/Users/a/.gradle/java_error_in_studio_12.hprof",
			enabled: true,
			want:    "Android Studio",
		},
		{
			name:    "filename layer JVM jmap",
			path:    "/tmp/java_pid99.hprof",
			enabled: true,
			want:    "JVM (jmap)",
		},
		{
			name:    "filename layer PhpStorm",
			path:    "/tmp/java_error_in_phpstorm.hprof",
			enabled: true,
			want:    "PhpStorm",
		},
		{
			name:    "filename layer IntelliJ IDEA",
			path:    "/tmp/java_error_in_idea_1.hprof",
			enabled: true,
			want:    "IntelliJ IDEA",
		},
		{
			name:    "filename layer Eclipse",
			path:    "/tmp/heapdump_20260521.hprof",
			enabled: true,
			want:    "Eclipse",
		},
		{
			name:    "path layer fallback Gradle daemon",
			path:    "/Users/a/.gradle/daemon/foo.hprof",
			enabled: true,
			want:    "Gradle daemon",
		},
		{
			name:    "path layer fallback Maven",
			path:    "/Users/a/.m2/repository/foo.hprof",
			enabled: true,
			want:    "Maven",
		},
		{
			name:    "path layer fallback JetBrains",
			path:    "/Users/a/Library/Logs/JetBrains/PhpStorm/heap.hprof",
			enabled: true,
			want:    "JetBrains",
		},
		{
			name:    "unknown fallback",
			path:    "/tmp/random.hprof",
			enabled: true,
			want:    "Unknown",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectHprofApp(tc.path, tc.enabled); got != tc.want {
				t.Errorf("DetectHprofApp(%q, %v) = %q, want %q", tc.path, tc.enabled, got, tc.want)
			}
		})
	}
}

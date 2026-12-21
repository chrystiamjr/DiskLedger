package snapshots

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// SnapshotKind identifies the producer category of an APFS local snapshot.
type SnapshotKind string

const (
	// KindTimeMachine indicates a local Time Machine snapshot with a parseable timestamp token.
	KindTimeMachine SnapshotKind = "timemachine"
	// KindSystem indicates a system or non-Time Machine local snapshot (such as macOS update snapshots).
	KindSystem SnapshotKind = "system"

	defaultQueryTimeout = 5 * time.Second
	guidedThinCommand   = "tmutil thinlocalsnapshots / 10000000000 1"
	tmPrefix            = "com.apple.TimeMachine."
	tmSuffix            = ".local"
	tmDateLayout        = "2006-01-02-150405"
)

// LocalSnapshot describes a deduplicated APFS local snapshot discovered via tmutil.
type LocalSnapshot struct {
	Name                string       `json:"name"`
	Volume              string       `json:"volume"`
	DateToken           string       `json:"dateToken,omitempty"`
	CreatedAtUnix       int64        `json:"createdAtUnix,omitempty"`
	Kind                SnapshotKind `json:"kind"`
	GuidedDeleteCommand string       `json:"guidedDeleteCommand,omitempty"`
}

// Report captures the result of a read-only APFS local snapshot query across volumes.
type Report struct {
	Available         bool            `json:"available"`
	UnavailableReason string          `json:"unavailableReason,omitempty"`
	Detail            string          `json:"detail,omitempty"`
	Snapshots         []LocalSnapshot `json:"snapshots"`
	GuidedThinCommand string          `json:"guidedThinCommand"`
	CheckedAtUnix     int64           `json:"checkedAtUnix"`
}

// CommandRunner executes a system command and returns its stdout output.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// DefaultVolumes returns the default APFS mount points queried for local snapshots.
func DefaultVolumes() []string {
	return []string{"/", "/System/Volumes/Data"}
}

func defaultRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// ListLocalSnapshots performs a strictly read-only query of APFS local snapshots
// using `tmutil listlocalsnapshots`, deduplicates snapshots across volumes, and
// builds guided Terminal commands for manual user cleanup.
func ListLocalSnapshots(ctx context.Context, runner CommandRunner, volumes []string) Report {
	if ctx == nil {
		ctx = context.Background()
	}
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > defaultQueryTimeout {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultQueryTimeout)
		defer cancel()
	}
	if runner == nil {
		runner = defaultRunner
	}
	if len(volumes) == 0 {
		volumes = DefaultVolumes()
	}

	report := Report{
		Snapshots:         make([]LocalSnapshot, 0),
		GuidedThinCommand: guidedThinCommand,
		CheckedAtUnix:     time.Now().Unix(),
	}

	seen := make(map[string]struct{})
	succeeded := 0
	var volumeErrors []string

	for _, vol := range volumes {
		out, err := runner(ctx, "tmutil", "listlocalsnapshots", vol)
		if err != nil {
			if errors.Is(err, exec.ErrNotFound) && succeeded == 0 && len(volumeErrors) == 0 {
				report.UnavailableReason = "tmutil_unavailable"
				report.Detail = err.Error()
				return report
			}
			volumeErrors = append(volumeErrors, formatVolumeError(vol, out, err))
			continue
		}

		succeeded++
		for _, snap := range parseSnapshotOutput(vol, out) {
			if _, exists := seen[snap.Name]; exists {
				continue
			}
			seen[snap.Name] = struct{}{}
			report.Snapshots = append(report.Snapshots, snap)
		}
	}

	if succeeded == 0 {
		report.UnavailableReason = "query_failed"
		report.Detail = strings.Join(volumeErrors, "; ")
		return report
	}

	slices.SortFunc(report.Snapshots, compareSnapshots)
	report.Available = true
	return report
}

func formatVolumeError(vol string, out []byte, err error) string {
	var exitErr *exec.ExitError
	trimmed := ""
	if errors.As(err, &exitErr) {
		trimmed = strings.TrimSpace(string(exitErr.Stderr))
	}
	if trimmed == "" {
		trimmed = strings.TrimSpace(string(out))
	}
	if trimmed != "" {
		return fmt.Sprintf("%s: %v (%s)", vol, err, trimmed)
	}
	return fmt.Sprintf("%s: %v", vol, err)
}

func parseSnapshotOutput(volume string, out []byte) []LocalSnapshot {
	lines := strings.Split(string(out), "\n")
	parsed := make([]LocalSnapshot, 0, len(lines))
	for _, line := range lines {
		name := strings.TrimSpace(line)
		if name == "" || isHeaderLine(name) || !strings.HasPrefix(name, "com.apple.") {
			continue
		}
		parsed = append(parsed, parseSnapshotName(volume, name))
	}
	return parsed
}

func isHeaderLine(line string) bool {
	return strings.HasPrefix(line, "Snapshots for ") && strings.HasSuffix(line, ":")
}

func parseSnapshotName(volume, name string) LocalSnapshot {
	snap := LocalSnapshot{
		Name:   name,
		Volume: volume,
		Kind:   KindSystem,
	}

	if strings.HasPrefix(name, tmPrefix) && strings.HasSuffix(name, tmSuffix) {
		token := strings.TrimSuffix(strings.TrimPrefix(name, tmPrefix), tmSuffix)
		if ts, err := time.ParseInLocation(tmDateLayout, token, time.Local); err == nil {
			snap.Kind = KindTimeMachine
			snap.DateToken = token
			snap.CreatedAtUnix = ts.Unix()
			snap.GuidedDeleteCommand = "tmutil deletelocalsnapshots " + token
		}
	}

	return snap
}

func compareSnapshots(a, b LocalSnapshot) int {
	// Put dated snapshots (CreatedAtUnix > 0) before 0-timestamp system snapshots,
	// ordering dated ones newest-first and breaking ties by Name ascending.
	if a.CreatedAtUnix != b.CreatedAtUnix {
		if a.CreatedAtUnix == 0 {
			return 1
		}
		if b.CreatedAtUnix == 0 {
			return -1
		}
		return cmp.Compare(b.CreatedAtUnix, a.CreatedAtUnix)
	}
	return cmp.Compare(a.Name, b.Name)
}

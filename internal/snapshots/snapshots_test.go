package snapshots

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestDefaultVolumes(t *testing.T) {
	vols := DefaultVolumes()
	if len(vols) != 2 || vols[0] != "/" || vols[1] != "/System/Volumes/Data" {
		t.Fatalf("unexpected DefaultVolumes: %#v", vols)
	}
	// Mutating returned slice must not affect subsequent calls.
	vols[0] = "/mutated"
	vols2 := DefaultVolumes()
	if vols2[0] != "/" {
		t.Fatalf("DefaultVolumes returned shared backing slice: %#v", vols2)
	}
}

func TestListLocalSnapshots_ParsesTimeMachineAndSystemAndDeduplicates(t *testing.T) {
	runner := func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "tmutil" {
			t.Fatalf("unexpected command %q", name)
		}
		if len(args) != 2 || args[0] != "listlocalsnapshots" {
			t.Fatalf("unexpected args %#v", args)
		}
		switch args[1] {
		case "/":
			return []byte(strings.Join([]string{
				"Snapshots for disk /:",
				"",
				"com.apple.TimeMachine.2026-12-16-093000.local",
				"com.apple.TimeMachine.2026-12-17-120000.local",
				"com.apple.os.update-9A3B12E0",
			}, "\n")), nil
		case "/System/Volumes/Data":
			return []byte(strings.Join([]string{
				"Snapshots for disk /System/Volumes/Data:",
				"com.apple.TimeMachine.2026-12-17-120000.local",
			}, "\n")), nil
		default:
			t.Fatalf("unexpected volume %q", args[1])
			return nil, nil
		}
	}

	report := ListLocalSnapshots(context.Background(), runner, DefaultVolumes())

	if !report.Available {
		t.Fatalf("expected Available=true, got false (reason=%q, detail=%q)", report.UnavailableReason, report.Detail)
	}
	if report.UnavailableReason != "" {
		t.Fatalf("expected empty UnavailableReason, got %q", report.UnavailableReason)
	}
	if report.GuidedThinCommand != "tmutil thinlocalsnapshots / 10000000000 1" {
		t.Fatalf("unexpected GuidedThinCommand: %q", report.GuidedThinCommand)
	}
	if report.CheckedAtUnix <= 0 {
		t.Fatalf("expected positive CheckedAtUnix, got %d", report.CheckedAtUnix)
	}
	if len(report.Snapshots) != 3 {
		t.Fatalf("expected 3 deduplicated snapshots, got %d: %#v", len(report.Snapshots), report.Snapshots)
	}

	newest := report.Snapshots[0]
	if newest.Name != "com.apple.TimeMachine.2026-12-17-120000.local" {
		t.Fatalf("expected newest snapshot first, got %q", newest.Name)
	}
	if newest.Volume != "/" {
		t.Fatalf("expected first-seen volume '/', got %q", newest.Volume)
	}
	if newest.Kind != KindTimeMachine {
		t.Fatalf("expected Kind=%q, got %q", KindTimeMachine, newest.Kind)
	}
	if newest.DateToken != "2026-12-17-120000" {
		t.Fatalf("expected DateToken='2026-12-17-120000', got %q", newest.DateToken)
	}
	expectedNewestTime, err := time.ParseInLocation("2006-01-02-150405", "2026-12-17-120000", time.Local)
	if err != nil {
		t.Fatalf("time.ParseInLocation failed: %v", err)
	}
	if newest.CreatedAtUnix != expectedNewestTime.Unix() {
		t.Fatalf("expected CreatedAtUnix=%d, got %d", expectedNewestTime.Unix(), newest.CreatedAtUnix)
	}
	if newest.GuidedDeleteCommand != "tmutil deletelocalsnapshots 2026-12-17-120000" {
		t.Fatalf("unexpected GuidedDeleteCommand: %q", newest.GuidedDeleteCommand)
	}

	older := report.Snapshots[1]
	if older.Name != "com.apple.TimeMachine.2026-12-16-093000.local" {
		t.Fatalf("expected older Time Machine snapshot second, got %q", older.Name)
	}
	if older.Kind != KindTimeMachine || older.DateToken != "2026-12-16-093000" {
		t.Fatalf("unexpected older snapshot fields: %#v", older)
	}
	if older.GuidedDeleteCommand != "tmutil deletelocalsnapshots 2026-12-16-093000" {
		t.Fatalf("unexpected older GuidedDeleteCommand: %q", older.GuidedDeleteCommand)
	}

	sys := report.Snapshots[2]
	if sys.Name != "com.apple.os.update-9A3B12E0" {
		t.Fatalf("expected system snapshot last, got %q", sys.Name)
	}
	if sys.Kind != KindSystem {
		t.Fatalf("expected Kind=%q, got %q", KindSystem, sys.Kind)
	}
	if sys.DateToken != "" {
		t.Fatalf("expected empty DateToken for system snapshot, got %q", sys.DateToken)
	}
	if sys.CreatedAtUnix != 0 {
		t.Fatalf("expected CreatedAtUnix=0 for system snapshot, got %d", sys.CreatedAtUnix)
	}
	if sys.GuidedDeleteCommand != "" {
		t.Fatalf("expected empty GuidedDeleteCommand for system snapshot, got %q", sys.GuidedDeleteCommand)
	}
}

func TestListLocalSnapshots_EmptyOutput(t *testing.T) {
	runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		return []byte("Snapshots for disk " + args[1] + ":\n\n"), nil
	}

	report := ListLocalSnapshots(context.Background(), runner, []string{"/"})
	if !report.Available {
		t.Fatalf("expected Available=true, got false")
	}
	if report.Snapshots == nil {
		t.Fatalf("expected non-nil empty Snapshots slice")
	}
	if len(report.Snapshots) != 0 {
		t.Fatalf("expected 0 snapshots, got %d", len(report.Snapshots))
	}

	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if !strings.Contains(string(raw), `"snapshots":[]`) {
		t.Fatalf("expected JSON snapshots to serialize as [], got: %s", string(raw))
	}
}

func TestListLocalSnapshots_MissingTmutil(t *testing.T) {
	runner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, exec.ErrNotFound
	}

	report := ListLocalSnapshots(context.Background(), runner, nil)
	if report.Available {
		t.Fatalf("expected Available=false when tmutil missing")
	}
	if report.UnavailableReason != "tmutil_unavailable" {
		t.Fatalf("expected UnavailableReason='tmutil_unavailable', got %q", report.UnavailableReason)
	}
	if report.Snapshots == nil || len(report.Snapshots) != 0 {
		t.Fatalf("expected non-nil empty Snapshots slice, got %#v", report.Snapshots)
	}
	if report.GuidedThinCommand != "tmutil thinlocalsnapshots / 10000000000 1" {
		t.Fatalf("unexpected GuidedThinCommand: %q", report.GuidedThinCommand)
	}
}

func TestListLocalSnapshots_TimeoutAndPartialVolumeFailure(t *testing.T) {
	t.Run("partial volume failure keeps successful results", func(t *testing.T) {
		runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[1] == "/" {
				return []byte("Snapshots for disk /:\ncom.apple.TimeMachine.2026-12-17-120000.local\n"), nil
			}
			return []byte("volume error"), errors.New("exit status 1")
		}

		report := ListLocalSnapshots(context.Background(), runner, DefaultVolumes())
		if !report.Available {
			t.Fatalf("expected Available=true on partial failure, got false (reason=%q, detail=%q)", report.UnavailableReason, report.Detail)
		}
		if report.UnavailableReason != "" {
			t.Fatalf("expected empty UnavailableReason, got %q", report.UnavailableReason)
		}
		if len(report.Snapshots) != 1 || report.Snapshots[0].Name != "com.apple.TimeMachine.2026-12-17-120000.local" {
			t.Fatalf("unexpected snapshots: %#v", report.Snapshots)
		}
	})

	t.Run("all volumes fail with generic error", func(t *testing.T) {
		runner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
			return []byte("permission denied"), errors.New("exit status 1")
		}

		report := ListLocalSnapshots(context.Background(), runner, DefaultVolumes())
		if report.Available {
			t.Fatalf("expected Available=false when all volumes fail")
		}
		if report.UnavailableReason != "query_failed" {
			t.Fatalf("expected UnavailableReason='query_failed', got %q", report.UnavailableReason)
		}
		if strings.TrimSpace(report.Detail) == "" {
			t.Fatalf("expected non-empty Detail on query failure")
		}
		if report.Snapshots == nil || len(report.Snapshots) != 0 {
			t.Fatalf("expected non-nil empty Snapshots slice")
		}
	})

	t.Run("all volumes fail on timeout", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
		defer cancel()

		runner := func(callCtx context.Context, _ string, _ ...string) ([]byte, error) {
			<-callCtx.Done()
			return nil, callCtx.Err()
		}

		report := ListLocalSnapshots(ctx, runner, DefaultVolumes())
		if report.Available {
			t.Fatalf("expected Available=false on timeout")
		}
		if report.UnavailableReason != "query_failed" {
			t.Fatalf("expected UnavailableReason='query_failed', got %q", report.UnavailableReason)
		}
		if !strings.Contains(report.Detail, context.DeadlineExceeded.Error()) {
			t.Fatalf("expected Detail to mention deadline exceeded, got %q", report.Detail)
		}
	})
}

func TestListLocalSnapshots_SortingTieBreakAndMalformedTimestamp(t *testing.T) {
	runner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte(strings.Join([]string{
			"Snapshots for disk /:",
			"com.apple.os.update-ZZZ",
			"com.apple.os.update-AAA",
			"com.apple.TimeMachine.not-a-date.local",
		}, "\n")), nil
	}

	report := ListLocalSnapshots(context.Background(), runner, []string{"/"})
	if !report.Available {
		t.Fatalf("expected Available=true")
	}
	if len(report.Snapshots) != 3 {
		t.Fatalf("expected 3 snapshots, got %d", len(report.Snapshots))
	}
	// All have CreatedAtUnix == 0, so sorted by Name ascending.
	wantOrder := []string{
		"com.apple.TimeMachine.not-a-date.local",
		"com.apple.os.update-AAA",
		"com.apple.os.update-ZZZ",
	}
	for i, want := range wantOrder {
		if report.Snapshots[i].Name != want {
			t.Fatalf("index %d: expected %q, got %q", i, want, report.Snapshots[i].Name)
		}
		if report.Snapshots[i].Kind != KindSystem {
			t.Fatalf("index %d: expected KindSystem, got %q", i, report.Snapshots[i].Kind)
		}
	}
}

func TestListLocalSnapshots_EnforcesDefaultDeadline(t *testing.T) {
	var sawDeadline bool
	var remaining time.Duration
	runner := func(callCtx context.Context, _ string, _ ...string) ([]byte, error) {
		dl, ok := callCtx.Deadline()
		sawDeadline = ok
		if ok {
			remaining = time.Until(dl)
		}
		return []byte("Snapshots for disk /:\n"), nil
	}

	// No deadline on caller context -> should get ~5s deadline.
	ListLocalSnapshots(context.Background(), runner, []string{"/"})
	if !sawDeadline {
		t.Fatalf("expected ListLocalSnapshots to apply a deadline when caller has none")
	}
	if remaining <= 0 || remaining > 5*time.Second+100*time.Millisecond {
		t.Fatalf("unexpected deadline remaining: %v", remaining)
	}

	// Longer deadline (30s) -> should clamp to ~5s.
	longCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ListLocalSnapshots(longCtx, runner, []string{"/"})
	if remaining > 5*time.Second+100*time.Millisecond {
		t.Fatalf("expected longer deadline to be clamped to ~5s, got %v", remaining)
	}

	// Tighter deadline (50ms) -> should preserve tighter deadline.
	shortCtx, cancelShort := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelShort()
	ListLocalSnapshots(shortCtx, runner, []string{"/"})
	if remaining > 100*time.Millisecond {
		t.Fatalf("expected tighter deadline to be preserved, got %v", remaining)
	}
}

func TestReport_JSONCamelCaseTags(t *testing.T) {
	runner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte(strings.Join([]string{
			"Snapshots for disk /:",
			"com.apple.TimeMachine.2026-12-17-120000.local",
			"com.apple.os.update-9A3B12E0",
		}, "\n")), nil
	}

	report := ListLocalSnapshots(context.Background(), runner, []string{"/"})
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	for _, key := range []string{"available", "snapshots", "guidedThinCommand", "checkedAtUnix"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("expected camelCase key %q in JSON: %s", key, string(raw))
		}
	}
	if _, hasOmitted := decoded["unavailableReason"]; hasOmitted {
		t.Fatalf("expected unavailableReason to be omitted when empty: %s", string(raw))
	}

	items, ok := decoded["snapshots"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("expected 2 snapshot JSON objects, got %#v", decoded["snapshots"])
	}
	tm := items[0].(map[string]any)
	for _, key := range []string{"name", "volume", "dateToken", "createdAtUnix", "kind", "guidedDeleteCommand"} {
		if _, ok := tm[key]; !ok {
			t.Fatalf("expected camelCase key %q in TimeMachine snapshot JSON: %#v", key, tm)
		}
	}
	sys := items[1].(map[string]any)
	for _, omitted := range []string{"dateToken", "createdAtUnix", "guidedDeleteCommand"} {
		if _, exists := sys[omitted]; exists {
			t.Fatalf("expected %q to be omitted on system snapshot JSON: %#v", omitted, sys)
		}
	}
}

func TestDefaultRunner_MissingBinary(t *testing.T) {
	_, err := defaultRunner(context.Background(), "definitely-nonexistent-binary-for-snapshots-test")
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("expected exec.ErrNotFound, got %v", err)
	}
}

func TestListLocalSnapshots_VolumeGroupHeaderAndNonAppleOutputFiltered(t *testing.T) {
	t.Run("header and warning only produces zero snapshots", func(t *testing.T) {
		runner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
			return []byte(strings.Join([]string{
				"Snapshots for volume group containing disk /:",
				"tmutil: warning: unexpected diagnostic message",
				"",
			}, "\n")), nil
		}

		report := ListLocalSnapshots(context.Background(), runner, []string{"/"})
		if !report.Available {
			t.Fatalf("expected Available=true, got false (reason=%q, detail=%q)", report.UnavailableReason, report.Detail)
		}
		if len(report.Snapshots) != 0 {
			t.Fatalf("expected 0 snapshots, got %d: %#v", len(report.Snapshots), report.Snapshots)
		}
	})

	t.Run("filters non-apple warnings while keeping real snapshots", func(t *testing.T) {
		runner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
			return []byte(strings.Join([]string{
				"Snapshots for volume group containing disk /:",
				"Warning: non-snapshot line should be ignored",
				"com.apple.TimeMachine.2026-12-17-120000.local",
				"com.apple.os.update-9A3B12E0",
			}, "\n")), nil
		}

		report := ListLocalSnapshots(context.Background(), runner, []string{"/"})
		if !report.Available {
			t.Fatalf("expected Available=true, got false (reason=%q, detail=%q)", report.UnavailableReason, report.Detail)
		}
		if len(report.Snapshots) != 2 {
			t.Fatalf("expected 2 real snapshots, got %d: %#v", len(report.Snapshots), report.Snapshots)
		}
		if report.Snapshots[0].Name != "com.apple.TimeMachine.2026-12-17-120000.local" || report.Snapshots[0].Kind != KindTimeMachine {
			t.Fatalf("unexpected first snapshot: %#v", report.Snapshots[0])
		}
		if report.Snapshots[1].Name != "com.apple.os.update-9A3B12E0" || report.Snapshots[1].Kind != KindSystem {
			t.Fatalf("unexpected second snapshot: %#v", report.Snapshots[1])
		}
	})
}

func TestListLocalSnapshots_PreservesPriorVolumeErrorAndExitErrorStderr(t *testing.T) {
	t.Run("ErrNotFound after prior volume error reports query_failed with both errors", func(t *testing.T) {
		runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[1] == "/" {
				return []byte("permission denied"), errors.New("exit status 1")
			}
			return nil, exec.ErrNotFound
		}

		report := ListLocalSnapshots(context.Background(), runner, DefaultVolumes())
		if report.Available {
			t.Fatalf("expected Available=false")
		}
		if report.UnavailableReason != "query_failed" {
			t.Fatalf("expected UnavailableReason='query_failed', got %q", report.UnavailableReason)
		}
		if !strings.Contains(report.Detail, "permission denied") {
			t.Fatalf("expected Detail to preserve prior volume error, got %q", report.Detail)
		}
		if !strings.Contains(report.Detail, exec.ErrNotFound.Error()) {
			t.Fatalf("expected Detail to include subsequent ErrNotFound, got %q", report.Detail)
		}
	})

	t.Run("formatVolumeError preserves trimmed ExitError stderr over stdout", func(t *testing.T) {
		_, err := defaultRunner(context.Background(), "sh", "-c", "echo 'Snapshots for disk /:'; echo '  operation denied  ' >&2; exit 1")
		if err == nil {
			t.Fatalf("expected command error")
		}
		formatted := formatVolumeError("/", []byte("Snapshots for disk /:\n"), err)
		if !strings.Contains(formatted, "operation denied") {
			t.Fatalf("expected stderr in formatted error, got %q", formatted)
		}
		if strings.Contains(formatted, "Snapshots for disk /:") {
			t.Fatalf("expected stderr to take precedence over stdout, got %q", formatted)
		}
	})
}

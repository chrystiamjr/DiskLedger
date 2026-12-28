package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
	"github.com/envolvosystems/heap-sweeper/internal/scanner"
	"github.com/envolvosystems/heap-sweeper/internal/snapshots"
)

func int64Ptr(v int64) *int64 { return &v }

func TestRedactHomePath_BoundarySafe(t *testing.T) {
	home := "/Users/alice"

	tests := []struct {
		name string
		text string
		home string
		want string
	}{
		{
			name: "exact match",
			text: "/Users/alice",
			home: home,
			want: "~",
		},
		{
			name: "child path",
			text: "/Users/alice/Caches",
			home: home,
			want: "~/Caches",
		},
		{
			name: "embedded in error message",
			text: "open /Users/alice/secret: permission denied",
			home: home,
			want: "open ~/secret: permission denied",
		},
		{
			name: "sibling username must not corrupt",
			text: "/Users/alice2/other",
			home: home,
			want: "/Users/alice2/other",
		},
		{
			name: "trailing slash in homeDir normalized",
			text: "/Users/alice/Library/Logs",
			home: "/Users/alice/",
			want: "~/Library/Logs",
		},
		{
			name: "multiple occurrences with delimiters",
			text: "cp \"/Users/alice/a.txt\" '/Users/alice/b.txt' (`/Users/alice`,=/Users/alice:done)",
			home: home,
			want: "cp \"~/a.txt\" '~/b.txt' (`~`,=~:done)",
		},
		{
			name: "equals prefix and trailing backtick",
			text: "HOME=/Users/alice `ls /Users/alice`",
			home: home,
			want: "HOME=~ `ls ~`",
		},
		{
			name: "prefix inside deeper path must not match",
			text: "/Volumes/Backup/Users/alice/Caches",
			home: home,
			want: "/Volumes/Backup/Users/alice/Caches",
		},
		{
			name: "empty homeDir leaves text untouched",
			text: "/Users/alice/Caches",
			home: "",
			want: "/Users/alice/Caches",
		},
		{
			name: "root homeDir leaves text untouched",
			text: "/Users/alice/Caches",
			home: "/",
			want: "/Users/alice/Caches",
		},
		{
			name: "dot homeDir leaves text untouched",
			text: "/Users/alice/Caches",
			home: ".",
			want: "/Users/alice/Caches",
		},
		{
			name: "text without homeDir untouched",
			text: "/var/log/system.log",
			home: home,
			want: "/var/log/system.log",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := RedactHomePath(tc.text, tc.home)
			if got != tc.want {
				t.Fatalf("RedactHomePath(%q, %q) = %q, want %q", tc.text, tc.home, got, tc.want)
			}
		})
	}
}

func TestBuildDocument_DeterministicOrderAndNoRawID(t *testing.T) {
	home := "/Users/alice"
	now := time.Date(2026, 12, 21, 15, 30, 0, 0, time.UTC)

	req := ExportRequest{
		Format: FormatJSON,
		Locale: "pt",
		Volume: scanner.VolumeInfo{
			Path:           home,
			TotalBytes:     500 * 1024 * 1024 * 1024,
			UsedBytes:      300 * 1024 * 1024 * 1024,
			AvailableBytes: 200 * 1024 * 1024 * 1024,
		},
		Overview: []scanner.Observation{
			{
				ID:             "dir:/Users/alice/Library/Caches",
				Path:           "/Users/alice/Library/Caches",
				Kind:           "directory",
				Status:         scanner.StatusComplete,
				Category:       classify.CacheLocation,
				Risk:           classify.RiskLow,
				ActionMode:     policy.ModeQuarantine,
				AllocatedBytes: int64Ptr(200),
				PrivateBytes:   int64Ptr(120),
				LogicalBytes:   int64Ptr(180),
				GuidedCommand:  "rm -rf /Users/alice/Library/Caches",
				Detail:         "checked /Users/alice/Library/Caches",
				ModTimeUnix:    now.Add(-time.Hour).Unix(),
			},
			{
				ID:             "dir:/Users/alice/nil-z",
				Path:           "/Users/alice/nil-z",
				Kind:           "directory",
				Status:         scanner.StatusPermissionDenied,
				Category:       classify.System,
				Risk:           classify.RiskHigh,
				ActionMode:     policy.ModeReadOnly,
				AllocatedBytes: nil,
				Detail:         "open /Users/alice/nil-z: permission denied",
			},
			{
				ID:             "dir:/Users/alice/nil-a",
				Path:           "/Users/alice/nil-a",
				Kind:           "directory",
				Status:         scanner.StatusTimeout,
				Category:       classify.Unknown,
				Risk:           classify.RiskMedium,
				ActionMode:     policy.ModeGuided,
				AllocatedBytes: nil,
				Detail:         "timed out at /Users/alice/nil-a",
			},
			{
				ID:             "dir:/Users/alice/big-b",
				Path:           "/Users/alice/big-b",
				Kind:           "directory",
				Status:         scanner.StatusComplete,
				Category:       classify.DevelopmentArtifacts,
				Risk:           classify.RiskLow,
				ActionMode:     policy.ModeQuarantine,
				AllocatedBytes: int64Ptr(1024),
			},
			{
				ID:             "dir:/Users/alice/big-a",
				Path:           "/Users/alice/big-a",
				Kind:           "directory",
				Status:         scanner.StatusComplete,
				Category:       classify.DevelopmentArtifacts,
				Risk:           classify.RiskLow,
				ActionMode:     policy.ModeQuarantine,
				AllocatedBytes: int64Ptr(1024),
			},
		},
		Dumps: []scanner.Observation{
			{
				ID:             "file:/Users/alice/crash.hprof",
				Path:           "/Users/alice/crash.hprof",
				Kind:           "file",
				Status:         scanner.StatusComplete,
				Category:       classify.PossibleDump,
				Risk:           classify.RiskLow,
				ActionMode:     policy.ModeQuarantine,
				AllocatedBytes: int64Ptr(512),
				App:            "Java",
				GuidedCommand:  "rm /Users/alice/crash.hprof",
				Detail:         "heap dump in /Users/alice",
			},
		},
		DrillPath: "/Users/alice/Downloads",
		DrillItems: []scanner.Observation{
			{
				ID:             "file:/Users/alice/Downloads/b.iso",
				Path:           "/Users/alice/Downloads/b.iso",
				Kind:           "file",
				Status:         scanner.StatusComplete,
				Category:       classify.PersonalFiles,
				Risk:           classify.RiskMedium,
				ActionMode:     policy.ModeReadOnly,
				AllocatedBytes: int64Ptr(256),
			},
			{
				ID:             "file:/Users/alice/Downloads/a.iso",
				Path:           "/Users/alice/Downloads/a.iso",
				Kind:           "file",
				Status:         scanner.StatusComplete,
				Category:       classify.PersonalFiles,
				Risk:           classify.RiskMedium,
				ActionMode:     policy.ModeReadOnly,
				AllocatedBytes: int64Ptr(2048),
			},
		},
		Snapshots: snapshots.Report{
			Available:         true,
			GuidedThinCommand: "tmutil thinlocalsnapshots / 10000000000 1",
			Snapshots: []snapshots.LocalSnapshot{
				{
					Name:                "com.apple.TimeMachine.2026-12-21-100000.local",
					Volume:              "/",
					Kind:                snapshots.KindTimeMachine,
					DateToken:           "2026-12-21-100000",
					CreatedAtUnix:       now.Add(-5 * time.Hour).Unix(),
					GuidedDeleteCommand: "tmutil deletelocalsnapshots 2026-12-21-100000",
				},
			},
		},
		QuarantineCount: 2,
		QuarantineBytes: 4096,
	}

	doc, err := BuildDocument(req, home, now)
	if err != nil {
		t.Fatalf("BuildDocument failed: %v", err)
	}

	if doc.SchemaVersion != "1" {
		t.Fatalf("SchemaVersion = %q, want %q", doc.SchemaVersion, "1")
	}
	if doc.GeneratedAt != "2026-12-21T15:30:00Z" {
		t.Fatalf("GeneratedAt = %q, want %q", doc.GeneratedAt, "2026-12-21T15:30:00Z")
	}
	if doc.Locale != "pt-BR" {
		t.Fatalf("Locale = %q, want %q", doc.Locale, "pt-BR")
	}
	if doc.Volume.Path != "~" {
		t.Fatalf("Volume.Path = %q, want ~", doc.Volume.Path)
	}
	if doc.Quarantine.Count != 2 || doc.Quarantine.Bytes != 4096 {
		t.Fatalf("unexpected quarantine section: %+v", doc.Quarantine)
	}
	if !doc.Snapshots.Available || doc.Snapshots.Count != 1 || len(doc.Snapshots.Items) != 1 {
		t.Fatalf("unexpected snapshots section: %+v", doc.Snapshots)
	}

	wantOrder := []string{"~/big-a", "~/big-b", "~/Library/Caches", "~/nil-a", "~/nil-z"}
	if len(doc.Overview) != len(wantOrder) {
		t.Fatalf("len(Overview) = %d, want %d", len(doc.Overview), len(wantOrder))
	}
	for i, wantPath := range wantOrder {
		if doc.Overview[i].Path != wantPath {
			t.Fatalf("Overview[%d].Path = %q, want %q", i, doc.Overview[i].Path, wantPath)
		}
	}

	if doc.Drill == nil || doc.Drill.Path != "~/Downloads" {
		t.Fatalf("unexpected Drill: %+v", doc.Drill)
	}
	if doc.Drill.Items[0].Path != "~/Downloads/a.iso" || doc.Drill.Items[1].Path != "~/Downloads/b.iso" {
		t.Fatalf("unexpected Drill order: %+v", doc.Drill.Items)
	}

	// Mutating input pointers must not affect built document.
	*req.Overview[0].AllocatedBytes = 999999
	*req.Overview[0].PrivateBytes = 888888
	if *doc.Overview[2].AllocatedBytes != 200 {
		t.Fatalf("Document shared AllocatedBytes pointer with input request")
	}
	if doc.Overview[2].PrivateBytes == nil || *doc.Overview[2].PrivateBytes != 120 {
		t.Fatalf("Document PrivateBytes = %v, want 120 (isolated from input)", doc.Overview[2].PrivateBytes)
	}

	jsonBytes, err := Render(doc, FormatJSON)
	if err != nil {
		t.Fatalf("Render JSON failed: %v", err)
	}
	mdBytes, err := Render(doc, FormatMarkdown)
	if err != nil {
		t.Fatalf("Render Markdown failed: %v", err)
	}

	for name, out := range map[string]string{"json": string(jsonBytes), "markdown": string(mdBytes)} {
		if strings.Contains(out, home) {
			t.Fatalf("%s output leaked raw homeDir %q:\n%s", name, home, out)
		}
	}

	var rawMap map[string]any
	if err := json.Unmarshal(jsonBytes, &rawMap); err != nil {
		t.Fatalf("unmarshal json failed: %v", err)
	}
	overviewSlice, ok := rawMap["overview"].([]any)
	if !ok || len(overviewSlice) != len(wantOrder) {
		t.Fatalf("unexpected json overview: %#v", rawMap["overview"])
	}
	for i, entry := range overviewSlice {
		obj := entry.(map[string]any)
		if _, hasID := obj["id"]; hasID {
			t.Fatalf("overview[%d] leaked raw id field: %#v", i, obj)
		}
	}
}

func TestBuildDocument_GeneratedAtUnixAndEmptySlices(t *testing.T) {
	req := ExportRequest{
		Locale:          "fr-FR",
		GeneratedAtUnix: 1700000000,
		Snapshots: snapshots.Report{
			Available:         false,
			UnavailableReason: "tmutil_unavailable",
		},
	}

	doc, err := BuildDocument(req, "/Users/alice", time.Time{})
	if err != nil {
		t.Fatalf("BuildDocument failed: %v", err)
	}
	if doc.Locale != "en-US" {
		t.Fatalf("Locale = %q, want en-US", doc.Locale)
	}
	if doc.GeneratedAt != time.Unix(1700000000, 0).UTC().Format(time.RFC3339) {
		t.Fatalf("GeneratedAt = %q, want %q", doc.GeneratedAt, time.Unix(1700000000, 0).UTC().Format(time.RFC3339))
	}
	if doc.Overview == nil || doc.Snapshots.Items == nil {
		t.Fatalf("expected non-nil empty slices, got overview=%#v snapshots=%#v", doc.Overview, doc.Snapshots.Items)
	}
	if doc.Drill != nil {
		t.Fatalf("expected nil Drill when DrillPath and DrillItems empty, got %+v", doc.Drill)
	}
	if len(doc.Dumps) != 0 {
		t.Fatalf("expected empty Dumps, got %+v", doc.Dumps)
	}

	data, err := Render(doc, FormatJSON)
	if err != nil {
		t.Fatalf("Render JSON failed: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if _, hasDumps := raw["dumps"]; hasDumps {
		t.Fatalf("expected dumps omitted when empty")
	}
	if _, hasDrill := raw["drill"]; hasDrill {
		t.Fatalf("expected drill omitted when nil")
	}
	if raw["overview"] == nil {
		t.Fatalf("expected overview to serialize as [] not null")
	}
	snaps := raw["snapshots"].(map[string]any)
	if snaps["items"] == nil {
		t.Fatalf("expected snapshots.items to serialize as [] not null")
	}
}

func TestRender_JSONAndLocalizedMarkdown(t *testing.T) {
	home := "/Users/alice"
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

	baseReq := ExportRequest{
		Volume: scanner.VolumeInfo{
			Path:           home,
			TotalBytes:     2 * 1024 * 1024 * 1024 * 1024,
			UsedBytes:      1536 * 1024 * 1024,
			AvailableBytes: 512 * 1024,
		},
		Overview: []scanner.Observation{
			{
				ID:             "dir:/Users/alice/pipe|name",
				Path:           "/Users/alice/pipe|name",
				Kind:           "directory",
				Status:         scanner.StatusPartial,
				Category:       classify.CacheLocation,
				Risk:           classify.RiskLow,
				ActionMode:     policy.ModeQuarantine,
				AllocatedBytes: int64Ptr(1536 * 1024),
				Detail:         "line1\nline2|pipe",
			},
			{
				ID:             "dir:/Users/alice/small",
				Path:           "/Users/alice/small",
				Kind:           "file",
				Status:         scanner.StatusCancelled,
				Category:       classify.Unknown,
				Risk:           classify.RiskMedium,
				ActionMode:     policy.ModeReadOnly,
				AllocatedBytes: int64Ptr(512),
			},
		},
		Dumps: []scanner.Observation{
			{
				ID:             "file:/Users/alice/app.core",
				Path:           "/Users/alice/app.core",
				Kind:           "file",
				Status:         scanner.StatusComplete,
				Category:       classify.PossibleDump,
				Risk:           classify.RiskLow,
				ActionMode:     policy.ModeQuarantine,
				AllocatedBytes: int64Ptr(1024 * 1024 * 1024),
				App:            "MyApp",
			},
		},
		DrillPath: "/Users/alice/Projects",
		DrillItems: []scanner.Observation{
			{
				ID:             "dir:/Users/alice/Projects/node_modules",
				Path:           "/Users/alice/Projects/node_modules",
				Kind:           "directory",
				Status:         scanner.StatusComplete,
				Category:       classify.DevelopmentArtifacts,
				Risk:           classify.RiskLow,
				ActionMode:     policy.ModeQuarantine,
				AllocatedBytes: int64Ptr(2 * 1024 * 1024),
			},
		},
		Snapshots: snapshots.Report{
			Available:         true,
			GuidedThinCommand: "tmutil thinlocalsnapshots / 10000000000 1",
			Snapshots: []snapshots.LocalSnapshot{
				{
					Name:                "com.apple.TimeMachine.2026-12-21-100000.local",
					Volume:              "/",
					Kind:                snapshots.KindTimeMachine,
					CreatedAtUnix:       now.Add(-2 * time.Hour).Unix(),
					GuidedDeleteCommand: "tmutil deletelocalsnapshots 2026-12-21-100000",
				},
			},
		},
		QuarantineCount: 3,
		QuarantineBytes: 2560,
	}

	t.Run("json round-trip", func(t *testing.T) {
		req := baseReq
		req.Locale = "en-US"
		doc, err := BuildDocument(req, home, now)
		if err != nil {
			t.Fatalf("BuildDocument failed: %v", err)
		}
		data, err := Render(doc, FormatJSON)
		if err != nil {
			t.Fatalf("Render JSON failed: %v", err)
		}
		var roundTrip Document
		if err := json.Unmarshal(data, &roundTrip); err != nil {
			t.Fatalf("json round-trip failed: %v", err)
		}
		if roundTrip.SchemaVersion != "1" || roundTrip.Locale != "en-US" || roundTrip.Quarantine.Count != 3 {
			t.Fatalf("unexpected round-trip doc: %+v", roundTrip)
		}
		if len(roundTrip.Overview) != 2 || len(roundTrip.Dumps) != 1 || roundTrip.Drill == nil {
			t.Fatalf("missing sections in round-trip doc: %+v", roundTrip)
		}
	})

	t.Run("en-US markdown active snapshots", func(t *testing.T) {
		req := baseReq
		req.Locale = "en-US"
		doc, err := BuildDocument(req, home, now)
		if err != nil {
			t.Fatalf("BuildDocument failed: %v", err)
		}
		out, err := Render(doc, FormatMarkdown)
		if err != nil {
			t.Fatalf("Render Markdown failed: %v", err)
		}
		md := string(out)
		for _, want := range []string{
			"# DiskLedger Diagnostic Report",
			"## Volume Summary",
			"2.0 TiB",
			"1.5 GiB",
			"512.0 KiB",
			"## Measured Areas",
			`~/pipe\|name`,
			"line1 line2\\|pipe",
			"512 B",
			"## Attention / Permissions / Timeouts",
			"## Detected Dumps",
			"~/app.core",
			"## Inspected Folder",
			"~/Projects",
			"~/Projects/node_modules",
			"## APFS Local Snapshots",
			"com.apple.TimeMachine.2026-12-21-100000.local",
			"tmutil thinlocalsnapshots / 10000000000 1",
			"purgeable",
			"## Quarantine Summary",
			"2.5 KiB",
		} {
			if !strings.Contains(md, want) {
				t.Fatalf("en-US markdown missing %q:\n%s", want, md)
			}
		}
	})

	t.Run("pt-BR markdown empty snapshots", func(t *testing.T) {
		req := baseReq
		req.Locale = "pt-BR"
		req.Snapshots = snapshots.Report{
			Available:         true,
			GuidedThinCommand: "tmutil thinlocalsnapshots / 10000000000 1",
			Snapshots:         nil,
		}
		doc, err := BuildDocument(req, home, now)
		if err != nil {
			t.Fatalf("BuildDocument failed: %v", err)
		}
		out, err := Render(doc, FormatMarkdown)
		if err != nil {
			t.Fatalf("Render Markdown failed: %v", err)
		}
		md := string(out)
		for _, want := range []string{
			"# Relatório de Diagnóstico do DiskLedger",
			"## Resumo do Volume",
			"2,0 TiB",
			"1,5 GiB",
			"512,0 KiB",
			"## Áreas Medidas",
			"## Atenção / Permissões / Timeouts",
			"## Dumps Detectados",
			"## Pasta Inspecionada",
			"## Snapshots Locais APFS",
			"Nenhum snapshot local encontrado",
			"purgeable",
			"## Resumo da Quarentena",
			"2,5 KiB",
		} {
			if !strings.Contains(md, want) {
				t.Fatalf("pt-BR markdown missing %q:\n%s", want, md)
			}
		}
		if strings.Contains(md, "thinlocalsnapshots") {
			t.Fatalf("pt-BR markdown unexpectedly emitted thin command for 0 snapshots:\n%s", md)
		}
	})

	t.Run("markdown attention includes not_scanned and excludes complete", func(t *testing.T) {
		req := ExportRequest{
			Locale: "en-US",
			Overview: []scanner.Observation{
				{
					ID:     "dir:/Users/alice/skipped",
					Path:   "/Users/alice/skipped",
					Kind:   "directory",
					Status: scanner.StatusNotScanned,
					Detail: "budget exhausted",
				},
				{
					ID:     "dir:/Users/alice/ok",
					Path:   "/Users/alice/ok",
					Kind:   "directory",
					Status: scanner.StatusComplete,
					Detail: "fully scanned",
				},
				{
					ID:     "dir:/Users/alice/denied",
					Path:   "/Users/alice/denied",
					Kind:   "directory",
					Status: scanner.StatusPermissionDenied,
				},
				{
					ID:     "dir:/Users/alice/timed-out",
					Path:   "/Users/alice/timed-out",
					Kind:   "directory",
					Status: scanner.StatusTimeout,
				},
				{
					ID:     "dir:/Users/alice/part",
					Path:   "/Users/alice/part",
					Kind:   "directory",
					Status: scanner.StatusPartial,
				},
				{
					ID:     "dir:/Users/alice/cancel",
					Path:   "/Users/alice/cancel",
					Kind:   "directory",
					Status: scanner.StatusCancelled,
				},
			},
		}
		doc, err := BuildDocument(req, home, now)
		if err != nil {
			t.Fatalf("BuildDocument failed: %v", err)
		}
		out, err := Render(doc, FormatMarkdown)
		if err != nil {
			t.Fatalf("Render Markdown failed: %v", err)
		}
		md := string(out)
		start := strings.Index(md, "## Attention / Permissions / Timeouts")
		end := strings.Index(md, "## APFS Local Snapshots")
		if start < 0 || end <= start {
			t.Fatalf("could not isolate Attention section:\n%s", md)
		}
		section := md[start:end]
		for _, want := range []string{
			"~/skipped | not_scanned | budget exhausted",
			"~/denied | permission_denied",
			"~/timed-out | timeout",
			"~/part | partial",
			"~/cancel | cancelled",
		} {
			if !strings.Contains(section, want) {
				t.Fatalf("Attention section missing %q:\n%s", want, section)
			}
		}
		if strings.Contains(section, "~/ok") {
			t.Fatalf("Attention section unexpectedly included complete item:\n%s", section)
		}
	})

	t.Run("markdown unavailable snapshots and empty sections", func(t *testing.T) {
		req := ExportRequest{
			Locale: "en-US",
			Snapshots: snapshots.Report{
				Available:         false,
				UnavailableReason: "tmutil_unavailable",
				GuidedThinCommand: "tmutil thinlocalsnapshots / 10000000000 1",
			},
		}
		doc, err := BuildDocument(req, home, now)
		if err != nil {
			t.Fatalf("BuildDocument failed: %v", err)
		}
		out, err := Render(doc, FormatMarkdown)
		if err != nil {
			t.Fatalf("Render Markdown failed: %v", err)
		}
		md := string(out)
		for _, want := range []string{
			"No measured areas.",
			"No warnings or access issues.",
			"Unavailable",
			"tmutil_unavailable",
		} {
			if !strings.Contains(md, want) {
				t.Fatalf("markdown missing %q:\n%s", want, md)
			}
		}
		if strings.Contains(md, "thinlocalsnapshots") {
			t.Fatalf("markdown unexpectedly emitted thin command when snapshots are unavailable:\n%s", md)
		}
	})
}

func TestRender_InvalidFormatReturnsError(t *testing.T) {
	doc := Document{SchemaVersion: "1", Locale: "en-US"}
	if _, err := Render(doc, Format("yaml")); err == nil {
		t.Fatalf("expected error for unsupported format, got nil")
	}
}

func TestWriteAtomic_WritesFileAndLeavesNoTemp(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "report.json")
	payload := []byte("{\"schemaVersion\":\"1\"}\n")

	if err := WriteAtomic(dest, payload); err != nil {
		t.Fatalf("WriteAtomic failed: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("content mismatch: got %q, want %q", string(got), string(payload))
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "report.json" {
		t.Fatalf("unexpected files in dir: %+v", entries)
	}

	info, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("perm = %o, want 0644", info.Mode().Perm())
	}
}

func TestWriteAtomic_ErrorPaths(t *testing.T) {
	if err := WriteAtomic("", []byte("x")); err == nil {
		t.Fatalf("expected error for empty destPath")
	}
	missing := filepath.Join(t.TempDir(), "no-such-dir", "report.json")
	if err := WriteAtomic(missing, []byte("x")); err == nil {
		t.Fatalf("expected error when parent dir does not exist")
	}
}

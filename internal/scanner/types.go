package scanner

import (
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
)

// Status describes the measurement outcome for a scanned filesystem item.
type Status string

const (
	StatusComplete          Status = "complete"
	StatusPartial           Status = "partial"
	StatusTimeout           Status = "timeout"
	StatusPermissionDenied  Status = "permission_denied"
	StatusCancelled         Status = "cancelled"
	StatusSkippedSymlink    Status = "skipped_symlink"
	StatusSkippedMount      Status = "skipped_mount"
	StatusDuplicateHardlink Status = "duplicate_hardlink"
	StatusNotScanned        Status = "not_scanned"
)

// VolumeInfo summarizes filesystem capacity for the volume containing Path.
type VolumeInfo struct {
	Path           string `json:"path"`
	TotalBytes     uint64 `json:"totalBytes"`
	UsedBytes      uint64 `json:"usedBytes"`
	AvailableBytes uint64 `json:"availableBytes"`
}

// Observation represents a single measured filesystem item (directory, file, symlink, or mount).
type Observation struct {
	ID                string            `json:"id"`
	Path              string            `json:"path"`
	DisplayPath       string            `json:"displayPath"`
	Kind              string            `json:"kind"`
	Status            Status            `json:"status"`
	Category          classify.Category `json:"category"`
	Risk              classify.Risk     `json:"risk"`
	ReviewPriority    int               `json:"reviewPriority"`
	ActionMode        policy.ActionMode `json:"actionMode"`
	Eligible          bool              `json:"eligible"`
	CriticalProtected bool              `json:"criticalProtected,omitempty"`
	IsVirtualDisk     bool              `json:"isVirtualDisk,omitempty"`
	NoticeKey         string            `json:"noticeKey,omitempty"`
	NoticeSeverity    string            `json:"noticeSeverity,omitempty"`
	Hint              string            `json:"hint"`
	HintKey           string            `json:"hintKey,omitempty"`
	GuidedCommand     string            `json:"guidedCommand"`
	GuidedCommands    []string          `json:"guidedCommands,omitempty"`
	Detail            string            `json:"detail"`
	AllocatedBytes    *int64            `json:"allocatedBytes"`
	LogicalBytes      *int64            `json:"logicalBytes"`
	PrivateBytes      *int64            `json:"privateBytes,omitempty"`
	HardLinks         int               `json:"hardLinks"`
	App               string            `json:"app"`
	ModTimeUnix       int64             `json:"modTimeUnix"`
	CanDrill          bool              `json:"canDrill"`
	Source            string            `json:"source,omitempty"`
}

// ProgressEvent reports incremental progress during Overview, FullScan, or InspectRoot scans.
type ProgressEvent struct {
	Completed   int    `json:"completed"`
	Total       int    `json:"total"`
	CurrentPath string `json:"currentPath"`
	ElapsedMs   int64  `json:"elapsedMs"`
	Phase       string `json:"phase,omitempty"`
	Percent     int    `json:"percent"`
}

// Options configures concurrency, time budgets, and traversal limits.
type Options struct {
	Workers          int                         `json:"workers"`
	Timeout          time.Duration               `json:"timeout"`
	Budget           time.Duration               `json:"budget"`
	IncludeFiles     bool                        `json:"includeFiles"`
	MinFileBytes     int64                       `json:"minFileBytes"`
	MaxChildren      int                         `json:"maxChildren"`
	MaxFiles         int                         `json:"maxFiles"`
	HomeDir          string                      `json:"homeDir"`
	ExcludedPatterns []string                    `json:"excludedPatterns,omitempty"`
	Env              *classify.EnvConfig         `json:"-"`
	AIEnv            *classify.AIEnvConfig       `json:"-"`
	WorktreeStatusFn classify.WorktreeStatusFunc `json:"-"`
}

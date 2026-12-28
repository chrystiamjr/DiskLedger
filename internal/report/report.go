package report

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/envolvosystems/heap-sweeper/internal/scanner"
	"github.com/envolvosystems/heap-sweeper/internal/snapshots"
)

// SchemaVersion is the canonical JSON schema version for diagnostic reports.
const SchemaVersion = "1"

// Format identifies the serialized output format of a diagnostic report.
type Format string

const (
	// FormatJSON renders the canonical schemaVersion "1" JSON document.
	FormatJSON Format = "json"
	// FormatMarkdown renders a localized human-readable Markdown report.
	FormatMarkdown Format = "markdown"

	localeEN = "en-US"
	localePT = "pt-BR"
)

var binaryUnits = [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}

// ExportRequest carries the diagnostic state exported by DiskLedger.
type ExportRequest struct {
	Format          Format                `json:"format"`
	Locale          string                `json:"locale"` // "en-US" | "pt-BR"
	Volume          scanner.VolumeInfo    `json:"volume"`
	Overview        []scanner.Observation `json:"overview"`
	Dumps           []scanner.Observation `json:"dumps"`
	DrillPath       string                `json:"drillPath,omitempty"`
	DrillItems      []scanner.Observation `json:"drillItems,omitempty"`
	Snapshots       snapshots.Report      `json:"snapshots"`
	QuarantineCount int                   `json:"quarantineCount"`
	QuarantineBytes int64                 `json:"quarantineBytes"`
	GeneratedAtUnix int64                 `json:"generatedAtUnix,omitempty"`
}

// ExportResult reports the outcome of a user-initiated report export.
type ExportResult struct {
	Saved        bool   `json:"saved"`
	Cancelled    bool   `json:"cancelled"`
	Path         string `json:"path,omitempty"`
	DisplayPath  string `json:"displayPath,omitempty"`
	Format       Format `json:"format"`
	BytesWritten int    `json:"bytesWritten"`
}

// Document is the canonical, privacy-redacted schemaVersion "1" report DTO.
// It intentionally omits scanner.Observation.ID and unredacted absolute paths.
type Document struct {
	SchemaVersion string            `json:"schemaVersion"`
	GeneratedAt   string            `json:"generatedAt"`
	Locale        string            `json:"locale"`
	Volume        VolumeSection     `json:"volume"`
	Quarantine    QuarantineSection `json:"quarantine"`
	Snapshots     SnapshotSection   `json:"snapshots"`
	Overview      []ObservationItem `json:"overview"`
	Dumps         []ObservationItem `json:"dumps,omitempty"`
	Drill         *DrillSection     `json:"drill,omitempty"`
}

// VolumeSection summarizes capacity metrics for the scanned volume.
type VolumeSection struct {
	Path           string `json:"path"`
	TotalBytes     uint64 `json:"totalBytes"`
	UsedBytes      uint64 `json:"usedBytes"`
	AvailableBytes uint64 `json:"availableBytes"`
}

// QuarantineSection summarizes items currently held in quarantine.
type QuarantineSection struct {
	Count int   `json:"count"`
	Bytes int64 `json:"bytes"`
}

// SnapshotSection summarizes APFS local snapshots discovered on the system.
type SnapshotSection struct {
	Available         bool           `json:"available"`
	UnavailableReason string         `json:"unavailableReason,omitempty"`
	Count             int            `json:"count"`
	GuidedThinCommand string         `json:"guidedThinCommand"`
	Items             []SnapshotItem `json:"items"`
}

// SnapshotItem is a single APFS local snapshot entry in the exported report.
type SnapshotItem struct {
	Name                string `json:"name"`
	Volume              string `json:"volume"`
	Kind                string `json:"kind"`
	DateToken           string `json:"dateToken,omitempty"`
	CreatedAt           string `json:"createdAt,omitempty"`
	GuidedDeleteCommand string `json:"guidedDeleteCommand,omitempty"`
}

// DrillSection captures the currently inspected folder and its children.
type DrillSection struct {
	Path  string            `json:"path"`
	Items []ObservationItem `json:"items"`
}

// ObservationItem is the redacted, deterministic representation of a scanned item.
type ObservationItem struct {
	Path           string `json:"path"`
	Kind           string `json:"kind"`
	Category       string `json:"category"`
	Risk           string `json:"risk"`
	ActionMode     string `json:"actionMode"`
	Status         string `json:"status"`
	AllocatedBytes *int64 `json:"allocatedBytes"`
	PrivateBytes   *int64 `json:"privateBytes,omitempty"`
	LogicalBytes   *int64 `json:"logicalBytes,omitempty"`
	App            string `json:"app,omitempty"`
	ModTime        string `json:"modTime,omitempty"`
	GuidedCommand  string `json:"guidedCommand,omitempty"`
	Detail         string `json:"detail,omitempty"`
}

// RedactHomePath replaces boundary-delimited occurrences of homeDir with "~"
// without corrupting sibling paths such as "/Users/alice2/other".
func RedactHomePath(text, homeDir string) string {
	trimmedHome := strings.TrimSpace(homeDir)
	if text == "" || trimmedHome == "" {
		return text
	}
	cleanHome := filepath.Clean(trimmedHome)
	if cleanHome == "" || cleanHome == "." || cleanHome == "/" || cleanHome == string(filepath.Separator) {
		return text
	}
	if !strings.Contains(text, cleanHome) {
		return text
	}

	var b strings.Builder
	b.Grow(len(text))
	pos := 0
	for pos < len(text) {
		rel := strings.Index(text[pos:], cleanHome)
		if rel < 0 {
			b.WriteString(text[pos:])
			break
		}
		start := pos + rel
		end := start + len(cleanHome)

		if hasValidLeadingBoundary(text, start) && hasValidTrailingBoundary(text, end) {
			b.WriteString(text[pos:start])
			b.WriteByte('~')
		} else {
			b.WriteString(text[pos:end])
		}
		pos = end
	}
	return b.String()
}

func hasValidLeadingBoundary(text string, start int) bool {
	if start == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(text[:start])
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case ':', ',', '(', '"', '\'', '`', '=':
		return true
	default:
		return false
	}
}

func hasValidTrailingBoundary(text string, end int) bool {
	if end >= len(text) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(text[end:])
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case '/', ':', ',', ')', '"', '\'', '`':
		return true
	default:
		return false
	}
}

func normalizeLocale(locale string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "pt") {
		return localePT
	}
	return localeEN
}

func resolveGeneratedAt(unixSec int64, now time.Time) string {
	if unixSec > 0 {
		return time.Unix(unixSec, 0).UTC().Format(time.RFC3339)
	}
	if !now.IsZero() {
		return now.UTC().Format(time.RFC3339)
	}
	return time.Now().UTC().Format(time.RFC3339)
}

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func projectObservations(items []scanner.Observation, homeDir string) []ObservationItem {
	out := make([]ObservationItem, 0, len(items))
	for _, obs := range items {
		item := ObservationItem{
			Path:           RedactHomePath(obs.Path, homeDir),
			Kind:           obs.Kind,
			Category:       string(obs.Category),
			Risk:           string(obs.Risk),
			ActionMode:     string(obs.ActionMode),
			Status:         string(obs.Status),
			AllocatedBytes: cloneInt64Ptr(obs.AllocatedBytes),
			PrivateBytes:   cloneInt64Ptr(obs.PrivateBytes),
			LogicalBytes:   cloneInt64Ptr(obs.LogicalBytes),
			App:            RedactHomePath(obs.App, homeDir),
			GuidedCommand:  RedactHomePath(obs.GuidedCommand, homeDir),
			Detail:         RedactHomePath(obs.Detail, homeDir),
		}
		if obs.ModTimeUnix > 0 {
			item.ModTime = time.Unix(obs.ModTimeUnix, 0).UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	slices.SortFunc(out, compareObservationItems)
	return out
}

func compareObservationItems(a, b ObservationItem) int {
	switch {
	case a.AllocatedBytes != nil && b.AllocatedBytes == nil:
		return -1
	case a.AllocatedBytes == nil && b.AllocatedBytes != nil:
		return 1
	case a.AllocatedBytes != nil && b.AllocatedBytes != nil:
		if c := cmp.Compare(*b.AllocatedBytes, *a.AllocatedBytes); c != 0 {
			return c
		}
	}
	if c := cmp.Compare(a.Path, b.Path); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
		return c
	}
	return cmp.Compare(a.Status, b.Status)
}

func projectSnapshots(rep snapshots.Report, homeDir string) SnapshotSection {
	items := make([]SnapshotItem, 0, len(rep.Snapshots))
	for _, snap := range rep.Snapshots {
		item := SnapshotItem{
			Name:                RedactHomePath(snap.Name, homeDir),
			Volume:              RedactHomePath(snap.Volume, homeDir),
			Kind:                string(snap.Kind),
			DateToken:           snap.DateToken,
			GuidedDeleteCommand: RedactHomePath(snap.GuidedDeleteCommand, homeDir),
		}
		if snap.CreatedAtUnix > 0 {
			item.CreatedAt = time.Unix(snap.CreatedAtUnix, 0).UTC().Format(time.RFC3339)
		}
		items = append(items, item)
	}
	return SnapshotSection{
		Available:         rep.Available,
		UnavailableReason: RedactHomePath(rep.UnavailableReason, homeDir),
		Count:             len(items),
		GuidedThinCommand: RedactHomePath(rep.GuidedThinCommand, homeDir),
		Items:             items,
	}
}

// BuildDocument constructs a deterministic, privacy-redacted Document from req.
func BuildDocument(req ExportRequest, homeDir string, now time.Time) (Document, error) {
	doc := Document{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   resolveGeneratedAt(req.GeneratedAtUnix, now),
		Locale:        normalizeLocale(req.Locale),
		Volume: VolumeSection{
			Path:           RedactHomePath(req.Volume.Path, homeDir),
			TotalBytes:     req.Volume.TotalBytes,
			UsedBytes:      req.Volume.UsedBytes,
			AvailableBytes: req.Volume.AvailableBytes,
		},
		Quarantine: QuarantineSection{
			Count: req.QuarantineCount,
			Bytes: req.QuarantineBytes,
		},
		Snapshots: projectSnapshots(req.Snapshots, homeDir),
		Overview:  projectObservations(req.Overview, homeDir),
	}

	if len(req.Dumps) > 0 {
		doc.Dumps = projectObservations(req.Dumps, homeDir)
	}
	if req.DrillPath != "" || len(req.DrillItems) > 0 {
		doc.Drill = &DrillSection{
			Path:  RedactHomePath(req.DrillPath, homeDir),
			Items: projectObservations(req.DrillItems, homeDir),
		}
	}

	return doc, nil
}

// Render serializes doc into the requested Format (JSON or Markdown).
func Render(doc Document, format Format) ([]byte, error) {
	switch format {
	case FormatJSON:
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(doc); err != nil {
			return nil, fmt.Errorf("encode report json: %w", err)
		}
		return buf.Bytes(), nil
	case FormatMarkdown:
		return []byte(renderMarkdown(doc)), nil
	default:
		return nil, fmt.Errorf("unsupported report format: %q", format)
	}
}

// WriteAtomic writes data to destPath via a same-directory temp file, sync, chmod 0644,
// and rename so a partial write never leaves a truncated report at destPath.
func WriteAtomic(destPath string, data []byte) error {
	if strings.TrimSpace(destPath) == "" {
		return errors.New("destination path must not be empty")
	}
	dir := filepath.Dir(destPath)
	tmpFile, err := os.CreateTemp(dir, ".diskledger-report-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp report file: %w", err)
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
		return fmt.Errorf("write temp report file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("sync temp report file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp report file: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("chmod temp report file: %w", err)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return fmt.Errorf("rename temp report file: %w", err)
	}
	cleanup = false
	return nil
}

type mdLabels struct {
	title               string
	generatedAt         string
	locale              string
	volumeHeading       string
	path                string
	total               string
	used                string
	available           string
	measuredHeading     string
	noMeasured          string
	colPath             string
	colCategory         string
	colRisk             string
	colStatus           string
	colAllocated        string
	colPrivate          string
	colApp              string
	colDetail           string
	colSnapshot         string
	colVolume           string
	colKind             string
	colCreated          string
	colGuidedCmd        string
	attentionHeading    string
	noAttention         string
	dumpsHeading        string
	drillHeading        string
	drillEmpty          string
	snapshotsHeading    string
	snapshotsNote       string
	snapshotsUnavail    string
	snapshotsReason     string
	snapshotsCount      string
	snapshotsEmpty      string
	snapshotsThinCmd    string
	quarantineHeading   string
	quarantineItems     string
	quarantineTotalSize string
}

func labelsFor(locale string) mdLabels {
	if normalizeLocale(locale) == localePT {
		return mdLabels{
			title:               "Relatório de Diagnóstico do DiskLedger",
			generatedAt:         "Gerado em",
			locale:              "Idioma",
			volumeHeading:       "Resumo do Volume",
			path:                "Caminho",
			total:               "Total",
			used:                "Usado",
			available:           "Disponível",
			measuredHeading:     "Áreas Medidas",
			noMeasured:          "Nenhuma área medida.",
			colPath:             "Caminho",
			colCategory:         "Categoria",
			colRisk:             "Risco",
			colStatus:           "Status",
			colAllocated:        "Alocado",
			colPrivate:          "Privado",
			colApp:              "Aplicativo",
			colDetail:           "Detalhe",
			colSnapshot:         "Snapshot",
			colVolume:           "Volume",
			colKind:             "Tipo",
			colCreated:          "Criado em",
			colGuidedCmd:        "Comando guiado", //nolint:misspell // Portuguese word
			attentionHeading:    "Atenção / Permissões / Timeouts",
			noAttention:         "Nenhum aviso ou problema de acesso.",
			dumpsHeading:        "Dumps Detectados",
			drillHeading:        "Pasta Inspecionada",
			drillEmpty:          "Nenhum item encontrado nesta pasta.",
			snapshotsHeading:    "Snapshots Locais APFS",
			snapshotsNote:       "Nota: snapshots locais APFS podem aparecer como espaço purgeable gerenciado pelo macOS.",
			snapshotsUnavail:    "Indisponível neste sistema.",
			snapshotsReason:     "Motivo",
			snapshotsCount:      "Quantidade",
			snapshotsEmpty:      "Nenhum snapshot local encontrado.",
			snapshotsThinCmd:    "Comando guiado para redução", //nolint:misspell // Portuguese word
			quarantineHeading:   "Resumo da Quarentena",
			quarantineItems:     "Itens",
			quarantineTotalSize: "Tamanho total",
		}
	}
	return mdLabels{
		title:               "DiskLedger Diagnostic Report",
		generatedAt:         "Generated at",
		locale:              "Locale",
		volumeHeading:       "Volume Summary",
		path:                "Path",
		total:               "Total",
		used:                "Used",
		available:           "Available",
		measuredHeading:     "Measured Areas",
		noMeasured:          "No measured areas.",
		colPath:             "Path",
		colCategory:         "Category",
		colRisk:             "Risk",
		colStatus:           "Status",
		colAllocated:        "Allocated",
		colPrivate:          "Private",
		colApp:              "App",
		colDetail:           "Detail",
		colSnapshot:         "Snapshot",
		colVolume:           "Volume",
		colKind:             "Kind",
		colCreated:          "Created",
		colGuidedCmd:        "Guided command",
		attentionHeading:    "Attention / Permissions / Timeouts",
		noAttention:         "No warnings or access issues.",
		dumpsHeading:        "Detected Dumps",
		drillHeading:        "Inspected Folder",
		drillEmpty:          "No items found in this folder.",
		snapshotsHeading:    "APFS Local Snapshots",
		snapshotsNote:       "Note: APFS local snapshots may appear as purgeable space managed by macOS.",
		snapshotsUnavail:    "Unavailable on this system.",
		snapshotsReason:     "Reason",
		snapshotsCount:      "Count",
		snapshotsEmpty:      "No local snapshots found.",
		snapshotsThinCmd:    "Guided thin command",
		quarantineHeading:   "Quarantine Summary",
		quarantineItems:     "Items",
		quarantineTotalSize: "Total size",
	}
}

func renderMarkdown(doc Document) string {
	locale := normalizeLocale(doc.Locale)
	l := labelsFor(locale)
	var b strings.Builder

	writef(&b, "# %s\n\n", l.title)
	writef(&b, "- **%s:** %s\n", l.generatedAt, stripNewlines(doc.GeneratedAt))
	writef(&b, "- **%s:** %s\n\n", l.locale, locale)

	// Volume summary
	writef(&b, "## %s\n\n", l.volumeHeading)
	if doc.Volume.Path != "" {
		writef(&b, "- **%s:** %s\n", l.path, stripNewlines(doc.Volume.Path))
	}
	writef(&b, "- **%s:** %s\n", l.total, formatBinaryUint64(doc.Volume.TotalBytes, locale))
	writef(&b, "- **%s:** %s\n", l.used, formatBinaryUint64(doc.Volume.UsedBytes, locale))
	writef(&b, "- **%s:** %s\n\n", l.available, formatBinaryUint64(doc.Volume.AvailableBytes, locale))

	// Measured areas
	writef(&b, "## %s\n\n", l.measuredHeading)
	if len(doc.Overview) == 0 {
		writef(&b, "%s\n\n", l.noMeasured)
	} else {
		writeAreaTable(&b, l, locale, doc.Overview)
	}

	// Attention / Permissions / Timeouts
	writef(&b, "## %s\n\n", l.attentionHeading)
	attention := collectAttentionItems(doc)
	if len(attention) == 0 {
		writef(&b, "%s\n\n", l.noAttention)
	} else {
		writef(&b, "| %s | %s | %s |\n", l.colPath, l.colStatus, l.colDetail)
		b.WriteString("| --- | --- | --- |\n")
		for _, item := range attention {
			writef(&b, "| %s | %s | %s |\n",
				escapeTableCell(item.Path),
				escapeTableCell(item.Status),
				escapeTableCell(item.Detail),
			)
		}
		b.WriteByte('\n')
	}

	// Detected dumps
	if len(doc.Dumps) > 0 {
		writef(&b, "## %s\n\n", l.dumpsHeading)
		writef(&b, "| %s | %s | %s | %s | %s | %s |\n", l.colPath, l.colApp, l.colRisk, l.colStatus, l.colAllocated, l.colPrivate)
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, item := range doc.Dumps {
			writef(&b, "| %s | %s | %s | %s | %s | %s |\n",
				escapeTableCell(item.Path),
				escapeTableCell(item.App),
				escapeTableCell(item.Risk),
				escapeTableCell(item.Status),
				formatBinaryInt64Ptr(item.AllocatedBytes, locale),
				formatBinaryInt64Ptr(item.PrivateBytes, locale),
			)
		}
		b.WriteByte('\n')
	}

	// Inspected folder / Drill-down
	if doc.Drill != nil {
		writef(&b, "## %s\n\n", l.drillHeading)
		if doc.Drill.Path != "" {
			writef(&b, "- **%s:** %s\n\n", l.path, stripNewlines(doc.Drill.Path))
		}
		if len(doc.Drill.Items) == 0 {
			writef(&b, "%s\n\n", l.drillEmpty)
		} else {
			writeAreaTable(&b, l, locale, doc.Drill.Items)
		}
	}

	// APFS Local Snapshots
	writef(&b, "## %s\n\n", l.snapshotsHeading)
	writef(&b, "%s\n\n", l.snapshotsNote)
	if !doc.Snapshots.Available {
		writef(&b, "%s", l.snapshotsUnavail)
		if doc.Snapshots.UnavailableReason != "" {
			writef(&b, " (%s: %s)", l.snapshotsReason, stripNewlines(doc.Snapshots.UnavailableReason))
		}
		b.WriteString("\n\n")
	} else {
		writef(&b, "- **%s:** %d\n\n", l.snapshotsCount, doc.Snapshots.Count)
		if len(doc.Snapshots.Items) == 0 {
			writef(&b, "%s\n\n", l.snapshotsEmpty)
		} else {
			writef(&b, "| %s | %s | %s | %s | %s |\n",
				l.colSnapshot, l.colVolume, l.colKind, l.colCreated, l.colGuidedCmd)
			b.WriteString("| --- | --- | --- | --- | --- |\n")
			for _, snap := range doc.Snapshots.Items {
				writef(&b, "| %s | %s | %s | %s | %s |\n",
					escapeTableCell(snap.Name),
					escapeTableCell(snap.Volume),
					escapeTableCell(snap.Kind),
					escapeTableCell(snap.CreatedAt),
					escapeTableCell(snap.GuidedDeleteCommand),
				)
			}
			b.WriteByte('\n')
		}
	}
	if doc.Snapshots.Available && doc.Snapshots.Count > 0 && doc.Snapshots.GuidedThinCommand != "" {
		writef(&b, "- **%s:** `%s`\n\n", l.snapshotsThinCmd, stripNewlines(doc.Snapshots.GuidedThinCommand))
	}

	// Quarantine summary
	writef(&b, "## %s\n\n", l.quarantineHeading)
	writef(&b, "- **%s:** %d\n", l.quarantineItems, doc.Quarantine.Count)
	writef(&b, "- **%s:** %s\n", l.quarantineTotalSize, formatBinaryInt64(doc.Quarantine.Bytes, locale))

	return b.String()
}

func writef(b *strings.Builder, format string, args ...any) {
	_, _ = fmt.Fprintf(b, format, args...)
}

func writeAreaTable(b *strings.Builder, l mdLabels, locale string, items []ObservationItem) {
	writef(b, "| %s | %s | %s | %s | %s | %s |\n",
		l.colPath, l.colCategory, l.colRisk, l.colStatus, l.colAllocated, l.colPrivate)
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, item := range items {
		writef(b, "| %s | %s | %s | %s | %s | %s |\n",
			escapeTableCell(item.Path),
			escapeTableCell(item.Category),
			escapeTableCell(item.Risk),
			escapeTableCell(item.Status),
			formatBinaryInt64Ptr(item.AllocatedBytes, locale),
			formatBinaryInt64Ptr(item.PrivateBytes, locale),
		)
	}
	b.WriteByte('\n')
}

func collectAttentionItems(doc Document) []ObservationItem {
	var out []ObservationItem
	appendIfAttention := func(items []ObservationItem) {
		for _, item := range items {
			if isAttentionStatus(item.Status) {
				out = append(out, item)
			}
		}
	}
	appendIfAttention(doc.Overview)
	appendIfAttention(doc.Dumps)
	if doc.Drill != nil {
		appendIfAttention(doc.Drill.Items)
	}
	return out
}

func isAttentionStatus(status string) bool {
	switch scanner.Status(status) {
	case scanner.StatusTimeout,
		scanner.StatusPermissionDenied,
		scanner.StatusPartial,
		scanner.StatusCancelled,
		scanner.StatusNotScanned:
		return true
	default:
		return false
	}
}

func stripNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return s
}

func escapeTableCell(s string) string {
	return strings.ReplaceAll(stripNewlines(s), "|", `\|`)
}

func formatBinaryInt64Ptr(p *int64, locale string) string {
	if p == nil {
		return "—"
	}
	return formatBinaryInt64(*p, locale)
}

func formatBinaryInt64(bytes int64, locale string) string {
	if bytes < 0 {
		return "—"
	}
	return formatBinaryUint64(uint64(bytes), locale)
}

func formatBinaryUint64(bytes uint64, locale string) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	value := float64(bytes)
	unitIndex := 0
	for value >= 1024 && unitIndex < len(binaryUnits)-1 {
		value /= 1024
		unitIndex++
	}
	formatted := fmt.Sprintf("%.1f", value)
	if normalizeLocale(locale) == localePT {
		formatted = strings.Replace(formatted, ".", ",", 1)
	}
	return formatted + " " + binaryUnits[unitIndex]
}

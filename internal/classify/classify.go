package classify

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/envolvosystems/heap-sweeper/internal/safepath"
)

// Category identifies a storage area classification for macOS disk diagnostics.
type Category string

const (
	VirtualDisk          Category = "virtual_disk"
	Simulators           Category = "simulators"
	AIModels             Category = "ai_models"
	DeveloperTools       Category = "developer_tools"
	CacheLocation        Category = "cache_location"
	DevelopmentArtifacts Category = "development_artifacts"
	PossibleDump         Category = "possible_dump"
	Applications         Category = "applications"
	PersonalFiles        Category = "personal_files"
	Backups              Category = "backups"
	RepositoryMetadata   Category = "repository_metadata"
	System               Category = "system"
	Unknown              Category = "unknown"
)

// Risk represents the safety sensitivity of modifying a storage area.
type Risk string

const (
	RiskHigh   Risk = "high"
	RiskMedium Risk = "medium"
	RiskLow    Risk = "low"
)

// EnvConfig holds resolved environment overrides for all external ecosystems
// (AI/LLM model stores and modern package stores) so callers resolve env once.
type EnvConfig struct {
	AI       AIEnvConfig
	Packages PackageStoreEnvConfig
}

// ResolveEnv resolves AI/LLM (including launchctl override lookup) and modern
// package store environment overrides once for a scan or stage operation.
func ResolveEnv(ctx context.Context, homeDir string, launchctlFn LaunchctlLookupFunc) EnvConfig {
	return EnvConfig{
		AI:       ResolveAIEnv(ctx, homeDir, launchctlFn),
		Packages: ResolveProcessPackageStoreEnv(homeDir),
	}
}

// ResolveProcessEnv resolves ecosystem overrides from process environment variables only.
func ResolveProcessEnv(homeDir string) EnvConfig {
	return EnvConfig{
		AI:       ResolveProcessAIEnv(homeDir),
		Packages: ResolveProcessPackageStoreEnv(homeDir),
	}
}

// Normalize expands home prefixes and drops non-absolute override paths across all ecosystems.
func (e EnvConfig) Normalize(homeDir string) EnvConfig {
	cleanHome := cleanHomePath(homeDir)
	return EnvConfig{
		AI:       e.AI.Normalize(cleanHome),
		Packages: e.Packages.Normalize(cleanHome),
	}
}

// ResolveSymlinks canonicalizes any existing symlinked override paths across all ecosystems.
func (e EnvConfig) ResolveSymlinks() EnvConfig {
	return EnvConfig{
		AI:       e.AI.ResolveSymlinks(),
		Packages: e.Packages.ResolveSymlinks(),
	}
}

// Result holds classification metadata, review priority, hint, and optional
// read-only/copy-only inspection commands for external-tool-managed areas.
type Result struct {
	Category       Category
	Risk           Risk
	ReviewPriority int
	Hint           string
	HintKey        string
	GuidedCommand  string
	GuidedCommands []string
	Guided         *GuidedMatch
	AI             *AIMatch
	PackageStore   *PackageStoreMatch
}

var personalSubdirs = []string{
	"Downloads",
	"Documents",
	"Desktop",
	"Movies",
	"Pictures",
	"Music",
}

var systemPrefixes = []string{
	"/private/var/vm",
	"/var/vm",
	"/System",
	"/proc",
	"/sys",
	"/dev",
}

// Path classifies a filesystem path by safety sensitivity and storage category precedence.
func Path(path, homeDir string) Result {
	return PathWithEnvConfig(path, homeDir, ResolveProcessEnv(homeDir))
}

// PathWithEnvConfig classifies a filesystem path in a single pass using unified ecosystem overrides.
func PathWithEnvConfig(path, homeDir string, env EnvConfig) Result {
	cleanPath := filepath.Clean(path)
	cleanHome := ""
	if homeDir != "" {
		cleanHome = filepath.Clean(homeDir)
	}

	cat := Unknown
	risk := RiskHigh
	guided := ""
	var guidedList []string
	var aiMatch AIMatch
	matchedAI := false
	var guidedMatch GuidedMatch
	matchedGuided := false
	var pkgMatch PackageStoreMatch
	matchedPkg := false

	switch {
	case hasSegment(cleanPath, ".git"):
		cat = RepositoryMetadata
	case func() bool {
		guidedMatch, matchedGuided = MatchContainerOrXcodePath(cleanPath, cleanHome)
		return matchedGuided && guidedMatch.Runtime != RuntimeXcodeDerivedData
	}():
		cat = guidedMatch.Category
		risk = RiskHigh
		guided = guidedMatch.GuidedCommand
		guidedList = append([]string(nil), guidedMatch.GuidedCommands...)
	case strings.HasSuffix(cleanPath, ".qcow2"):
		cat = VirtualDisk
	case matchesAnyPrefixDir(cleanPath, systemPrefixes):
		cat = System
	case func() bool {
		aiMatch, matchedAI = MatchAIPathWithEnv(cleanPath, cleanHome, env.AI)
		return matchedAI
	}():
		cat = AIModels
		risk = RiskHigh
		guided = aiMatch.GuidedCommand
		guidedList = append([]string(nil), aiMatch.GuidedCommands...)
	case matchedGuided && guidedMatch.Runtime == RuntimeXcodeDerivedData:
		cat = guidedMatch.Category
		risk = RiskHigh
		guided = guidedMatch.GuidedCommand
		guidedList = append([]string(nil), guidedMatch.GuidedCommands...)
	case func() bool {
		pkgMatch, matchedPkg = MatchPackageStorePathWithEnv(cleanPath, cleanHome, env.Packages)
		return matchedPkg
	}():
		cat = pkgMatch.Category
		risk = pkgMatch.Risk
		guided = pkgMatch.GuidedCommand
		guidedList = append([]string(nil), pkgMatch.GuidedCommands...)
	case hasSegment(cleanPath, "Library/Developer"):
		cat = DeveloperTools
	case hasAnySegment(cleanPath, ".npm", ".cache", ".pub-cache", "Library/Caches"):
		cat = CacheLocation
		risk = RiskMedium
	case hasAnySegment(cleanPath, ".gradle", ".yarn", ".nvm", ".dartServer", "node_modules") ||
		strings.HasSuffix(cleanPath, "/target") ||
		strings.HasSuffix(cleanPath, "/build"):
		cat = DevelopmentArtifacts
		risk = RiskMedium
	case hasAnySuffix(cleanPath, ".hprof", ".heapsnapshot", ".dmp", ".core"):
		cat = PossibleDump
		risk = RiskMedium
	case strings.Contains(cleanPath, "/Backups") ||
		strings.Contains(cleanPath, "/backups") ||
		strings.HasSuffix(cleanPath, ".backupbundle") ||
		strings.HasSuffix(cleanPath, ".sparsebundle"):
		cat = Backups
	case strings.HasSuffix(cleanPath, ".app") || hasPrefixDir(cleanPath, "/Applications"):
		cat = Applications
		guided = "open /Applications"
	case matchesPersonalDir(cleanPath, cleanHome):
		cat = PersonalFiles
	}

	if len(guidedList) == 0 && guided != "" {
		guidedList = []string{guided}
	}

	hint, hintKey := hintFor(cleanPath, cat)
	var guidedPtr *GuidedMatch
	var aiPtr *AIMatch
	var pkgPtr *PackageStoreMatch
	if matchedGuided && (!matchedAI || guidedMatch.Runtime != RuntimeXcodeDerivedData) {
		gm := guidedMatch
		guidedPtr = &gm
		if gm.HintKey != "" {
			hint = gm.Hint
			hintKey = gm.HintKey
		}
	} else if matchedAI {
		am := aiMatch
		aiPtr = &am
		if am.HintKey != "" {
			hint = am.Hint
			hintKey = am.HintKey
		}
	} else if matchedPkg {
		pm := pkgMatch
		pkgPtr = &pm
		if pm.HintKey != "" {
			hint = pm.Hint
			hintKey = pm.HintKey
		}
	}
	return Result{
		Category:       cat,
		Risk:           risk,
		ReviewPriority: reviewPriority(cat),
		Hint:           hint,
		HintKey:        hintKey,
		GuidedCommand:  guided,
		GuidedCommands: guidedList,
		Guided:         guidedPtr,
		AI:             aiPtr,
		PackageStore:   pkgPtr,
	}
}

func reviewPriority(cat Category) int {
	switch cat {
	case CacheLocation, DevelopmentArtifacts, DeveloperTools, Simulators, AIModels, PossibleDump, VirtualDisk, Applications:
		return 0
	case PersonalFiles:
		return 1
	default:
		return 2
	}
}

var pathHints = []struct {
	marker string
	hint   string
	key    string
}{
	{"/.gradle/wrapper/dists", "Review downloaded Gradle versions", "hint.gradle_wrapper"},
	{"/.gradle/caches", "Inspect build and dependency caches", "hint.gradle_caches"},
	{"/.npm/_npx", "Review npx package installs", "hint.npm_npx"},
	{"/.npm/_cacache", "Inspect npm package cache", "hint.npm_cacache"},
	{"/.yarn", "Inspect Yarn packages and versions", "hint.yarn"},
	{"/.nvm", "Review installed Node versions", "hint.nvm"},
	{"/.pub-cache", "Inspect Dart packages", "hint.pub_cache"},
	{"/.dartServer", "Inspect Dart analysis data", "hint.dart_server"},
	{"/.local", "Inspect local tools and environments", "hint.local_tools"},
}

func hintFor(cleanPath string, cat Category) (string, string) {
	for _, entry := range pathHints {
		if strings.Contains(cleanPath, entry.marker) {
			return entry.hint, entry.key
		}
	}

	switch cat {
	case VirtualDisk:
		return "Review images/cache in Docker", "hint.virtual_disk"
	case Simulators:
		return "Review devices/runtimes in Xcode", "hint.simulators"
	case AIModels:
		return "Inspect local AI/LLM models with copy-only guided commands", "hint.ai_pytorch"
	case CacheLocation, DevelopmentArtifacts:
		return "Inspect cached packages and builds", "hint.cache_artifacts"
	case DeveloperTools:
		return "Review SDKs and build artifacts", "hint.developer_tools"
	case Applications:
		return "Review apps you no longer use", "hint.applications"
	case PersonalFiles:
		return "Review before archiving off-volume", "hint.personal_files"
	case PossibleDump:
		return "Check whether debugging still needs it", "hint.possible_dump"
	case Backups:
		return "Review retention in the backup app", "hint.backups"
	case RepositoryMetadata, System:
		return "Keep; not a cleanup candidate", "hint.keep_protected"
	default:
		return "Open this area to identify its contents", "hint.open_area"
	}
}

var filenamePatterns = []struct {
	prefix string
	app    string
}{
	{"java_error_in_phpstorm", "PhpStorm"},
	{"java_error_in_webstorm", "WebStorm"},
	{"java_error_in_idea", "IntelliJ IDEA"},
	{"java_error_in_intellij", "IntelliJ IDEA"},
	{"java_error_in_pycharm", "PyCharm"},
	{"java_error_in_rider", "Rider"},
	{"java_error_in_goland", "GoLand"},
	{"java_error_in_datagrip", "DataGrip"},
	{"java_error_in_rubymine", "RubyMine"},
	{"java_error_in_clion", "CLion"},
	{"java_error_in_studio", "Android Studio"},
	{"java_error_in_dataspell", "DataSpell"},
	{"java_error_in_aqua", "Aqua"},
	{"java_error_in_fleet", "Fleet"},
	{"heapdump_", "Eclipse"},
}

var pathAppPatterns = []struct {
	marker string
	app    string
}{
	{"/Library/Logs/JetBrains/", "JetBrains"},
	{"/Library/Application Support/JetBrains/", "JetBrains"},
	{"/.config/JetBrains/", "JetBrains"},
	{"/.cache/JetBrains/", "JetBrains"},
	{"/.gradle/", "Gradle daemon"},
	{"/.m2/", "Maven"},
	{"/var/log/jenkins/", "Jenkins"},
	{"/jenkins/", "Jenkins"},
	{"/.android/", "Android tools"},
	{"/elasticsearch/", "Elasticsearch"},
	{"/tomcat/", "Tomcat"},
	{"/kafka/", "Kafka"},
	{"/cassandra/", "Cassandra"},
}

// DetectHprofApp infers the application that created a .hprof file using
// filename patterns first, then parent-path heuristics.
func DetectHprofApp(path string, enabled bool) string {
	if !enabled {
		return "—"
	}

	name := filepath.Base(path)
	for _, pat := range filenamePatterns {
		if strings.HasPrefix(name, pat.prefix) {
			return pat.app
		}
	}
	if strings.HasPrefix(name, "java_pid") && strings.HasSuffix(name, ".hprof") {
		return "JVM (jmap)"
	}
	if strings.HasPrefix(name, "hs_err_pid") {
		return "JVM crash"
	}

	slashPath := filepath.ToSlash(path)
	for _, pat := range pathAppPatterns {
		if strings.Contains(slashPath, pat.marker) {
			return pat.app
		}
	}

	return "Unknown"
}

func hasSegment(cleanPath, seg string) bool {
	return strings.HasSuffix(cleanPath, "/"+seg) || strings.Contains(cleanPath, "/"+seg+"/")
}

func hasAnySegment(cleanPath string, segs ...string) bool {
	for _, seg := range segs {
		if hasSegment(cleanPath, seg) {
			return true
		}
	}
	return false
}

func hasAnySuffix(s string, suffixes ...string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(s, suffix) {
			return true
		}
	}
	return false
}

func hasPrefixDir(cleanPath, dir string) bool {
	return safepath.HasPrefixDir(cleanPath, dir)
}

func matchesAnyPrefixDir(cleanPath string, dirs []string) bool {
	for _, dir := range dirs {
		if hasPrefixDir(cleanPath, dir) {
			return true
		}
	}
	return false
}

func matchesPersonalDir(cleanPath, cleanHome string) bool {
	if cleanHome == "" {
		return false
	}
	for _, sub := range personalSubdirs {
		if hasPrefixDir(cleanPath, filepath.Join(cleanHome, sub)) {
			return true
		}
	}
	return false
}

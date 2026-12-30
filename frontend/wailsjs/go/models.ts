export namespace config {

	export class PresetToggles {
	    docker: boolean;
	    simulators: boolean;
	    aiModels: boolean;
	    packageStores: boolean;
	    agentWorktrees: boolean;
	    applications: boolean;
	    buildCaches: boolean;
	    userCaches: boolean;
	    personalFolders: boolean;
	    hprofDumps: boolean;

	    static createFrom(source: any = {}) {
	        return new PresetToggles(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.docker = source["docker"];
	        this.simulators = source["simulators"];
	        this.aiModels = source["aiModels"];
	        this.packageStores = source["packageStores"];
	        this.agentWorktrees = source["agentWorktrees"];
	        this.applications = source["applications"];
	        this.buildCaches = source["buildCaches"];
	        this.userCaches = source["userCaches"];
	        this.personalFolders = source["personalFolders"];
	        this.hprofDumps = source["hprofDumps"];
	    }
	}
	export class Settings {
	    language: string;
	    presets: PresetToggles;
	    customRoots: string[];
	    dumpScanFolders: string[];
	    excludedPatterns: string[];
	    budgetSeconds: number;
	    areaTimeoutSeconds: number;
	    overviewDepth: number;
	    maxChildren: number;
	    minDisplayMiB: number;
	    largeFileMiB: number;
	    includeLargeFilesByDefault: boolean;
	    dumpMinSizeMB: number;
	    dumpMinAgeDays: number;
	    appDetection: boolean;

	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.presets = this.convertValues(source["presets"], PresetToggles);
	        this.customRoots = source["customRoots"];
	        this.dumpScanFolders = source["dumpScanFolders"];
	        this.excludedPatterns = source["excludedPatterns"];
	        this.budgetSeconds = source["budgetSeconds"];
	        this.areaTimeoutSeconds = source["areaTimeoutSeconds"];
	        this.overviewDepth = source["overviewDepth"];
	        this.maxChildren = source["maxChildren"];
	        this.minDisplayMiB = source["minDisplayMiB"];
	        this.largeFileMiB = source["largeFileMiB"];
	        this.includeLargeFilesByDefault = source["includeLargeFilesByDefault"];
	        this.dumpMinSizeMB = source["dumpMinSizeMB"];
	        this.dumpMinAgeDays = source["dumpMinAgeDays"];
	        this.appDetection = source["appDetection"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace quarantine {

	export class Entry {
	    id: string;
	    batchId: string;
	    originalPath: string;
	    quarantinedPath: string;
	    kind: string;
	    category: string;
	    allocatedBytes: number;
	    stagedAt: string;
	    status: string;

	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.batchId = source["batchId"];
	        this.originalPath = source["originalPath"];
	        this.quarantinedPath = source["quarantinedPath"];
	        this.kind = source["kind"];
	        this.category = source["category"];
	        this.allocatedBytes = source["allocatedBytes"];
	        this.stagedAt = source["stagedAt"];
	        this.status = source["status"];
	    }
	}

}

export namespace report {

	export class DiffItem {
	    path: string;
	    kind: string;
	    category: string;
	    source: string;
	    status: string;
	    beforeBytes?: number;
	    afterBytes?: number;
	    deltaBytes: number;
	    beforeStatus?: string;
	    afterStatus?: string;

	    static createFrom(source: any = {}) {
	        return new DiffItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.category = source["category"];
	        this.source = source["source"];
	        this.status = source["status"];
	        this.beforeBytes = source["beforeBytes"];
	        this.afterBytes = source["afterBytes"];
	        this.deltaBytes = source["deltaBytes"];
	        this.beforeStatus = source["beforeStatus"];
	        this.afterStatus = source["afterStatus"];
	    }
	}
	export class ExportRequest {
	    format: string;
	    locale: string;
	    volume: scanner.VolumeInfo;
	    overview: scanner.Observation[];
	    dumps: scanner.Observation[];
	    drillPath?: string;
	    drillItems?: scanner.Observation[];
	    snapshots: snapshots.Report;
	    quarantineCount: number;
	    quarantineBytes: number;
	    generatedAtUnix?: number;

	    static createFrom(source: any = {}) {
	        return new ExportRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.format = source["format"];
	        this.locale = source["locale"];
	        this.volume = this.convertValues(source["volume"], scanner.VolumeInfo);
	        this.overview = this.convertValues(source["overview"], scanner.Observation);
	        this.dumps = this.convertValues(source["dumps"], scanner.Observation);
	        this.drillPath = source["drillPath"];
	        this.drillItems = this.convertValues(source["drillItems"], scanner.Observation);
	        this.snapshots = this.convertValues(source["snapshots"], snapshots.Report);
	        this.quarantineCount = source["quarantineCount"];
	        this.quarantineBytes = source["quarantineBytes"];
	        this.generatedAtUnix = source["generatedAtUnix"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ExportResult {
	    saved: boolean;
	    cancelled: boolean;
	    path?: string;
	    displayPath?: string;
	    format: string;
	    bytesWritten: number;

	    static createFrom(source: any = {}) {
	        return new ExportResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.saved = source["saved"];
	        this.cancelled = source["cancelled"];
	        this.path = source["path"];
	        this.displayPath = source["displayPath"];
	        this.format = source["format"];
	        this.bytesWritten = source["bytesWritten"];
	    }
	}
	export class HistoryEntry {
	    id: string;
	    generatedAt: string;
	    volumePath: string;
	    volumeTotalBytes: number;
	    volumeUsedBytes: number;
	    volumeAvailableBytes: number;
	    overviewCount: number;
	    dumpsCount: number;
	    totalMeasuredBytes: number;
	    quarantineCount: number;
	    quarantineBytes: number;

	    static createFrom(source: any = {}) {
	        return new HistoryEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.generatedAt = source["generatedAt"];
	        this.volumePath = source["volumePath"];
	        this.volumeTotalBytes = source["volumeTotalBytes"];
	        this.volumeUsedBytes = source["volumeUsedBytes"];
	        this.volumeAvailableBytes = source["volumeAvailableBytes"];
	        this.overviewCount = source["overviewCount"];
	        this.dumpsCount = source["dumpsCount"];
	        this.totalMeasuredBytes = source["totalMeasuredBytes"];
	        this.quarantineCount = source["quarantineCount"];
	        this.quarantineBytes = source["quarantineBytes"];
	    }
	}
	export class ScanDiff {
	    before: HistoryEntry;
	    after: HistoryEntry;
	    volumeAvailableDelta: number;
	    volumeUsedDelta: number;
	    measuredDelta: number;
	    quarantineBytesDelta: number;
	    quarantineCountDelta: number;
	    grewCount: number;
	    shrankCount: number;
	    addedCount: number;
	    removedCount: number;
	    unchangedCount: number;
	    unmeasuredCount: number;
	    items: DiffItem[];

	    static createFrom(source: any = {}) {
	        return new ScanDiff(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.before = this.convertValues(source["before"], HistoryEntry);
	        this.after = this.convertValues(source["after"], HistoryEntry);
	        this.volumeAvailableDelta = source["volumeAvailableDelta"];
	        this.volumeUsedDelta = source["volumeUsedDelta"];
	        this.measuredDelta = source["measuredDelta"];
	        this.quarantineBytesDelta = source["quarantineBytesDelta"];
	        this.quarantineCountDelta = source["quarantineCountDelta"];
	        this.grewCount = source["grewCount"];
	        this.shrankCount = source["shrankCount"];
	        this.addedCount = source["addedCount"];
	        this.removedCount = source["removedCount"];
	        this.unchangedCount = source["unchangedCount"];
	        this.unmeasuredCount = source["unmeasuredCount"];
	        this.items = this.convertValues(source["items"], DiffItem);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace scanner {

	export class Observation {
	    id: string;
	    path: string;
	    displayPath: string;
	    kind: string;
	    status: string;
	    category: string;
	    risk: string;
	    reviewPriority: number;
	    actionMode: string;
	    eligible: boolean;
	    criticalProtected?: boolean;
	    isVirtualDisk?: boolean;
	    noticeKey?: string;
	    noticeSeverity?: string;
	    hint: string;
	    hintKey?: string;
	    guidedCommand: string;
	    guidedCommands?: string[];
	    detail: string;
	    allocatedBytes?: number;
	    logicalBytes?: number;
	    privateBytes?: number;
	    hardLinks: number;
	    app: string;
	    modTimeUnix: number;
	    canDrill: boolean;
	    source?: string;

	    static createFrom(source: any = {}) {
	        return new Observation(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.path = source["path"];
	        this.displayPath = source["displayPath"];
	        this.kind = source["kind"];
	        this.status = source["status"];
	        this.category = source["category"];
	        this.risk = source["risk"];
	        this.reviewPriority = source["reviewPriority"];
	        this.actionMode = source["actionMode"];
	        this.eligible = source["eligible"];
	        this.criticalProtected = source["criticalProtected"];
	        this.isVirtualDisk = source["isVirtualDisk"];
	        this.noticeKey = source["noticeKey"];
	        this.noticeSeverity = source["noticeSeverity"];
	        this.hint = source["hint"];
	        this.hintKey = source["hintKey"];
	        this.guidedCommand = source["guidedCommand"];
	        this.guidedCommands = source["guidedCommands"];
	        this.detail = source["detail"];
	        this.allocatedBytes = source["allocatedBytes"];
	        this.logicalBytes = source["logicalBytes"];
	        this.privateBytes = source["privateBytes"];
	        this.hardLinks = source["hardLinks"];
	        this.app = source["app"];
	        this.modTimeUnix = source["modTimeUnix"];
	        this.canDrill = source["canDrill"];
	        this.source = source["source"];
	    }
	}
	export class VolumeInfo {
	    path: string;
	    totalBytes: number;
	    usedBytes: number;
	    availableBytes: number;

	    static createFrom(source: any = {}) {
	        return new VolumeInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.totalBytes = source["totalBytes"];
	        this.usedBytes = source["usedBytes"];
	        this.availableBytes = source["availableBytes"];
	    }
	}

}

export namespace snapshots {

	export class LocalSnapshot {
	    name: string;
	    volume: string;
	    dateToken?: string;
	    createdAtUnix?: number;
	    kind: string;
	    guidedDeleteCommand?: string;

	    static createFrom(source: any = {}) {
	        return new LocalSnapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.volume = source["volume"];
	        this.dateToken = source["dateToken"];
	        this.createdAtUnix = source["createdAtUnix"];
	        this.kind = source["kind"];
	        this.guidedDeleteCommand = source["guidedDeleteCommand"];
	    }
	}
	export class Report {
	    available: boolean;
	    unavailableReason?: string;
	    detail?: string;
	    snapshots: LocalSnapshot[];
	    guidedThinCommand: string;
	    checkedAtUnix: number;

	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.unavailableReason = source["unavailableReason"];
	        this.detail = source["detail"];
	        this.snapshots = this.convertValues(source["snapshots"], LocalSnapshot);
	        this.guidedThinCommand = source["guidedThinCommand"];
	        this.checkedAtUnix = source["checkedAtUnix"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}


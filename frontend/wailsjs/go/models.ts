export namespace config {
	
	export class PresetToggles {
	    docker: boolean;
	    simulators: boolean;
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

export namespace scanner {
	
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


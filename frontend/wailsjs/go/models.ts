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


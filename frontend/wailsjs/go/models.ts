export namespace main {
	
	export class CacheStats {
	    bytesUsed: number;
	    files: number;
	    uploadsQueued: number;
	    uploadsInProgress: number;
	    erroredFiles: number;
	    outOfSpace: boolean;
	    path: string;
	    pathMeta: string;
	
	    static createFrom(source: any = {}) {
	        return new CacheStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bytesUsed = source["bytesUsed"];
	        this.files = source["files"];
	        this.uploadsQueued = source["uploadsQueued"];
	        this.uploadsInProgress = source["uploadsInProgress"];
	        this.erroredFiles = source["erroredFiles"];
	        this.outOfSpace = source["outOfSpace"];
	        this.path = source["path"];
	        this.pathMeta = source["pathMeta"];
	    }
	}
	export class MountStatus {
	    mountPoint: string;
	    cacheGB: number;
	    autoMount: boolean;
	    mounted: boolean;
	    cache?: CacheStats;
	
	    static createFrom(source: any = {}) {
	        return new MountStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mountPoint = source["mountPoint"];
	        this.cacheGB = source["cacheGB"];
	        this.autoMount = source["autoMount"];
	        this.mounted = source["mounted"];
	        this.cache = this.convertValues(source["cache"], CacheStats);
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
	export class Quota {
	    total?: number;
	    used?: number;
	    free?: number;
	    trashed?: number;
	
	    static createFrom(source: any = {}) {
	        return new Quota(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.used = source["used"];
	        this.free = source["free"];
	        this.trashed = source["trashed"];
	    }
	}
	export class Provider {
	    label: string;
	    color: string;
	    limits: string[];
	
	    static createFrom(source: any = {}) {
	        return new Provider(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.color = source["color"];
	        this.limits = source["limits"];
	    }
	}
	export class Cloud {
	    name: string;
	    type: string;
	    provider: Provider;
	    quota?: Quota;
	    error: string;
	    helpUrl: string;
	    mount: MountStatus;
	    needsReconnect: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Cloud(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.provider = this.convertValues(source["provider"], Provider);
	        this.quota = this.convertValues(source["quota"], Quota);
	        this.error = source["error"];
	        this.helpUrl = source["helpUrl"];
	        this.mount = this.convertValues(source["mount"], MountStatus);
	        this.needsReconnect = source["needsReconnect"];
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
	
	
	
	export class WizardProvider {
	    type: string;
	    label: string;
	    color: string;
	    needsClientId: boolean;
	    hasDefaultClient: boolean;
	    note: string;
	    guideUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new WizardProvider(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.label = source["label"];
	        this.color = source["color"];
	        this.needsClientId = source["needsClientId"];
	        this.hasDefaultClient = source["hasDefaultClient"];
	        this.note = source["note"];
	        this.guideUrl = source["guideUrl"];
	    }
	}

}


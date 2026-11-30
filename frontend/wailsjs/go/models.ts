export namespace main {
	
	export class LoadStats {
	    ms: number;
	    memMB: number;
	
	    static createFrom(source: any = {}) {
	        return new LoadStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ms = source["ms"];
	        this.memMB = source["memMB"];
	    }
	}
	export class ModelEvent {
	    id: string;
	    state: string;
	    expiresAt?: number;
	    reason?: string;
	    load?: LoadStats;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ModelEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.state = source["state"];
	        this.expiresAt = source["expiresAt"];
	        this.reason = source["reason"];
	        this.load = this.convertValues(source["load"], LoadStats);
	        this.error = source["error"];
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
	export class ModelInfo {
	    id: string;
	    name: string;
	    label: string;
	    method: string;
	
	    static createFrom(source: any = {}) {
	        return new ModelInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.label = source["label"];
	        this.method = source["method"];
	    }
	}
	export class RunOptions {
	    models: string[];
	    language: string;
	
	    static createFrom(source: any = {}) {
	        return new RunOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.models = source["models"];
	        this.language = source["language"];
	    }
	}
	export class StartResult {
	    run: number;
	    models: string[];
	
	    static createFrom(source: any = {}) {
	        return new StartResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.run = source["run"];
	        this.models = source["models"];
	    }
	}
	export class StopResult {
	    run: number;
	    audioSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new StopResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.run = source["run"];
	        this.audioSeconds = source["audioSeconds"];
	    }
	}

}


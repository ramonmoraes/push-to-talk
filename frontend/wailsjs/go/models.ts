export namespace main {
	
	export class WebhookMessage {
	    ID: string;
	    Text: string;
	    Language: string;
	    Model: string;
	    AudioSeconds: number;
	    RecordedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new WebhookMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.Text = source["Text"];
	        this.Language = source["Language"];
	        this.Model = source["Model"];
	        this.AudioSeconds = source["AudioSeconds"];
	        this.RecordedAt = source["RecordedAt"];
	    }
	}
	export class Delivery {
	    id: number;
	    deliveryId: string;
	    run: number;
	    message: WebhookMessage;
	    state: string;
	    attempts: number;
	    lastError: string;
	    lastStatus: number;
	    nextAttemptMs: number;
	    createdMs: number;
	    sentMs: number;
	
	    static createFrom(source: any = {}) {
	        return new Delivery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.deliveryId = source["deliveryId"];
	        this.run = source["run"];
	        this.message = this.convertValues(source["message"], WebhookMessage);
	        this.state = source["state"];
	        this.attempts = source["attempts"];
	        this.lastError = source["lastError"];
	        this.lastStatus = source["lastStatus"];
	        this.nextAttemptMs = source["nextAttemptMs"];
	        this.createdMs = source["createdMs"];
	        this.sentMs = source["sentMs"];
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
	export class OutboxCounts {
	    retrying: number;
	    held: number;
	    sent: number;
	
	    static createFrom(source: any = {}) {
	        return new OutboxCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.retrying = source["retrying"];
	        this.held = source["held"];
	        this.sent = source["sent"];
	    }
	}
	export class OutboxView {
	    waiting: Delivery[];
	    counts: OutboxCounts;
	
	    static createFrom(source: any = {}) {
	        return new OutboxView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.waiting = this.convertValues(source["waiting"], Delivery);
	        this.counts = this.convertValues(source["counts"], OutboxCounts);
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
	export class WebhookHeader {
	    name: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new WebhookHeader(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	    }
	}
	export class WebhookConfig {
	    url: string;
	    method: string;
	    headers: WebhookHeader[];
	    body: string;
	    timeoutSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new WebhookConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.method = source["method"];
	        this.headers = this.convertValues(source["headers"], WebhookHeader);
	        this.body = source["body"];
	        this.timeoutSeconds = source["timeoutSeconds"];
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
	
	
	export class WebhookResult {
	    status: number;
	    statusText: string;
	    response: string;
	    ms: number;
	
	    static createFrom(source: any = {}) {
	        return new WebhookResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.statusText = source["statusText"];
	        this.response = source["response"];
	        this.ms = source["ms"];
	    }
	}
	export class WebhookSettingsView {
	    config: WebhookConfig;
	    hotkey: string;
	    methods: string[];
	
	    static createFrom(source: any = {}) {
	        return new WebhookSettingsView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config = this.convertValues(source["config"], WebhookConfig);
	        this.hotkey = source["hotkey"];
	        this.methods = source["methods"];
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


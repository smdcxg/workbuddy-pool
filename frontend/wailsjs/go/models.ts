export namespace core {
	
	export class CaptureStatus {
	    running: boolean;
	    port: number;
	    caInstalled: boolean;
	    caPath: string;
	    captured: number;
	    capturedWorkBuddy: number;
	    capturedQoder: number;
	    capturedTrae: number;
	    lastUser: string;
	    lastQoder: string;
	    lastTrae: string;
	    lastError: string;
	
	    static createFrom(source: any = {}) {
	        return new CaptureStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.port = source["port"];
	        this.caInstalled = source["caInstalled"];
	        this.caPath = source["caPath"];
	        this.captured = source["captured"];
	        this.capturedWorkBuddy = source["capturedWorkBuddy"];
	        this.capturedQoder = source["capturedQoder"];
	        this.capturedTrae = source["capturedTrae"];
	        this.lastUser = source["lastUser"];
	        this.lastQoder = source["lastQoder"];
	        this.lastTrae = source["lastTrae"];
	        this.lastError = source["lastError"];
	    }
	}
	export class DesktopInfo {
	    path: string;
	    running: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DesktopInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.running = source["running"];
	    }
	}
	export class LogEntry {
	    at: string;
	    level: string;
	    msg: string;
	
	    static createFrom(source: any = {}) {
	        return new LogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.level = source["level"];
	        this.msg = source["msg"];
	    }
	}

}

export namespace hub {
	
	export class ChatRecord {
	    id?: number;
	    at: string;
	    model: string;
	    native?: string;
	    platform?: string;
	    account?: string;
	    status: number;
	    durationMs: number;
	    promptTokens?: number;
	    completionTokens?: number;
	    totalTokens?: number;
	    estimated?: boolean;
	    stream?: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ChatRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.at = source["at"];
	        this.model = source["model"];
	        this.native = source["native"];
	        this.platform = source["platform"];
	        this.account = source["account"];
	        this.status = source["status"];
	        this.durationMs = source["durationMs"];
	        this.promptTokens = source["promptTokens"];
	        this.completionTokens = source["completionTokens"];
	        this.totalTokens = source["totalTokens"];
	        this.estimated = source["estimated"];
	        this.stream = source["stream"];
	        this.error = source["error"];
	    }
	}
	export class ModelAlias {
	    id: string;
	    name?: string;
	    workbuddy?: string;
	    qoder?: string;
	    trae?: string;
	    platform?: string;
	
	    static createFrom(source: any = {}) {
	        return new ModelAlias(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.workbuddy = source["workbuddy"];
	        this.qoder = source["qoder"];
	        this.trae = source["trae"];
	        this.platform = source["platform"];
	    }
	}
	export class ModelOption {
	    value: string;
	    label: string;
	
	    static createFrom(source: any = {}) {
	        return new ModelOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.value = source["value"];
	        this.label = source["label"];
	    }
	}
	export class ModelView {
	    id: string;
	    object: string;
	    created: number;
	    owned_by: string;
	    name?: string;
	    platforms?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ModelView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.object = source["object"];
	        this.created = source["created"];
	        this.owned_by = source["owned_by"];
	        this.name = source["name"];
	        this.platforms = source["platforms"];
	    }
	}
	export class RequestDetail {
	    id?: number;
	    at: string;
	    model: string;
	    native?: string;
	    platform?: string;
	    account?: string;
	    status: number;
	    durationMs: number;
	    promptTokens?: number;
	    completionTokens?: number;
	    totalTokens?: number;
	    estimated?: boolean;
	    stream?: boolean;
	    error?: string;
	    reqText?: string;
	    reqSize?: number;
	    reqTrunc?: boolean;
	    respText?: string;
	    respSize?: number;
	    respTrunc?: boolean;
	    respKind?: string;
	
	    static createFrom(source: any = {}) {
	        return new RequestDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.at = source["at"];
	        this.model = source["model"];
	        this.native = source["native"];
	        this.platform = source["platform"];
	        this.account = source["account"];
	        this.status = source["status"];
	        this.durationMs = source["durationMs"];
	        this.promptTokens = source["promptTokens"];
	        this.completionTokens = source["completionTokens"];
	        this.totalTokens = source["totalTokens"];
	        this.estimated = source["estimated"];
	        this.stream = source["stream"];
	        this.error = source["error"];
	        this.reqText = source["reqText"];
	        this.reqSize = source["reqSize"];
	        this.reqTrunc = source["reqTrunc"];
	        this.respText = source["respText"];
	        this.respSize = source["respSize"];
	        this.respTrunc = source["respTrunc"];
	        this.respKind = source["respKind"];
	    }
	}
	export class UsageRow {
	    platform: string;
	    model: string;
	    requests: number;
	    promptTokens: number;
	    completionTokens: number;
	    totalTokens: number;
	    estimated?: boolean;
	    cost: number;
	
	    static createFrom(source: any = {}) {
	        return new UsageRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.platform = source["platform"];
	        this.model = source["model"];
	        this.requests = source["requests"];
	        this.promptTokens = source["promptTokens"];
	        this.completionTokens = source["completionTokens"];
	        this.totalTokens = source["totalTokens"];
	        this.estimated = source["estimated"];
	        this.cost = source["cost"];
	    }
	}
	export class UsageDay {
	    date: string;
	    requests: number;
	    promptTokens: number;
	    completionTokens: number;
	    totalTokens: number;
	    estimated?: boolean;
	    cost: number;
	    rows: UsageRow[];
	
	    static createFrom(source: any = {}) {
	        return new UsageDay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.requests = source["requests"];
	        this.promptTokens = source["promptTokens"];
	        this.completionTokens = source["completionTokens"];
	        this.totalTokens = source["totalTokens"];
	        this.estimated = source["estimated"];
	        this.cost = source["cost"];
	        this.rows = this.convertValues(source["rows"], UsageRow);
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

export namespace qoder {
	
	export class Account {
	    id: string;
	    email: string;
	    name?: string;
	    region?: string;
	    uid?: string;
	    machine_code?: string;
	    machine_id?: string;
	    machine_token?: string;
	    machine_type?: string;
	    user_info_json?: string;
	    user_type?: string;
	    personal_access_token?: string;
	    job_token?: string;
	    refresh_token?: string;
	    token_expire_at?: number;
	    proxy?: string;
	    added_at?: string;
	    disabled: boolean;
	    source?: string;
	
	    static createFrom(source: any = {}) {
	        return new Account(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.email = source["email"];
	        this.name = source["name"];
	        this.region = source["region"];
	        this.uid = source["uid"];
	        this.machine_code = source["machine_code"];
	        this.machine_id = source["machine_id"];
	        this.machine_token = source["machine_token"];
	        this.machine_type = source["machine_type"];
	        this.user_info_json = source["user_info_json"];
	        this.user_type = source["user_type"];
	        this.personal_access_token = source["personal_access_token"];
	        this.job_token = source["job_token"];
	        this.refresh_token = source["refresh_token"];
	        this.token_expire_at = source["token_expire_at"];
	        this.proxy = source["proxy"];
	        this.added_at = source["added_at"];
	        this.disabled = source["disabled"];
	        this.source = source["source"];
	    }
	}
	export class DeviceLoginStatus {
	    status: string;
	    message: string;
	    email?: string;
	
	    static createFrom(source: any = {}) {
	        return new DeviceLoginStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.message = source["message"];
	        this.email = source["email"];
	    }
	}

}

export namespace trae {
	
	export class Account {
	    id: string;
	    email?: string;
	    name?: string;
	    uid?: string;
	    region?: string;
	    token?: string;
	    refresh_token?: string;
	    token_expire_at?: number;
	    refresh_expire_at?: number;
	    device_id?: string;
	    machine_id?: string;
	    sqm_id?: string;
	    dev_device_id?: string;
	    ide_version?: string;
	    ide_version_code?: string;
	    user_info_json?: string;
	    proxy?: string;
	    added_at?: string;
	    disabled: boolean;
	    source?: string;
	
	    static createFrom(source: any = {}) {
	        return new Account(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.email = source["email"];
	        this.name = source["name"];
	        this.uid = source["uid"];
	        this.region = source["region"];
	        this.token = source["token"];
	        this.refresh_token = source["refresh_token"];
	        this.token_expire_at = source["token_expire_at"];
	        this.refresh_expire_at = source["refresh_expire_at"];
	        this.device_id = source["device_id"];
	        this.machine_id = source["machine_id"];
	        this.sqm_id = source["sqm_id"];
	        this.dev_device_id = source["dev_device_id"];
	        this.ide_version = source["ide_version"];
	        this.ide_version_code = source["ide_version_code"];
	        this.user_info_json = source["user_info_json"];
	        this.proxy = source["proxy"];
	        this.added_at = source["added_at"];
	        this.disabled = source["disabled"];
	        this.source = source["source"];
	    }
	}

}

export namespace wb {
	
	export class Account {
	    id: string;
	    platform?: string;
	    nickname?: string;
	    userId: string;
	    domain?: string;
	    product?: string;
	    userAgent?: string;
	    authorization: string;
	    refreshToken?: string;
	    deviceToken?: string;
	    proxy?: string;
	    enabled: boolean;
	    source?: string;
	    addedAt?: string;
	    tokenRefreshedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new Account(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.platform = source["platform"];
	        this.nickname = source["nickname"];
	        this.userId = source["userId"];
	        this.domain = source["domain"];
	        this.product = source["product"];
	        this.userAgent = source["userAgent"];
	        this.authorization = source["authorization"];
	        this.refreshToken = source["refreshToken"];
	        this.deviceToken = source["deviceToken"];
	        this.proxy = source["proxy"];
	        this.enabled = source["enabled"];
	        this.source = source["source"];
	        this.addedAt = source["addedAt"];
	        this.tokenRefreshedAt = source["tokenRefreshedAt"];
	    }
	}
	export class AccountCheckin {
	    id: string;
	    userId: string;
	    nickname: string;
	    active: boolean;
	    todayCheckedIn: boolean;
	    streakDays: number;
	    dailyCredit: number;
	    todayCredit: number;
	    totalCredits: number;
	    at?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountCheckin(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.userId = source["userId"];
	        this.nickname = source["nickname"];
	        this.active = source["active"];
	        this.todayCheckedIn = source["todayCheckedIn"];
	        this.streakDays = source["streakDays"];
	        this.dailyCredit = source["dailyCredit"];
	        this.todayCredit = source["todayCredit"];
	        this.totalCredits = source["totalCredits"];
	        this.at = source["at"];
	        this.error = source["error"];
	    }
	}
	export class AccountCredit {
	    id: string;
	    userId: string;
	    nickname: string;
	    credits: number;
	    base: number;
	    bonus: number;
	    addon: number;
	    benefit: number;
	    total: number;
	    isPaid: boolean;
	    plan: string;
	    at: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountCredit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.userId = source["userId"];
	        this.nickname = source["nickname"];
	        this.credits = source["credits"];
	        this.base = source["base"];
	        this.bonus = source["bonus"];
	        this.addon = source["addon"];
	        this.benefit = source["benefit"];
	        this.total = source["total"];
	        this.isPaid = source["isPaid"];
	        this.plan = source["plan"];
	        this.at = source["at"];
	        this.error = source["error"];
	    }
	}
	export class AccountView {
	    id: string;
	    platform: string;
	    region?: string;
	    nickname: string;
	    userId: string;
	    domain: string;
	    proxy: string;
	    enabled: boolean;
	    hasDeviceToken: boolean;
	    hasRefreshToken: boolean;
	    source: string;
	    addedAt: string;
	    tokenRefreshedAt?: string;
	    accessTTLDays: number;
	    refreshTTLDays: number;
	    coolingSeconds: number;
	    invalid: boolean;
	    active: boolean;
	    credits: number;
	    baseCredits: number;
	    bonusCredits: number;
	    addonCredits: number;
	    benefitCredit: number;
	    quotaTotal: number;
	    quotaUsed: number;
	    creditsAt?: string;
	    creditsErr?: string;
	    plan?: string;
	    isPaid: boolean;
	    todayCheckedIn: boolean;
	    streakDays: number;
	    dailyCredit: number;
	    checkinAt?: string;
	    checkinErr?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.platform = source["platform"];
	        this.region = source["region"];
	        this.nickname = source["nickname"];
	        this.userId = source["userId"];
	        this.domain = source["domain"];
	        this.proxy = source["proxy"];
	        this.enabled = source["enabled"];
	        this.hasDeviceToken = source["hasDeviceToken"];
	        this.hasRefreshToken = source["hasRefreshToken"];
	        this.source = source["source"];
	        this.addedAt = source["addedAt"];
	        this.tokenRefreshedAt = source["tokenRefreshedAt"];
	        this.accessTTLDays = source["accessTTLDays"];
	        this.refreshTTLDays = source["refreshTTLDays"];
	        this.coolingSeconds = source["coolingSeconds"];
	        this.invalid = source["invalid"];
	        this.active = source["active"];
	        this.credits = source["credits"];
	        this.baseCredits = source["baseCredits"];
	        this.bonusCredits = source["bonusCredits"];
	        this.addonCredits = source["addonCredits"];
	        this.benefitCredit = source["benefitCredit"];
	        this.quotaTotal = source["quotaTotal"];
	        this.quotaUsed = source["quotaUsed"];
	        this.creditsAt = source["creditsAt"];
	        this.creditsErr = source["creditsErr"];
	        this.plan = source["plan"];
	        this.isPaid = source["isPaid"];
	        this.todayCheckedIn = source["todayCheckedIn"];
	        this.streakDays = source["streakDays"];
	        this.dailyCredit = source["dailyCredit"];
	        this.checkinAt = source["checkinAt"];
	        this.checkinErr = source["checkinErr"];
	    }
	}
	export class ClaimResult {
	    id: string;
	    userId: string;
	    nickname: string;
	    claimed: boolean;
	    already: boolean;
	    credit: number;
	    streakDays: number;
	    message?: string;
	    error?: string;
	    at?: string;
	
	    static createFrom(source: any = {}) {
	        return new ClaimResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.userId = source["userId"];
	        this.nickname = source["nickname"];
	        this.claimed = source["claimed"];
	        this.already = source["already"];
	        this.credit = source["credit"];
	        this.streakDays = source["streakDays"];
	        this.message = source["message"];
	        this.error = source["error"];
	        this.at = source["at"];
	    }
	}
	export class ImportResult {
	    added: AccountView[];
	    updated?: AccountView[];
	    notes: string[];
	    scanned: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = this.convertValues(source["added"], AccountView);
	        this.updated = this.convertValues(source["updated"], AccountView);
	        this.notes = source["notes"];
	        this.scanned = source["scanned"];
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
	    maxInput: number;
	    supportsImage: boolean;
	    supportsTool: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ModelInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.maxInput = source["maxInput"];
	        this.supportsImage = source["supportsImage"];
	        this.supportsTool = source["supportsTool"];
	    }
	}
	export class Patch {
	    enabled?: boolean;
	    proxy?: string;
	    nickname?: string;
	
	    static createFrom(source: any = {}) {
	        return new Patch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.proxy = source["proxy"];
	        this.nickname = source["nickname"];
	    }
	}
	export class ProxyProbe {
	    ok: boolean;
	    protocol: string;
	    status: number;
	    latencyMs: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ProxyProbe(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.protocol = source["protocol"];
	        this.status = source["status"];
	        this.latencyMs = source["latencyMs"];
	        this.error = source["error"];
	    }
	}
	export class Status {
	    running: boolean;
	    addr: string;
	    baseURL: string;
	    lanAccess: boolean;
	    lanToken?: string;
	    lanURLs?: string[];
	    requireKeyLoopback: boolean;
	    version?: string;
	    updateLatest?: string;
	    updateURL?: string;
	    upstream: string;
	    secretsPath: string;
	    accountsPath: string;
	    storePath?: string;
	    secretsOK: boolean;
	    tokenExp?: string;
	    tokenTTLDays: number;
	    refreshExp?: string;
	    refreshTTLDays: number;
	    lastRefreshAt?: string;
	    lastRefreshErr?: string;
	    requests: number;
	    requestErrors: number;
	    requestsByAccount?: Record<string, number>;
	    lastRequestAt?: string;
	    lastChatError?: string;
	    modelCount: number;
	    autoRefresh: boolean;
	    startedAt?: string;
	    lastError?: string;
	    accountCount: number;
	    enabledCount: number;
	    coolingCount: number;
	    creditsTotal: number;
	    creditsKnown: number;
	    autoCheckin: boolean;
	    checkedInToday: number;
	    accounts: AccountView[];
	    activeAccountId?: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.addr = source["addr"];
	        this.baseURL = source["baseURL"];
	        this.lanAccess = source["lanAccess"];
	        this.lanToken = source["lanToken"];
	        this.lanURLs = source["lanURLs"];
	        this.requireKeyLoopback = source["requireKeyLoopback"];
	        this.version = source["version"];
	        this.updateLatest = source["updateLatest"];
	        this.updateURL = source["updateURL"];
	        this.upstream = source["upstream"];
	        this.secretsPath = source["secretsPath"];
	        this.accountsPath = source["accountsPath"];
	        this.storePath = source["storePath"];
	        this.secretsOK = source["secretsOK"];
	        this.tokenExp = source["tokenExp"];
	        this.tokenTTLDays = source["tokenTTLDays"];
	        this.refreshExp = source["refreshExp"];
	        this.refreshTTLDays = source["refreshTTLDays"];
	        this.lastRefreshAt = source["lastRefreshAt"];
	        this.lastRefreshErr = source["lastRefreshErr"];
	        this.requests = source["requests"];
	        this.requestErrors = source["requestErrors"];
	        this.requestsByAccount = source["requestsByAccount"];
	        this.lastRequestAt = source["lastRequestAt"];
	        this.lastChatError = source["lastChatError"];
	        this.modelCount = source["modelCount"];
	        this.autoRefresh = source["autoRefresh"];
	        this.startedAt = source["startedAt"];
	        this.lastError = source["lastError"];
	        this.accountCount = source["accountCount"];
	        this.enabledCount = source["enabledCount"];
	        this.coolingCount = source["coolingCount"];
	        this.creditsTotal = source["creditsTotal"];
	        this.creditsKnown = source["creditsKnown"];
	        this.autoCheckin = source["autoCheckin"];
	        this.checkedInToday = source["checkedInToday"];
	        this.accounts = this.convertValues(source["accounts"], AccountView);
	        this.activeAccountId = source["activeAccountId"];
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


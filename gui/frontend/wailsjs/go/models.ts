export namespace files {
	
	export class Entry {
	    name: string;
	    path: string;
	    isDir: boolean;
	    size: number;
	    modified: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.isDir = source["isDir"];
	        this.size = source["size"];
	        this.modified = source["modified"];
	        this.kind = source["kind"];
	    }
	}
	export class FileEntry {
	    name: string;
	    ext: string;
	    size: number;
	    modified: string;
	    isDir: boolean;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new FileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.ext = source["ext"];
	        this.size = source["size"];
	        this.modified = source["modified"];
	        this.isDir = source["isDir"];
	        this.kind = source["kind"];
	    }
	}
	export class ImageContent {
	    path: string;
	    mime: string;
	    data: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new ImageContent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.mime = source["mime"];
	        this.data = source["data"];
	        this.size = source["size"];
	    }
	}
	export class Task {
	    name: string;
	    path: string;
	    fileCount: number;
	    updated: string;
	    files: FileEntry[];
	
	    static createFrom(source: any = {}) {
	        return new Task(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.fileCount = source["fileCount"];
	        this.updated = source["updated"];
	        this.files = this.convertValues(source["files"], FileEntry);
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
	export class TextContent {
	    path: string;
	    content: string;
	    truncated: boolean;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new TextContent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.content = source["content"];
	        this.truncated = source["truncated"];
	        this.size = source["size"];
	    }
	}

}

export namespace main {
	
	export class State {
	    root: string;
	    rootValid: boolean;
	    version: string;
	    settings: settings.Settings;
	    python: pythonenv.Status;
	    r: renv.Status;
	    hasCore: boolean;
	    workingPlace: boolean;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.root = source["root"];
	        this.rootValid = source["rootValid"];
	        this.version = source["version"];
	        this.settings = this.convertValues(source["settings"], settings.Settings);
	        this.python = this.convertValues(source["python"], pythonenv.Status);
	        this.r = this.convertValues(source["r"], renv.Status);
	        this.hasCore = source["hasCore"];
	        this.workingPlace = source["workingPlace"];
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

export namespace mcpservice {
	
	export class Status {
	    running: boolean;
	    attached: boolean;
	    pid: number;
	    port: number;
	    token: string;
	    url: string;
	    logs: string[];
	    lastError: string;
	    uptimeSec: number;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.attached = source["attached"];
	        this.pid = source["pid"];
	        this.port = source["port"];
	        this.token = source["token"];
	        this.url = source["url"];
	        this.logs = source["logs"];
	        this.lastError = source["lastError"];
	        this.uptimeSec = source["uptimeSec"];
	    }
	}

}

export namespace promptgen {
	
	export class Request {
	    taskName: string;
	    dataFiles: string[];
	    outputs: string[];
	    analysis: string;
	    extra: string;
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.taskName = source["taskName"];
	        this.dataFiles = source["dataFiles"];
	        this.outputs = source["outputs"];
	        this.analysis = source["analysis"];
	        this.extra = source["extra"];
	    }
	}

}

export namespace pythonenv {
	
	export class Status {
	    venvPython: string;
	    venvExists: boolean;
	    systemPython: string;
	    systemOk: boolean;
	    venvReady: boolean;
	    depsOk: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.venvPython = source["venvPython"];
	        this.venvExists = source["venvExists"];
	        this.systemPython = source["systemPython"];
	        this.systemOk = source["systemOk"];
	        this.venvReady = source["venvReady"];
	        this.depsOk = source["depsOk"];
	        this.message = source["message"];
	    }
	}

}

export namespace renv {
	
	export class Status {
	    rscriptPath: string;
	    installed: boolean;
	    version: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rscriptPath = source["rscriptPath"];
	        this.installed = source["installed"];
	        this.version = source["version"];
	        this.message = source["message"];
	    }
	}

}

export namespace rpkg {
	
	export class InstalledPkg {
	    name: string;
	    version: string;
	    title: string;
	    priority: string;
	    isBuiltin: boolean;
	    libPath: string;
	    built: string;
	    rVersion: string;
	    rCompat: boolean;
	
	    static createFrom(source: any = {}) {
	        return new InstalledPkg(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.title = source["title"];
	        this.priority = source["priority"];
	        this.isBuiltin = source["isBuiltin"];
	        this.libPath = source["libPath"];
	        this.built = source["built"];
	        this.rVersion = source["rVersion"];
	        this.rCompat = source["rCompat"];
	    }
	}
	export class OpResult {
	    ok: boolean;
	    pkgName: string;
	    action: string;
	    cancelled: boolean;
	    durationMs: number;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new OpResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.pkgName = source["pkgName"];
	        this.action = source["action"];
	        this.cancelled = source["cancelled"];
	        this.durationMs = source["durationMs"];
	        this.error = source["error"];
	    }
	}
	export class StorePkg {
	    name: string;
	    version: string;
	    title: string;
	    description: string;
	    category: string;
	    rVersion: string;
	    rCompat: boolean;
	    fromTaskView?: boolean;
	    author: string;
	    license: string;
	    source: string;
	    repoUrl: string;
	    homepage: string;
	    score: number;
	
	    static createFrom(source: any = {}) {
	        return new StorePkg(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.rVersion = source["rVersion"];
	        this.rCompat = source["rCompat"];
	        this.fromTaskView = source["fromTaskView"];
	        this.author = source["author"];
	        this.license = source["license"];
	        this.source = source["source"];
	        this.repoUrl = source["repoUrl"];
	        this.homepage = source["homepage"];
	        this.score = source["score"];
	    }
	}
	export class SearchResult {
	    items: StorePkg[];
	    total: number;
	    page: number;
	    pageSize: number;
	    totalPages: number;
	    usedSource: string;
	    fallbackNote: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], StorePkg);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.totalPages = source["totalPages"];
	        this.usedSource = source["usedSource"];
	        this.fallbackNote = source["fallbackNote"];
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

export namespace runner {
	
	export class Result {
	    ok: boolean;
	    exitCode: number;
	    stdout: string;
	    stderr: string;
	    timedOut: boolean;
	    durationMs: number;
	    scriptPath: string;
	    cwd: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.exitCode = source["exitCode"];
	        this.stdout = source["stdout"];
	        this.stderr = source["stderr"];
	        this.timedOut = source["timedOut"];
	        this.durationMs = source["durationMs"];
	        this.scriptPath = source["scriptPath"];
	        this.cwd = source["cwd"];
	        this.error = source["error"];
	    }
	}

}

export namespace settings {
	
	export class ThemeColors {
	    text: string;
	    text2: string;
	    bg: string;
	    card: string;
	    primary: string;
	    aux: string;
	    emphasis: string;
	
	    static createFrom(source: any = {}) {
	        return new ThemeColors(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.text2 = source["text2"];
	        this.bg = source["bg"];
	        this.card = source["card"];
	        this.primary = source["primary"];
	        this.aux = source["aux"];
	        this.emphasis = source["emphasis"];
	    }
	}
	export class CustomTheme {
	    light: ThemeColors;
	    dark: ThemeColors;
	
	    static createFrom(source: any = {}) {
	        return new CustomTheme(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.light = this.convertValues(source["light"], ThemeColors);
	        this.dark = this.convertValues(source["dark"], ThemeColors);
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
	export class Settings {
	    projectRoot: string;
	    theme: string;
	    themePreset: string;
	    accent: string;
	    customTheme: CustomTheme;
	    rscriptPath: string;
	    pythonPath: string;
	    mcpTransport: string;
	    mcpPort: number;
	    mcpToken: string;
	    updateOwner: string;
	    updateRepo: string;
	    cranMirror: string;
	    pkgSearchSource: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectRoot = source["projectRoot"];
	        this.theme = source["theme"];
	        this.themePreset = source["themePreset"];
	        this.accent = source["accent"];
	        this.customTheme = this.convertValues(source["customTheme"], CustomTheme);
	        this.rscriptPath = source["rscriptPath"];
	        this.pythonPath = source["pythonPath"];
	        this.mcpTransport = source["mcpTransport"];
	        this.mcpPort = source["mcpPort"];
	        this.mcpToken = source["mcpToken"];
	        this.updateOwner = source["updateOwner"];
	        this.updateRepo = source["updateRepo"];
	        this.cranMirror = source["cranMirror"];
	        this.pkgSearchSource = source["pkgSearchSource"];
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

export namespace updater {
	
	export class Status {
	    currentVersion: string;
	    configured: boolean;
	    hasUpdate: boolean;
	    message: string;
	    latestVersion?: string;
	    releaseNotes?: string;
	    releaseUrl?: string;
	    publishedAt?: string;
	    assetName?: string;
	    downloadUrl?: string;
	    assetSize?: number;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.currentVersion = source["currentVersion"];
	        this.configured = source["configured"];
	        this.hasUpdate = source["hasUpdate"];
	        this.message = source["message"];
	        this.latestVersion = source["latestVersion"];
	        this.releaseNotes = source["releaseNotes"];
	        this.releaseUrl = source["releaseUrl"];
	        this.publishedAt = source["publishedAt"];
	        this.assetName = source["assetName"];
	        this.downloadUrl = source["downloadUrl"];
	        this.assetSize = source["assetSize"];
	    }
	}

}


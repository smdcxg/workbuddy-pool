// 浏览器开发预览用的 Wails 运行时 mock。
// 仅在 `vite dev`（import.meta.env.DEV）且没有真实 Wails 注入时加载，
// 用来在浏览器里调 UI/动效；构建产物不会包含（DEV 分支会被静态剔除）。

const listeners = {};

function emit(name, payload) {
  (listeners[name] || []).forEach((cb) => {
    try { cb(payload); } catch (e) { console.warn("[mock] event error", e); }
  });
}

const now = new Date();

const accounts = [
  { id: "wb-demo-1", platform: "workbuddy", nickname: "WorkBuddy (secrets.json)", userId: "92fbd34-c93a", domain: "www.workbuddy.cn", proxy: "", enabled: true, hasDeviceToken: true, hasRefreshToken: true, source: "local", addedAt: "2026-11-01", accessTTLDays: 27.8, refreshTTLDays: 27.8, coolingSeconds: 0, invalid: false, active: false, credits: 1537.55, baseCredits: 500, bonusCredits: 0, addonCredits: 0, benefitCredit: 1037.55, quotaTotal: 1700, quotaUsed: 162.45, plan: "体验版", isPaid: true, todayCheckedIn: true, streakDays: 10, dailyCredit: 100 },
  { id: "wb-demo-2", platform: "workbuddy", nickname: "19ed0b…eb85", userId: "19ed0b-eb85", domain: "www.workbuddy.cn", proxy: "http://1.2.3.4:8080", enabled: true, hasDeviceToken: true, hasRefreshToken: true, source: "paste", addedAt: "2026-11-20", accessTTLDays: 27.8, refreshTTLDays: 27.8, coolingSeconds: 0, invalid: false, active: true, credits: 2224.64, baseCredits: 500, bonusCredits: 0, addonCredits: 0, benefitCredit: 1724.64, quotaTotal: 2800, quotaUsed: 575.36, plan: "体验版", isPaid: true, todayCheckedIn: true, streakDays: 8, dailyCredit: 100 },
  { id: "wb-demo-3", platform: "workbuddy", nickname: "c4728c…cb5a", userId: "c4728c-cb5a", domain: "www.workbuddy.cn", proxy: "socks5://5.6.7.8:1080", enabled: true, hasDeviceToken: false, hasRefreshToken: true, source: "paste", addedAt: "2026-11-22", accessTTLDays: 27.8, refreshTTLDays: 27.8, coolingSeconds: 0, invalid: false, active: false, credits: 2486.02, baseCredits: 500, bonusCredits: 0, addonCredits: 0, benefitCredit: 1986.02, quotaTotal: 2800, quotaUsed: 313.98, plan: "体验版", isPaid: true, todayCheckedIn: true, streakDays: 8, dailyCredit: 100 },
  { id: "tr-demo-1", platform: "trae", nickname: "用户6146312032…", userId: "152328-3291", domain: "", proxy: "", enabled: true, hasDeviceToken: true, hasRefreshToken: true, source: "capture", addedAt: "2026-11-25", accessTTLDays: 12.0, refreshTTLDays: 30, coolingSeconds: 0, invalid: false, active: false, credits: 1221, baseCredits: 500, bonusCredits: 0, addonCredits: 0, benefitCredit: 721, quotaTotal: 1300, quotaUsed: 78, plan: "Credits", isPaid: true, todayCheckedIn: false, streakDays: 0, dailyCredit: 0 },
];

const st = {
  running: true,
  addr: "127.0.0.1:8800",
  baseURL: "http://127.0.0.1:8800/v1",
  lanAccess: false,
  lanURLs: [],
  lanToken: "wbk_demo_9f2c8e4a71b3",
  requireKeyLoopback: false,
  version: "1.2.1",
  updateLatest: "",
  updateURL: "",
  upstream: "https://www.workbuddy.cn",
  accountsPath: "C:\\Users\\Administrator\\AppData\\Roaming\\workbuddy-pool\\accounts.json",
  accountCount: 4,
  enabledCount: 4,
  coolingCount: 0,
  creditsTotal: 7469.21,
  creditsKnown: 4,
  checkedInToday: 3,
  autoCheckin: true,
  activeAccountId: "wb-demo-2",
  modelCount: 52,
  requests: 128,
  requestErrors: 3,
  lastRequestAt: new Date(Date.now() - 42 * 1000).toISOString(),
  lastChatError: "",
};

const aliases = [
  { id: "deepseek-v4", name: "DeepSeek V4", workbuddy: "deepseek-v4.1-flash", qoder: "DeepSeek-Flash", trae: "deepseek-v4.1-flash", platform: "" },
  { id: "glm-cheap", name: "GLM 低价通道", workbuddy: "glm-5.3-flash", qoder: "", trae: "", platform: "workbuddy" },
];

const prices = { "glm-5.4": { in: 4, out: 16 }, "deepseek-v4.1-flash": { in: 1, out: 4 } };

const platformModels = {
  workbuddy: [
    { value: "deepseek-v4.1-flash", label: "DeepSeek-V4.1-Flash（deepseek-v4.1-flash）" },
    { value: "glm-5.4", label: "GLM-5.4（glm-5.4）" },
    { value: "glm-5.3-flash", label: "GLM-5.3-Flash（glm-5.3-flash）" },
  ],
  qoder: [
    { value: "DeepSeek-Flash", label: "DeepSeek Flash（DeepSeek-Flash）" },
    { value: "Auto", label: "Auto（Auto）" },
  ],
  trae: [
    { value: "deepseek-v4.1-flash", label: "DeepSeek-V4.1-Flash（deepseek-v4.1-flash）" },
    { value: "glm-5.3", label: "GLM-5.3（glm-5.3）" },
  ],
};

const unified = [
  { id: "deepseek-v4.1-flash-1017", name: "deepseek-v4.1-flash-1017", platforms: ["workbuddy", "qoder", "trae"] },
  { id: "均衡", name: "均衡", platforms: ["workbuddy"] },
  { id: "极致", name: "极致", platforms: ["workbuddy"] },
  { id: "快速", name: "快速", platforms: ["workbuddy"] },
  { id: "Auto", name: "Auto", platforms: ["qoder"] },
  { id: "Ultimate", name: "Ultimate", platforms: ["qoder"] },
];

const wbModels = platformModels.workbuddy.map((m) => ({ id: m.value, name: m.label.split("（")[0], maxInput: 200000, supportsTool: true, supportsImage: false }));

const recent = [
  { at: "12-07 09:13:04", model: "no-such-model-xyz", platform: "", account: "", status: 0, durationMs: 4, totalTokens: 0, error: "未知模型: no-such-model-xyz" },
  { at: "12-07 09:10:22", model: "glm-5.4", native: "glm-5.4", platform: "workbuddy", account: "19ed0b…", status: 200, durationMs: 1830, promptTokens: 1204, completionTokens: 356, totalTokens: 1560, stream: true },
  { at: "12-07 09:08:57", model: "deepseek-v4", native: "DeepSeek-Flash", platform: "qoder", account: "q-6fa2c1", status: 200, durationMs: 2640, promptTokens: 890, completionTokens: 512, totalTokens: 1402, stream: true },
  { at: "12-07 09:05:11", model: "glm-cheap", native: "glm-5.3-flash", platform: "workbuddy", account: "c4728c…", status: 200, durationMs: 990, promptTokens: 340, completionTokens: 128, totalTokens: 468 },
  { at: "12-07 09:01:43", model: "glm-5.4", native: "glm-5.4", platform: "workbuddy", account: "19ed0b…", status: 200, durationMs: 2210, promptTokens: 780, completionTokens: 640, totalTokens: 1420 },
  { at: "12-07 08:58:02", model: "deepseek-v4", native: "deepseek-v4.1-flash", platform: "trae", account: "tr-91c3", status: 429, durationMs: 310, promptTokens: 0, completionTokens: 0, totalTokens: 0, error: "trae HTTP 429" },
];

const usage = [
  {
    date: "2026-12-07", requests: 128, promptTokens: 186400, completionTokens: 52300, totalTokens: 238700, cost: 1.42,
    rows: [
      { platform: "workbuddy", model: "glm-5.4", requests: 86, promptTokens: 132000, completionTokens: 38000, totalTokens: 170000, cost: 1.14 },
      { platform: "qoder", model: "deepseek-v4", requests: 32, promptTokens: 44100, completionTokens: 11200, totalTokens: 55300, cost: 0.22 },
      { platform: "trae", model: "glm-5.4", requests: 10, promptTokens: 10300, completionTokens: 3100, totalTokens: 13400, cost: 0.06 },
    ],
  },
  {
    date: "2026-12-06", requests: 201, promptTokens: 294000, completionTokens: 81000, totalTokens: 375000, cost: 2.31,
    rows: [
      { platform: "workbuddy", model: "glm-5.4", requests: 140, promptTokens: 210000, completionTokens: 59000, totalTokens: 269000, cost: 1.78 },
      { platform: "qoder", model: "deepseek-v4", requests: 61, promptTokens: 84000, completionTokens: 22000, totalTokens: 106000, cost: 0.53 },
    ],
  },
  { date: "2026-12-05", requests: 96, promptTokens: 128000, completionTokens: 36000, totalTokens: 164000, cost: 0.98, rows: [{ platform: "workbuddy", model: "glm-5.4", requests: 70, promptTokens: 96000, completionTokens: 27000, totalTokens: 123000, cost: 0.82 }, { platform: "trae", model: "glm-5.4", requests: 26, promptTokens: 32000, completionTokens: 9000, totalTokens: 41000, cost: 0.16 }] },
  { date: "2026-12-04", requests: 152, promptTokens: 210000, completionTokens: 58000, totalTokens: 268000, cost: 1.65, rows: [{ platform: "workbuddy", model: "glm-5.4", requests: 110, promptTokens: 158000, completionTokens: 44000, totalTokens: 202000, cost: 1.34 }, { platform: "qoder", model: "deepseek-v4", requests: 42, promptTokens: 52000, completionTokens: 14000, totalTokens: 66000, cost: 0.31 }] },
  { date: "2026-12-03", requests: 61, promptTokens: 82000, completionTokens: 21000, totalTokens: 103000, cost: 0.62, rows: [{ platform: "workbuddy", model: "glm-5.3-flash", requests: 61, promptTokens: 82000, completionTokens: 21000, totalTokens: 103000, cost: 0.62 }] },
  { date: "2026-12-02", requests: 178, promptTokens: 246000, completionTokens: 69000, totalTokens: 315000, cost: 1.92, rows: [{ platform: "workbuddy", model: "glm-5.4", requests: 130, promptTokens: 184000, completionTokens: 52000, totalTokens: 236000, cost: 1.57 }, { platform: "qoder", model: "deepseek-v4", requests: 48, promptTokens: 62000, completionTokens: 17000, totalTokens: 79000, cost: 0.35 }] },
  { date: "2026-12-01", requests: 34, promptTokens: 44000, completionTokens: 12000, totalTokens: 56000, cost: 0.33, rows: [{ platform: "workbuddy", model: "glm-5.4", requests: 34, promptTokens: 44000, completionTokens: 12000, totalTokens: 56000, cost: 0.33 }] },
];

const logs = [
  { at: "2026-12-07 09:12:57", level: "info", msg: "剩余积分: 4 个账号合计 7469.21" },
  { at: "2026-12-07 09:12:52", level: "info", msg: "号池: 4 个账号（启用 4）" },
  { at: "2026-12-07 09:12:52", level: "info", msg: "Trae 模型通道目录已就绪（120 个映射）" },
  { at: "2026-12-07 09:12:51", level: "info", msg: "统一网关已启动（局域网）：http://[::]:8800" },
  { at: "2026-12-07 09:12:51", level: "info", msg: "Qoder 内部网关未启动：Qoder 号池为空" },
  { at: "2026-12-07 09:12:51", level: "info", msg: "WorkBuddy 桥已启动: http://127.0.0.1:0 上游 https://www.workbuddy.cn" },
];

function statusSnapshot() {
  return {
    ...st,
    accounts: accounts.map((a) => ({ ...a, active: a.id === st.activeAccountId })),
    requestsByAccount: Object.fromEntries(accounts.map((a, i) => [a.id, [86, 32, 10, 0][i] || 0])),
  };
}

const handlers = {
  WorkBuddyStatus: async () => statusSnapshot(),
  Logs: async () => logs.slice(),
  GetModelAliases: async () => aliases.map((a) => ({ ...a })),
  SetModelAliases: async (list) => { aliases.splice(0, aliases.length, ...(list || [])); },
  PlatformModels: async (p) => platformModels[p] || [],
  UnifiedModels: async () => unified.slice(),
  WorkBuddyModels: async () => wbModels.slice(),
  WorkBuddyModelPrices: async () => JSON.parse(JSON.stringify(prices)),
  WorkBuddySetModelPrices: async (m) => { Object.keys(prices).forEach((k) => delete prices[k]); Object.assign(prices, m || {}); },
  WorkBuddyAutoStart: async () => false,
  WorkBuddySetAutoStart: async () => {},
  WorkBuddyCloseToTray: async () => false,
  WorkBuddySetCloseToTray: async () => {},
  WorkBuddySetActiveAccount: async (id) => { st.activeAccountId = id || ""; emit("workbuddy"); },
  WorkBuddySetAutoCheckin: async (v) => { st.autoCheckin = !!v; emit("workbuddy"); },
  WorkBuddySetRequireKeyLoopback: async (v) => { st.requireKeyLoopback = !!v; emit("workbuddy"); return st.lanToken; },
  WorkBuddySetLanAccess: async (v) => { st.lanAccess = !!v; emit("workbuddy"); return st.lanToken; },
  WorkBuddyRegenerateLanKey: async () => { st.lanToken = "wbk_demo_" + Math.random().toString(36).slice(2, 12); emit("workbuddy"); return st.lanToken; },
  StartWorkBuddyBridge: async () => { st.running = true; emit("workbuddy"); },
  StopWorkBuddyBridge: async () => { st.running = false; emit("workbuddy"); },
  WorkBuddyRefreshCredits: async () => accounts.map((a) => ({ id: a.id, credits: a.credits })),
  WorkBuddyClaimDaily: async () => accounts.map((a) => ({ id: a.id, claimed: false, already: true, credit: 0 })),
  WorkBuddyRecentRequests: async () => recent.slice(),
  WorkBuddyUsage: async (days) => usage.slice(0, days || 7),
  WorkBuddyExportAccount: async () => JSON.stringify({ demo: true, note: "mock export" }, null, 2),
  WorkBuddyNormalizeProxy: async (raw) => raw || "",
  WorkBuddyTestProxy: async () => ({ ok: true, protocol: "http", message: "mock: 代理可用" }),
  WorkBuddyOpenDataDir: async () => {},
  WorkBuddyReloadAccounts: async () => {},
  WorkBuddyUpdateAccount: async () => {},
  WorkBuddyDeleteAccounts: async () => {},
  WorkBuddyCheckUpdate: async () => "",
  RefreshWorkBuddyToken: async () => {},
  WorkBuddySetAutoCheckinForce: async () => {},
};

const fallback = async () => [];

window.go = {
  core: {
    App: new Proxy(handlers, {
      get: (target, prop) => (typeof prop === "string" ? target[prop] || fallback : undefined),
    }),
  },
};

window.runtime = {
  EventsOn(name, cb) {
    (listeners[name] = listeners[name] || []).push(cb);
  },
  EventsOff(name) {
    delete listeners[name];
  },
  BrowserOpenURL(url) {
    window.open(url, "_blank");
  },
};

// 模拟启动事件：稍后触发一次 workbuddy，让页面走正常刷新路径。
setTimeout(() => emit("workbuddy"), 600);

console.info("[mock] Wails 运行时 mock 已启用（仅浏览器预览）");

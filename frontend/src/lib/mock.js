// 浏览器开发预览用的 Wails 运行时 mock。
// 仅在 `vite dev`（import.meta.env.DEV）且没有真实 Wails 注入时加载，
// 用来在浏览器里调 UI/动效；构建产物不会包含（DEV 分支会被静态剔除）。
// 覆盖 App 暴露的全部绑定，状态可变更（增删改、领取、启停），便于验证交互。

const listeners = {};

function emit(name, payload) {
  (listeners[name] || []).forEach((cb) => {
    try {
      cb(payload);
    } catch (e) {
      console.warn("[mock] event error", e);
    }
  });
}

const todayStr = new Date().toLocaleDateString("sv-SE");
const dayStr = (offset) => {
  const d = new Date();
  d.setDate(d.getDate() - offset);
  return d.toLocaleDateString("sv-SE");
};
const clock = (offsetMin) => {
  const d = new Date(Date.now() - offsetMin * 60000);
  return d.toLocaleTimeString("zh-CN", { hour12: false });
};

const accounts = [
  {
    id: "wb-1a2b3c4d5e6f", platform: "workbuddy", nickname: "", phone: "18200008605", userId: "92fbd34-c93a",
    domain: "www.workbuddy.cn", proxy: "", enabled: true, hasDeviceToken: true, hasRefreshToken: true,
    source: "local", addedAt: "2026-11-01T09:00:00+08:00", accessTTLDays: 27.8, refreshTTLDays: 27.8,
    coolingSeconds: 0, invalid: false, credits: 1537.55, baseCredits: 500, bonusCredits: 0, addonCredits: 0,
    benefitCredit: 1037.55, quotaTotal: 1700, quotaUsed: 162.45, plan: "体验版", isPaid: true,
    todayCheckedIn: true, streakDays: 10, dailyCredit: 100,
  },
  {
    id: "wb-2b3c4d5e6f70", platform: "workbuddy", nickname: "工作号", phone: "17600002140", userId: "19ed0b-eb85",
    domain: "www.workbuddy.cn", proxy: "http://1.2.3.4:8080", enabled: true, hasDeviceToken: true,
    hasRefreshToken: true, source: "paste", addedAt: "2026-11-20T11:20:00+08:00", accessTTLDays: 27.8,
    refreshTTLDays: 27.8, coolingSeconds: 0, invalid: false, credits: 2224.64, baseCredits: 500, bonusCredits: 0,
    addonCredits: 0, benefitCredit: 1724.64, quotaTotal: 2800, quotaUsed: 575.36, plan: "体验版", isPaid: true,
    todayCheckedIn: true, streakDays: 8, dailyCredit: 100,
  },
  {
    id: "wb-3c4d5e6f7081", platform: "workbuddy", nickname: "", phone: "13800001149", userId: "c4728c-cb5a",
    domain: "www.workbuddy.cn", proxy: "socks5://5.6.7.8:1080", enabled: true, hasDeviceToken: false,
    hasRefreshToken: true, source: "paste", addedAt: "2026-11-22T15:40:00+08:00", accessTTLDays: 3.2,
    refreshTTLDays: 27.8, coolingSeconds: 0, invalid: false, credits: 2486.02, baseCredits: 500, bonusCredits: 0,
    addonCredits: 0, benefitCredit: 1986.02, quotaTotal: 2800, quotaUsed: 313.98, plan: "体验版", isPaid: true,
    todayCheckedIn: true, streakDays: 8, dailyCredit: 100,
  },
  {
    id: "q-6fa2c1d9e01", platform: "qoder", region: "cn", nickname: "qoder.cn@qq.com", userId: "u_88123",
    domain: "", proxy: "", enabled: true, hasDeviceToken: true, hasRefreshToken: true, source: "device-login",
    addedAt: "2026-11-24T10:00:00+08:00", accessTTLDays: 12.0, refreshTTLDays: 30, coolingSeconds: 0,
    invalid: false, credits: 980, baseCredits: 500, bonusCredits: 0, addonCredits: 0, benefitCredit: 480,
    quotaTotal: 1000, quotaUsed: 20, plan: "Pro", isPaid: true, todayCheckedIn: true, streakDays: 3,
    dailyCredit: 50,
  },
  {
    id: "t-91c3ab77d20", platform: "trae", nickname: "用户614631203220", phone: "182******05", userId: "1523284074303291", domain: "",
    proxy: "", enabled: true, hasDeviceToken: true, hasRefreshToken: true, source: "capture",
    addedAt: "2026-11-25T14:12:00+08:00", accessTTLDays: 12.0, refreshTTLDays: 30, coolingSeconds: 0,
    invalid: false, credits: 1221, baseCredits: 500, bonusCredits: 0, addonCredits: 0, benefitCredit: 721,
    quotaTotal: 1300, quotaUsed: 78, plan: "Credits", isPaid: true, todayCheckedIn: true, streakDays: 1,
    dailyCredit: 100, creditsAt: new Date(Date.now() - 45000).toISOString(),
  },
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
  storePath: "C:\\Users\\Administrator\\AppData\\Roaming\\workbuddy-pool\\pool.db",
  autoRefresh: true,
  accountCount: accounts.length,
  enabledCount: accounts.filter((a) => a.enabled).length,
  coolingCount: 0,
  creditsTotal: 0,
  creditsKnown: 0,
  checkedInToday: 0,
  autoCheckin: true,
  activeAccountId: "wb-2b3c4d5e6f70",
  modelCount: 52,
  requests: 128,
  requestErrors: 3,
  lastRequestAt: new Date(Date.now() - 42000).toISOString(),
  lastChatError: "",
  startedAt: new Date(Date.now() - 3600 * 1000).toISOString(),
};

const aliases = [
  { id: "deepseek-v4", name: "DeepSeek V4", workbuddy: "deepseek-v4.1-flash", qoder: "DeepSeek-Flash", trae: "deepseek-v4.1-flash", platform: "" },
  { id: "glm-cheap", name: "GLM 低价通道", workbuddy: "glm-5.3-flash", qoder: "", trae: "", platform: "workbuddy" },
];

const prices = {
  "glm-5.4": { in: 4, out: 16 },
  "deepseek-v4.1-flash": { in: 1, out: 4 },
  "DeepSeek-Flash": { in: 1, out: 4 },
};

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
  { id: "deepseek-v4.1-flash", object: "model", created: 0, owned_by: "workbuddy-pool", name: "DeepSeek-V4.1-Flash", platforms: ["workbuddy", "qoder", "trae"] },
  { id: "glm-5.4", object: "model", created: 0, owned_by: "workbuddy-pool", name: "GLM-5.4", platforms: ["workbuddy"] },
  { id: "glm-5.3-flash", object: "model", created: 0, owned_by: "workbuddy-pool", name: "GLM-5.3-Flash", platforms: ["workbuddy", "trae"] },
  { id: "Auto", object: "model", created: 0, owned_by: "workbuddy-pool", name: "Auto", platforms: ["qoder"] },
  { id: "Ultimate", object: "model", created: 0, owned_by: "workbuddy-pool", name: "Ultimate", platforms: ["qoder"] },
];

const wbModels = platformModels.workbuddy.map((m) => ({
  id: m.value,
  name: m.label.split("（")[0],
  maxInput: 200000,
  supportsTool: true,
  supportsImage: false,
}));

const recent = [
  { id: 108, at: clock(1), model: "glm-5.4", native: "glm-5.4", platform: "workbuddy", account: "19ed0b…", status: 200, durationMs: 1830, promptTokens: 1204, completionTokens: 356, totalTokens: 1560, stream: true },
  { id: 107, at: clock(4), model: "deepseek-v4", native: "DeepSeek-Flash", platform: "qoder", account: "q-6fa2c1", status: 200, durationMs: 2640, promptTokens: 890, completionTokens: 512, totalTokens: 1402, stream: true, estimated: true },
  { id: 106, at: clock(9), model: "glm-cheap", native: "glm-5.3-flash", platform: "workbuddy", account: "c4728c…", status: 200, durationMs: 990, promptTokens: 340, completionTokens: 128, totalTokens: 468 },
  { id: 105, at: clock(12), model: "no-such-model-xyz", platform: "", account: "", status: 0, durationMs: 4, totalTokens: 0, error: "未知模型: no-such-model-xyz" },
  { id: 104, at: clock(18), model: "deepseek-v4", native: "deepseek-v4.1-flash", platform: "trae", account: "t-91c3ab", status: 429, durationMs: 310, totalTokens: 0, error: "trae HTTP 429" },
  { id: 103, at: clock(26), model: "glm-5.4", native: "glm-5.4", platform: "workbuddy", account: "19ed0b…", status: 200, durationMs: 2210, promptTokens: 780, completionTokens: 640, totalTokens: 1420 },
  { id: 102, at: clock(41), model: "Auto", native: "Auto", platform: "qoder", account: "q-6fa2c1", status: 200, durationMs: 1520, promptTokens: 2100, completionTokens: 420, totalTokens: 2520, stream: true },
  { id: 101, at: clock(55), model: "glm-5.3-flash", native: "glm-5.3-flash", platform: "trae", account: "t-91c3ab", status: 200, durationMs: 1180, promptTokens: 620, completionTokens: 210, totalTokens: 830, estimated: true },
];

// 请求详情的 mock：按列表记录拼出请求/返回正文（仅 dev 预览用）。
function requestDetailOf(r) {
  const messages = [
    { role: "system", content: "你是一个严谨的编程助手。" },
    { role: "user", content: "帮我把这个函数改成异步的，并补上错误处理。" },
  ];
  if (r.id === 107) {
    messages.splice(1, 0, { role: "user", content: "（历史上下文）" + "汉".repeat(60) + "…〔已截断，原 30000 字〕" });
  }
  const reqText = JSON.stringify({
    model: r.model,
    stream: !!r.stream,
    temperature: 0.7,
    messages,
  });
  let respText = "";
  let respKind = "";
  if (r.error) {
    respKind = "error";
    respText = JSON.stringify({ error: { message: r.error, type: "upstream_error" } });
  } else if (r.stream) {
    respKind = "stream";
    respText = JSON.stringify({
      model: r.native || r.model,
      content: "好的，下面是改造后的异步版本：\n\nasync function load(id) {\n  try {\n    const res = await fetch(`/api/items/${id}`);\n    return await res.json();\n  } catch (err) {\n    console.error(err);\n    return null;\n  }\n}",
      finish_reason: "stop",
      chunks: 36,
      usage: { prompt_tokens: r.promptTokens, completion_tokens: r.completionTokens, total_tokens: r.totalTokens },
    });
  } else {
    respKind = "json";
    respText = JSON.stringify({
      id: "chatcmpl-demo-" + r.id,
      model: r.native || r.model,
      choices: [{ index: 0, message: { role: "assistant", content: "已处理完成。" }, finish_reason: "stop" }],
      usage: { prompt_tokens: r.promptTokens, completion_tokens: r.completionTokens, total_tokens: r.totalTokens },
    });
  }
  return {
    ...r,
    reqText,
    reqSize: r.id === 107 ? 423000 : reqText.length + 120,
    reqTrunc: r.id === 107,
    respText,
    respSize: respText.length,
    respTrunc: false,
    respKind,
  };
}

function usageDay(offset, requests, prompt, completion, cost, rows) {
  return {
    date: dayStr(offset),
    requests,
    promptTokens: prompt,
    completionTokens: completion,
    totalTokens: prompt + completion,
    estimated: rows.some((r) => r.estimated),
    cost,
    rows,
  };
}

const usage = [
  usageDay(0, 46, 68400, 19200, 0.41, [
    { platform: "workbuddy", model: "glm-5.4", requests: 31, promptTokens: 46200, completionTokens: 13100, totalTokens: 59300, cost: 0.29 },
    { platform: "qoder", model: "deepseek-v4", requests: 10, promptTokens: 15200, completionTokens: 4100, totalTokens: 19300, cost: 0.08, estimated: true },
    { platform: "trae", model: "glm-5.3-flash", requests: 5, promptTokens: 7000, completionTokens: 2000, totalTokens: 9000, cost: 0.04 },
  ]),
  usageDay(1, 128, 186400, 52300, 1.42, [
    { platform: "workbuddy", model: "glm-5.4", requests: 86, promptTokens: 132000, completionTokens: 38000, totalTokens: 170000, cost: 1.14 },
    { platform: "qoder", model: "deepseek-v4", requests: 32, promptTokens: 44100, completionTokens: 11200, totalTokens: 55300, cost: 0.22 },
    { platform: "trae", model: "glm-5.3-flash", requests: 10, promptTokens: 10300, completionTokens: 3100, totalTokens: 13400, cost: 0.06 },
  ]),
  usageDay(2, 201, 294000, 81000, 2.31, [
    { platform: "workbuddy", model: "glm-5.4", requests: 140, promptTokens: 210000, completionTokens: 59000, totalTokens: 269000, cost: 1.78 },
    { platform: "qoder", model: "deepseek-v4", requests: 61, promptTokens: 84000, completionTokens: 22000, totalTokens: 106000, cost: 0.53 },
  ]),
  usageDay(3, 96, 128000, 36000, 0.98, [
    { platform: "workbuddy", model: "glm-5.4", requests: 70, promptTokens: 96000, completionTokens: 27000, totalTokens: 123000, cost: 0.82 },
    { platform: "trae", model: "glm-5.3-flash", requests: 26, promptTokens: 32000, completionTokens: 9000, totalTokens: 41000, cost: 0.16 },
  ]),
  usageDay(4, 152, 210000, 58000, 1.65, [
    { platform: "workbuddy", model: "glm-5.4", requests: 110, promptTokens: 158000, completionTokens: 44000, totalTokens: 202000, cost: 1.34 },
    { platform: "qoder", model: "deepseek-v4", requests: 42, promptTokens: 52000, completionTokens: 14000, totalTokens: 66000, cost: 0.31 },
  ]),
  usageDay(5, 61, 82000, 21000, 0.62, [
    { platform: "workbuddy", model: "glm-5.3-flash", requests: 61, promptTokens: 82000, completionTokens: 21000, totalTokens: 103000, cost: 0.62 },
  ]),
  usageDay(6, 178, 246000, 69000, 1.92, [
    { platform: "workbuddy", model: "glm-5.4", requests: 130, promptTokens: 184000, completionTokens: 52000, totalTokens: 236000, cost: 1.57 },
    { platform: "qoder", model: "deepseek-v4", requests: 48, promptTokens: 62000, completionTokens: 17000, totalTokens: 79000, cost: 0.35 },
  ]),
  usageDay(7, 34, 44000, 12000, 0.33, [
    { platform: "workbuddy", model: "glm-5.4", requests: 34, promptTokens: 44000, completionTokens: 12000, totalTokens: 56000, cost: 0.33 },
  ]),
  usageDay(8, 88, 120000, 33000, 0.84, [
    { platform: "workbuddy", model: "glm-5.4", requests: 60, promptTokens: 86000, completionTokens: 24000, totalTokens: 110000, cost: 0.62 },
    { platform: "trae", model: "glm-5.3-flash", requests: 28, promptTokens: 34000, completionTokens: 9000, totalTokens: 43000, cost: 0.22 },
  ]),
  usageDay(9, 143, 198000, 54000, 1.36, [
    { platform: "workbuddy", model: "glm-5.4", requests: 100, promptTokens: 142000, completionTokens: 39000, totalTokens: 181000, cost: 1.19 },
    { platform: "qoder", model: "deepseek-v4", requests: 43, promptTokens: 56000, completionTokens: 15000, totalTokens: 71000, cost: 0.17 },
  ]),
];

const logs = [
  { at: clock(1), level: "info", msg: "剩余积分：5 个账号合计 8448.21" },
  { at: clock(2), level: "info", msg: "Trae 模型通道目录已就绪（120 个映射）" },
  { at: clock(3), level: "warn", msg: "trae HTTP 429：账号 t-91c3ab 冷却 60s" },
  { at: clock(4), level: "info", msg: "号池：5 个账号（启用 5）" },
  { at: clock(5), level: "info", msg: "统一网关已启动：http://127.0.0.1:8800" },
];

const capture = {
  running: false,
  port: 8899,
  caInstalled: false,
  caPath: "C:\\Users\\Administrator\\AppData\\Roaming\\workbuddy-pool\\ca\\ca.crt",
  captured: 0,
  capturedWorkBuddy: 0,
  capturedQoder: 0,
  capturedTrae: 0,
  lastUser: "",
  lastQoder: "",
  lastTrae: "",
  lastError: "",
};

function recompute() {
  const known = accounts.filter((a) => a.credits >= 0);
  st.accountCount = accounts.length;
  st.enabledCount = accounts.filter((a) => a.enabled).length;
  st.creditsKnown = known.length;
  st.creditsTotal = known.reduce((s, a) => s + a.credits, 0);
  st.checkedInToday = accounts.filter((a) => a.todayCheckedIn).length;
}

function view(a) {
  return { ...a, active: a.id === st.activeAccountId };
}

function statusSnapshot() {
  recompute();
  return {
    ...st,
    accounts: accounts.map(view),
    requestsByAccount: Object.fromEntries(accounts.map((a, i) => [a.id, [86, 32, 10, 4, 0, 6][i] || 0])),
  };
}

function importResult(added = 1) {
  const list = [];
  for (let i = 0; i < added; i++) {
    const a = {
      id: "wb-" + Math.random().toString(16).slice(2, 14),
      platform: "workbuddy",
      nickname: "新导入账号 " + (i + 1),
      userId: "u" + Math.floor(Math.random() * 100000),
      domain: "www.workbuddy.cn",
      enabled: true,
      hasRefreshToken: true,
      source: "local",
      addedAt: new Date().toISOString(),
      accessTTLDays: 27.8,
      refreshTTLDays: 27.8,
      coolingSeconds: 0,
      invalid: false,
      credits: 500,
      plan: "体验版",
      isPaid: true,
      todayCheckedIn: false,
      streakDays: 0,
      dailyCredit: 100,
    };
    accounts.push(a);
    list.push(view(a));
  }
  recompute();
  emit("workbuddy");
  return { added: list, updated: [], notes: [], scanned: ["%APPDATA%\\CodeBuddyExtension\\Data\\Public\\auth"] };
}

let autoStart = false;
let closeToTray = true;
const handlers = {
  // —— 状态 ——
  WorkBuddyStatus: async () => statusSnapshot(),
  WorkBuddyAccounts: async () => accounts.map(view),
  WorkBuddyDataDir: async () => "C:\\Users\\Administrator\\AppData\\Roaming\\workbuddy-pool",
  WorkBuddyOpenDataDir: async () => {},
  Logs: async () => logs.slice(),
  ClearLogs: async () => {
    logs.splice(0, logs.length);
  },

  // —— 网关 ——
  StartWorkBuddyBridge: async () => {
    if (!st.running) st.startedAt = new Date().toISOString();
    st.running = true;
    emit("workbuddy");
  },
  StopWorkBuddyBridge: async () => {
    st.running = false;
    st.startedAt = "";
    emit("workbuddy");
  },
  WorkBuddySetLanAccess: async (v) => {
    st.lanAccess = !!v;
    st.lanURLs = v ? ["http://192.168.1.20:8800/v1"] : [];
    emit("workbuddy");
    return st.lanToken;
  },
  WorkBuddySetRequireKeyLoopback: async (v) => {
    st.requireKeyLoopback = !!v;
    emit("workbuddy");
    return st.lanToken;
  },
  WorkBuddyRegenerateLanKey: async () => {
    st.lanToken = "wbk_demo_" + Math.random().toString(36).slice(2, 12);
    emit("workbuddy");
    return st.lanToken;
  },
  WorkBuddyModels: async () => wbModels.slice(),
  UnifiedModels: async () => unified.slice(),
  PlatformModels: async (p) => platformModels[p] || [],
  GetModelAliases: async () => aliases.map((a) => ({ ...a })),
  SetModelAliases: async (list) => {
    aliases.splice(0, aliases.length, ...(list || []));
    emit("workbuddy");
  },
  WorkBuddyModelPrices: async () => JSON.parse(JSON.stringify(prices)),
  WorkBuddySetModelPrices: async (m) => {
    Object.keys(prices).forEach((k) => delete prices[k]);
    Object.assign(prices, m || {});
    emit("workbuddy");
  },

  // —— 用量 ——
  WorkBuddyUsage: async (days) => usage.slice(0, days || 7),
  WorkBuddyRecentRequests: async () => recent.slice(),
  WorkBuddyRequestDetail: async (id) => {
    const r = recent.find((x) => x.id === id);
    return r ? requestDetailOf(r) : null;
  },

  // —— 账号 ——
  WorkBuddySetActiveAccount: async (id) => {
    st.activeAccountId = id || "";
    emit("workbuddy");
  },
  WorkBuddyAddAccount: async (inp) => {
    const a = {
      id: "wb-" + Math.random().toString(16).slice(2, 14),
      platform: "workbuddy",
      nickname: inp?.nickname || "手动添加",
      userId: inp?.userId || "u" + Math.floor(Math.random() * 100000),
      domain: inp?.domain || "www.workbuddy.cn",
      proxy: inp?.proxy || "",
      enabled: inp?.enabled !== false,
      hasRefreshToken: true,
      source: "manual",
      addedAt: new Date().toISOString(),
      accessTTLDays: 27.8,
      refreshTTLDays: 27.8,
      coolingSeconds: 0,
      invalid: false,
      credits: 500,
      plan: "体验版",
      isPaid: true,
      todayCheckedIn: false,
      streakDays: 0,
      dailyCredit: 100,
    };
    accounts.push(a);
    recompute();
    emit("workbuddy");
    return view(a);
  },
  QoderAddAccount: async (inp) => handlers.WorkBuddyAddAccount({ ...inp, platform: "qoder" }),
  TraeAddAccount: async (inp) => handlers.WorkBuddyAddAccount({ ...inp, platform: "trae" }),
  WorkBuddyUpdateAccount: async (id, patch) => {
    const a = accounts.find((x) => x.id === id);
    if (a && patch) {
      if (patch.enabled !== undefined) a.enabled = !!patch.enabled;
      if (patch.proxy !== undefined) a.proxy = patch.proxy;
      if (patch.nickname !== undefined) a.nickname = patch.nickname;
    }
    recompute();
    emit("workbuddy");
  },
  WorkBuddyDeleteAccounts: async (ids) => {
    (ids || []).forEach((id) => {
      const i = accounts.findIndex((x) => x.id === id);
      if (i >= 0) accounts.splice(i, 1);
    });
    recompute();
    emit("workbuddy");
  },
  WorkBuddyExportAccount: async (id, includeProxy) => {
    const a = accounts.find((x) => x.id === id) || {};
    const out = { ...a };
    if (!includeProxy) delete out.proxy;
    return JSON.stringify(out, null, 2);
  },
  WorkBuddyReloadAccounts: async () => {
    emit("workbuddy");
  },
  RefreshWorkBuddyToken: async () => statusSnapshot(),

  // —— 导入 ——
  WorkBuddyImportLocal: async () => importResult(1),
  QoderImportLocal: async () => importResult(1),
  TraeImportLocal: async () => importResult(1),
  WorkBuddyPasteImport: async () => importResult(1),
  PasteImportPlatform: async () => importResult(1),
  QoderStartDeviceLogin: async () => ({
    state: "dl_" + Math.random().toString(36).slice(2, 10),
    authUrl: "https://qoder.com/device/selectAccounts?challenge=demo",
    region: "cn",
  }),
  QoderPollDeviceLogin: async () => ({ status: "pending", message: "等待浏览器授权" }),
  QoderCancelDeviceLogin: async () => {},

  // —— 积分 / 签到 ——
  WorkBuddyRefreshCredits: async () =>
    accounts.map((a) => ({
      id: a.id,
      userId: a.userId,
      nickname: a.nickname,
      credits: a.credits,
      base: a.baseCredits || 0,
      bonus: a.bonusCredits || 0,
      addon: a.addonCredits || 0,
      benefit: a.benefitCredit || 0,
      total: a.quotaTotal || 0,
      isPaid: !!a.isPaid,
      plan: a.plan || "",
      at: new Date().toISOString(),
    })),
  WorkBuddyCheckinStatus: async () =>
    accounts.map((a) => ({
      id: a.id,
      userId: a.userId,
      nickname: a.nickname,
      active: a.enabled,
      todayCheckedIn: a.todayCheckedIn,
      streakDays: a.streakDays,
      dailyCredit: a.dailyCredit,
      todayCredit: a.todayCheckedIn ? a.dailyCredit : 0,
      totalCredits: a.dailyCredit * a.streakDays,
      at: new Date().toISOString(),
    })),
  WorkBuddyClaimDaily: async () => {
    const res = accounts.map((a) => {
      if (a.invalid) return { id: a.id, userId: a.userId, nickname: a.nickname, error: "凭据失效" };
      if (a.todayCheckedIn) {
        return { id: a.id, userId: a.userId, nickname: a.nickname, already: true, streakDays: a.streakDays, credit: 0 };
      }
      a.todayCheckedIn = true;
      a.streakDays = (a.streakDays || 0) + 1;
      a.credits = (a.credits >= 0 ? a.credits : 0) + (a.dailyCredit || 0);
      return {
        id: a.id,
        userId: a.userId,
        nickname: a.nickname,
        claimed: true,
        streakDays: a.streakDays,
        credit: a.dailyCredit || 0,
        at: new Date().toISOString(),
      };
    });
    recompute();
    emit("workbuddy");
    return res;
  },
  WorkBuddySetAutoCheckin: async (v) => {
    st.autoCheckin = !!v;
    emit("workbuddy");
  },

  // —— 代理 ——
  WorkBuddyNormalizeProxy: async (raw, protocol) => {
    const v = String(raw || "").trim();
    if (!v) return "";
    if (v.includes("://")) return v;
    const scheme = protocol || (v.includes("@") ? "socks5" : "http");
    return scheme + "://" + v;
  },
  WorkBuddyTestProxy: async (proxy) => ({
    ok: true,
    protocol: String(proxy || "").split("://")[0] || "http",
    status: 200,
    latencyMs: 120 + Math.floor(Math.random() * 200),
  }),

  // —— 系统 ——
  WorkBuddyAutoStart: async () => autoStart,
  WorkBuddySetAutoStart: async (value) => { autoStart = value; },
  WorkBuddyCloseToTray: async () => closeToTray,
  WorkBuddySetCloseToTray: async (value) => { closeToTray = value; },
  WorkBuddyCheckUpdate: async () => {
    st.updateLatest = "1.3.0";
    st.updateURL = "https://github.com/smdcxg/workbuddy-pool/releases/latest";
    return st.updateLatest;
  },

  // —— 取号 ——
  WorkBuddyCaptureStatus: async () => ({ ...capture }),
  WorkBuddyCaptureInstallCA: async () => {
    capture.caInstalled = true;
    return { ...capture };
  },
  WorkBuddyCaptureUninstallCA: async () => {
    capture.caInstalled = false;
    return { ...capture };
  },
  WorkBuddyCaptureStart: async () => {
    capture.running = true;
    capture.port = 8899;
    return { ...capture };
  },
  WorkBuddyCaptureStop: async () => {
    capture.running = false;
    return { ...capture };
  },
  WorkBuddyCaptureDesktop: async () => ({
    path: "C:\\Program Files\\WorkBuddy\\WorkBuddy.exe",
    running: false,
  }),
  WorkBuddyLaunchDesktop: async () => "已启动 WorkBuddy 桌面端（带取号代理参数）",
  QoderCaptureDesktop: async () => ({
    path: "C:\\Users\\Administrator\\AppData\\Local\\Programs\\Qoder\\Qoder.exe",
    running: true,
  }),
  QoderCaptureLaunchDesktop: async () => "已启动 Qoder（带取号代理参数）",
  QoderCaptureRestartDesktop: async () => "已重启 Qoder（带取号代理参数）",
  TraeCaptureDesktop: async () => ({
    path: "C:\\Users\\Administrator\\AppData\\Local\\Programs\\Trae CN\\Trae CN.exe",
    running: false,
  }),
  TraeCaptureLaunchDesktop: async () => "已启动 Trae CN（带取号代理参数）",
  TraeCaptureRestartDesktop: async () => "已重启 Trae CN（带取号代理参数）",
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

console.info("[mock] Wails 运行时 mock 已启用（仅浏览器预览），今日 =", todayStr);

import { fmtCredit } from "./format.js";

export const PLAT_LABEL = { workbuddy: "WorkBuddy", qoder: "Qoder", trae: "Trae CN" };
export const PLATFORMS = Object.keys(PLAT_LABEL);
export const COLORS = {
  workbuddy: "#498bff", qoder: "#9a79ff", trae: "#27d6ba",
  in: "#4c90ff", out: "#a07aff", other: "#ffb053",
};

export function localDate(d = new Date()) {
  return [d.getFullYear(), ...[d.getMonth() + 1, d.getDate()].map((v) => String(v).padStart(2, "0"))].join("-");
}

// 后端按有记录的日期倒排。图表按本地日历补齐间隔，明细表只保留实际记录。
export function usageView(rows, days, today = localDate()) {
  const end = new Date(today + "T12:00:00");
  const index = new Map(rows.map((d) => [d.date, d]));
  const calendar = Array.from({ length: days }, (_, i) => {
    const date = localDate(end);
    end.setDate(end.getDate() - 1);
    return index.get(date) || {
      date, requests: 0, promptTokens: 0, completionTokens: 0, totalTokens: 0, cost: 0, rows: [],
    };
  });
  const usage = calendar.filter((d) => index.has(d.date));
  const totals = { requests: 0, prompt: 0, completion: 0, total: 0, cost: 0, estimated: false };
  const platforms = new Map();
  const models = new Map();
  for (const d of usage) {
    totals.requests += d.requests || 0;
    totals.prompt += d.promptTokens || 0;
    totals.completion += d.completionTokens || 0;
    totals.total += d.totalTokens || 0;
    totals.cost += d.cost || 0;
    totals.estimated ||= !!d.estimated;
    for (const r of d.rows || []) {
      const platform = r.platform || "其他";
      const model = r.model || "未知模型";
      const count = r.totalTokens || 0;
      platforms.set(platform, (platforms.get(platform) || 0) + count);
      models.set(model, (models.get(model) || 0) + count);
    }
  }
  const ranked = (map) => Array.from(map)
    .filter(([, v]) => v > 0)
    .sort((a, b) => b[1] - a[1]);
  const byPlatform = ranked(platforms).map(([id, value]) => ({
    id, name: PLAT_LABEL[id] || id, value, color: COLORS[id] || COLORS.other,
  }));
  const byModel = ranked(models).map(([name, value]) => ({ name, value }));
  return { today: calendar[0], usage, calendar, totals, byPlatform, byModel };
}

export const requestOK = (r) => !r.error && r.status >= 200 && r.status < 300;

export function requestStats(records) {
  const ok = records.filter(requestOK).length;
  const durations = records.filter(requestOK).map((r) => r.durationMs).filter(Number.isFinite);
  return {
    ok,
    errors: records.length - ok,
    rate: records.length ? (ok / records.length) * 100 : null,
    avgMs: durations.length ? Math.round(durations.reduce((a, b) => a + b, 0) / durations.length) : null,
  };
}

export function quotaOf(a) {
  const available = Number.isFinite(a.credits) && a.credits >= 0 ? a.credits : null;
  const used = a.quotaUsed > 0 ? a.quotaUsed
    : a.quotaTotal > 0 && available !== null ? Math.max(0, a.quotaTotal - available) : null;
  const total = a.quotaTotal > 0 ? a.quotaTotal : used !== null && available !== null ? used + available : null;
  return { available, used, total, pct: total && available !== null ? Math.min(100, available / total * 100) : null };
}

export function poolStats(accounts) {
  const known = accounts.filter((a) => quotaOf(a).available !== null);
  return {
    count: accounts.length, enabled: accounts.filter((a) => a.enabled).length,
    checked: accounts.filter((a) => a.todayCheckedIn).length,
    invalid: accounts.filter((a) => a.invalid).length,
    known: known.length, credits: known.length ? known.reduce((sum, a) => sum + a.credits, 0) : null,
  };
}

export function uptime(start, now = Date.now()) {
  const elapsed = Math.floor((now - Date.parse(start)) / 1000);
  if (!Number.isFinite(elapsed) || elapsed < 0) return "—";
  return [Math.floor(elapsed / 3600), Math.floor(elapsed / 60) % 60, elapsed % 60]
    .map((n) => String(n).padStart(2, "0")).join(":");
}

export const prettyNumber = (n) => Math.round(n).toLocaleString("en-US");
export const prettyCredit = (n) => n == null || n < 0 ? "—" : Number(fmtCredit(n)).toLocaleString("en-US");

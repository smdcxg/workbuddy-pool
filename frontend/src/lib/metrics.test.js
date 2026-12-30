import { test } from "node:test";
import assert from "node:assert/strict";
import { usageView, poolStats, quotaOf, requestStats, uptime } from "./metrics.js";

test("按自然日补齐跨月间隔，忽略区间外的记录和未来日期", () => {
  const { calendar, usage, totals, today } = usageView([
    { date: "2027-01-02", requests: 6 },
    { date: "2026-12-30", requests: 3 },
    { date: "2026-12-26", requests: 1 },
    { date: "2026-12-25", requests: 42 },
  ], 7, "2027-01-01");
  assert.equal(today.requests, 0);
  assert.equal(usage.length, 2);
  assert.equal(totals.requests, 4);
  assert.deepEqual(calendar.map((d) => d.requests), [0, 0, 3, 0, 0, 0, 1]);
});

test("合并跨平台的同名模型，保留估算和平台占比", () => {
  const rows = [
    { platform: "qoder", model: "llm", totalTokens: 11 },
    { platform: "workbuddy", model: "llm", totalTokens: 12 },
    { platform: "qoder", model: "other", totalTokens: 2 },
  ];
  const data = usageView([{ date: "2024-02-29", rows, estimated: true, totalTokens: 25,
    requests: 3, cost: 1.23, promptTokens: 15, completionTokens: 10 }], 7, "2024-03-01");
  assert.deepEqual(data.totals, { requests: 3, total: 25, cost: 1.23, prompt: 15, completion: 10, estimated: true });
  assert.deepEqual(data.byPlatform.map((p) => p.value), [13, 12]);
  assert.deepEqual(data.byModel.map((m) => m.value), [23, 2]);
});

test("零积分和未知积分分别展示，未知余额不能推导已用量", () => {
  assert.equal(poolStats([{ credits: -1 }]).credits, null);
  assert.equal(poolStats([{ credits: 0 }]).credits, 0);
  assert.equal(poolStats([{ credits: -1 }, { credits: 2.75 }]).credits, 2.75);
  assert.equal(quotaOf({ credits: -1, quotaTotal: 120 }).used, null);
  assert.equal(quotaOf({ credits: 0, quotaTotal: 120 }).used, 120);
  assert.equal(quotaOf({ credits: 9, quotaUsed: 1 }).pct, 90);
});

test("成功率和平均耗时只在有样本时显示", () => {
  assert.equal(requestStats([]).rate, null);
  const stats = requestStats([{ status: 200, durationMs: 130 }, { status: 200, error: "failed" }, { status: 429 }, { status: 200, durationMs: 150 }]);
  assert.deepEqual(stats, { ok: 2, errors: 2, rate: 50, avgMs: 140 });
});

test("运行计时超过一天后继续累计，开始时间缺失时不虚构运行时长", () => {
  assert.equal(uptime("", 0), "—");
  assert.equal(uptime("2026-01-01T00:00:00Z", Date.parse("2026-01-02T02:03:04Z")), "26:03:04");
});

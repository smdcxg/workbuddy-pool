import { useCallback, useEffect, useMemo, useState } from "react";
import { useApp } from "../lib/app-context.js";
import { Api } from "../lib/wails.js";
import { Stagger, StaggerItem, useReducedMotion } from "../lib/motion.jsx";
import AnimatedNumber from "../components/AnimatedNumber.jsx";
import RequestDetailModal from "../components/RequestDetail.jsx";
import { CHART_COLORS, ChartLegend, Donut, ModelBars, RequestsTrend, TokensTrend } from "../components/charts.jsx";
import { fmtCost, fmtCredit, fmtTokens, fmtWhen, shortId } from "../lib/format.js";

const PLAT_LABEL = { workbuddy: "WorkBuddy", qoder: "Qoder", trae: "Trae CN" };
const RANGES = [
  [7, "7 天"],
  [14, "14 天"],
  [30, "30 天"],
];

const clip = (s, n = 16) => (!s ? "" : s.length > n ? s.slice(0, n) + "…" : s);
const clockOf = (s) => String(s || "").split(" ").pop();
const snapAt = (s) => {
  if (!s) return "";
  const d = new Date(s);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleTimeString("zh-CN", { hour12: false });
};

const acctName = (a) => a.nickname || shortId(a.userId || a.id, 12);
const acctColor = (a) => CHART_COLORS[a.platform] || CHART_COLORS.series[0];
const acctKnown = (a) => a.credits >= 0;
const acctHasUsed = (a) => a.quotaUsed > 0 || a.quotaTotal > 0;
const acctLeft = (a) => (a.credits > 0 ? a.credits : 0);
const acctUsed = (a) =>
  a.quotaUsed > 0 ? a.quotaUsed : a.quotaTotal > 0 ? Math.max(0, a.quotaTotal - acctLeft(a)) : 0;
const acctPct = (a) => {
  if (!acctKnown(a) || !acctHasUsed(a)) return 0;
  const total = acctUsed(a) + acctLeft(a);
  return total > 0 ? Math.round((acctLeft(a) / total) * 100) : 0;
};
const acctRing = (a) => [
  { name: "已用", value: acctUsed(a), color: CHART_COLORS.used },
  { name: "可用", value: acctLeft(a), color: acctColor(a) },
];

function platTag(platform) {
  return (
    <span className={"plat-tag plat-" + platform}>
      <span className="plat-dot" />
      {PLAT_LABEL[platform] || platform || "未知"}
    </span>
  );
}

function statusTag(r) {
  if (r.error) return <span className="tag tag-danger">失败</span>;
  if (r.status >= 200 && r.status < 300) return <span className="tag tag-success">{r.status}</span>;
  if (r.status >= 400 && r.status < 500) return <span className="tag tag-warning">{r.status}</span>;
  return <span className="tag tag-danger">{r.status || "—"}</span>;
}

function checkinTag(a) {
  if (a.invalid) return <span className="tag tag-danger">凭据失效</span>;
  return a.todayCheckedIn ? (
    <span className="tag tag-success">已签到{a.streakDays ? ` · ${a.streakDays} 天` : ""}</span>
  ) : (
    <span className="tag">未签到</span>
  );
}

// 首次出现延迟：到点后才把数值交给补间，之后数值变化不再等待。
function useReady(delay = 0) {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => setReady(true), delay * 1000);
    return () => clearTimeout(t);
  }, [delay]);
  return ready;
}

function AcctRow({ a, delay, switching, onPick }) {
  const ready = useReady(delay);
  const known = acctKnown(a) && acctHasUsed(a);
  const total = acctUsed(a) + acctLeft(a);
  return (
    <button
      type="button"
      className="acct-row"
      onClick={() => onPick(a)}
      disabled={!!switching}
      title="点击切换为当前账号"
    >
      <span className="acct-line">
        {platTag(a.platform)}
        <span className="grow truncate">
          <span className="acct-name truncate">{acctName(a)}</span>
          <span className="mute" style={{ fontSize: "var(--fs-xs)" }}>
            {" "}
            {a.plan || "—"}
          </span>
        </span>
        {checkinTag(a)}
        <span className="acct-mini">
          已用{" "}
          <b>
            <AnimatedNumber
              value={acctHasUsed(a) ? acctUsed(a) : null}
              format={fmtCredit}
              placeholder="—"
              delay={delay}
            />
          </b>
        </span>
        <span className="acct-mini">
          可用{" "}
          <b>
            <AnimatedNumber value={acctKnown(a) ? acctLeft(a) : null} format={fmtCredit} placeholder="—" delay={delay} />
          </b>
        </span>
        <span className="acct-switch">{switching === a.id ? "切换中…" : "切换"}</span>
      </span>
      <span className="acct-bar-row">
        <span className="acct-bar">
          {known ? <i style={{ width: (ready ? acctPct(a) : 0) + "%", background: acctColor(a) }} /> : null}
        </span>
        <span className="acct-total">
          总量 <AnimatedNumber value={known ? total : null} format={fmtCredit} placeholder="—" delay={delay} />
        </span>
      </span>
    </button>
  );
}

export default function Overview() {
  const { st, refresh, go, notify } = useApp();
  const reduce = useReducedMotion();
  const [days, setDays] = useState(7);
  const [usage, setUsage] = useState([]);
  const [recent, setRecent] = useState([]);
  const [busy, setBusy] = useState("");
  const [switching, setSwitching] = useState("");
  const [detailId, setDetailId] = useState(null);

  const load = useCallback(async () => {
    try {
      const [u, r] = await Promise.all([Api.WorkBuddyUsage(days), Api.WorkBuddyRecentRequests()]);
      setUsage(u || []);
      setRecent(r || []);
    } catch (e) {
      // 网关未启动时可能拿不到，忽略即可
    }
  }, [days]);

  useEffect(() => {
    load();
  }, [load, st?.requests, st?.requestErrors]);

  const todayStr = new Date().toLocaleDateString("sv-SE");
  const today = useMemo(() => usage.find((d) => d.date === todayStr) || null, [usage, todayStr]);

  const accounts = st?.accounts || [];
  const checked = accounts.filter((a) => a.todayCheckedIn).length;
  const invalid = accounts.filter((a) => a.invalid).length;
  const current = accounts.find((a) => a.active) || null;
  const others = accounts.filter((a) => !a.active);

  const totals = useMemo(() => {
    const t = { requests: 0, prompt: 0, completion: 0, total: 0, cost: 0, estimated: false };
    usage.forEach((d) => {
      t.requests += d.requests || 0;
      t.prompt += d.promptTokens || 0;
      t.completion += d.completionTokens || 0;
      t.total += d.totalTokens || 0;
      t.cost += d.cost || 0;
      if (d.estimated) t.estimated = true;
    });
    return t;
  }, [usage]);

  const byPlatform = useMemo(() => {
    const acc = {};
    usage.forEach((d) =>
      (d.rows || []).forEach((r) => {
        acc[r.platform] = (acc[r.platform] || 0) + (r.totalTokens || 0);
      })
    );
    return Object.entries(acc)
      .filter(([, v]) => v > 0)
      .sort((a, b) => b[1] - a[1])
      .map(([k, v]) => ({ name: PLAT_LABEL[k] || k, value: v, color: CHART_COLORS[k] || CHART_COLORS.series[0] }));
  }, [usage]);

  const modelRows = useMemo(() => {
    const acc = {};
    usage.forEach((d) =>
      (d.rows || []).forEach((r) => {
        const cur = acc[r.model] || { name: r.model, value: 0, platform: r.platform };
        cur.value += r.totalTokens || 0;
        acc[r.model] = cur;
      })
    );
    return Object.values(acc)
      .filter((m) => m.value > 0)
      .sort((a, b) => b.value - a.value)
      .slice(0, 6)
      .map((m) => ({
        name: clip(m.name, 22),
        value: m.value,
        color: CHART_COLORS[m.platform] || CHART_COLORS.series[0],
      }));
  }, [usage]);

  const tokenMix = useMemo(
    () =>
      [
        { name: "输入", value: totals.prompt, color: CHART_COLORS.in },
        { name: "输出", value: totals.completion, color: CHART_COLORS.out },
      ].filter((d) => d.value > 0),
    [totals]
  );

  const reqMix = useMemo(() => {
    const ok = recent.filter((r) => !r.error && r.status >= 200 && r.status < 300).length;
    const err = recent.length - ok;
    return {
      ok,
      err,
      rate: recent.length ? Math.round((ok / recent.length) * 100) : 0,
      data: [
        { name: "成功", value: ok, color: CHART_COLORS.ok },
        { name: "失败", value: err, color: CHART_COLORS.err },
      ].filter((d) => d.value > 0),
    };
  }, [recent]);

  const avgTokens = totals.requests ? Math.round(totals.total / totals.requests) : 0;

  const refreshCredits = async () => {
    if (busy) return;
    setBusy("credits");
    try {
      await Api.WorkBuddyRefreshCredits();
      await refresh();
      notify("积分已刷新", "success");
    } catch (e) {
      notify("刷新积分失败：" + (e?.message || e), "error");
    } finally {
      setBusy("");
    }
  };

  const claimDaily = async () => {
    if (busy) return;
    setBusy("claim");
    try {
      const res = (await Api.WorkBuddyClaimDaily()) || [];
      const claimed = res.filter((r) => r.claimed).length;
      const already = res.filter((r) => r.already).length;
      const failed = res.filter((r) => r.error).length;
      await refresh();
      await load();
      notify(
        `领取完成：新领 ${claimed}，今日已领 ${already}${failed ? `，失败 ${failed}` : ""}`,
        failed ? "error" : "success"
      );
    } catch (e) {
      notify("一键领取失败：" + (e?.message || e), "error");
    } finally {
      setBusy("");
    }
  };

  const setActive = async (id, name) => {
    if (switching) return;
    setSwitching(id || "auto");
    try {
      await Api.WorkBuddySetActiveAccount(id);
      await refresh();
      notify(id ? `已切换到 ${name}` : "已恢复自动轮询", "success");
    } catch (e) {
      notify("切换账号失败：" + (e?.message || e), "error");
    } finally {
      setSwitching("");
    }
  };

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-title">总览</div>
          <div className="page-sub">
            {todayStr} · 签到 {checked}/{accounts.length} · 网关 {st?.running ? "运行中" : "已停止"}
          </div>
        </div>
        <div className="page-actions">
          <button className="btn" onClick={refreshCredits} disabled={!!busy}>
            {busy === "credits" ? "刷新中…" : "刷新积分"}
          </button>
          <button className="btn btn-primary" onClick={claimDaily} disabled={!!busy}>
            {busy === "claim" ? "领取中…" : "一键领取"}
          </button>
        </div>
      </div>

      <Stagger className="grid grid-4">
        <StaggerItem className="kpi">
          <div className="kpi-label">今日签到</div>
          <div className="kpi-value">
            <AnimatedNumber value={checked} delay={0.15} />
            <span className="kpi-unit">/ {accounts.length}</span>
          </div>
          <div className="kpi-foot">{invalid ? `${invalid} 个账号凭据失效` : "全部账号状态正常"}</div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">剩余积分</div>
          <div className="kpi-value">
            <AnimatedNumber value={st?.creditsTotal ?? 0} format={(v) => fmtCredit(v)} delay={0.23} />
          </div>
          <div className="kpi-foot">{st?.creditsKnown ?? 0} 个账号已查询</div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">今日请求</div>
          <div className="kpi-value">
            <AnimatedNumber value={today?.requests ?? 0} delay={0.31} />
          </div>
          <div className="kpi-foot">累计失败 {st?.requestErrors ?? 0} 次</div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">今日费用</div>
          <div className="kpi-value">
            <AnimatedNumber value={today?.cost ?? 0} format={(v) => fmtCost(v) || "0"} delay={0.39} />
          </div>
          <div className="kpi-foot">
            <AnimatedNumber value={today?.totalTokens || 0} format={fmtTokens} delay={0.47} /> tokens
            {today?.estimated ? " · ≈ 估算" : ""}
          </div>
        </StaggerItem>
      </Stagger>

      <div className="grid grid-sidebar">
        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">当前账号</div>
              <div className="card-sub">网关按当前账号所属平台选模型；点下面任意账号即可切换</div>
            </div>
            {current ? (
              <button
                className="btn btn-ghost btn-sm"
                onClick={() => setActive("", "")}
                disabled={!!switching}
                title="取消固定，恢复按平台自动轮询"
              >
                恢复自动轮询
              </button>
            ) : (
              <span className="tag">自动轮询</span>
            )}
          </div>

          {accounts.length === 0 ? (
            <div className="empty">
              <div className="empty-title">号池还是空的</div>
              <div>到「账号」页导入本机登录或粘贴导入</div>
              <button className="btn btn-primary btn-sm" onClick={() => go("accounts")}>
                去添加账号
              </button>
            </div>
          ) : (
            <div className="acct">
              {current ? (
                <div className="acct-current">
                  <div className="acct-top">
                    {platTag(current.platform)}
                    <div className="grow truncate">
                      <div className="acct-name truncate">{acctName(current)}</div>
                      <div className="mute" style={{ fontSize: "var(--fs-xs)" }}>
                        {current.plan || "—"}
                        {current.coolingSeconds > 0 ? ` · 冷却 ${current.coolingSeconds}s` : ""}
                        {snapAt(current.creditsAt) ? ` · 积分快照 ${snapAt(current.creditsAt)}` : ""}
                      </div>
                    </div>
                    {checkinTag(current)}
                    <span className="tag tag-primary">当前</span>
                  </div>
                  <div className="acct-body">
                    <div className="acct-ring">
                      <Donut
                        data={acctRing(current)}
                        height={128}
                        reduce={reduce}
                        delay={0.2}
                        centerValue={
                          acctKnown(current) && acctHasUsed(current) ? (
                            <AnimatedNumber
                              value={acctPct(current)}
                              format={(v) => Math.round(v) + "%"}
                              placeholder="—"
                              delay={0.2}
                            />
                          ) : (
                            "—"
                          )
                        }
                        centerLabel="可用"
                        fmt={fmtCredit}
                      />
                    </div>
                    <div className="stat-row">
                      <div className="stat">
                        <span className="stat-label">已用积分</span>
                        <span className="stat-value">
                          <AnimatedNumber
                            value={acctHasUsed(current) ? acctUsed(current) : null}
                            format={fmtCredit}
                            placeholder="—"
                            delay={0.28}
                          />
                        </span>
                      </div>
                      <div className="stat">
                        <span className="stat-label">可用积分</span>
                        <span className="stat-value">
                          <AnimatedNumber
                            value={acctKnown(current) ? acctLeft(current) : null}
                            format={fmtCredit}
                            placeholder="—"
                            delay={0.36}
                          />
                        </span>
                      </div>
                      <div className="stat">
                        <span className="stat-label">本周期总量</span>
                        <span className="stat-value">
                          <AnimatedNumber
                            value={acctKnown(current) && acctHasUsed(current) ? acctUsed(current) + acctLeft(current) : null}
                            format={fmtCredit}
                            placeholder="—"
                            delay={0.44}
                          />
                        </span>
                      </div>
                    </div>
                  </div>
                </div>
              ) : (
                <div className="notice notice-info">
                  当前没有固定账号，网关按平台可用性自动轮询。点下面任意账号即可固定使用它。
                </div>
              )}

              <div className="acct-list">
                {others.map((a, i) => (
                  <AcctRow
                    key={a.id}
                    a={a}
                    delay={0.35 + i * 0.09}
                    switching={switching}
                    onPick={(p) => setActive(p.id, acctName(p))}
                  />
                ))}
              </div>
            </div>
          )}
        </div>

        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">请求状态</div>
              <div className="card-sub">最近 {recent.length} 条记录</div>
            </div>
            <button className="btn btn-ghost btn-sm" onClick={() => go("usage")}>
              更多
            </button>
          </div>
          <Donut
            data={reqMix.data}
            height={150}
            reduce={reduce}
            delay={0.25}
            centerValue={
              recent.length ? (
                <AnimatedNumber value={reqMix.rate} format={(v) => Math.round(v) + "%"} placeholder="—" delay={0.25} />
              ) : (
                "—"
              )
            }
            centerLabel="成功率"
            fmt={(v) => `${v} 次`}
          />
          <ChartLegend
            items={[
              {
                label: "成功",
                color: CHART_COLORS.ok,
                value: <AnimatedNumber value={reqMix.ok} delay={0.33} />,
              },
              {
                label: "失败",
                color: CHART_COLORS.err,
                value: <AnimatedNumber value={reqMix.err} delay={0.41} />,
              },
            ]}
          />
          <div className="feed">
            <div className="feed-head">
              <span>最新请求</span>
              <span className="mute">时间 · 模型 · tokens</span>
            </div>
            {recent.length === 0 ? (
              <div className="mute" style={{ padding: "6px" }}>
                还没有请求记录
              </div>
            ) : (
              recent.map((r, i) => (
                <button
                  type="button"
                  className={"feed-row" + (r.id ? "" : " is-static")}
                  key={r.id || r.at + "|" + i}
                  title={r.id ? "点击查看请求 / 返回详情" : r.error || r.model}
                  onClick={() => {
                    if (r.id) setDetailId(r.id);
                  }}
                >
                  <span className="feed-at">{clockOf(r.at)}</span>
                  <span className="feed-model truncate">{r.model}</span>
                  <span className="feed-tok">
                    {r.totalTokens ? fmtTokens(r.totalTokens) + (r.estimated ? " ≈" : "") : "—"}
                  </span>
                  {statusTag(r)}
                </button>
              ))
            )}
          </div>
        </div>
      </div>

      <div className="grid grid-sidebar">
        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">Token 趋势</div>
              <div className="card-sub">近 {days} 天 · 按天堆叠</div>
            </div>
            <div className="seg">
              {RANGES.map(([n, label]) => (
                <button
                  key={n}
                  type="button"
                  className={"seg-item" + (days === n ? " on" : "")}
                  onClick={() => setDays(n)}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>
          <TokensTrend data={usage} height={220} reduce={reduce} delay={0.3} />
          <ChartLegend
            items={[
              {
                label: "输入",
                color: CHART_COLORS.in,
                value: <AnimatedNumber value={totals.prompt} format={fmtTokens} delay={0.38} />,
              },
              {
                label: "输出",
                color: CHART_COLORS.out,
                value: <AnimatedNumber value={totals.completion} format={fmtTokens} delay={0.46} />,
              },
            ]}
          />
        </div>

        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">Token 用量</div>
              <div className="card-sub">近 {days} 天 · 输入 / 输出占比</div>
            </div>
          </div>
          <Donut
            data={tokenMix}
            height={150}
            reduce={reduce}
            delay={0.32}
            centerValue={<AnimatedNumber value={totals.total} format={fmtTokens} placeholder="—" delay={0.32} />}
            centerLabel="总 token"
            fmt={fmtTokens}
          />
          <ChartLegend
            items={[
              {
                label: "输入",
                color: CHART_COLORS.in,
                value: <AnimatedNumber value={totals.prompt} format={fmtTokens} delay={0.4} />,
              },
              {
                label: "输出",
                color: CHART_COLORS.out,
                value: <AnimatedNumber value={totals.completion} format={fmtTokens} delay={0.48} />,
              },
            ]}
          />
          <div className="stat-row" style={{ marginTop: "var(--sp-3)" }}>
            <div className="stat">
              <span className="stat-label">今日</span>
              <span className="stat-value">
                <AnimatedNumber value={today?.totalTokens || 0} format={fmtTokens} delay={0.56} />
              </span>
            </div>
            <div className="stat">
              <span className="stat-label">平均每次</span>
              <span className="stat-value">
                <AnimatedNumber value={avgTokens} format={fmtTokens} delay={0.64} />
              </span>
            </div>
            <div className="stat">
              <span className="stat-label">请求数</span>
              <span className="stat-value">
                <AnimatedNumber value={totals.requests} delay={0.72} />
              </span>
            </div>
          </div>
        </div>
      </div>

      <div className="grid grid-3">
        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">模型 Top {modelRows.length}</div>
              <div className="card-sub">近 {days} 天 · 按 token 总量</div>
            </div>
          </div>
          <ModelBars data={modelRows} reduce={reduce} delay={0.3} />
        </div>

        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">每日请求</div>
              <div className="card-sub">近 {days} 天 · 请求次数</div>
            </div>
          </div>
          <RequestsTrend data={usage} height={200} reduce={reduce} delay={0.36} />
        </div>

        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">平台占比</div>
              <div className="card-sub">近 {days} 天 · 按 token 总量</div>
            </div>
          </div>
          <Donut
            data={byPlatform}
            height={180}
            reduce={reduce}
            delay={0.42}
            centerValue={<AnimatedNumber value={totals.total} format={fmtTokens} placeholder="—" delay={0.42} />}
            centerLabel="总 token"
            fmt={fmtTokens}
          />
          <ChartLegend
            items={byPlatform.map((d, i) => ({
              label: d.name,
              color: d.color,
              value: <AnimatedNumber value={d.value} format={fmtTokens} delay={0.5 + i * 0.08} />,
            }))}
          />
        </div>
      </div>

      <div className="grid grid-sidebar">
        <div className="card flush">
          <div className="card-head">
            <div>
              <div className="card-title">最近请求</div>
              <div className="card-sub">最近 {Math.min(recent.length, 8)} 条</div>
            </div>
            <button className="btn btn-ghost btn-sm" onClick={() => go("usage")}>
              查看全部
            </button>
          </div>
          {recent.length === 0 ? (
            <div className="empty">
              <div className="empty-title">还没有请求记录</div>
              <div>把客户端指向网关地址后即可看到</div>
            </div>
          ) : (
            <div className="table-wrap">
              <table className="grid">
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>模型</th>
                    <th>平台</th>
                    <th>账号</th>
                    <th>状态</th>
                    <th className="num">tokens</th>
                    <th className="num">耗时</th>
                  </tr>
                </thead>
                <tbody>
                  {recent.slice(0, 8).map((r, i) => (
                    <tr
                      key={r.id || r.at + "|" + i}
                      className={r.id ? "row-click" : ""}
                      title={r.id ? "点击查看请求 / 返回详情" : r.error || ""}
                      onClick={() => {
                        if (r.id) setDetailId(r.id);
                      }}
                    >
                      <td className="nowrap mute">{r.at}</td>
                      <td className="truncate" style={{ maxWidth: 180 }} title={r.model}>
                        {r.model}
                      </td>
                      <td>{r.platform ? platTag(r.platform) : <span className="mute">—</span>}</td>
                      <td className="nowrap mute">{r.account || "—"}</td>
                      <td title={r.error || ""}>{statusTag(r)}</td>
                      <td className="num">
                        {r.totalTokens ? fmtTokens(r.totalTokens) + (r.estimated ? " ≈" : "") : "—"}
                      </td>
                      <td className="num mute">{r.durationMs ? `${r.durationMs}ms` : "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">网关状态</div>
              <div className="card-sub">统一入口，聚合三平台模型</div>
            </div>
            <button className="btn btn-ghost btn-sm" onClick={() => go("gateway")}>
              打开
            </button>
          </div>
          <dl className="kv">
            <dt>状态</dt>
            <dd>
              <span className={"dot " + (st?.running ? "on" : "off")} /> {st?.running ? "运行中" : "已停止"}
            </dd>
            <dt>地址</dt>
            <dd className="mono truncate">{st?.baseURL || "—"}</dd>
            <dt>模型</dt>
            <dd>
              <AnimatedNumber value={st?.modelCount ?? 0} delay={0.6} /> 个
            </dd>
            <dt>最近请求</dt>
            <dd>{st?.lastRequestAt ? fmtWhen(st.lastRequestAt) : "—"}</dd>
            <dt>最近错误</dt>
            <dd className="truncate">{st?.lastChatError || st?.lastError || "—"}</dd>
          </dl>
          {st?.updateLatest ? (
            <div className="notice notice-info" style={{ marginTop: "var(--sp-3)" }}>
              发现新版本 v{st.updateLatest}
            </div>
          ) : null}
        </div>
      </div>

      <RequestDetailModal id={detailId} onClose={() => setDetailId(null)} />
    </div>
  );
}

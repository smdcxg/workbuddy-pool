import { useCallback, useEffect, useMemo, useState } from "react";
import { useApp } from "../lib/app-context.js";
import { Api } from "../lib/wails.js";
import { Stagger, StaggerItem, useReducedMotion } from "../lib/motion.jsx";
import AnimatedNumber from "../components/AnimatedNumber.jsx";
import RequestDetailModal from "../components/RequestDetail.jsx";
import { CHART_COLORS, ChartLegend, CostBars, Donut, TokensTrend } from "../components/charts.jsx";
import { fmtCost, fmtTokens } from "../lib/format.js";

const PLAT_LABEL = { workbuddy: "WorkBuddy", qoder: "Qoder", trae: "Trae CN" };
const RANGES = [
  [7, "7 天"],
  [14, "14 天"],
  [30, "30 天"],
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

export default function Usage() {
  const { st, notify } = useApp();
  const reduce = useReducedMotion();
  const [days, setDays] = useState(7);
  const [usage, setUsage] = useState([]);
  const [recent, setRecent] = useState([]);
  const [sel, setSel] = useState("");
  const [logFilter, setLogFilter] = useState("all");
  const [q, setQ] = useState("");
  const [busy, setBusy] = useState(false);
  const [detailId, setDetailId] = useState(null);

  const load = useCallback(async () => {
    setBusy(true);
    try {
      const [u, r] = await Promise.all([Api.WorkBuddyUsage(days), Api.WorkBuddyRecentRequests()]);
      setUsage(u || []);
      setRecent(r || []);
    } catch (e) {
      notify("读取用量失败：" + (e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  }, [days, notify]);

  useEffect(() => {
    load();
  }, [load]);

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

  const day = useMemo(() => usage.find((d) => d.date === sel) || usage[0] || null, [usage, sel]);

  const logs = useMemo(() => {
    const kw = q.trim().toLowerCase();
    return recent.filter((r) => {
      if (logFilter === "ok" && (r.error || !(r.status >= 200 && r.status < 300))) return false;
      if (logFilter === "err" && !r.error && r.status >= 200 && r.status < 300) return false;
      if (!kw) return true;
      return [r.model, r.native, r.account, r.platform].some((v) => (v || "").toLowerCase().includes(kw));
    });
  }, [recent, logFilter, q]);

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-title">用量</div>
          <div className="page-sub">
            近 {days} 天 · 请求 {totals.requests} 次 · {fmtTokens(totals.total)} tokens
            {totals.estimated ? " · 含估算" : ""}
          </div>
        </div>
        <div className="page-actions">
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
          <button className="btn" onClick={load} disabled={busy}>
            {busy ? "刷新中…" : "刷新"}
          </button>
        </div>
      </div>

      <Stagger className="grid grid-4">
        <StaggerItem className="kpi">
          <div className="kpi-label">请求</div>
          <div className="kpi-value">
            <AnimatedNumber value={totals.requests} />
            <span className="kpi-unit">次</span>
          </div>
          <div className="kpi-foot">累计失败 {st?.requestErrors ?? 0} 次</div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">输入 token</div>
          <div className="kpi-value">
            <AnimatedNumber value={totals.prompt} format={(v) => fmtTokens(v)} />
          </div>
          <div className="kpi-foot">提示词与上下文</div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">输出 token</div>
          <div className="kpi-value">
            <AnimatedNumber value={totals.completion} format={(v) => fmtTokens(v)} />
          </div>
          <div className="kpi-foot">模型生成内容</div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">费用估算</div>
          <div className="kpi-value">
            <AnimatedNumber value={totals.cost} format={(v) => fmtCost(v) || "0"} />
          </div>
          <div className="kpi-foot">{totals.cost > 0 ? "按网关页配置的单价计算" : "未配置单价"}</div>
        </StaggerItem>
      </Stagger>

      <div className="grid grid-sidebar">
        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">Token 趋势</div>
              <div className="card-sub">按天堆叠，输入 / 输出</div>
            </div>
          </div>
          <TokensTrend data={usage} height={220} reduce={reduce} />
          <ChartLegend
            items={[
              { label: "输入", color: CHART_COLORS.in, value: fmtTokens(totals.prompt) },
              { label: "输出", color: CHART_COLORS.out, value: fmtTokens(totals.completion) },
            ]}
          />
        </div>
        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title">平台占比</div>
              <div className="card-sub">按 token 总量</div>
            </div>
          </div>
          <Donut
            data={byPlatform}
            height={180}
            reduce={reduce}
            centerValue={fmtTokens(totals.total)}
            centerLabel="总 token"
            fmt={fmtTokens}
          />
          <ChartLegend items={byPlatform.map((d) => ({ label: d.name, color: d.color, value: fmtTokens(d.value) }))} />
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <div>
            <div className="card-title">费用趋势</div>
            <div className="card-sub">按天估算费用</div>
          </div>
        </div>
        <CostBars data={usage} height={180} reduce={reduce} />
      </div>

      <div className="grid grid-sidebar">
        <div className="card flush">
          <div className="card-head">
            <div>
              <div className="card-title">按天明细</div>
              <div className="card-sub">点击某一天查看当天模型分布</div>
            </div>
          </div>
          {usage.length === 0 ? (
            <div className="empty">
              <div className="empty-title">还没有用量数据</div>
              <div>把客户端指向网关后即可看到</div>
            </div>
          ) : (
            <div className="table-wrap">
              <table className="grid">
                <thead>
                  <tr>
                    <th>日期</th>
                    <th className="num">请求</th>
                    <th className="num">输入</th>
                    <th className="num">输出</th>
                    <th className="num">费用</th>
                  </tr>
                </thead>
                <tbody>
                  {usage.map((d) => (
                    <tr
                      key={d.date}
                      className={day?.date === d.date ? "is-selected" : ""}
                      style={{ cursor: "pointer" }}
                      onClick={() => setSel(d.date)}
                    >
                      <td className="mono nowrap">
                        {d.date}
                        {d.estimated ? <span className="mute"> ≈</span> : null}
                      </td>
                      <td className="num">{d.requests}</td>
                      <td className="num">{fmtTokens(d.promptTokens)}</td>
                      <td className="num">{fmtTokens(d.completionTokens)}</td>
                      <td className="num">{fmtCost(d.cost)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="card flush">
          <div className="card-head">
            <div>
              <div className="card-title">{day ? day.date : "当天"} 模型分布</div>
              <div className="card-sub">{day ? `${day.requests} 次请求` : "—"}</div>
            </div>
          </div>
          {!day || (day.rows || []).length === 0 ? (
            <div className="empty">
              <div className="empty-title">当天没有模型记录</div>
            </div>
          ) : (
            <div className="table-wrap">
              <table className="grid">
                <thead>
                  <tr>
                    <th>平台</th>
                    <th>模型</th>
                    <th className="num">请求</th>
                    <th className="num">tokens</th>
                    <th className="num">费用</th>
                  </tr>
                </thead>
                <tbody>
                  {(day.rows || []).map((r, i) => (
                    <tr key={r.platform + "|" + r.model + "|" + i}>
                      <td>{platTag(r.platform)}</td>
                      <td className="mono truncate" style={{ maxWidth: 170 }} title={r.model}>
                        {r.model}
                        {r.estimated ? <span className="mute"> ≈</span> : null}
                      </td>
                      <td className="num">{r.requests}</td>
                      <td className="num">{fmtTokens(r.totalTokens)}</td>
                      <td className="num">{fmtCost(r.cost)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>

      <div className="card flush">
        <div className="card-head">
          <div>
            <div className="card-title">请求记录</div>
            <div className="card-sub">
              最近 {recent.length} 条 · 显示 {logs.length} 条
            </div>
          </div>
          <div className="row" style={{ gap: "var(--sp-2)" }}>
            <div className="seg">
              {[
                ["all", "全部"],
                ["ok", "成功"],
                ["err", "失败"],
              ].map(([id, label]) => (
                <button
                  key={id}
                  type="button"
                  className={"seg-item" + (logFilter === id ? " on" : "")}
                  onClick={() => setLogFilter(id)}
                >
                  {label}
                </button>
              ))}
            </div>
            <input
              className="input"
              style={{ width: 200 }}
              placeholder="搜索模型 / 账号"
              value={q}
              onChange={(e) => setQ(e.target.value)}
            />
          </div>
        </div>
        {logs.length === 0 ? (
          <div className="empty">
            <div className="empty-title">没有匹配的请求记录</div>
          </div>
        ) : (
          <div className="table-wrap">
            <table className="grid">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>请求模型</th>
                  <th>原生模型</th>
                  <th>平台</th>
                  <th>账号</th>
                  <th>状态</th>
                  <th className="num">tokens</th>
                  <th className="num">耗时</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((r, i) => (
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
                    <td className="truncate mute" style={{ maxWidth: 160 }} title={r.native}>
                      {r.native || "—"}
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

      <RequestDetailModal id={detailId} onClose={() => setDetailId(null)} />
    </div>
  );
}

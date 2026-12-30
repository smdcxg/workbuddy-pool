import { useEffect, useMemo, useRef, useState } from "react";
import { Activity, ArrowDownToLine, ArrowUpFromLine, ChartColumn, CircleDollarSign, RefreshCw } from "lucide-react";
import { Stagger } from "../lib/motion.jsx";
import RequestDetailModal from "../components/RequestDetail.jsx";
import { DailyBars, ModelRanking, RangeSwitch, UsageCharts } from "../components/charts.jsx";
import { Metric, Sparkline } from "../components/Metrics.jsx";
import { fmtCost, fmtTokens } from "../lib/format.js";
import { COLORS, PLAT_LABEL, prettyNumber, requestOK } from "../lib/metrics.js";
import { useUsage } from "../lib/useUsage.js";

function platTag(platform) {
  return (
    <span className={"plat-tag plat-" + platform}>
      <span className="plat-dot" />
      {PLAT_LABEL[platform] || platform || "未知"}
    </span>
  );
}

function statusTag(r) {
  if (r.error) return <span className="tag tag-danger">{r.status || "失败"}</span>;
  if (r.status >= 200 && r.status < 300) return <span className="tag tag-success">{r.status}</span>;
  if (r.status >= 400 && r.status < 500) return <span className="tag tag-warning">{r.status}</span>;
  return <span className="tag tag-danger">{r.status || "—"}</span>;
}

export default function Usage() {
  const [days, setDays] = useState(7);
  const data = useUsage(days);
  const { usage, recent, totals, calendar, stats, busy, load, error, ready } = data;
  const requests = useRef(null);
  const jumpToLogs = useRef(new URLSearchParams(window.location.search).get("tab") === "requests");
  useEffect(() => {
    if (!busy && jumpToLogs.current) {
      jumpToLogs.current = false;
      requests.current?.scrollIntoView();
    }
  }, [busy]);
  const [sel, setSel] = useState("");
  const [logFilter, setLogFilter] = useState("all");
  const [q, setQ] = useState("");
  const [detailId, setDetailId] = useState(null);
  const day = useMemo(() => usage.find((d) => d.date === sel) || usage[0] || null, [usage, sel]);

  const logs = useMemo(() => {
    const kw = q.trim().toLowerCase();
    return recent.filter((r) => {
      if (logFilter === "ok" && !requestOK(r)) return false;
      if (logFilter === "err" && requestOK(r)) return false;
      if (!kw) return true;
      return [r.model, r.native, r.account, r.platform].some((v) => (v || "").toLowerCase().includes(kw));
    });
  }, [recent, logFilter, q]);

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-title">用量分析</div>
          <div className="page-sub">近 {days} 天{ready && ` · 共 ${prettyNumber(totals.total)} Token`}{totals.estimated && " · 含估算"}</div>
        </div>
        <div className="page-actions">
          <RangeSwitch days={days} onChange={setDays} />
          <button className="btn" onClick={load} disabled={busy}>
            <RefreshCw size={15} className={busy ? "spinning" : ""} />刷新
          </button>
        </div>
      </div>
      {error && <div className="notice notice-error" role="alert">{error}</div>}
      {!ready && busy && <div className="loading">正在读取用量…</div>}
      {ready && <>
      <Stagger className="grid grid-4">
        <Metric label="成功请求" icon={Activity} value={totals.requests} color={COLORS.trae}
          note={`日均 ${(totals.requests / days).toFixed(1)} 次`}>
          <Sparkline values={calendar.map((d) => d.requests).reverse()} title="成功请求趋势"/>
        </Metric>
        <Metric label="输入 Token" icon={ArrowDownToLine} value={totals.prompt} format={fmtTokens} color={COLORS.in}
          note={totals.total ? `占比 ${(100 * totals.prompt / totals.total).toFixed(1)}%` : "暂无用量"}>
          <Sparkline values={calendar.map((d) => d.promptTokens).reverse()} title="输入趋势" />
        </Metric>
        <Metric label="输出 Token" icon={ArrowUpFromLine} value={totals.completion} format={fmtTokens} color={COLORS.out}
          note={totals.total ? `占比 ${(100 * totals.completion / totals.total).toFixed(1)}%` : "暂无用量"}>
          <Sparkline values={calendar.map((d) => d.completionTokens).reverse()} title="输出趋势" />
        </Metric>
        <Metric label="估算费用" icon={CircleDollarSign} value={totals.cost || null} format={fmtCost} color="#ffb555"
          note={totals.cost ? "按已配置单价计算" : "暂无计费数据"}>
          <Sparkline values={calendar.map((d) => d.cost).reverse()} title="费用趋势" />
        </Metric>
      </Stagger>
      <UsageCharts data={data} days={days} />
      <div className="grid grid-2">
        <div className="card">
          <div className="card-head">
            <div className="card-title"><ChartColumn size={18}/>费用趋势</div>
            <span className="mute">近 {days} 天 · 每日估算</span>
          </div>
          {totals.cost ? <DailyBars data={calendar} cost /> : <div className="chart-empty">网关配置单价后可查看费用趋势</div>}
        </div>
        <ModelRanking data={data.byModel} days={days} />
      </div>
      <div className="grid grid-2 usage-details">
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

      <div className="card flush" ref={requests}>
        <div className="card-head">
          <div>
            <div className="card-title">请求记录</div>
            <div className="card-sub">
              最近 {recent.length} 条 · 成功 {stats.ok} · 失败 {stats.errors} · 显示 {logs.length} 条
              {stats.avgMs != null && ` · 成功请求平均耗时 ${stats.avgMs} ms`}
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

      </>}
      <RequestDetailModal id={detailId} onClose={() => setDetailId(null)} />
    </div>
  );
}

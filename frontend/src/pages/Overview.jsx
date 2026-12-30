import { useState } from "react";
import { Activity, ArrowRight, CalendarCheck2, ChartNoAxesColumn, Check, ChevronRight, Coins,
  Layers3, ListFilter, RefreshCw, UsersRound, Waypoints } from "lucide-react";
import { useApp } from "../lib/app-context.js";
import { Api } from "../lib/wails.js";
import { Stagger } from "../lib/motion.jsx";
import { acctLabel, fmtCost, fmtTokens, fmtWhen } from "../lib/format.js";
import { COLORS, PLAT_LABEL, poolStats, prettyCredit, prettyNumber, quotaOf, requestOK } from "../lib/metrics.js";
import { useUsage } from "../lib/useUsage.js";
import { DailyBars, ModelRanking, UsageCharts } from "../components/charts.jsx";
import RequestDetailModal from "../components/RequestDetail.jsx";
import GatewayPanel from "../components/GatewayPanel.jsx";
import { CreditBars, Metric, Sparkline } from "../components/Metrics.jsx";

function OverviewMetrics({ accounts, data }) {
  const { refresh, notify } = useApp();
  const [busy, setBusy] = useState(false);
  const pool = poolStats(accounts);
  const { today, calendar, ready } = data;
  const week = calendar.slice(0, 7).reverse();
  const refreshCredits = async () => {
    setBusy(true);
    try {
      await Api.WorkBuddyRefreshCredits();
      await refresh();
      notify("积分已刷新", "success");
    } catch (e) {
      notify("刷新积分失败，" + (e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  };
  return (
    <Stagger className="grid grid-4">
      <Metric label="已启用账号" icon={UsersRound} color={COLORS.in} value={pool.enabled} suffix={"/ " + pool.count}
        note={pool.count ? <><CalendarCheck2 size={13} />今日签到 {pool.checked} / {pool.count}</> : "暂无账号"}>
        {pool.count > 0 && <div className="mini-ring" title="今日签到进度">
          <svg viewBox="0 0 50 50">
            <circle cx="25" cy="25" r="21" stroke="var(--panel-3)" strokeWidth="4.5" fill="none" />
            <circle cx="25" cy="25" r="21" stroke="currentColor" strokeWidth="4.5" fill="none"
              strokeLinecap="round" pathLength="100" strokeDasharray={100 * pool.checked / pool.count + " 100"} />
          </svg>
          {pool.checked === pool.count ? <Check size={21} /> : <span>{Math.round(pool.checked / pool.count * 100)}%</span>}
        </div>}
      </Metric>
      <Metric label="剩余积分" icon={Coins} color="#ffb555" value={pool.credits} format={prettyCredit}
        action={<button className="icon-action" title="刷新积分" aria-label="刷新积分" onClick={refreshCredits} disabled={busy || !pool.count}>
          <RefreshCw size={13} className={busy ? "spinning" : ""} /></button>}
        note={busy ? "正在查询积分…" : `已查询 ${pool.known} 个账号`}>
        <CreditBars accounts={accounts} />
      </Metric>
      <Metric label="今日成功请求" icon={Activity} color={COLORS.trae} value={ready ? today.requests : null}
        note={ready ? "昨日 " + prettyNumber(calendar[1].requests) + " 次" : "—"}>
        <Sparkline values={week.map((d) => d.requests)} title="近 7 天成功请求数"/>
      </Metric>
      <Metric label="今日 Token" icon={Layers3} color={COLORS.out} value={ready ? today.totalTokens : null} format={fmtTokens}
        title={ready ? prettyNumber(today.totalTokens) + (today.estimated ? " · 含估算" : "") : "—"}
        note={<>估算费用 {today.cost > 0 ? fmtCost(today.cost) : "—"}</>}>
        <Sparkline values={week.map((d) => d.totalTokens)} title="近 7 天 Token 用量"/>
      </Metric>
    </Stagger>
  );
}

function AccountList({ accounts }) {
  const { st, go, notify, refresh } = useApp();
  const [switching, setSwitching] = useState("");
  const current = accounts.find((a) => a.id === st.activeAccountId);
  const sorted = current ? [current, ...accounts.filter((a) => a !== current)] : accounts;
  const select = async (a) => {
    setSwitching(a?.id || "auto");
    try {
      await Api.WorkBuddySetActiveAccount(a?.id || "");
      await refresh();
      notify(a ? "已切换到 " + acctLabel(a) : "已恢复自动轮询", "success");
    } catch (e) {
      notify("切换账号失败，" + (e?.message || e), "error");
    } finally {
      setSwitching("");
    }
  };
  return (
    <section className="card pool-panel">
      <div className="card-head">
        <div className="card-title"><Waypoints size={18} />账号池
          {st.activeAccountId ? <button className="btn btn-sm" onClick={() => select(null)} disabled={!!switching}>恢复自动轮询</button>
            : <span className="tag">自动轮询</span>}
        </div>
        <button className="text-link" onClick={() => go("accounts")}>管理账号 <ArrowRight /></button>
      </div>
      {!accounts.length ? (
        <div className="empty"><UsersRound size={26}/><strong>添加第一个账号</strong>
          <span>支持 WorkBuddy、Qoder 和 Trae CN</span>
          <button className="btn btn-primary" onClick={() => go("accounts")}>去添加账号</button>
        </div>
      ) : (
        <div className="pool-list">
          {sorted.map((a) => {
            const active = a === current;
            const { pct, used, total, available } = quotaOf(a);
            const detail = [a.plan, "已用 " + prettyCredit(used), "总量 " + prettyCredit(total),
              a.creditsAt && "更新时间 " + fmtWhen(a.creditsAt), a.streakDays && "连续签到 " + a.streakDays + " 天"].filter(Boolean).join(" · ");
            return (
              <button key={a.id} className={"pool-line" + (active ? " current" : "")} disabled={!!switching}
                title={(active ? "取消固定" : "设为当前账号") + " · " + detail}
                style={{ "--accent": COLORS[a.platform] }} onClick={() => select(active ? null : a)}>
                <span className="platform"><i />{PLAT_LABEL[a.platform] || a.platform}</span>
                <span className="truncate">{acctLabel(a)}</span>
                <span className="credit-cell">
                  <span>{prettyCredit(available)} <small>{total ? "/ " + prettyCredit(total) : ""}</small></span>
                  {pct != null && <span className="bar"><i style={{ width: pct + "%" }} /></span>}
                </span>
                <span className={a.invalid ? "bad" : a.todayCheckedIn && a.enabled ? "good" : "mute"}>
                  {a.invalid ? "凭据失效" : !a.enabled ? "已停用" : a.coolingSeconds > 0 ? "冷却中" : a.todayCheckedIn ? "已签到" : "未签到"}
                </span>
                <span className={active ? "tag tag-primary" : "swap"}>{switching === a.id ? "切换中" : active ? "当前" : "切换"}</span>
              </button>
            );
          })}
        </div>
      )}
    </section>
  );
}

function Requests({ data }) {
  const { go } = useApp();
  const [detailId, setDetailId] = useState(null);
  const { stats, recent } = data;
  return (
    <section className="card recent-panel">
      <div className="card-head">
        <div className="card-title"><ListFilter size={18} />最近请求</div>
        <button className="text-link" onClick={() => go("usage", "requests")}>查看全部 <ArrowRight /></button>
      </div>
      {!recent.length ? <div className="empty">
          <Activity size={26}/><strong>暂无请求记录</strong>
          <button className="text-link" onClick={() => go("gateway", "access")}>查看接入配置 <ArrowRight /></button>
        </div> : (
        <>
          <div className="recent-summary">
            <span>最近 {recent.length} 条</span><span className="good">成功 {stats.ok}</span>
            <span className={stats.errors ? "bad" : ""}>失败 {stats.errors}</span>
            <span>成功率 {stats.rate.toFixed(1)}%</span>
          </div>
          <div className="recent-list">
            {recent.slice(0, 12).map((r, i) => (
              <button className="request-line" key={r.id || i} title={r.error || r.model}
                onClick={() => setDetailId(r.id)} disabled={!r.id}>
                <i className={"dot " + (requestOK(r) ? "on" : "off")} />
                <span className="truncate">{r.model || "未知模型"}</span>
                <span className="mute">{r.totalTokens ? (r.estimated ? "≈ " : "") + fmtTokens(r.totalTokens) : r.status || "—"}</span>
                <time className="mute">{r.at?.split(" ").pop()}</time>
                <ChevronRight size={14} />
              </button>
            ))}
          </div>
        </>
      )}
      <RequestDetailModal id={detailId} onClose={() => setDetailId(null)} />
    </section>
  );
}

export default function Overview() {
  const { st, go } = useApp();
  const [days, setDays] = useState(7);
  const data = useUsage(days);
  const accounts = st.accounts || [];
  const invalid = accounts.filter((a) => a.invalid).length;
  const showCharts = data.hasHistory;
  const charts = <UsageCharts days={days} onChange={setDays} data={data} />;
  return (
    <div className="page">
      <GatewayPanel />
      {data.error && <div role="alert" className="notice notice-error">{data.error}<button className="btn btn-sm" onClick={data.load}>重试</button></div>}
      {invalid > 0 && <div className="notice notice-warn">{invalid} 个账号凭据失效<button className="text-link" onClick={() => go("accounts")}>前往处理 <ArrowRight/></button></div>}
      <OverviewMetrics accounts={accounts} data={data} />
      {showCharts && charts}
      <div className="grid grid-sidebar">
        <AccountList accounts={accounts} />
        <Requests data={data} />
      </div>
      {!showCharts && charts}
      {data.totals.requests > 0 && <div className="grid grid-2">
        <ModelRanking data={data.byModel} days={days} />
        <div className="card">
          <div className="card-head">
            <div className="card-title"><ChartNoAxesColumn size={18}/>每日成功请求</div>
            <span className="mute">近 {days} 天 · {prettyNumber(data.totals.requests)} 次</span>
          </div>
          <DailyBars data={data.calendar} />
        </div>
      </div>}
      {st.updateLatest && <button className="btn" onClick={() => go("system","about")}>发现新版本 v{st.updateLatest}</button>}
    </div>
  );
}

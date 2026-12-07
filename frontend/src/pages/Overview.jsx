import { useEffect, useState } from "react";
import { Api } from "../lib/wails.js";
import { fmtCredit } from "../lib/format.js";
import { motion, AnimatePresence, useReducedMotion, staggerContainer, fadeUp } from "../lib/motion.jsx";

export default function Overview({ st, logs, refresh, notify, go }) {
  const [creditsBusy, setCreditsBusy] = useState(false);
  const [claimBusy, setClaimBusy] = useState(false);
  const [pickBusy, setPickBusy] = useState("");
  const [recent, setRecent] = useState([]);
  const [usage, setUsage] = useState([]);
  const reduceMotion = useReducedMotion();
  const reqCount = (st.requests || 0) + (st.requestErrors || 0);

  useEffect(() => {
    let alive = true;
    Api.WorkBuddyRecentRequests()
      .then((r) => { if (alive && Array.isArray(r)) setRecent(r.slice(0, 20)); })
      .catch(() => {});
    Api.WorkBuddyUsage(7)
      .then((u) => { if (alive && Array.isArray(u)) setUsage(u); })
      .catch(() => {});
    return () => { alive = false; };
  }, [reqCount]);

  const accounts = Array.isArray(st.accounts) ? st.accounts : [];
  const invalidCount = accounts.filter((a) => a.invalid).length;
  const baseSum = accounts.reduce((s, a) => s + (a.baseCredits > 0 ? a.baseCredits : 0), 0);
  const benefitSum = accounts.reduce((s, a) => s + (a.benefitCredit > 0 ? a.benefitCredit : 0), 0);
  const activeId = st.activeAccountId || "";
  const activeAcc = accounts.find((a) => a.id === activeId);
  // 只统计「总量 ≥ 剩余」的账号，避免平台奖励没有总量时算出负数已用。
  const quotaAccounts = accounts.filter((a) => a.credits >= 0 && a.quotaTotal > 0 && a.quotaTotal + 0.001 >= a.credits);
  const quotaTotalSum = quotaAccounts.reduce((s, a) => s + a.quotaTotal, 0);
  const quotaUsedSum = quotaAccounts.reduce((s, a) => s + (a.quotaUsed || 0), 0);
  const totalReq = (st.requests || 0) + (st.requestErrors || 0);
  const successRate = totalReq > 0 ? Math.round(((st.requests || 0) / totalReq) * 100) : null;
  const lastReqAt = st.lastRequestAt ? new Date(st.lastRequestAt) : null;
  const lastReqText = lastReqAt && !Number.isNaN(lastReqAt.getTime())
    ? lastReqAt.toLocaleTimeString("zh-CN", { hour12: false })
    : "—";
  const reqByAcc = st.requestsByAccount || {};
  const reqChips = accounts
    .map((a) => ({ a, n: reqByAcc[a.id] || 0 }))
    .filter((x) => x.n > 0)
    .sort((x, y) => y.n - x.n);

  const platformStats = ["workbuddy", "qoder", "trae"].map((p) => {
    const list = accounts.filter((a) => (a.platform || "workbuddy") === p);
    const known = list.filter((a) => a.credits >= 0);
    return {
      platform: p,
      label: p === "qoder" ? "Qoder" : p === "trae" ? "Trae" : "WorkBuddy",
      total: list.length,
      enabled: list.filter((a) => a.enabled).length,
      invalid: list.filter((a) => a.invalid).length,
      credits: known.reduce((s, a) => s + a.credits, 0),
      known: known.length,
    };
  });

  const refreshCredits = async () => {
    setCreditsBusy(true);
    try {
      const res = await Api.WorkBuddyRefreshCredits();
      await refresh();
      const known = (res || []).filter((c) => c.credits >= 0);
      const sum = known.reduce((s, c) => s + c.credits, 0);
      notify(res && res.length ? `积分已刷新：${known.length}/${res.length} 个账号，合计 ${fmtCredit(sum)}` : "号池为空");
    } catch (e) {
      notify("刷新积分失败: " + e);
    } finally {
      setCreditsBusy(false);
    }
  };

  const claimDaily = async () => {
    setClaimBusy(true);
    try {
      const res = await Api.WorkBuddyClaimDaily();
      await refresh();
      const list = res || [];
      const claimed = list.filter((r) => r.claimed);
      const already = list.filter((r) => r.already);
      const failed = list.filter((r) => r.error);
      const plus = claimed.reduce((s, r) => s + (r.credit || 0), 0);
      if (!list.length) notify("号池为空或没有可用账号");
      else notify(`领取完成：新领 ${claimed.length} 个（+${plus}），今日已领 ${already.length}` + (failed.length ? `，失败 ${failed.length}` : ""));
    } catch (e) {
      notify("领取失败: " + e);
    } finally {
      setClaimBusy(false);
    }
  };

  const recentLogs = (logs || []).slice(-6).reverse();

  const setCurrent = async (a) => {
    if (pickBusy) return;
    setPickBusy(a.id);
    try {
      await Api.WorkBuddySetActiveAccount(a.id);
      await refresh();
      notify(`已设为当前消耗：${a.nickname || shortUid(a.userId)}`);
    } catch (e) {
      notify("设置当前账号失败: " + e);
    } finally {
      setPickBusy("");
    }
  };

  return (
    <div className="dash">
      <div className="page-head">
        <h2>总览</h2>
        <span className="page-sub">网关状态、号池积分与今日签到一览</span>
        <span className="spacer" />
        <button disabled={creditsBusy} onClick={refreshCredits}>{creditsBusy ? "刷新中…" : "刷新积分"}</button>
        <button className="primary" disabled={claimBusy} onClick={claimDaily}>{claimBusy ? "领取中…" : "一键领取"}</button>
      </div>

      <motion.div className="kpi-grid" variants={staggerContainer} initial="initial" animate="animate">
        <motion.div className="kpi" variants={fadeUp} whileHover={reduceMotion ? undefined : { y: -3 }}>
          <span className="kpi-icon">◉</span>
          <div className="kpi-label">可用账号</div>
          <div className="kpi-value">{st.enabledCount || 0}<span className="muted" style={{ fontSize: 14 }}> / {st.accountCount || 0}</span></div>
          <div className="kpi-hint">
            冷却 {st.coolingCount || 0} · 失效 {invalidCount}
          </div>
        </motion.div>
        <motion.div className={"kpi" + (st.creditsKnown ? " accent" : "")} variants={fadeUp} whileHover={reduceMotion ? undefined : { y: -3 }}>
          <span className="kpi-icon">✦</span>
          <div className="kpi-label">剩余积分</div>
          <div className="kpi-value">{st.creditsKnown ? fmtCredit(st.creditsTotal) : "-"}</div>
          <div className="kpi-hint">
            {st.creditsKnown
              ? quotaTotalSum > 0
                ? `总量 ${fmtCredit(quotaTotalSum)} · 已用 ${fmtCredit(quotaUsedSum)}`
                : `基础 ${fmtCredit(baseSum)} · 平台奖励 ${fmtCredit(benefitSum)}`
              : "点「刷新积分」查询"}
          </div>
        </motion.div>
        <motion.div className="kpi" variants={fadeUp} whileHover={reduceMotion ? undefined : { y: -3 }}>
          <span className="kpi-icon">✓</span>
          <div className="kpi-label">今日签到</div>
          <div className="kpi-value">{st.checkedInToday || 0}<span className="muted" style={{ fontSize: 14 }}> / {st.enabledCount || 0}</span></div>
          <div className="kpi-hint">{st.autoCheckin ? "自动领取已开启" : "自动领取未开启"}</div>
        </motion.div>
        <motion.div className={"kpi" + (st.running ? " accent" : "")} variants={fadeUp} whileHover={reduceMotion ? undefined : { y: -3 }}>
          <span className="kpi-icon">⌁</span>
          <div className="kpi-label">网关状态</div>
          <div className={"kpi-value small"}>{st.running ? "运行中" : "已停止"}</div>
          <div className="kpi-hint mono">{st.running ? st.baseURL : st.addr || "127.0.0.1:8800"}</div>
        </motion.div>
      </motion.div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>平台分布</h3>
          <span className="spacer" />
          <span className="muted" style={{ fontSize: 11 }}>模型按同名合并，置顶账号决定实际调用平台</span>
        </div>
        <motion.div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))", gap: 10 }} variants={staggerContainer} initial="initial" animate="animate">
          {platformStats.map((p) => (
            <motion.div key={p.platform} className="acct-card" style={{ padding: 12 }} variants={fadeUp}>
              <div className="acct-head">
                <span className="acct-name">{p.label}</span>
                <span className={"tag " + (p.enabled > 0 ? "blue" : "")}>{p.enabled} 启用</span>
                {p.invalid > 0 ? <span className="tag yellow">{p.invalid} 失效</span> : null}
              </div>
              <div className="acct-nums">
                <div>
                  <div className="acct-remain">{p.known ? fmtCredit(p.credits) : "—"}</div>
                  <div className="acct-total">剩余积分{p.known ? ` · ${p.known} 个已查询` : ""}</div>
                </div>
                <div className="acct-used">账号 {p.total} 个</div>
              </div>
            </motion.div>
          ))}
        </motion.div>
      </div>

      <div className="card">
        <div className="req-stats">
          <div className="req-stat">
            <span className="req-label">成功请求</span>
            <span className="req-value">{st.requests || 0}</span>
          </div>
          <div className="req-stat">
            <span className="req-label">失败请求</span>
            <span className="req-value warn">{st.requestErrors || 0}</span>
          </div>
          <div className="req-stat">
            <span className="req-label">成功率</span>
            <span className="req-value">{successRate === null ? "—" : successRate + "%"}</span>
          </div>
          <div className="req-stat">
            <span className="req-label">最近请求</span>
            <span className="req-value small">{lastReqText}</span>
          </div>
          <span className="spacer" />
          <span className="muted" style={{ fontSize: 11 }}>本次运行 · 网关重启后重新计数</span>
        </div>
        {reqChips.length > 0 ? (
          <div className="req-account-chips">
            {reqChips.map(({ a, n }) => (
              <span className="chip blue" key={a.id}>{a.nickname || shortUid(a.userId)} · {n} 次</span>
            ))}
          </div>
        ) : (
          <div className="field-note" style={{ marginTop: 8 }}>
            还没有代理请求。把 IDE / 客户端指向 <span className="mono">{st.baseURL}</span> 后，这里会实时累计。
          </div>
        )}
        {st.lastChatError ? (
          <div className="acct-err" style={{ marginTop: 8 }} title={st.lastChatError}>最近失败原因：{st.lastChatError}</div>
        ) : null}
      </div>

      <div className="card" style={{ marginTop: 16 }}>
        <div className="toolbar" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>最近请求</h3>
          <span className="muted" style={{ fontSize: 12 }}>本次运行 · 最近 {recent.length} 条 · 含实际路由平台与 token 用量</span>
        </div>
        {recent.length === 0 ? (
          <div className="field-note">还没有请求记录。把客户端指向网关并发送一次对话后，这里会显示模型、平台、耗时与 tokens。</div>
        ) : (
          <div className="table-wrap" style={{ maxHeight: 280 }}>
            <table className="grid">
              <thead>
                <tr><th>时间</th><th>模型</th><th>平台</th><th>账号</th><th>状态</th><th>耗时</th><th>Tokens（输入/输出）</th></tr>
              </thead>
              <tbody>
                <AnimatePresence initial={false}>
                  {recent.map((r, i) => (
                    <motion.tr
                      key={`${r.at}-${r.model}-${i}`}
                      layout
                      initial={{ opacity: 0, y: 6 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0 }}
                      transition={{ duration: 0.22 }}
                    >
                      <td className="mono" style={{ fontSize: 11 }}>{r.at}</td>
                      <td>
                        <span title={r.native || r.model}>{r.model}</span>
                        {r.stream ? <span className="tag" style={{ marginLeft: 6 }}>流式</span> : null}
                      </td>
                      <td>{r.platform ? <span className={"tag " + (r.platform === "qoder" ? "green" : r.platform === "trae" ? "yellow" : "")}>{platformLabel(r.platform)}</span> : "-"}</td>
                      <td className="mono" style={{ fontSize: 11 }}>{r.account || "-"}</td>
                      <td>
                        {r.status === 200
                          ? <span className="tag green">200</span>
                          : <span className="tag yellow" title={r.error || ""}>{r.status || "失败"}</span>}
                      </td>
                      <td>{r.durationMs}ms</td>
                      <td>{r.totalTokens ? `${r.totalTokens}（${r.promptTokens || 0}/${r.completionTokens || 0}）` : "-"}</td>
                    </motion.tr>
                  ))}
                </AnimatePresence>
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="card" style={{ marginTop: 16 }}>
        <div className="toolbar" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>用量与费用</h3>
          <span className="muted" style={{ fontSize: 12 }}>近 7 天 · 单价在「设置 → 用量单价」配置，仅本地估算</span>
        </div>
        {usage.length === 0 ? (
          <div className="field-note">还没有 token 用量记录。成功请求后按天累计到这里（保存在数据目录 usage.json）。</div>
        ) : (
          <>
            <div className="stat-line" style={{ marginBottom: 12 }}>
              <div>
                <div className="stat-num" style={{ fontSize: 18 }}>{usage[0].requests}</div>
                <span className="muted">今日请求</span>
              </div>
              <div>
                <div className="stat-num" style={{ fontSize: 18 }}>{fmtTokens(usage[0].totalTokens)}</div>
                <span className="muted">今日 tokens</span>
              </div>
              <div>
                <div className="stat-num" style={{ fontSize: 18 }}>{fmtCost(usage[0].cost)}</div>
                <span className="muted">今日估算费用</span>
              </div>
              <div>
                <div className="stat-num" style={{ fontSize: 18 }}>{fmtCost(usage.reduce((s, d) => s + (d.cost || 0), 0))}</div>
                <span className="muted">近 7 天费用</span>
              </div>
            </div>
            <div className="table-wrap" style={{ maxHeight: 240 }}>
              <table className="grid">
                <thead>
                  <tr><th>平台</th><th>模型</th><th>请求</th><th>输入</th><th>输出</th><th>合计 tokens</th><th>估算费用</th></tr>
                </thead>
                <tbody>
                  {usage[0].rows.map((r, i) => (
                    <tr key={i}>
                      <td>{platformLabel(r.platform)}</td>
                      <td>{r.model}</td>
                      <td>{r.requests}</td>
                      <td>{r.promptTokens}</td>
                      <td>{r.completionTokens}</td>
                      <td>{r.totalTokens}</td>
                      <td>{fmtCost(r.cost)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="field-note" style={{ marginTop: 8 }}>
              近 7 天：{usage.reduce((s, d) => s + (d.requests || 0), 0)} 次请求 · {fmtTokens(usage.reduce((s, d) => s + (d.totalTokens || 0), 0))} tokens
            </div>
          </>
        )}
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 12 }}>
          <h3 style={{ margin: 0 }}>账号概览</h3>
          <span className={"tag " + (activeAcc ? "blue" : "")}>
            当前消耗：{activeAcc ? (activeAcc.nickname || shortUid(activeAcc.userId)) : "自动轮询"}
          </span>
          <span className="spacer" />
          <button onClick={() => go("accounts")}>切换 / 管理号池</button>
        </div>
        {accounts.length === 0 ? (
          <div className="empty" style={{ padding: 18 }}>
            号池为空。去「导入账号」从本机或粘贴内容导入。
            <div style={{ marginTop: 10 }}><button className="primary" onClick={() => go("import")}>去导入</button></div>
          </div>
        ) : (
          <motion.div className="acct-grid" variants={staggerContainer} initial="initial" animate="animate">
            {accounts.map((a) => (
              <AccountPanel
                key={a.id}
                a={a}
                current={a.id === activeId}
                reqs={reqByAcc[a.id] || 0}
                onPick={() => setCurrent(a)}
                pickBusy={pickBusy === a.id}
              />
            ))}
          </motion.div>
        )}
      </div>

      <div className="card" style={{ marginTop: 16 }}>
        <div className="toolbar" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>最近日志</h3>
          <span className="spacer" />
          <button onClick={() => go("logs")}>全部日志</button>
        </div>
        {recentLogs.length === 0 ? (
          <div className="empty" style={{ padding: 18 }}>暂无日志。</div>
        ) : (
          <div className="mono" style={{ fontSize: 12 }}>
            {recentLogs.map((l, i) => (
              <div className="log-line" key={i}>
                <span className="muted">{l.at}</span>{" "}
                <span className={"lv-" + l.level}>[{l.level}]</span> {l.msg}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

function shortUid(u) {
  if (!u) return "-";
  return u.length > 12 ? `${u.slice(0, 6)}…${u.slice(-4)}` : u;
}

function platformLabel(p) {
  if (p === "qoder") return "Qoder";
  if (p === "trae") return "Trae";
  if (p === "workbuddy") return "WorkBuddy";
  return p || "-";
}

function fmtTokens(n) {
  const v = Number(n) || 0;
  if (v >= 1e6) return (v / 1e6).toFixed(2).replace(/\.?0+$/, "") + "M";
  if (v >= 1e3) return (v / 1e3).toFixed(1).replace(/\.?0+$/, "") + "K";
  return String(v);
}

function fmtCost(v) {
  const n = Number(v) || 0;
  if (n <= 0) return "-";
  return (n >= 1 ? n.toFixed(2) : n.toFixed(4)).replace(/\.?0+$/, "");
}

// AccountPanel 用进度条展示单个账号的额度占用：剩余/总量/已用 + 积分构成。
function AccountPanel({ a, current, reqs, onPick, pickBusy }) {
  const reduceMotion = useReducedMotion();
  const known = a.credits >= 0;
  const total = a.quotaTotal > 0 ? a.quotaTotal : 0;
  const hasTotal = known && total > 0 && total + 0.001 >= a.credits;
  const used = a.quotaUsed > 0 ? a.quotaUsed : hasTotal ? Math.max(0, total - a.credits) : 0;
  const pct = hasTotal ? Math.max(0, Math.min(100, (a.credits / total) * 100)) : 0;
  const pctText = pct >= 99.95 ? "100%" : pct.toFixed(1) + "%";
  const status = a.invalid ? ["yellow", "失效"]
    : a.coolingSeconds > 0 ? ["yellow", `冷却 ${a.coolingSeconds}s`]
      : !a.enabled ? ["", "停用"] : null;
  return (
    <motion.div
      className={"acct-card" + (current ? " current" : "")}
      variants={fadeUp}
      whileHover={reduceMotion ? undefined : { y: -3 }}
      transition={{ type: "spring", stiffness: 320, damping: 26 }}
    >
      <div className="acct-head">
        <span className="acct-name" title={a.userId}>{a.nickname || shortUid(a.userId)}</span>
        <span className={"tag " + (a.platform === "qoder" ? "green" : a.platform === "trae" ? "yellow" : "")}>{a.platform === "qoder" ? (a.region === "intl" ? "Qoder 国际" : "Qoder CN") : a.platform === "trae" ? "Trae CN" : "WorkBuddy"}</span>
        {current ? <span className="tag blue">当前</span> : null}
        {status ? <span className={"tag " + status[0]}>{status[1]}</span> : null}
        {!current && a.enabled ? (
          <button
            type="button"
            className="acct-pick"
            title="设为当前消耗账号"
            disabled={pickBusy}
            onClick={onPick}
          >
            <span className="acct-pick-icon">⚑</span>{pickBusy ? "设置中…" : "设为当前"}
          </button>
        ) : null}
      </div>
      <div className="acct-sub">
        <span className="mono">{shortUid(a.userId)}</span>
        <span className="acct-plan">{a.plan || (a.isPaid ? "付费" : "免费")}</span>
      </div>

      <div className="acct-nums">
        <div>
          <div className="acct-remain">{known ? fmtCredit(a.credits) : "—"}</div>
          <div className="acct-total">剩余{hasTotal ? ` / 总量 ${fmtCredit(total)}` : ""}</div>
        </div>
        <div className="acct-used">
          {known ? (hasTotal ? `已用 ${fmtCredit(used)}` : "未提供总量") : (a.creditsErr ? "查询失败" : "未查询")}
          {a.creditsErr ? <div className="acct-err" title={a.creditsErr}>刷新积分重试</div> : null}
        </div>
      </div>

      {hasTotal ? (
        <>
          <div className="quota-bar" title={`剩余 ${fmtCredit(a.credits)} / 总量 ${fmtCredit(total)}`}>
            <div className="quota-remain" style={{ width: pct + "%" }} />
          </div>
          <div className="quota-legend">
            <span>已用 {fmtCredit(used)}</span>
            <span>{pctText} 可用</span>
          </div>
        </>
      ) : null}

      <div className="chip-row">
        {a.baseCredits > 0 ? <span className="chip blue">基础 {fmtCredit(a.baseCredits)}</span> : null}
        {a.benefitCredit > 0 ? <span className="chip green">平台奖励 {fmtCredit(a.benefitCredit)}</span> : null}
        {a.bonusCredits > 0 ? <span className="chip">赠送 {fmtCredit(a.bonusCredits)}</span> : null}
        {a.addonCredits > 0 ? <span className="chip">加购 {fmtCredit(a.addonCredits)}</span> : null}
        {!known ? <span className="chip">积分未查询</span> : null}
      </div>

      <div className="acct-foot">
        <span className={"tag " + (a.todayCheckedIn ? "blue" : "yellow")}>
          {a.todayCheckedIn ? `已签到${a.streakDays > 0 ? ` · ${a.streakDays}天` : ""}` : "未签到"}
        </span>
        <span>{a.proxy ? "独立代理出口" : "直连"}</span>
        {reqs > 0 ? <span>请求 {reqs} 次</span> : null}
        <span className="spacer" />
        <span>凭据 {(a.accessTTLDays || 0).toFixed(1)}d</span>
      </div>
    </motion.div>
  );
}

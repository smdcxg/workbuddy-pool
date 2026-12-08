import { useEffect, useState } from "react";
import { Api } from "../lib/wails.js";
import { fmtCredit, fmtTokens, fmtCost } from "../lib/format.js";
import { motion, AnimatePresence, useReducedMotion, staggerContainer, fadeUp } from "../lib/motion.jsx";
import { Modal } from "../components/ovcharts.jsx";
import { CreditsDonut, UsageBars, TokensTrend, SuccessDonut } from "../components/charts.jsx";
import AnimatedNumber from "../components/AnimatedNumber.jsx";

const PLATFORM_COLORS = { workbuddy: "#4f8cff", qoder: "#34d399", trae: "#fbbf24" };

export default function Overview({ st, logs, refresh, notify, go }) {
  const [creditsBusy, setCreditsBusy] = useState(false);
  const [claimBusy, setClaimBusy] = useState(false);
  const [pickBusy, setPickBusy] = useState("");
  const [recent, setRecent] = useState([]);
  const [usage, setUsage] = useState([]);
  const [modal, setModal] = useState("");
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
    <div className="dash dash-tight">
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
          <div className="kpi-value"><AnimatedNumber value={st.enabledCount || 0} /><span className="muted" style={{ fontSize: 14 }}> / {st.accountCount || 0}</span></div>
          <div className="kpi-hint">
            冷却 {st.coolingCount || 0} · 失效 {invalidCount}
          </div>
        </motion.div>
        <motion.div className={"kpi" + (st.creditsKnown ? " accent" : "")} variants={fadeUp} whileHover={reduceMotion ? undefined : { y: -3 }}>
          <span className="kpi-icon">✦</span>
          <div className="kpi-label">剩余积分</div>
          <div className="kpi-value"><AnimatedNumber value={st.creditsKnown ? st.creditsTotal : null} format={fmtCredit} /></div>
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
          <div className="kpi-value"><AnimatedNumber value={st.checkedInToday || 0} /><span className="muted" style={{ fontSize: 14 }}> / {st.enabledCount || 0}</span></div>
          <div className="kpi-hint">{st.autoCheckin ? "自动领取已开启" : "自动领取未开启"}</div>
        </motion.div>
        <motion.div className={"kpi" + (st.running ? " accent" : "")} variants={fadeUp} whileHover={reduceMotion ? undefined : { y: -3 }}>
          <span className="kpi-icon">⌁</span>
          <div className="kpi-label">网关状态</div>
          <div className={"kpi-value small"}>{st.running ? "运行中" : "已停止"}</div>
          <div className="kpi-hint mono">{st.running ? st.baseURL : st.addr || "127.0.0.1:8800"}</div>
        </motion.div>
      </motion.div>

      <div className="ov-row2">
        <motion.div className="card ov-card" variants={fadeUp}>
          <div className="ov-card-head">
            <h3>平台分布</h3>
            <span className="spacer" />
            <span className="muted" style={{ fontSize: 10 }}>按剩余积分</span>
          </div>
          <div className="ov-split">
            <CreditsDonut
              data={platformStats.map((p) => ({ name: p.label, value: p.known ? p.credits : 0, enabled: p.enabled, total: p.total }))}
              centerTop={<AnimatedNumber value={st.creditsKnown ? st.creditsTotal : null} format={fmtCredit} placeholder="—" />}
              centerSub="剩余积分"
            />
            <div className="ov-legend">
              {platformStats.map((p) => (
                <div className="ov-legend-row" key={p.platform} title={`${p.label}：已启用 ${p.enabled} / 共 ${p.total} 个账号`}>
                  <span className="dot-square" style={{ background: PLATFORM_COLORS[p.platform] }} />
                  <span className="ov-legend-name">{p.label}</span>
                  <span className="spacer" />
                  <span className="mono"><AnimatedNumber value={p.known ? p.credits : null} format={fmtCredit} placeholder="—" /></span>
                </div>
              ))}
            </div>
          </div>
        </motion.div>

        <motion.div className="card ov-card" variants={fadeUp}>
          <div className="ov-card-head">
            <h3>用量与费用</h3>
            <span className="spacer" />
            <button style={{ padding: "2px 8px", fontSize: 11 }} onClick={() => setModal("usage")}>用量明细</button>
          </div>
          <AnimatePresence mode="wait" initial={false}>
            {usage.length === 0 ? (
              <motion.div
                key="empty"
                className="field-note"
                style={{ margin: "auto 0" }}
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
              >
                还没有 token 用量记录，成功请求后按天累计。
              </motion.div>
            ) : (
              <motion.div
                key="data"
                initial={{ opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.3 }}
              >
                <div className="ov-mini-stats">
                  <div><div className="n"><AnimatedNumber value={usage[0].requests} /></div><div className="l">今日请求</div></div>
                  <div><div className="n">{usage[0].estimated ? "≈" : ""}<AnimatedNumber value={usage[0].promptTokens} format={fmtTokens} /></div><div className="l">输入 tokens</div></div>
                  <div><div className="n">{usage[0].estimated ? "≈" : ""}<AnimatedNumber value={usage[0].completionTokens} format={fmtTokens} /></div><div className="l">输出 tokens</div></div>
                  <div><div className="n"><AnimatedNumber value={usage[0].cost > 0 ? usage[0].cost : null} format={fmtCost} /></div><div className="l">费用</div></div>
                </div>
                <TokensTrend
                  reduce={reduceMotion}
                  data={[...usage].reverse().map((d) => ({
                    date: d.date.slice(5),
                    total: d.totalTokens,
                    requests: d.requests,
                    cost: d.cost,
                    estimated: d.estimated,
                  }))}
                />
                <div className="ov-foot-note">
                  近 7 天 {usage.reduce((s, d) => s + d.requests, 0)} 次 · {usage.some((d) => d.estimated) ? "≈" : ""}{fmtTokens(usage.reduce((s, d) => s + d.totalTokens, 0))} tokens · 费用 {usage.some((d) => d.estimated) ? "≈" : ""}{fmtCost(usage.reduce((s, d) => s + d.cost, 0))}
                  {usage.some((d) => d.estimated) ? "（≈ 为上游未返回 usage 时按模型分词器比例估算，不含平台模板开销）" : ""}
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </motion.div>

        <motion.div className="card ov-card" variants={fadeUp}>
          <div className="ov-card-head">
            <h3>请求统计</h3>
            <span className="spacer" />
            <button style={{ padding: "2px 8px", fontSize: 11 }} onClick={() => setModal("recent")}>最近请求</button>
          </div>
          <div className="ov-req">
            <SuccessDonut
              success={st.requests || 0}
              fail={st.requestErrors || 0}
              reduce={reduceMotion}
              label={<AnimatedNumber value={successRate} format={(v) => (v >= 99.95 ? "100%" : v.toFixed(1) + "%")} placeholder="—" />}
            />
            <div className="ov-req-nums">
              <div><b><AnimatedNumber value={st.requests || 0} /></b>成功</div>
              <div><b><AnimatedNumber value={st.requestErrors || 0} /></b>失败</div>
              <div><b className="mono" style={{ fontSize: 13 }}>{lastReqText}</b>最近请求</div>
              <div><b><AnimatedNumber value={st.coolingCount || 0} /></b>冷却账号</div>
            </div>
          </div>
          {st.lastChatError ? <div className="acct-err" style={{ marginTop: 8 }} title={st.lastChatError}>最近失败：{st.lastChatError}</div> : null}
        </motion.div>
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 8 }}>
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


      <AnimatePresence>
        {modal === "recent" ? (
          <Modal title="最近请求" wide onClose={() => setModal("")}>
            {recent.length === 0 ? (
              <div className="field-note">还没有请求记录。把客户端指向网关并发送一次对话后，这里会显示模型、平台、耗时与 tokens。</div>
            ) : (
              <div className="table-wrap" style={{ maxHeight: "62vh" }}>
                <table className="grid">
                  <thead>
                    <tr><th>时间</th><th>模型</th><th>平台</th><th>账号</th><th>状态</th><th>耗时</th><th>Tokens（输入/输出）</th></tr>
                  </thead>
                  <tbody>
                    {recent.map((r, i) => (
                      <tr key={`${r.at}-${r.model}-${i}`}>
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
                        <td>{r.totalTokens ? `${r.estimated ? "≈" : ""}${r.totalTokens}（${r.promptTokens || 0}/${r.completionTokens || 0}）` : "-"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Modal>
        ) : null}
        {modal === "usage" ? (
          <Modal title="用量与费用明细" wide onClose={() => setModal("")}>
            {usage.length === 0 ? (
              <div className="field-note">还没有 token 用量记录。成功请求后按天累计到 usage.json。</div>
            ) : (
              <div className="usage-scroll" style={{ maxHeight: "62vh" }}>
                <div style={{ padding: "2px 2px 12px" }}>
                  <UsageBars
                    height={180}
                    reduce={reduceMotion}
                    data={[...usage].reverse().map((d) => ({
                      date: d.date.slice(5),
                      input: d.promptTokens,
                      output: d.completionTokens,
                      total: d.totalTokens,
                      requests: d.requests,
                      cost: d.cost,
                      estimated: d.estimated,
                    }))}
                  />
                  <div className="ov-legend-inline">
                    <span><span className="dot-square" style={{ background: "#4f8cff", marginRight: 4 }} />输入</span>
                    <span><span className="dot-square" style={{ background: "#34d399", marginRight: 4 }} />输出</span>
                    <span style={{ flex: 1 }} />
                    <span>柱高=当日 tokens</span>
                  </div>
                </div>
                {usage.map((d) => (
                  <div className="usage-day" key={d.date}>
                    <div className="usage-day-head">
                      <span className="d mono">{d.date}</span>
                      <span>{d.requests} 次</span>
                      <span>{d.estimated ? "≈" : ""}{fmtTokens(d.totalTokens)} tokens</span>
                      <span>费用 {fmtCost(d.cost)}</span>
                      <span className="spacer" />
                      <span className="muted">输入 {d.promptTokens} / 输出 {d.completionTokens}</span>
                    </div>
                    <table className="grid">
                      <thead>
                        <tr><th>平台</th><th>模型</th><th>请求</th><th>输入</th><th>输出</th><th>合计 tokens</th><th>估算费用</th></tr>
                      </thead>
                      <tbody>
                        {d.rows.map((r, i) => (
                          <tr key={i}>
                            <td>{platformLabel(r.platform)}</td>
                            <td>{r.model}</td>
                            <td>{r.requests}</td>
                            <td>{r.promptTokens}</td>
                            <td>{r.completionTokens}</td>
                            <td>{r.estimated ? "≈" : ""}{r.totalTokens}</td>
                            <td>{fmtCost(r.cost)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                ))}
              </div>
            )}
          </Modal>
        ) : null}
      </AnimatePresence>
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
            <span className="acct-pick-icon">{pickBusy ? "…" : "⚑"}</span>
          </button>
        ) : null}
      </div>
      <div className="acct-sub">
        <span className="mono">{shortUid(a.userId)}</span>
        <span className="acct-plan">{a.plan || (a.isPaid ? "付费" : "免费")}</span>
      </div>

      <div className="acct-nums">
        <div>
          <div className="acct-remain" title={[a.baseCredits>0?`基础 ${fmtCredit(a.baseCredits)}`:"", a.benefitCredit>0?`平台奖励 ${fmtCredit(a.benefitCredit)}`:"", a.bonusCredits>0?`赠送 ${fmtCredit(a.bonusCredits)}`:"", a.addonCredits>0?`加购 ${fmtCredit(a.addonCredits)}`:""].filter(Boolean).join(" · ")}><AnimatedNumber value={known ? a.credits : null} format={fmtCredit} placeholder="—" /></div>
          <div className="acct-total">剩余{hasTotal ? ` / 总量 ${fmtCredit(total)}` : ""}</div>
        </div>
        <div className="acct-used">
          {known ? (hasTotal ? <>已用 <AnimatedNumber value={used} format={fmtCredit} /></> : "未提供总量") : (a.creditsErr ? "查询失败" : "未查询")}
          {a.creditsErr ? <div className="acct-err" title={a.creditsErr}>刷新积分重试</div> : null}
        </div>
      </div>

      {hasTotal ? (
        <>
          <div className="quota-bar" title={`剩余 ${fmtCredit(a.credits)} / 总量 ${fmtCredit(total)}`}>
            <div className="quota-remain" style={{ width: pct + "%" }} />
          </div>
          <div className="quota-legend">
            <span>已用 <AnimatedNumber value={used} format={fmtCredit} /></span>
            <span><AnimatedNumber value={pct} format={(v) => (v >= 99.95 ? "100%" : v.toFixed(1) + "%")} /> 可用</span>
          </div>
        </>
      ) : null}

      <div className="acct-foot">
        <span
          className={"tag " + (a.todayCheckedIn ? "blue" : "yellow")}
          title={a.todayCheckedIn ? "连续签到天数（Trae/Qoder 为本机记录）" : undefined}
        >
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

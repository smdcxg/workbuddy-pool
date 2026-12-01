import { useMemo, useState } from "react";
import { Api } from "../lib/wails.js";
import { fmtWhen, shortId, fmtCredit } from "../lib/format.js";

export default function Credits({ st, refresh, notify }) {
  const [creditsBusy, setCreditsBusy] = useState(false);
  const [checkinBusy, setCheckinBusy] = useState(false);
  const [claimBusy, setClaimBusy] = useState(false);

  const accounts = useMemo(() => (Array.isArray(st.accounts) ? st.accounts : []), [st.accounts]);
  const errorCount = accounts.filter((a) => a.creditsErr || a.checkinErr).length;
  const hasQoder = accounts.some((a) => a.platform === "qoder");
  const hasTrae = accounts.some((a) => a.platform === "trae");
  const baseSum = accounts.reduce((s, a) => s + (a.baseCredits > 0 ? a.baseCredits : 0), 0);
  const benefitSum = accounts.reduce((s, a) => s + (a.benefitCredit > 0 ? a.benefitCredit : 0), 0);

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

  const refreshCheckin = async () => {
    setCheckinBusy(true);
    try {
      const res = await Api.WorkBuddyCheckinStatus();
      await refresh();
      const checked = (res || []).filter((c) => c.todayCheckedIn).length;
      notify(res && res.length ? `签到状态已刷新：今日已领 ${checked}/${res.length}` : "号池为空");
    } catch (e) {
      notify("查询签到失败: " + e);
    } finally {
      setCheckinBusy(false);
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

  const setAuto = async (v) => {
    try {
      await Api.WorkBuddySetAutoCheckin(v);
      await refresh();
      notify(v ? "已开启每日自动领取" : "已关闭每日自动领取");
    } catch (e) {
      notify("操作失败: " + e);
    }
  };

  return (
    <div className="dash">
      <div className="page-head">
        <h2>积分与签到</h2>
        <span className="page-sub">逐号查询剩余积分、每日签到状态，可一键或自动领取</span>
      </div>

      <div className="kpi-grid">
        <div className={"kpi" + (st.creditsKnown ? " accent" : "")}>
          <span className="kpi-icon">✦</span>
          <div className="kpi-label">剩余积分合计</div>
          <div className="kpi-value">{st.creditsKnown ? fmtCredit(st.creditsTotal) : "-"}</div>
          <div className="kpi-hint">
            {st.creditsKnown
              ? (hasQoder || hasTrae)
                ? `WorkBuddy 基础 ${fmtCredit(baseSum)} · 奖励 ${fmtCredit(benefitSum)}（${[hasQoder ? "Qoder" : "", hasTrae ? "Trae" : ""].filter(Boolean).join(" / ")} 按配额计）`
                : `基础 ${fmtCredit(baseSum)} · 平台奖励 ${fmtCredit(benefitSum)}`
              : "尚未查询"}
          </div>
        </div>
        <div className="kpi">
          <span className="kpi-icon">✓</span>
          <div className="kpi-label">今日已领</div>
          <div className="kpi-value">{st.checkedInToday || 0}<span className="muted" style={{ fontSize: 14 }}> / {st.enabledCount || 0}</span></div>
          <div className="kpi-hint">{st.autoCheckin ? "自动领取运行中" : "自动领取未开启"}</div>
        </div>
        <div className="kpi">
          <span className="kpi-icon">◷</span>
          <div className="kpi-label">查询异常</div>
          <div className="kpi-value">{errorCount}</div>
          <div className="kpi-hint">积分或签到查询失败的账号</div>
        </div>
        <div className="kpi">
          <span className="kpi-icon">↻</span>
          <div className="kpi-label">自动领取</div>
          <div className={"kpi-value small"}>{st.autoCheckin ? "已开启" : "未开启"}</div>
          <div className="kpi-hint">每 30 分钟检查一次</div>
        </div>
      </div>

      <div className="card">
        <div className="toolbar">
          <button disabled={creditsBusy} onClick={refreshCredits}>{creditsBusy ? "刷新中…" : "刷新积分"}</button>
          <button disabled={checkinBusy} onClick={refreshCheckin}>{checkinBusy ? "查询中…" : "刷新签到状态"}</button>
          <button className="primary" disabled={claimBusy} onClick={claimDaily}>{claimBusy ? "领取中…" : "一键领取"}</button>
          <label className="muted" style={{ display: "flex", alignItems: "center", gap: 6, cursor: "pointer" }}>
            <input type="checkbox" checked={!!st.autoCheckin} onChange={(e) => setAuto(e.target.checked)} />
            每日自动领取
          </label>
        </div>
      </div>

      <div className="card">
        <h3>账号积分明细</h3>
        {accounts.length === 0 ? (
          <div className="empty" style={{ padding: 24 }}>号池为空。</div>
        ) : (
          <div className="table-wrap">
            <table className="grid">
              <thead>
                <tr>
                  <th>账号</th>
                  <th>UID</th>
                  <th>套餐</th>
                  <th>剩余积分</th>
                  <th>构成（基础 / 奖励）</th>
                  <th>连续签到</th>
                  <th>今日</th>
                  <th>最近查询</th>
                  <th>备注</th>
                </tr>
              </thead>
              <tbody>
                {accounts.map((a) => {
                  const err = a.creditsErr || a.checkinErr || "";
                  return (
                    <tr key={a.id}>
                      <td>
                        <span className={"tag " + (a.platform === "qoder" ? "green" : a.platform === "trae" ? "yellow" : "")} style={{ marginRight: 6 }}>
                          {a.platform === "qoder" ? (a.region === "intl" ? "Qoder 国际" : "Qoder CN") : a.platform === "trae" ? "Trae" : "WB"}
                        </span>
                        {a.nickname || "-"}
                      </td>
                      <td title={a.userId}>{shortId(a.userId, 8)}</td>
                      <td>{a.plan || <span className="muted">-</span>}{a.isPaid ? <span className="tag blue">付费</span> : null}</td>
                      <td>{a.credits >= 0 ? <span className={"tag " + (a.credits > 0 ? "blue" : "yellow")}>{fmtCredit(a.credits)}</span> : <span className="muted">-</span>}</td>
                      <td className="muted" style={{ fontSize: 12 }}>
                        {fmtCredit(a.baseCredits)}
                        {a.benefitCredit > 0 ? ` / ${fmtCredit(a.benefitCredit)}` : ""}
                        {a.bonusCredits > 0 ? ` / 赠 ${fmtCredit(a.bonusCredits)}` : ""}
                        {a.addonCredits > 0 ? ` / 购 ${fmtCredit(a.addonCredits)}` : ""}
                      </td>
                      <td>{a.streakDays > 0 ? `${a.streakDays} 天` : "-"}</td>
                      <td>
                        {a.todayCheckedIn ? <span className="tag blue">已领{a.dailyCredit > 0 ? ` +${a.dailyCredit}` : ""}</span>
                          : <span className="tag yellow">未领{a.dailyCredit > 0 ? ` +${a.dailyCredit}` : ""}</span>}
                      </td>
                      <td className="muted">{fmtWhen(a.creditsAt || a.checkinAt)}</td>
                      <td>{err ? <span className="tag yellow" title={err}>异常</span> : <span className="muted">正常</span>}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="card">
        <h3>说明</h3>
        <div className="field-note">
          · 「一键领取」先逐号查询签到状态，未领且活动有效才调用领取，重复领取由服务端幂等返回「今日已领取」。<br />
          · 积分会自动刷新：客户端启动时拉一次，之后每 5 分钟后台刷新，页面每 15 秒同步显示最新数字。<br />
          · 开启「每日自动领取」后，客户端启动 45 秒先跑一轮，之后每 30 分钟检查；开关会持久化到本客户端设置。<br />
          · 每号可设置独立代理，积分查询与领取都走该代理出口；Trae 的积分按其 entitlement 配额折算成同一口径。
        </div>
      </div>
    </div>
  );
}

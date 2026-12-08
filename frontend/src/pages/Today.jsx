import { useCallback, useEffect, useMemo, useState } from "react";
import { useApp } from "../lib/app-context.js";
import { Api } from "../lib/wails.js";
import { Stagger, StaggerItem, useReducedMotion } from "../lib/motion.jsx";
import AnimatedNumber from "../components/AnimatedNumber.jsx";
import { CHART_COLORS, ChartLegend, TokensTrend } from "../components/charts.jsx";
import { fmtCost, fmtCredit, fmtTokens, fmtWhen, shortId } from "../lib/format.js";

const PLAT_LABEL = { workbuddy: "WorkBuddy", qoder: "Qoder", trae: "Trae CN" };

function platTag(platform) {
  return (
    <span className={"plat-tag plat-" + platform}>
      <span className="plat-dot" />
      {PLAT_LABEL[platform] || platform || "未知"}
    </span>
  );
}

function statusTag(status) {
  if (!status) return <span className="tag tag-danger">失败</span>;
  if (status >= 200 && status < 300) return <span className="tag tag-success">{status}</span>;
  if (status >= 400 && status < 500) return <span className="tag tag-warning">{status}</span>;
  return <span className="tag tag-danger">{status}</span>;
}

export default function Today() {
  const { st, refresh, go, notify } = useApp();
  const reduce = useReducedMotion();
  const [usage, setUsage] = useState([]);
  const [recent, setRecent] = useState([]);
  const [busy, setBusy] = useState("");

  const load = useCallback(async () => {
    try {
      const [u, r] = await Promise.all([Api.WorkBuddyUsage(7), Api.WorkBuddyRecentRequests()]);
      setUsage(u || []);
      setRecent(r || []);
    } catch (e) {
      // 网关未启动时可能拿不到，忽略即可
    }
  }, []);

  useEffect(() => {
    load();
  }, [load, st?.requests, st?.requestErrors]);

  const todayStr = new Date().toLocaleDateString("sv-SE");
  const today = useMemo(() => usage.find((d) => d.date === todayStr) || null, [usage, todayStr]);

  const accounts = st?.accounts || [];
  const checked = accounts.filter((a) => a.todayCheckedIn).length;
  const invalid = accounts.filter((a) => a.invalid).length;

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
    try {
      await Api.WorkBuddySetActiveAccount(id);
      await refresh();
      notify(id ? `已固定使用 ${name}` : "已恢复自动轮询", "success");
    } catch (e) {
      notify("设置当前账号失败：" + (e?.message || e), "error");
    }
  };

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-title">今日</div>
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
            <AnimatedNumber value={checked} />
            <span className="kpi-unit">/ {accounts.length}</span>
          </div>
          <div className="kpi-foot">
            {invalid ? `${invalid} 个账号凭据失效` : "全部账号状态正常"}
          </div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">剩余积分</div>
          <div className="kpi-value">
            <AnimatedNumber value={st?.creditsTotal ?? 0} format={(v) => fmtCredit(v)} />
          </div>
          <div className="kpi-foot">{st?.creditsKnown ?? 0} 个账号已查询</div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">今日请求</div>
          <div className="kpi-value">
            <AnimatedNumber value={today?.requests ?? 0} />
          </div>
          <div className="kpi-foot">累计失败 {st?.requestErrors ?? 0} 次</div>
        </StaggerItem>
        <StaggerItem className="kpi">
          <div className="kpi-label">今日费用</div>
          <div className="kpi-value">
            <AnimatedNumber value={today?.cost ?? 0} format={(v) => fmtCost(v) || "0"} />
          </div>
          <div className="kpi-foot">
            {fmtTokens(today?.totalTokens || 0)} tokens{today?.estimated ? " · ≈ 估算" : ""}
          </div>
        </StaggerItem>
      </Stagger>

      <div className="grid grid-sidebar">
        <div className="card flush">
          <div className="card-head">
            <div>
              <div className="card-title">今日领取明细</div>
              <div className="card-sub">各账号签到状态与剩余积分</div>
            </div>
            <button className="btn btn-ghost btn-sm" onClick={() => go("accounts")}>
              管理账号
            </button>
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
            <div>
              {accounts.map((a) => (
                <div className="list-row" key={a.id}>
                  {platTag(a.platform)}
                  <div className="grow truncate">
                    <div className="truncate">{a.nickname || shortId(a.userId || a.id)}</div>
                    <div className="mute" style={{ fontSize: "var(--fs-xs)" }}>
                      {a.plan || "—"}
                      {a.streakDays ? ` · 连续 ${a.streakDays} 天` : ""}
                    </div>
                  </div>
                  {a.invalid ? (
                    <span className="tag tag-danger">凭据失效</span>
                  ) : a.todayCheckedIn ? (
                    <span className="tag tag-success">已签到</span>
                  ) : (
                    <span className="tag">未签到</span>
                  )}
                  <span className="mono nowrap">{fmtCredit(a.credits)}</span>
                  {a.active ? (
                    <span className="tag tag-primary">当前</span>
                  ) : (
                    <button
                      className="btn btn-ghost btn-sm"
                      title="固定使用该账号"
                      onClick={() => setActive(a.id, a.nickname || shortId(a.id))}
                    >
                      设为当前
                    </button>
                  )}
                </div>
              ))}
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
            <dd>{st?.modelCount ?? 0} 个</dd>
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
                    <tr key={r.at + "|" + i}>
                      <td className="nowrap mute">{r.at}</td>
                      <td className="truncate" style={{ maxWidth: 180 }} title={r.model}>
                        {r.model}
                      </td>
                      <td>{r.platform ? platTag(r.platform) : <span className="mute">—</span>}</td>
                      <td className="nowrap mute">{r.account || "—"}</td>
                      <td>{r.error ? <span className="tag tag-danger">失败</span> : statusTag(r.status)}</td>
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
              <div className="card-title">近 7 天用量</div>
              <div className="card-sub">输入 / 输出 token</div>
            </div>
          </div>
          <TokensTrend data={usage} height={200} reduce={reduce} />
          <ChartLegend
            items={[
              { label: "输入", color: CHART_COLORS.in },
              { label: "输出", color: CHART_COLORS.out },
            ]}
          />
        </div>
      </div>
    </div>
  );
}

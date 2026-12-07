import { useEffect, useMemo, useState } from "react";
import { Api, openExternal } from "../lib/wails.js";
import { shortId, fmtCredit, maskProxy, copyText } from "../lib/format.js";
import { motion, AnimatePresence, EASE } from "../lib/motion.jsx";
import ActionMenu from "../components/ActionMenu.jsx";

const EMPTY_FORM = { nickname: "", userId: "", authorization: "", deviceToken: "", refreshToken: "", domain: "www.workbuddy.cn", proxy: "" };
const EMPTY_QFORM = { email: "", name: "", personalAccessToken: "", jobToken: "", proxy: "", region: "cn" };
const EMPTY_TFORM = { email: "", name: "", token: "", refreshToken: "", proxy: "" };

export default function Accounts({ st, refresh, notify }) {
  const [busy, setBusy] = useState(false);
  const [showAdd, setShowAdd] = useState(false);
  const [form, setForm] = useState(EMPTY_FORM);
  const [qform, setQform] = useState(EMPTY_QFORM);
  const [tform, setTform] = useState(EMPTY_TFORM);
  const [addPlatform, setAddPlatform] = useState("workbuddy");
  const [proxyEdit, setProxyEdit] = useState(null);
  const [platformFilter, setPlatformFilter] = useState("all");
  const [qoderBusy, setQoderBusy] = useState(false);

  const accounts = useMemo(() => (Array.isArray(st.accounts) ? st.accounts : []), [st.accounts]);
  const filtered = useMemo(
    () => (platformFilter === "all" ? accounts : accounts.filter((a) => (a.platform || "workbuddy") === platformFilter)),
    [accounts, platformFilter]
  );
  const wbCount = accounts.filter((a) => (a.platform || "workbuddy") === "workbuddy").length;
  const qdCount = accounts.filter((a) => a.platform === "qoder").length;
  const trCount = accounts.filter((a) => a.platform === "trae").length;
  const activeId = st.activeAccountId || "";
  const activeAcc = accounts.find((a) => a.id === activeId);

  // 进入号池页先拉一次，避免刚导入后列表还是旧状态。
  useEffect(() => { refresh(); }, [refresh]);

  const act = async (fn, okMsg) => {
    setBusy(true);
    try {
      await fn();
      if (okMsg) notify(okMsg);
      await refresh();
    } catch (e) {
      notify("操作失败: " + e);
    } finally {
      setBusy(false);
    }
  };

  const doAdd = () => act(async () => {
    if (addPlatform === "trae") {
      if (!tform.token.trim() && !tform.refreshToken.trim()) {
        throw new Error("Trae 账号需要 Token（Cloud-IDE-JWT）或 refreshToken");
      }
      await Api.TraeAddAccount({
        email: tform.email.trim(),
        name: tform.name.trim(),
        token: tform.token.trim(),
        refresh_token: tform.refreshToken.trim(),
        proxy: tform.proxy.trim(),
        region: "cn",
      });
      setTform(EMPTY_TFORM);
      setShowAdd(false);
      return;
    }
    if (addPlatform === "qoder") {
      if (!qform.email.trim()) throw new Error("Qoder 账号需要邮箱");
      if (!qform.personalAccessToken.trim() && !qform.jobToken.trim()) {
        throw new Error("Qoder 账号需要 PAT 或个人会话凭据（jt-/dt-）");
      }
      await Api.QoderAddAccount({
        email: qform.email.trim(),
        name: qform.name.trim(),
        region: qform.region || "cn",
        personal_access_token: qform.personalAccessToken.trim(),
        job_token: qform.jobToken.trim(),
        proxy: qform.proxy.trim(),
      });
      setQform(EMPTY_QFORM);
      setShowAdd(false);
      return;
    }
    if (!form.userId.trim() || !form.authorization.trim()) throw new Error("userId 与 authorization 必填");
    await Api.WorkBuddyAddAccount({
      nickname: form.nickname.trim(),
      userId: form.userId.trim(),
      authorization: form.authorization.trim(),
      deviceToken: form.deviceToken.trim(),
      refreshToken: form.refreshToken.trim(),
      domain: form.domain.trim() || "www.workbuddy.cn",
      proxy: form.proxy.trim(),
      enabled: true,
    });
    setForm(EMPTY_FORM);
    setShowAdd(false);
  }, "已添加账号");

  // Qoder 浏览器设备授权（国际 / CN 分开）：打开授权页 → 轮询 → 自动入库。
  const qoderLogin = async (region) => {
    if (qoderBusy) return;
    setQoderBusy(true);
    try {
      const s = await Api.QoderStartDeviceLogin(region);
      if (!s || !s.authUrl) throw new Error("未获取到授权地址");
      openExternal(s.authUrl);
      notify(`已打开 ${region === "intl" ? "Qoder 国际版" : "Qoder CN"} 授权页，登录并确认后会自动加号`);
      for (let i = 0; i < 150; i++) {
        await new Promise((r) => setTimeout(r, 2000));
        const p = await Api.QoderPollDeviceLogin(s.state);
        if (p && p.status === "ok") {
          await refresh();
          notify("Qoder 授权成功：" + (p.email || "账号已入库"));
          return;
        }
        if (p && (p.status === "expired" || p.status === "error")) {
          throw new Error(p.message || "授权失败");
        }
      }
      await Api.QoderCancelDeviceLogin(s.state);
      throw new Error("授权超时，请重试");
    } catch (e) {
      notify("Qoder 授权失败: " + e);
    } finally {
      setQoderBusy(false);
    }
  };

  const doTraeLocal = () => act(async () => {
    const res = await Api.TraeImportLocal("cn");
    const added = res && res.added ? res.added.length : 0;
    const updated = res && res.updated ? res.updated.length : 0;
    const notes = res && res.notes ? res.notes : [];
    notify(`Trae CN 本机导入：新增 ${added}，更新 ${updated}` + (notes.length ? `；${notes[0]}` : ""));
  });

  const doQoderLocal = (region) => act(async () => {
    const res = await Api.QoderImportLocal(region);
    const added = res && res.added ? res.added.length : 0;
    const updated = res && res.updated ? res.updated.length : 0;
    const notes = res && res.notes ? res.notes : [];
    notify(`${region === "intl" ? "Qoder 国际版" : "Qoder CN"} 本机导入：新增 ${added}，更新 ${updated}` + (notes.length ? `；${notes[0]}` : ""));
  });

  const toggle = (acc) => act(() => Api.WorkBuddyUpdateAccount(acc.id, { enabled: !acc.enabled }));

  // 固定「当前消耗」的账号；空 id = 恢复自动轮询。
  const setActive = (id) => act(() => Api.WorkBuddySetActiveAccount(id), id ? "已设为当前消耗账号" : "已恢复自动轮询");

  const openProxy = (acc) => {
    const raw = acc.proxy || "";
    const proto = raw.startsWith("socks5h") ? "socks5h" : raw.startsWith("socks5") ? "socks5" : "http";
    setProxyEdit({ acc, text: acc.proxy || "", proto, preview: "", err: "", saving: false });
  };

  // 输入变化后 250ms 调后端规范化，实时预览/校验。
  const peText = proxyEdit ? proxyEdit.text : "";
  const peProto = proxyEdit ? proxyEdit.proto : "";
  useEffect(() => {
    if (!proxyEdit) return;
    let alive = true;
    const t = setTimeout(async () => {
      try {
        const n = await Api.WorkBuddyNormalizeProxy(peText, peProto);
        if (alive) setProxyEdit((pe) => (pe ? { ...pe, preview: n, err: "" } : pe));
      } catch (e) {
        if (alive) setProxyEdit((pe) => (pe ? { ...pe, preview: "", err: String(e) } : pe));
      }
    }, 250);
    return () => { alive = false; clearTimeout(t); };
  }, [peText, peProto, proxyEdit !== null]);

  const saveProxyModal = async () => {
    if (!proxyEdit) return;
    setProxyEdit((pe) => (pe ? { ...pe, saving: true } : pe));
    try {
      const normalized = await Api.WorkBuddyNormalizeProxy(proxyEdit.text, proxyEdit.proto);
      await Api.WorkBuddyUpdateAccount(proxyEdit.acc.id, { proxy: normalized });
      await refresh();
      notify(normalized ? "代理已保存" : "已清除代理（直连）");
      setProxyEdit(null);
    } catch (e) {
      setProxyEdit((pe) => (pe ? { ...pe, saving: false, err: String(e) } : pe));
    }
  };

  const clearProxy = () => setProxyEdit((pe) => (pe ? { ...pe, text: "" } : pe));

  // 依次尝试所选协议/HTTP/SOCKS5/远程DNS，哪个通用哪个（需保存生效）。
  const testProxyModal = async () => {
    if (!proxyEdit) return;
    const text = proxyEdit.text;
    const cur = proxyEdit.proto;
    setProxyEdit((pe) => (pe ? { ...pe, testing: true, testMsg: "", testOK: null } : pe));
    const tryProto = async (proto) => {
      const normalized = await Api.WorkBuddyNormalizeProxy(text, proto);
      if (!normalized) throw new Error("代理内容为空");
      const r = await Api.WorkBuddyTestProxy(normalized);
      return { normalized, r };
    };
    const order = [];
    for (const p of [cur, "http", "socks5", "socks5h"]) {
      if (!order.includes(p)) order.push(p);
    }
    const errs = [];
    try {
      for (const proto of order) {
        try {
          const res = await tryProto(proto);
          if (res.r.ok) {
            const switched = proto !== cur;
            setProxyEdit((pe) => (pe ? {
              ...pe, proto, preview: res.normalized, testing: false, testOK: true, err: "",
              testMsg: (switched ? `${cur.toUpperCase()} 不通，` : "") +
                `${proto.toUpperCase()} 可用（HTTP ${res.r.status} · ${res.r.latencyMs}ms）` +
                (switched ? "，已自动切换协议，点保存生效" : ""),
            } : pe));
            return;
          }
          errs.push(`${proto.toUpperCase()}: ${res.r.error || "未知错误"}`);
        } catch (e) {
          errs.push(`${proto.toUpperCase()}: ${String(e)}`);
        }
      }
      throw new Error("所有协议都不通 —— " + errs.join("；"));
    } catch (e) {
      setProxyEdit((pe) => (pe ? { ...pe, testing: false, testOK: false, testMsg: String(e) } : pe));
    }
  };

  // 导出导入码：完整账号 JSON（含凭据与代理），在另一台机器「粘贴导入」即可。
  const exportAcc = async (acc, includeProxy = true) => {
    try {
      const code = await Api.WorkBuddyExportAccount(acc.id, includeProxy);
      const ok = await copyText(code);
      notify(ok
        ? (includeProxy ? "导入码已复制（含账号凭据与代理），到目标机器粘贴导入" : "导入码已复制（含凭据、不含代理），目标机器导入后需重配代理")
        : "复制失败，请重试");
    } catch (e) {
      notify("导出失败: " + e);
    }
  };

  const del = (acc) => {
    if (!window.confirm(`删除账号 ${acc.nickname || acc.userId}？`)) return;
    act(() => Api.WorkBuddyDeleteAccounts([acc.id]), "已删除账号");
  };

  const doImportLocal = () => act(async () => {
    const res = await Api.WorkBuddyImportLocal();
    const added = (res && res.added) ? res.added.length : 0;
    const notes = (res && res.notes) ? res.notes : [];
    notify(`本机导入：${added} 个账号` + (notes.length ? `；${notes.slice(0, 3).join("；")}` : ""));
  });

  const doRefreshCredits = () => act(async () => {    const res = await Api.WorkBuddyRefreshCredits();
    const list = Array.isArray(res) ? res : [];
    const known = list.filter((c) => c.credits >= 0).length;
    const failed = list.filter((c) => c.credits < 0);
    const firstErr = failed.length ? (failed[0].error || "未知错误") : "";
    notify(
      `积分已刷新：${known}/${list.length} 个账号可读` +
      (failed.length ? `；${failed.length} 个失败（${firstErr}）` : "")
    );
  });

  const inp = { background: "transparent", border: "1px solid rgba(255,255,255,.18)", borderRadius: 8, padding: "4px 8px", color: "inherit", width: "100%", fontSize: 12 };

  return (
    <div className="dash">
      <div className="page-head">
        <h2>号池列表</h2>
        <span className="page-sub">
          共 {accounts.length} 个账号（WorkBuddy {wbCount} · Qoder {qdCount} · Trae {trCount}），启用 {st.enabledCount || 0} 个 · 当前消耗：
          {activeAcc ? (activeAcc.nickname || shortId(activeAcc.userId)) : "自动轮询"}
        </span>
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: showAdd ? 14 : 0 }}>
          <ActionMenu
            label="添加账号"
            primary
            disabled={busy}
            items={[
              { label: "手动添加账号", hint: "填写凭据", onClick: () => setShowAdd(true) },
              { sep: true },
              { label: qoderBusy ? "Qoder 授权中…（国际）" : "Qoder 授权加号（国际）", disabled: qoderBusy, onClick: () => qoderLogin("intl") },
              { label: qoderBusy ? "Qoder 授权中…（CN）" : "Qoder CN 授权加号", disabled: qoderBusy, onClick: () => qoderLogin("cn") },
            ]}
          />
          <ActionMenu
            label="本机导入"
            disabled={busy}
            items={[
              { label: "WorkBuddy 本机导入", onClick: doImportLocal },
              { label: "Qoder 国际本机导入", onClick: () => doQoderLocal("intl") },
              { label: "Qoder CN 本机导入", onClick: () => doQoderLocal("cn") },
              { label: "Trae CN 本机导入", onClick: doTraeLocal },
            ]}
          />
          <button disabled={busy} onClick={doRefreshCredits}>刷新积分</button>
          <ActionMenu
            label="更多"
            disabled={busy}
            items={[
              activeId ? { label: "恢复自动轮询", onClick: () => setActive("") } : null,
              { label: "续期全部凭据", onClick: () => act(() => Api.RefreshWorkBuddyToken(), "已刷新号池凭据") },
              { label: "重新加载号池", onClick: () => act(() => Api.WorkBuddyReloadAccounts(), "已从磁盘重新加载") },
            ].filter(Boolean)}
          />
          <span className="spacer" />
          <div className="seg">
            {[["all", "全部", accounts.length], ["workbuddy", "WorkBuddy", wbCount], ["qoder", "Qoder", qdCount], ["trae", "Trae", trCount]].map(([id, label, count]) => (
              <button key={id} className={platformFilter === id ? "on" : ""} disabled={busy} onClick={() => setPlatformFilter(id)}>
                {label}<span className="count">{count}</span>
              </button>
            ))}
          </div>
        </div>

        {showAdd ? (
          <div className="muted" style={{ display: "grid", gap: 8, gridTemplateColumns: "1fr 1fr", paddingTop: 6 }}>
            <div style={{ gridColumn: "1 / span 2", display: "flex", alignItems: "center", gap: 10 }}>
              <span style={{ fontSize: 13, fontWeight: 600 }}>添加账号</span>
              <div className="seg small">
                {[["workbuddy", "WorkBuddy"], ["qoder", "Qoder"], ["trae", "Trae CN"]].map(([id, label]) => (
                  <button key={id} type="button" className={addPlatform === id ? "on" : ""} disabled={busy} onClick={() => setAddPlatform(id)}>
                    {label}
                  </button>
                ))}
              </div>
              <span className="spacer" />
              <button type="button" disabled={busy} onClick={() => setShowAdd(false)}>收起</button>
            </div>
            {addPlatform === "trae" ? (
              <>
                <label>邮箱（可空）<input style={inp} value={tform.email} onChange={(e) => setTform({ ...tform, email: e.target.value })} /></label>
                <label>昵称（可空）<input style={inp} value={tform.name} onChange={(e) => setTform({ ...tform, name: e.target.value })} /></label>
                <label style={{ gridColumn: "1 / span 2" }}>Token（Cloud-IDE-JWT 后的 eyJ… 部分）<input style={inp} value={tform.token} onChange={(e) => setTform({ ...tform, token: e.target.value })} /></label>
                <label style={{ gridColumn: "1 / span 2" }}>refreshToken（可空；有它可自动续期）<input style={inp} value={tform.refreshToken} onChange={(e) => setTform({ ...tform, refreshToken: e.target.value })} /></label>
                <label style={{ gridColumn: "1 / span 2" }}>代理（可空：ip:port:账号:密码 或 socks5://u:p@h:1080）<input style={inp} value={tform.proxy} onChange={(e) => setTform({ ...tform, proxy: e.target.value })} /></label>
              </>
            ) : addPlatform === "qoder" ? (
              <>
                <div style={{ gridColumn: "1 / span 2", display: "flex", alignItems: "center", gap: 10 }}>
                  <span style={{ fontSize: 12 }}>区域</span>
                  <div className="seg small">
                    <button type="button" className={(qform.region || "cn") === "cn" ? "on" : ""} disabled={busy} onClick={() => setQform({ ...qform, region: "cn" })}>Qoder CN</button>
                    <button type="button" className={qform.region === "intl" ? "on" : ""} disabled={busy} onClick={() => setQform({ ...qform, region: "intl" })}>国际</button>
                  </div>
                </div>
                <label>邮箱<input style={inp} value={qform.email} onChange={(e) => setQform({ ...qform, email: e.target.value })} /></label>
                <label>昵称（可空）<input style={inp} value={qform.name} onChange={(e) => setQform({ ...qform, name: e.target.value })} /></label>
                <label style={{ gridColumn: "1 / span 2" }}>个人访问令牌 PAT（pt-…，推荐）<input style={inp} value={qform.personalAccessToken} onChange={(e) => setQform({ ...qform, personalAccessToken: e.target.value })} /></label>
                <label style={{ gridColumn: "1 / span 2" }}>或会话凭据 jt-/dt-（可空）<input style={inp} value={qform.jobToken} onChange={(e) => setQform({ ...qform, jobToken: e.target.value })} /></label>
                <label style={{ gridColumn: "1 / span 2" }}>代理（可空：ip:port:账号:密码 或 socks5://u:p@h:1080）<input style={inp} value={qform.proxy} onChange={(e) => setQform({ ...qform, proxy: e.target.value })} /></label>
              </>
            ) : (
              <>
                <label>昵称<input style={inp} value={form.nickname} onChange={(e) => setForm({ ...form, nickname: e.target.value })} /></label>
                <label>用户 ID (x-user-id)<input style={inp} value={form.userId} onChange={(e) => setForm({ ...form, userId: e.target.value })} /></label>
                <label style={{ gridColumn: "1 / span 2" }}>Authorization (可带或不带 Bearer)<input style={inp} value={form.authorization} onChange={(e) => setForm({ ...form, authorization: e.target.value })} /></label>
                <label>设备令牌 x-device-token（可空）<input style={inp} value={form.deviceToken} onChange={(e) => setForm({ ...form, deviceToken: e.target.value })} /></label>
                <label>刷新令牌 x-refresh-token（可空）<input style={inp} value={form.refreshToken} onChange={(e) => setForm({ ...form, refreshToken: e.target.value })} /></label>
                <label>域名<input style={inp} value={form.domain} onChange={(e) => setForm({ ...form, domain: e.target.value })} /></label>
                <label>代理（可空：ip:port:账号:密码 或 socks5://u:p@h:1080）<input style={inp} value={form.proxy} onChange={(e) => setForm({ ...form, proxy: e.target.value })} /></label>
              </>
            )}
            <div style={{ gridColumn: "1 / span 2" }}>
              <button className="primary" disabled={busy} onClick={doAdd}>添加账号</button>
            </div>
          </div>
        ) : null}
      </div>

      <div className="card">
        {filtered.length === 0 ? (
          <div className="empty" style={{ padding: 28 }}>
            {accounts.length === 0
              ? "号池为空。用上方「添加账号」或「本机导入」，也可到「导入账号」粘贴导入。"
              : "该平台暂无账号。切换上方平台筛选，或添加对应平台账号。"}
          </div>
        ) : (
          <div className="table-wrap">
            <table className="grid">
              <thead>
                <tr>
                  <th>启用</th>
                  <th style={{ width: "12%" }}>昵称</th>
                  <th>UID</th>
                  <th>状态</th>
                  <th>Access</th>
                  <th>剩余积分</th>
                  <th>今日签到</th>
                  <th style={{ width: "14%" }}>代理 IP</th>
                  <th style={{ width: 92 }}>操作</th>
                </tr>
              </thead>
              <tbody>
                {filtered.map((a) => (
                  <tr key={a.id}>
                    <td><input type="checkbox" checked={!!a.enabled} disabled={busy} onChange={() => toggle(a)} /></td>
                    <td title={a.nickname || ""}>
                      <span className={"tag " + (a.platform === "qoder" ? "green" : a.platform === "trae" ? "yellow" : "")} style={{ marginRight: 6 }}>
                        {a.platform === "qoder" ? (a.region === "intl" ? "Qoder 国际" : "Qoder CN") : a.platform === "trae" ? "Trae CN" : "WB"}
                      </span>
                      <span style={{ display: "inline-block", maxWidth: 100, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", verticalAlign: "middle" }}>
                        {a.nickname || "-"}
                      </span>
                    </td>
                    <td title={a.userId}>{shortId(a.userId)}</td>
                    <td>
                      {a.invalid ? <span className="tag yellow">失效</span>
                        : a.coolingSeconds > 0 ? <span className="tag yellow">冷却 {a.coolingSeconds}s</span>
                          : !a.enabled ? <span className="tag">停用</span>
                            : a.active ? <span className="tag blue">当前</span>
                              : <span className="tag blue">可用</span>}
                      {(a.platform || "workbuddy") === "workbuddy" && !a.hasDeviceToken ? <span className="tag" title="缺少 x-device-token，聊天可能被拒">无设备令牌</span> : null}
                    </td>
                    <td>{(a.accessTTLDays || 0).toFixed(1)}d</td>
                    <td
                      title={a.creditsErr ? "查询失败: " + a.creditsErr : [
                        a.plan ? "套餐: " + a.plan : "",
                        a.baseCredits > 0 ? "基础 " + fmtCredit(a.baseCredits) : "",
                        a.benefitCredit > 0 ? "平台奖励 " + fmtCredit(a.benefitCredit) : "",
                        a.bonusCredits > 0 ? "赠送 " + fmtCredit(a.bonusCredits) : "",
                        a.addonCredits > 0 ? "加购 " + fmtCredit(a.addonCredits) : "",
                      ].filter(Boolean).join(" · ")}
                    >
                      {a.credits === undefined || a.credits < 0
                        ? <span className="tag yellow" title={a.creditsErr ? "查询失败：" + a.creditsErr : "尚未查询，点上方「刷新积分」"}>
                            {a.creditsErr ? "失败" : "-"}
                          </span>
                        : <span className={"tag " + (a.credits > 0 ? "blue" : "yellow")}>{fmtCredit(a.credits)}</span>}
                    </td>
                    <td title={a.checkinErr ? "查询失败: " + a.checkinErr : ""}>
                      {a.checkinErr ? <span className="tag yellow">失败</span>
                        : a.todayCheckedIn ? <span className="tag blue">已领{a.streakDays > 0 ? ` · ${a.streakDays}天` : ""}</span>
                          : <span className="tag yellow">未领{a.dailyCredit > 0 ? ` +${a.dailyCredit}` : ""}</span>}
                    </td>
                    <td style={{ whiteSpace: "nowrap" }}>
                      <span className="mono" style={{ fontSize: 12, display: "inline-block", maxWidth: 110, overflow: "hidden", textOverflow: "ellipsis", verticalAlign: "middle" }} title={a.proxy || "直连"}>
                        {a.proxy ? maskProxy(a.proxy) : "直连"}
                      </span>
                    </td>
                    <td>
                      <ActionMenu
                        label="操作"
                        disabled={busy}
                        items={[
                          { label: "配置代理", hint: a.proxy ? "已配置" : "直连", onClick: () => openProxy(a) },
                          { label: a.active ? "恢复自动轮询" : "设为当前消耗", disabled: !a.enabled && !a.active, onClick: () => setActive(a.active ? "" : a.id) },
                          { sep: true },
                          { label: "导出导入码", onClick: () => exportAcc(a, true) },
                          { label: "导出（不含代理）", onClick: () => exportAcc(a, false) },
                          { label: "删除账号", danger: true, onClick: () => del(a) },
                        ]}
                      />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
      <AnimatePresence>
        {proxyEdit ? (
          <motion.div
            className="modal-mask"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.2 }}
            onClick={() => setProxyEdit(null)}
          >
            <motion.div
              className="modal"
              initial={{ opacity: 0, scale: 0.94, y: 14 }}
              animate={{ opacity: 1, scale: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.96, y: 8 }}
              transition={{ duration: 0.28, ease: EASE }}
              onClick={(e) => e.stopPropagation()}
            >
            <h3>代理配置 · {proxyEdit.acc.nickname || shortId(proxyEdit.acc.userId)}</h3>
            <div className="field-note" style={{ marginBottom: 10 }}>
              直接粘贴四行即可：<span className="mono">IP / 端口 / 账号 / 密码</span>（换行或空格分隔）；
              也支持 <span className="mono">ip:port:账号:密码</span> 或 <span className="mono">socks5://账号:密码@IP:端口</span>。
            </div>
            <div className="toolbar" style={{ marginBottom: 8 }}>
              <span className="muted">协议</span>
              <select value={proxyEdit.proto} onChange={(e) => setProxyEdit((pe) => (pe ? { ...pe, proto: e.target.value } : pe))}>
                <option value="http">HTTP</option>
                <option value="socks5">SOCKS5</option>
                <option value="socks5h">SOCKS5（远程 DNS）</option>
              </select>
              <span className="muted" style={{ fontSize: 12 }}>不确定就点「测试代理」自动识别 HTTP / SOCKS5；留空保存 = 直连</span>
            </div>
            <textarea
              value={proxyEdit.text}
              onChange={(e) => setProxyEdit((pe) => (pe ? { ...pe, text: e.target.value } : pe))}
              placeholder={"203.0.113.10\n8080\n账号\n密码"}
              spellCheck={false}
            />
            <div className="field-note" style={{ marginTop: 8 }}>
              预览：<span className="mono">{proxyEdit.preview ? maskProxy(proxyEdit.preview) : (proxyEdit.text.trim() ? "解析中…" : "直连（空）")}</span>
            </div>
            {proxyEdit.err ? (
              <div style={{ color: "#f87171", fontSize: 12, marginTop: 6 }}>解析失败：{proxyEdit.err}</div>
            ) : null}
            {proxyEdit.testMsg ? (
              <div style={{ color: proxyEdit.testOK ? "#4ade80" : "#f87171", fontSize: 12, marginTop: 6 }}>{proxyEdit.testMsg}</div>
            ) : null}
            <div className="toolbar" style={{ marginTop: 14, justifyContent: "flex-end" }}>
              <button disabled={proxyEdit.saving || proxyEdit.testing || !proxyEdit.text.trim()} onClick={testProxyModal}>
                {proxyEdit.testing ? "测试中…" : "测试代理"}
              </button>
              <button disabled={proxyEdit.saving || proxyEdit.testing} onClick={clearProxy}>清除代理</button>
              <button disabled={proxyEdit.saving || proxyEdit.testing} onClick={() => setProxyEdit(null)}>取消</button>
              <button className="primary" disabled={!!proxyEdit.err || proxyEdit.saving || proxyEdit.testing} onClick={saveProxyModal}>
                {proxyEdit.saving ? "保存中…" : "保存"}
              </button>
            </div>
            </motion.div>
          </motion.div>
        ) : null}
      </AnimatePresence>
    </div>
  );
}

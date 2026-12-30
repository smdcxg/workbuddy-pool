import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useApp } from "../lib/app-context.js";
import { Api, openExternal } from "../lib/wails.js";
import ActionMenu from "../components/ActionMenu.jsx";
import Modal from "../components/Modal.jsx";
import { acctLabel, copyText, fmtCredit, maskProxy, realNick, shortId } from "../lib/format.js";

import { Gift, Layers, Plus, RefreshCw, Search } from "lucide-react";
import { COLORS, PLAT_LABEL, PLATFORMS, poolStats, prettyCredit, quotaOf } from "../lib/metrics.js";

function platTag(platform) {
  return (
    <span className={"plat-tag plat-" + platform}>
      <span className="plat-dot" />
      {PLAT_LABEL[platform] || platform || "未知"}
    </span>
  );
}

function ImportSummary({ res }) {
  if (!res) return null;
  const added = res.added || [];
  const updated = res.updated || [];
  const notes = res.notes || [];
  const scanned = res.scanned || [];
  return (
    <div className="stack-tight">
      <div className="notice notice-info">
        新增 {added.length} 个，更新 {updated.length} 个{scanned.length ? ` · 扫描 ${scanned.length} 个位置` : ""}
      </div>
      {[...added, ...updated].map((a) => (
        <div className="list-row" key={a.id}>
          {platTag(a.platform)}
          <div className="grow truncate">{acctLabel(a)}</div>
          <span className="mute mono">{shortId(a.id, 12)}</span>
        </div>
      ))}
      {notes.map((n, i) => (
        <div className="notice notice-warn" key={i}>
          {n}
        </div>
      ))}
    </div>
  );
}

function AddAccountModal({ open, onClose }) {
  const { refresh, notify } = useApp();
  const [tab, setTab] = useState("local");
  const [busy, setBusy] = useState("");
  const [result, setResult] = useState(null);
  const [err, setErr] = useState("");

  const [pastePlatform, setPastePlatform] = useState("workbuddy");
  const [pasteText, setPasteText] = useState("");

  const [login, setLogin] = useState(null);
  const [loginMsg, setLoginMsg] = useState("");
  const [loginRegion, setLoginRegion] = useState("cn");
  const pollRef = useRef(0);
  const closeRef = useRef(onClose);
  closeRef.current = onClose;

  const [form, setForm] = useState({
    platform: "workbuddy",
    nickname: "",
    userId: "",
    email: "",
    token: "",
    deviceToken: "",
    refreshToken: "",
    domain: "www.workbuddy.cn",
    proxy: "",
    region: "cn",
  });

  useEffect(() => {
    if (!open) {
      setResult(null);
      setErr("");
      setBusy("");
      setLogin(null);
      setLoginMsg("");
    }
  }, [open]);

  useEffect(() => {
    if (!open || !login?.state) return;
    let alive = true;
    const tick = async () => {
      try {
        const s = await Api.QoderPollDeviceLogin(login.state);
        if (!alive) return;
        setLoginMsg(s?.message || "");
        if (s?.status && s.status !== "pending") {
          window.clearInterval(pollRef.current);
          if (s.status === "ok") {
            await refresh();
            notify(`授权成功：${s.email || "Qoder 账号"}`, "success");
            closeRef.current();
          } else {
            setErr(s?.message || "授权未完成");
          }
        }
      } catch (e) {
        if (alive) setErr("轮询授权状态失败：" + (e?.message || e));
      }
    };
    pollRef.current = window.setInterval(tick, 2000);
    return () => {
      alive = false;
      window.clearInterval(pollRef.current);
    };
  }, [open, login?.state, refresh, notify]);

  const run = async (key, fn) => {
    if (busy) return;
    setBusy(key);
    setErr("");
    try {
      await fn();
    } catch (e) {
      setErr(e?.message || String(e));
    } finally {
      setBusy("");
    }
  };

  const importLocal = (platform, region = "cn") =>
    run(`local-${platform}${platform === "qoder" ? "-" + region : ""}`, async () => {
      const res =
        platform === "workbuddy"
          ? await Api.WorkBuddyImportLocal()
          : platform === "qoder"
          ? await Api.QoderImportLocal(region)
          : await Api.TraeImportLocal("cn");
      setResult(res);
      await refresh();
      notify(`本机导入完成：新增 ${res?.added?.length || 0} 个`, "success");
    });

  const importPaste = () =>
    run("paste", async () => {
      if (!pasteText.trim()) {
        setErr("请先粘贴导入码");
        return;
      }
      const res = await Api.PasteImportPlatform(pastePlatform, pasteText);
      setResult(res);
      await refresh();
      notify(`粘贴导入完成：新增 ${res?.added?.length || 0} 个`, "success");
    });

  const startLogin = () =>
    run("login", async () => {
      const res = await Api.QoderStartDeviceLogin(loginRegion);
      setLogin(res);
      setLoginMsg("等待浏览器授权");
    });

  const cancelLogin = async () => {
    if (login?.state) {
      try {
        await Api.QoderCancelDeviceLogin(login.state);
      } catch (e) {
        /* 取消失败不需要打断用户 */
      }
    }
    setLogin(null);
    setLoginMsg("");
  };

  const addManual = () =>
    run("manual", async () => {
      const token = form.token.trim();
      if (form.platform === "workbuddy") {
        if (!form.userId.trim() || !token) {
          setErr("WorkBuddy 账号需要用户 ID 和 Authorization");
          return;
        }
        await Api.WorkBuddyAddAccount({
          nickname: form.nickname.trim(),
          userId: form.userId.trim(),
          domain: form.domain.trim() || "www.workbuddy.cn",
          authorization: token,
          deviceToken: form.deviceToken.trim(),
          refreshToken: form.refreshToken.trim(),
          proxy: form.proxy.trim(),
        });
      } else if (form.platform === "qoder") {
        if (!form.email.trim() && !form.userId.trim()) {
          setErr("Qoder 账号至少需要邮箱或 UID");
          return;
        }
        if (!token) {
          setErr("请填写令牌（pt- / jt- / jrt- 开头）");
          return;
        }
        const acc = {
          email: form.email.trim(),
          uid: form.userId.trim(),
          name: form.nickname.trim(),
          region: form.region || "cn",
          proxy: form.proxy.trim(),
        };
        if (token.startsWith("pt-")) acc.personal_access_token = token;
        else if (token.startsWith("jt-") || token.startsWith("dt-")) acc.job_token = token;
        else if (token.startsWith("jrt-") || token.startsWith("drt-")) acc.refresh_token = token;
        else {
          setErr("无法识别令牌类型：需要 pt- / jt- / jrt- 前缀");
          return;
        }
        await Api.QoderAddAccount(acc);
      } else {
        const refresh = form.refreshToken.trim() || (token.startsWith("rt-") ? token : "");
        const access = token.startsWith("rt-") ? "" : token;
        if (!access && !refresh) {
          setErr("Trae 账号需要 token 或 refresh token");
          return;
        }
        await Api.TraeAddAccount({
          email: form.email.trim(),
          uid: form.userId.trim(),
          name: form.nickname.trim(),
          token: access,
          refresh_token: refresh,
          proxy: form.proxy.trim(),
        });
      }
      await refresh();
      notify("账号已添加", "success");
      onClose();
    });

  return (
    <Modal
      open={open}
      title="添加账号"
      size="wide"
      onClose={onClose}
      footer={
        <button className="btn" onClick={onClose}>
          关闭
        </button>
      }
    >
      <div className="stack">
        <div className="seg">
          {[
            ["local", "本机导入"],
            ["paste", "粘贴导入"],
            ["login", "浏览器授权"],
            ["manual", "手动添加"],
          ].map(([id, label]) => (
            <button
              key={id}
              type="button"
              className={"seg-item" + (tab === id ? " on" : "")}
              onClick={() => {
                setTab(id);
                setErr("");
              }}
            >
              {label}
            </button>
          ))}
        </div>

        {err ? <div className="notice notice-error">{err}</div> : null}

        {tab === "local" ? (
          <div className="stack">
            <div className="field-note">从本机已登录的桌面端读取凭据，只读本机文件，不上传任何内容。</div>
            <div className="wrap">
              <button className="btn" disabled={!!busy} onClick={() => importLocal("workbuddy")}>
                {busy === "local-workbuddy" ? "导入中…" : "WorkBuddy 桌面端"}
              </button>
              <button className="btn" disabled={!!busy} onClick={() => importLocal("qoder", "cn")}>
                {busy === "local-qoder-cn" ? "导入中…" : "Qoder IDE（国内）"}
              </button>
              <button className="btn" disabled={!!busy} onClick={() => importLocal("qoder", "intl")}>
                {busy === "local-qoder-intl" ? "导入中…" : "Qoder IDE（国际）"}
              </button>
              <button className="btn" disabled={!!busy} onClick={() => importLocal("trae")}>
                {busy === "local-trae" ? "导入中…" : "Trae CN"}
              </button>
            </div>
            <ImportSummary res={result} />
          </div>
        ) : null}

        {tab === "paste" ? (
          <div className="stack">
            <div className="seg">
              {PLATFORMS.map((p) => (
                <button
                  key={p}
                  type="button"
                  className={"seg-item" + (pastePlatform === p ? " on" : "")}
                  onClick={() => setPastePlatform(p)}
                >
                  {PLAT_LABEL[p]}
                </button>
              ))}
            </div>
            <div className="field">
              <div className="field-label">导入码</div>
              <textarea
                className="textarea"
                value={pasteText}
                placeholder="粘贴账号 JSON、导出码，或「邮箱:pt-…」"
                onChange={(e) => setPasteText(e.target.value)}
              />
              <div className="field-note">导入码只在本机解析，凭据不会离开这台机器。</div>
            </div>
            <div>
              <button className="btn btn-primary" disabled={!!busy} onClick={importPaste}>
                {busy === "paste" ? "导入中…" : "导入"}
              </button>
            </div>
            <ImportSummary res={result} />
          </div>
        ) : null}

        {tab === "login" ? (
          <div className="stack">
            <div className="seg">
              {[
                ["cn", "Qoder CN"],
                ["intl", "Qoder 国际"],
              ].map(([id, label]) => (
                <button
                  key={id}
                  type="button"
                  className={"seg-item" + (loginRegion === id ? " on" : "")}
                  disabled={!!login}
                  onClick={() => setLoginRegion(id)}
                >
                  {label}
                </button>
              ))}
            </div>
            <div className="field-note">
              在浏览器里登录 Qoder 并确认授权，账号会自动入池；授权窗口约 5 分钟内有效。
            </div>
            {login ? (
              <div className="stack-tight">
                <div className="copy-field">
                  <code title={login.authUrl || login.url}>{login.authUrl || login.url}</code>
                  <button className="btn btn-sm" onClick={() => openExternal(login.authUrl || login.url)}>
                    打开浏览器
                  </button>
                </div>
                <div className="loading">
                  <span className="spinner" />
                  {loginMsg || "等待浏览器授权"}
                </div>
                <div>
                  <button className="btn btn-ghost btn-sm" onClick={cancelLogin}>
                    取消授权
                  </button>
                </div>
              </div>
            ) : (
              <div>
                <button className="btn btn-primary" disabled={!!busy} onClick={startLogin}>
                  {busy === "login" ? "发起中…" : "开始授权"}
                </button>
              </div>
            )}
          </div>
        ) : null}

        {tab === "manual" ? (
          <div className="stack">
            <div className="seg">
              {PLATFORMS.map((p) => (
                <button
                  key={p}
                  type="button"
                  className={"seg-item" + (form.platform === p ? " on" : "")}
                  onClick={() => setForm((f) => ({ ...f, platform: p }))}
                >
                  {PLAT_LABEL[p]}
                </button>
              ))}
            </div>
            <div className="grid grid-2">
              <div className="field">
                <div className="field-label">昵称（可选）</div>
                <input
                  className="input"
                  value={form.nickname}
                  onChange={(e) => setForm((f) => ({ ...f, nickname: e.target.value }))}
                />
              </div>
              <div className="field">
                <div className="field-label">{form.platform === "workbuddy" ? "用户 ID" : "UID（可选）"}</div>
                <input
                  className="input"
                  value={form.userId}
                  onChange={(e) => setForm((f) => ({ ...f, userId: e.target.value }))}
                />
              </div>
              {form.platform === "workbuddy" ? null : (
                <div className="field">
                  <div className="field-label">邮箱</div>
                  <input
                    className="input"
                    value={form.email}
                    onChange={(e) => setForm((f) => ({ ...f, email: e.target.value }))}
                  />
                </div>
              )}
              <div className="field">
                <div className="field-label">
                  {form.platform === "workbuddy"
                    ? "Authorization"
                    : form.platform === "qoder"
                    ? "令牌"
                    : "Token（Cloud-IDE-JWT）"}
                </div>
                <input
                  className="input"
                  value={form.token}
                  placeholder={
                    form.platform === "workbuddy"
                      ? "Bearer eyJ…"
                      : form.platform === "qoder"
                      ? "pt-… / jt-… / jrt-…"
                      : "eyJ…"
                  }
                  onChange={(e) => setForm((f) => ({ ...f, token: e.target.value }))}
                />
              </div>
              {form.platform === "workbuddy" ? (
                <>
                  <div className="field">
                    <div className="field-label">设备令牌 x-device-token（可选）</div>
                    <input
                      className="input"
                      value={form.deviceToken}
                      onChange={(e) => setForm((f) => ({ ...f, deviceToken: e.target.value }))}
                    />
                  </div>
                  <div className="field">
                    <div className="field-label">刷新令牌 x-refresh-token（可选）</div>
                    <input
                      className="input"
                      value={form.refreshToken}
                      onChange={(e) => setForm((f) => ({ ...f, refreshToken: e.target.value }))}
                    />
                  </div>
                  <div className="field">
                    <div className="field-label">域名</div>
                    <input
                      className="input"
                      value={form.domain}
                      placeholder="www.workbuddy.cn"
                      onChange={(e) => setForm((f) => ({ ...f, domain: e.target.value }))}
                    />
                  </div>
                </>
              ) : null}
              {form.platform === "qoder" ? (
                <div className="field">
                  <div className="field-label">区域</div>
                  <div className="seg">
                    {[
                      ["cn", "Qoder CN"],
                      ["intl", "国际"],
                    ].map(([id, label]) => (
                      <button
                        key={id}
                        type="button"
                        className={"seg-item" + ((form.region || "cn") === id ? " on" : "")}
                        onClick={() => setForm((f) => ({ ...f, region: id }))}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                </div>
              ) : null}
              {form.platform === "trae" ? (
                <div className="field">
                  <div className="field-label">refreshToken（可选，有它可自动续期）</div>
                  <input
                    className="input"
                    value={form.refreshToken}
                    placeholder="rt-…"
                    onChange={(e) => setForm((f) => ({ ...f, refreshToken: e.target.value }))}
                  />
                </div>
              ) : null}
              <div className="field">
                <div className="field-label">代理（可选）</div>
                <input
                  className="input"
                  value={form.proxy}
                  placeholder="http://host:port 或 socks5://user:pass@host:port"
                  onChange={(e) => setForm((f) => ({ ...f, proxy: e.target.value }))}
                />
              </div>
            </div>
            <div>
              <button className="btn btn-primary" disabled={!!busy} onClick={addManual}>
                {busy === "manual" ? "添加中…" : "添加"}
              </button>
            </div>
          </div>
        ) : null}
      </div>
    </Modal>
  );
}

function ProxyModal({ acc, onClose }) {
  const { refresh, notify } = useApp();
  const [protocol, setProtocol] = useState("");
  const [raw, setRaw] = useState("");
  const [normalized, setNormalized] = useState("");
  const [probe, setProbe] = useState(null);
  const [busy, setBusy] = useState("");

  useEffect(() => {
    if (acc) {
      setRaw(acc.proxy || "");
      setNormalized(acc.proxy || "");
      setProbe(null);
      setProtocol("");
    }
  }, [acc]);

  useEffect(() => {
    if (!acc) return;
    const t = window.setTimeout(async () => {
      try {
        setNormalized((await Api.WorkBuddyNormalizeProxy(raw, protocol)) || "");
      } catch (e) {
        setNormalized("");
      }
    }, 250);
    return () => window.clearTimeout(t);
  }, [acc, raw, protocol]);

  const test = async () => {
    if (!normalized) return;
    setBusy("test");
    setProbe(null);
    try {
      setProbe(await Api.WorkBuddyTestProxy(normalized));
    } catch (e) {
      setProbe({ ok: false, error: e?.message || String(e) });
    } finally {
      setBusy("");
    }
  };

  const save = async (value) => {
    setBusy("save");
    try {
      await Api.WorkBuddyUpdateAccount(acc.id, { proxy: value });
      await refresh();
      notify(value ? "代理已更新" : "代理已清空", "success");
      onClose();
    } catch (e) {
      notify("保存代理失败：" + (e?.message || e), "error");
    } finally {
      setBusy("");
    }
  };

  return (
    <Modal
      open={!!acc}
      title={"修改代理 · " + acctLabel(acc)}
      size="narrow"
      onClose={onClose}
      footer={
        <>
          <button className="btn btn-ghost" onClick={() => save("")} disabled={!!busy}>
            清空代理
          </button>
          <button className="btn" onClick={onClose}>
            取消
          </button>
          <button className="btn btn-primary" onClick={() => save(normalized)} disabled={!!busy || !normalized}>
            {busy === "save" ? "保存中…" : "保存"}
          </button>
        </>
      }
    >
      <div className="stack">
        <div className="field">
          <div className="field-label">协议</div>
          <div className="seg">
            {[
              ["", "自动"],
              ["http", "http"],
              ["https", "https"],
              ["socks5", "socks5"],
            ].map(([id, label]) => (
              <button
                key={label}
                type="button"
                className={"seg-item" + (protocol === id ? " on" : "")}
                onClick={() => setProtocol(id)}
              >
                {label}
              </button>
            ))}
          </div>
        </div>
        <div className="field">
          <div className="field-label">代理地址</div>
          <input
            className="input"
            value={raw}
            placeholder="host:port 或 user:pass@host:port"
            onChange={(e) => setRaw(e.target.value)}
          />
          <div className="field-note">实际生效：{normalized || "（直连）"}</div>
        </div>
        <div className="row" style={{ gap: "var(--sp-2)", alignItems: "center" }}>
          <button className="btn btn-sm" onClick={test} disabled={!!busy || !normalized}>
            {busy === "test" ? "测试中…" : "测试连通性"}
          </button>
          {probe ? (
            probe.ok ? (
              <span className="tag tag-success">
                可用 · {probe.protocol} · {probe.status} · {probe.latencyMs}ms
              </span>
            ) : (
              <span className="tag tag-danger">{probe.error || "不可用"}</span>
            )
          ) : null}
        </div>
      </div>
    </Modal>
  );
}

function extractAuthFields(text) {
  const raw = (text || "").trim();
  if (!raw) return {};
  const lines = raw.split(/\r?\n/);
  const pick = (names) => {
    for (const line of lines) {
      const i = line.indexOf(":");
      if (i <= 0) continue;
      const k = line.slice(0, i).trim().toLowerCase();
      if (!names.includes(k)) continue;
      const v = line.slice(i + 1).trim();
      return v.replace(/^["']|["']$/g, "").trim();
    }
    return "";
  };
  const isHeaderBlock = lines.some((l) =>
    /^(authorization|x-device-token|x-refresh-token|x-user-id|user-id)\s*:/i.test(l.trim())
  );
  if (!isHeaderBlock) return { token: raw };
  return {
    token: pick(["authorization"]),
    deviceToken: pick(["x-device-token", "device-token", "devicetoken", "device_token"]),
    refreshToken: pick(["x-refresh-token", "refresh-token", "refreshtoken", "refresh_token"]),
  };
}

function extractTraeAuth(text) {
  const raw = (text || "").trim();
  if (!raw) return {};
  const jwt = raw.match(/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/);
  const rt = raw.match(/(?:refresh[_-]?token|refreshToken)["'\s:=]+([A-Za-z0-9._~+/=-]{20,})/i);
  let token = jwt ? jwt[0] : "";
  let refreshToken = rt ? rt[1] : "";
  if (!token && !refreshToken && raw.length >= 20 && !/\s/.test(raw)) refreshToken = raw;
  return { token, refreshToken };
}

// 不校验签名，只读 JWT payload 做归属校验。
function decodeJwtPayload(token) {
  try {
    const t = (token || "").replace(/^bearer\s+/i, "").trim();
    const parts = t.split(".");
    if (parts.length !== 3) return null;
    const b64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    const pad = b64 + "===".slice((b64.length + 3) % 4);
    const bin = atob(pad);
    const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
    return JSON.parse(new TextDecoder().decode(bytes));
  } catch (e) {
    return null;
  }
}

function jwtSub(token) {
  const c = decodeJwtPayload(token);
  return c ? c.sub || c.userId || c.uid || "" : "";
}

function traeJwtUID(token) {
  const c = decodeJwtPayload(token);
  if (!c) return "";
  return (c.data && c.data.id) || c.uid || c.userId || "";
}

function ReauthModal({ acc, onClose }) {
  const { refresh, notify } = useApp();
  const [text, setText] = useState("");
  const [deviceToken, setDeviceToken] = useState("");
  const [refreshToken, setRefreshToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const isTrae = acc?.platform === "trae";

  useEffect(() => {
    if (!acc) return;
    setText("");
    setDeviceToken("");
    setRefreshToken("");
    setErr("");
    setBusy(false);
  }, [acc]);

  const submit = async () => {
    if (busy || !acc) return;
    setErr("");
    if (isTrae) {
      const ex = extractTraeAuth(text);
      const token = (ex.token || "").trim();
      const rt = (ex.refreshToken || refreshToken).trim();
      if (!token && !rt) {
        setErr("请粘贴新的 Trae Token（eyJ…）或 refreshToken");
        return;
      }
      const uid = token ? traeJwtUID(token) : "";
      if (uid && acc.userId && uid !== acc.userId) {
        setErr("粘贴的 Token 属于另一个账号（uid " + shortId(uid, 14) + "），与当前账号不一致，请确认登录的是同一个账号");
        return;
      }
      setBusy(true);
      try {
        await Api.TraeAddAccount({
          uid: acc.userId,
          name: acc.nickname || "",
          region: acc.region || "cn",
          token,
          refresh_token: rt,
        });
        await refresh();
        notify(`已更新凭据：${acctLabel(acc)}`, "success");
        onClose();
      } catch (e) {
        setErr(e?.message || String(e));
      } finally {
        setBusy(false);
      }
      return;
    }
    const ex = extractAuthFields(text);
    const token = (ex.token || "").trim();
    if (!token) {
      setErr("请粘贴新的 Authorization（Bearer eyJ…）或整段请求头");
      return;
    }
    const sub = jwtSub(token);
    if (sub && acc.userId && sub !== acc.userId) {
      setErr("粘贴的令牌属于另一个账号（sub " + shortId(sub, 14) + "），与当前账号不一致，请确认登录的是同一个手机号");
      return;
    }
    setBusy(true);
    try {
      await Api.WorkBuddyAddAccount({
        userId: acc.userId,
        domain: acc.domain || "www.workbuddy.cn",
        authorization: token,
        deviceToken: (ex.deviceToken || deviceToken).trim(),
        refreshToken: (ex.refreshToken || refreshToken).trim(),
        nickname: acc.nickname || "",
        proxy: acc.proxy || "",
      });
      await refresh();
      notify(`已更新凭据：${acctLabel(acc)}`, "success");
      onClose();
    } catch (e) {
      setErr(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={!!acc}
      title={"重新授权 · " + acctLabel(acc)}
      size="wide"
      onClose={onClose}
      footer={
        <>
          <button className="btn" onClick={onClose} disabled={busy}>
            取消
          </button>
          <button className="btn btn-primary" onClick={submit} disabled={busy}>
            {busy ? "保存中…" : "更新凭据"}
          </button>
        </>
      }
    >
      <div className="stack">
        <div className="notice notice-info">
          {isTrae
            ? `请在 Trae CN 重新登录${acc?.phone ? `手机号 ${acc.phone} 对应的账号` : "该账号"}，复制新的 Token（eyJ…）或登录态 JSON 粘贴到下面；也可以直接在「添加账号 → 本机导入」重新导入。只会更新凭据并清除失效状态，代理与启用开关保持不变。`
            : `${acc?.phone ? `请用手机号 ${acc.phone} 重新登录 WorkBuddy，` : "请重新登录这个 WorkBuddy 账号，"}从 F12 网络请求里复制 Authorization 请求头（或整段请求头）粘贴到下面。只会更新凭据并清除失效状态，代理与启用开关保持不变。`}
        </div>
        <div className="field">
          <div className="field-label">{isTrae ? "新的 Trae Token 或登录态 JSON" : "新的 Authorization 或整段请求头"}</div>
          <textarea
            className="textarea"
            value={text}
            placeholder={
              isTrae
                ? "粘贴 Trae Token（eyJ…）或含 token / refreshToken 的 JSON"
                : "Authorization: Bearer eyJ…\n或整段 F12 请求头：Authorization / X-Device-Token / X-User-Id"
            }
            onChange={(e) => setText(e.target.value)}
          />
        </div>
        {isTrae ? (
          <div className="field">
            <div className="field-label">refreshToken（可选，粘贴的 JSON 里带则无需填）</div>
            <input className="input" value={refreshToken} onChange={(e) => setRefreshToken(e.target.value)} />
          </div>
        ) : (
          <div className="grid grid-2">
            <div className="field">
              <div className="field-label">x-device-token（可选）</div>
              <input
                className="input"
                value={deviceToken}
                placeholder="留空则保持原值"
                onChange={(e) => setDeviceToken(e.target.value)}
              />
            </div>
            <div className="field">
              <div className="field-label">x-refresh-token（可选）</div>
              <input className="input" value={refreshToken} onChange={(e) => setRefreshToken(e.target.value)} />
            </div>
          </div>
        )}
        {err ? <div className="notice notice-error">{err}</div> : null}
      </div>
    </Modal>
  );
}

function PlatformFilters({ accounts, platform, setPlatform }) {
  return (
    <div className="grid grid-4 platform-filters" role="group" aria-label="平台筛选">
      {["all", ...PLATFORMS].map((id) => {
        const members = id === "all" ? accounts : accounts.filter((a) => a.platform === id);
        const stats = poolStats(members);
        return (
          <button key={id} className="card platform-filter" aria-pressed={platform === id}
            style={{ "--accent": COLORS[id] || "#64bcff" }} onClick={() => setPlatform(id)}>
            <span className="row-between">
              <span className="row">
                {id === "all" ? <Layers size={16} /> : <i />}
                {PLAT_LABEL[id] || "全部平台"}
              </span>
              <span className="mute">{stats.count} 个账号</span>
            </span>
            <span className="balance">{prettyCredit(stats.credits)}<small>剩余积分</small></span>
            <span className="row-between">
              <span>启用 {stats.enabled}</span><span>已签到 {stats.checked} / {stats.count}</span>
            </span>
          </button>
        );
      })}
    </div>
  );
}

export default function Accounts() {
  const { st, refresh, notify, claimBusy, claimDaily } = useApp();
  const accounts = st?.accounts || [];
  const [platform, setPlatform] = useState("all");
  const [status, setStatus] = useState("all");
  const [q, setQ] = useState("");
  const [busy, setBusy] = useState("");
  const [addOpen, setAddOpen] = useState(false);
  const [proxyAcc, setProxyAcc] = useState(null);
  const [reauthAcc, setReauthAcc] = useState(null);
  const [delAcc, setDelAcc] = useState(null);
  const [exportBox, setExportBox] = useState(null);

  const [order, setOrder] = useState("default");
  const invalidCount = accounts.filter((a) => a.invalid).length;
  const checkedCount = accounts.filter((a) => a.todayCheckedIn).length;

  const filtered = useMemo(() => {
    const kw = q.trim().toLowerCase();
    const list = accounts.filter((a) => {
      if (platform !== "all" && a.platform !== platform) return false;
      if (status === "enabled" && !a.enabled) return false;
      if (status === "invalid" && !a.invalid) return false;
      if (status === "disabled" && a.enabled) return false;
      if (status === "cooling" && !a.coolingSeconds) return false;
      if (status === "unchecked" && a.todayCheckedIn) return false;
      if (!kw) return true;
      return [a.nickname, a.phone, a.username, a.userId, a.id, a.proxy].some((v) => (v || "").toLowerCase().includes(kw));
    });
    if (order !== "default") {
      list.sort((a, b) => {
        if (a.credits < 0 || b.credits < 0) return Number(a.credits < 0) - Number(b.credits < 0);
        return order === "asc" ? a.credits - b.credits : b.credits - a.credits;
      });
    }
    return list;
  }, [accounts, platform, status, q, order]);

  const act = useCallback(
    async (key, fn) => {
      if (busy) return;
      setBusy(key);
      try {
        await fn();
      } catch (e) {
        notify(e?.message || String(e), "error");
      } finally {
        setBusy("");
      }
    },
    [busy, notify]
  );

  const refreshCredits = () =>
    act("credits", async () => {
      await Api.WorkBuddyRefreshCredits();
      await refresh();
      notify("积分已刷新", "success");
    });

  const setActive = (a) =>
    act("active", async () => {
      await Api.WorkBuddySetActiveAccount(a.active ? "" : a.id);
      await refresh();
      notify(a.active ? "已恢复自动轮询" : `已固定使用 ${acctLabel(a)}`, "success");
    });

  const toggleEnabled = (a) =>
    act("toggle", async () => {
      await Api.WorkBuddyUpdateAccount(a.id, { enabled: !a.enabled });
      await refresh();
    });

  const exportCode = (a, includeProxy) =>
    act("export", async () => {
      const code = await Api.WorkBuddyExportAccount(a.id, includeProxy);
      setExportBox({ title: acctLabel(a) + (includeProxy ? " · 含代理" : " · 不含代理"), code });
    });

  const remove = () =>
    act("delete", async () => {
      await Api.WorkBuddyDeleteAccounts([delAcc.id]);
      await refresh();
      notify(`已删除 ${acctLabel(delAcc)}`, "success");
      setDelAcc(null);
    });

  const copyId = async (a) => {
    const ok = await copyText(a.id);
    notify(ok ? "账号 ID 已复制" : "复制失败", ok ? "success" : "error");
  };

  const quotaPct = (a) => quotaOf(a).pct ?? 0;

  const creditTitle = (a) =>
    [
      a.creditsErr ? "查询失败：" + a.creditsErr : "",
      a.plan ? "套餐：" + a.plan : "",
      quotaOf(a).used !== null ? "已用 " + prettyCredit(quotaOf(a).used) : "",
      a.baseCredits > 0 ? "基础 " + fmtCredit(a.baseCredits) : "",
      a.benefitCredit > 0 ? "平台奖励 " + fmtCredit(a.benefitCredit) : "",
      a.bonusCredits > 0 ? "赠送 " + fmtCredit(a.bonusCredits) : "",
      a.addonCredits > 0 ? "加购 " + fmtCredit(a.addonCredits) : "",
    ]
      .filter(Boolean)
      .join(" · ");

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-title">账号池</div>
          <div className="page-sub">
            共 {accounts.length} 个 · 启用 {st?.enabledCount ?? 0} 个 · 失效 {invalidCount} 个 · 今日已签到{" "}
            {checkedCount} 个
          </div>
        </div>
        <div className="page-actions">
          <button className="btn btn-primary" onClick={() => setAddOpen(true)}>
            <Plus size={16} />添加账号
          </button>
          <button className="btn" onClick={refreshCredits} disabled={!!busy || claimBusy || !accounts.length}>
            <RefreshCw size={15} className={busy === "credits" ? "spinning" : ""}/>
            {busy === "credits" ? "刷新中…" : "刷新积分"}
          </button>
          <button className="btn" onClick={claimDaily} disabled={!!busy || claimBusy || !accounts.length}>
            <Gift size={15}/>{claimBusy ? "领取中…" : "一键领取"}
          </button>
          <ActionMenu
            label="更多"
            disabled={!!busy}
            items={[
              {
                label: "重新加载账号列表",
                onClick: () =>
                  act("reload", async () => {
                    await Api.WorkBuddyReloadAccounts();
                    await refresh();
                    notify("账号列表已重新加载", "success");
                  }),
              },
              {
                label: "刷新签到状态",
                onClick: () =>
                  act("checkin", async () => {
                    await Api.WorkBuddyCheckinStatus();
                    await refresh();
                    notify("签到状态已刷新", "success");
                  }),
              },
              {
                label: "刷新全部令牌",
                onClick: () =>
                  act("token", async () => {
                    await Api.RefreshWorkBuddyToken();
                    await refresh();
                    notify("令牌已刷新", "success");
                  }),
              },
            ]}
          />
        </div>
      </div>

      <PlatformFilters accounts={accounts} platform={platform} setPlatform={setPlatform} />
      <div className="card flush account-card">
        <div className="card-head">
          <div className="seg" aria-label="账号状态">
            {[
              ["all", "全部"], ["enabled", "启用"], ["disabled", "停用"], ["invalid", "失效"],
              ["cooling", "冷却中"], ["unchecked", "未签到"],
            ].map(([id, label]) => (
              <button key={id} type="button" aria-pressed={status === id}
                className={"seg-item" + (status === id ? " on" : "")} onClick={() => setStatus(id)}>
                {label}
              </button>
            ))}
          </div>
          <div className="wrap row">
            <span className="mute">显示 {filtered.length} / {accounts.length}</span>
            <select className="select" value={order} aria-label="积分排序" onChange={(e) => setOrder(e.target.value)}>
              <option value="default">默认排序</option>
              <option value="desc">积分从高到低</option>
              <option value="asc">积分从低到高</option>
            </select>
            <label className="search-box">
              <Search size={15} />
              <input className="input" placeholder="搜索昵称 / 手机号 / ID / 代理"
                value={q} onChange={(e) => setQ(e.target.value)} />
            </label>
          </div>
        </div>
        {accounts.length === 0 ? (
          <div className="empty">
            <div className="empty-title">号池还是空的</div>
            <div>可以从本机已登录的桌面端导入，或粘贴导入码</div>
            <button className="btn btn-primary btn-sm" onClick={() => setAddOpen(true)}>
              添加账号
            </button>
          </div>
        ) : filtered.length === 0 ? (
          <div className="empty">
            <div className="empty-title">没有匹配的账号</div>
            <button
              className="btn btn-sm"
              onClick={() => {
                setPlatform("all");
                setStatus("all");
                setQ("");
              }}
            >
              清除筛选
            </button>
          </div>
        ) : (
          <div className="table-wrap">
            <table className="grid">
              <thead>
                <tr>
                  <th>平台</th>
                  <th>账号</th>
                  <th>剩余积分 / 总量</th>
                  <th>签到</th>
                  <th>代理</th>
                  <th>启用</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {filtered.map((a) => (
                  <tr key={a.id} className={a.active ? "is-selected" : ""} style={{ "--accent": COLORS[a.platform] }}>
                    <td>{platTag(a.platform)}</td>
                    <td>
                      <div className="row" style={{ gap: 6, alignItems: "center" }}>
                        <span className="truncate account-name" title={acctLabel(a)}>
                          {acctLabel(a)}
                        </span>
                        {a.active ? <span className="tag tag-primary">当前</span> : null}
                        {!a.enabled ? <span className="tag">停用</span> : null}
                        {a.coolingSeconds > 0 ? (
                          <span className="tag tag-warning">冷却 {a.coolingSeconds}s</span>
                        ) : null}
                        {a.platform === "workbuddy" && !a.hasDeviceToken ? (
                          <span className="tag tag-warning" title="缺少 x-device-token，聊天可能被拒">
                            无设备令牌
                          </span>
                        ) : null}
                      </div>
                      <div className="mute mono" style={{ fontSize: "var(--fs-xs)" }}>
                        {realNick(a.nickname, a.platform) && (a.phone || a.username) ? `${a.phone || a.username} · ` : ""}
                        {shortId(a.userId || a.id, 14)}
                        {a.platform === "qoder" && a.region === "intl" ? " · 国际版" : ""}
                        {a.plan ? ` · ${a.plan}` : ""}
                        {a.accessTTLDays ? ` · Access ${a.accessTTLDays.toFixed(1)}d` : ""}
                      </div>
                    </td>
                    <td style={{ minWidth: 150 }} title={creditTitle(a)}>
                      <div className="credit-total">
                        {prettyCredit(a.credits)}
                        {a.quotaTotal ? <span className="mute"> / {prettyCredit(a.quotaTotal)}</span> : null}
                      </div>
                      {a.credits >= 0 && a.quotaTotal ? (
                        <div className={"bar" + (quotaPct(a) < 15 ? " danger" : quotaPct(a) < 35 ? " warn" : "")}>
                          <i style={{ width: quotaPct(a) + "%" }} />
                        </div>
                      ) : a.creditsErr ? (
                        <div className="mute" style={{ fontSize: "var(--fs-xs)" }} title={a.creditsErr}>
                          {a.creditsErr}
                        </div>
                      ) : null}
                    </td>
                    <td>
                      {a.invalid ? (
                        <span className="row" style={{ gap: 6, alignItems: "center" }}>
                          <span className="tag tag-danger" title={a.creditsErr || a.checkinErr || "凭据失效，请重新粘贴 Authorization"}>
                            凭据失效
                          </span>
                          {a.platform === "workbuddy" || a.platform === "trae" ? (
                            <button className="btn btn-sm" onClick={() => setReauthAcc(a)}>
                              重新授权
                            </button>
                          ) : null}
                        </span>
                      ) : a.todayCheckedIn ? (
                        <span className="tag tag-success">已签到{a.streakDays ? ` · ${a.streakDays} 天` : ""}</span>
                      ) : (
                        <span className="tag">未签到</span>
                      )}
                      {a.checkinErr ? (
                        <div className="mute" style={{ fontSize: "var(--fs-xs)" }} title={a.checkinErr}>
                          签到查询失败
                        </div>
                      ) : null}
                      {a.dailyCredit ? (
                        <div className="mute" style={{ fontSize: "var(--fs-xs)" }}>
                          每日 +{a.dailyCredit}
                        </div>
                      ) : null}
                    </td>
                    <td className="mono mute truncate proxy-cell" title={maskProxy(a.proxy) || "直连"}>
                      {maskProxy(a.proxy) || "直连"}
                    </td>
                    <td>
                      <button
                        type="button"
                        className={"switch" + (a.enabled ? " on" : "")}
                        aria-label={a.enabled ? "停用账号" : "启用账号"}
                        role="switch" aria-checked={a.enabled} disabled={!!busy}
                        onClick={() => toggleEnabled(a)}
                      />
                    </td>
                    <td className="row-actions">
                      <ActionMenu
                        label="操作"
                        items={[
                          { label: a.active ? "取消固定" : "设为当前", onClick: () => setActive(a) },
                          ...(a.platform === "workbuddy" || a.platform === "trae"
                            ? [
                                { label: "重新授权 / 更新凭据", onClick: () => setReauthAcc(a) },
                                { sep: true },
                              ]
                            : [{ sep: true }]),
                          { label: "导出导入码（不含代理）", onClick: () => exportCode(a, false) },
                          { label: "导出导入码（含代理）", onClick: () => exportCode(a, true) },
                          { label: "修改代理", onClick: () => setProxyAcc(a) },
                          { label: "复制账号 ID", onClick: () => copyId(a) },
                          { sep: true },
                          { label: "删除", danger: true, onClick: () => setDelAcc(a) },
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

      <AddAccountModal open={addOpen} onClose={() => setAddOpen(false)} />
      <ProxyModal acc={proxyAcc} onClose={() => setProxyAcc(null)} />
      <ReauthModal acc={reauthAcc} onClose={() => setReauthAcc(null)} />

      <Modal
        open={!!delAcc}
        title="删除账号"
        size="narrow"
        onClose={() => setDelAcc(null)}
        footer={
          <>
            <button className="btn" onClick={() => setDelAcc(null)}>
              取消
            </button>
            <button className="btn btn-danger" onClick={remove} disabled={busy === "delete"}>
              {busy === "delete" ? "删除中…" : "确认删除"}
            </button>
          </>
        }
      >
        <div className="stack-tight">
          <div>
            确认删除 <b>{acctLabel(delAcc)}</b>？
          </div>
          <div className="notice notice-warn">账号凭据与它的签到/领取记录会一并删除，无法撤销。</div>
        </div>
      </Modal>

      <Modal
        open={!!exportBox}
        title={"导入码 · " + (exportBox?.title || "")}
        size="narrow"
        onClose={() => setExportBox(null)}
        footer={
          <>
            <button className="btn" onClick={() => setExportBox(null)}>
              关闭
            </button>
            <button
              className="btn btn-primary"
              onClick={async () => {
                const ok = await copyText(exportBox.code);
                notify(ok ? "导入码已复制" : "复制失败，请手动选择复制", ok ? "success" : "error");
              }}
            >
              复制
            </button>
          </>
        }
      >
        <div className="stack-tight">
          <textarea className="textarea mono" readOnly value={exportBox?.code || ""} style={{ minHeight: 220 }} />
          <div className="field-note">导入码含账号凭据，请只发给你自己的另一台机器。</div>
        </div>
      </Modal>
    </div>
  );
}

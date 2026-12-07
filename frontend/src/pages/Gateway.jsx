import { useEffect, useState } from "react";
import { Api } from "../lib/wails.js";
import { copyText, fmtCtx } from "../lib/format.js";

export default function Gateway({ st, refresh, notify }) {
  const [models, setModels] = useState([]);
  const [unified, setUnified] = useState([]);
  const [busy, setBusy] = useState(false);
  const [showKey, setShowKey] = useState(false);

  useEffect(() => {
    let alive = true;
    Api.WorkBuddyModels()
      .then((m) => { if (alive && Array.isArray(m)) setModels(m); })
      .catch(() => {});
    Api.UnifiedModels()
      .then((m) => { if (alive && Array.isArray(m)) setUnified(m); })
      .catch(() => {});
    return () => { alive = false; };
  }, []);

  const base = st.baseURL || "http://127.0.0.1:8800/v1";
  const lanOn = !!st.lanAccess;
  const requireKey = !!st.requireKeyLoopback;
  const lanToken = st.lanToken || "";
  const lanURLs = Array.isArray(st.lanURLs) ? st.lanURLs : [];
  const lanBase = lanURLs[0] || "http://192.168.x.x:8800/v1";
  const keyText = lanToken ? (showKey ? lanToken : `${lanToken.slice(0, 10)}…${lanToken.slice(-6)}`) : "—";
  const fwCmd = 'netsh advfirewall firewall add rule name="WorkBuddyPool 8800" dir=in action=allow protocol=TCP localport=8800 profile=private';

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

  const copy = async (text, label) => {
    const ok = await copyText(text);
    notify(ok ? `已复制 ${label}` : text);
  };

  const toggleLan = async () => {
    if (!lanOn && !window.confirm("开启后，同一局域网内持有访问 Key 的设备都能使用这个号池。确定开启？")) return;
    await act(
      () => Api.WorkBuddySetLanAccess(!lanOn),
      lanOn ? "已关闭局域网访问，仅监听 127.0.0.1" : "已开启局域网访问，访问 Key 见下方"
    );
  };

  const toggleRequireKey = async () => {
    if (!requireKey && !window.confirm("开启后本机客户端也必须带访问 Key，未配置 Key 的客户端会返回 401。确定开启？")) return;
    await act(
      () => Api.WorkBuddySetRequireKeyLoopback(!requireKey),
      requireKey ? "已关闭本机 Key 校验，127.0.0.1 恢复免 Key" : "已开启本机 Key 校验，请在各客户端配置访问 Key"
    );
  };

  const regenLan = async () => {
    if (!window.confirm("重新生成后旧访问 Key 立即失效，已连接的局域网客户端会断开。继续？")) return;
    await act(() => Api.WorkBuddyRegenerateLanKey(), "局域网访问 Key 已重新生成");
  };

  const curl = `curl ${base}/chat/completions \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"glm-5.4","stream":true,"messages":[{"role":"user","content":"你好"}]}'`;

  const lanCurl = [
    `curl ${lanBase}/chat/completions`,
    `  -H "Authorization: Bearer <访问 Key>"`,
    `  -H "Content-Type: application/json"`,
    `  -d '{"model":"glm-5.4","stream":true,"messages":[{"role":"user","content":"你好"}]}'`,
  ].join(" " + String.fromCharCode(92) + "\n");

  return (
    <div className="dash">
      <div className="page-head">
        <h2>网关与接入</h2>
        <span className="page-sub">统一 OpenAI 兼容网关：WorkBuddy + Qoder + Trae 账号池共用，同名模型自动合并</span>
        <span className="spacer" />
        {st.running ? (
          <button disabled={busy} onClick={() => act(() => Api.StopWorkBuddyBridge(), "网关已停止")}>停止网关</button>
        ) : (
          <button className="primary glow" disabled={busy} onClick={() => act(() => Api.StartWorkBuddyBridge(), "网关已启动")}>启动网关</button>
        )}
      </div>

      <div className="grid-2">
        <div className="card">
          <h3>运行状态</h3>
          <div className="stat-line" style={{ marginBottom: 14 }}>
            <div>
              <div className="stat-num" style={{ fontSize: 18 }}>{st.running ? "运行中" : "已停止"}</div>
              <span className="muted">状态</span>
            </div>
            <div>
              <div className="stat-num" style={{ fontSize: 18 }}>{st.requests || 0}</div>
              <span className="muted">已代理请求</span>
            </div>
            <div>
              <div className="stat-num" style={{ fontSize: 18 }}>{unified.length || models.length}</div>
              <span className="muted">可用模型</span>
            </div>
          </div>
          <div className="kv">
            <span className="k">监听地址</span><span className="v mono">{st.addr || "127.0.0.1:8800"}{lanOn ? "（所有网卡）" : ""}</span>
            <span className="k">Base URL</span><span className="v mono">{base}</span>
            <span className="k">上游</span><span className="v mono">WorkBuddy / Qoder / Trae 内网网关（按置顶账号平台自动路由）</span>
            <span className="k">API Key</span><span className="v mono">{requireKey ? "本机与局域网请求都要填访问 Key" : lanOn ? "局域网请求填访问 Key；本机任意" : "本机任意（局域网未开启）"}</span>
          </div>
          <div className="toolbar" style={{ marginTop: 14 }}>
            <button disabled={busy} onClick={() => copy(base, "Base URL")}>复制 Base URL</button>
            <button disabled={busy} onClick={() => act(() => Api.RefreshWorkBuddyToken(), "已刷新号池凭据")}>续期全部凭据</button>
          </div>
          {st.lastError ? <div style={{ marginTop: 10, color: "#f87171", fontSize: 12 }}>{st.lastError}</div> : null}
        </div>

        <div className="card">
          <h3>接入配置</h3>
          <div className="field-note" style={{ marginBottom: 10 }}>
            · 供应商：自定义 → <span className="mono">OpenAI Compatible</span>，协议 Chat Completions<br />
            · Base URL：<span className="mono">{base}</span>，API Key {requireKey ? "填访问 Key（本机也需要）" : "任意"}<br />
            · Model ID：从统一列表选；置顶 WorkBuddy / Qoder / Trae 账号分别走对应平台原生模型<br />
            · 需要统一命名时到「设置 → 模型映射」建别名（同一个 ID 分别映射各平台模型）
          </div>
          <pre className="mono" style={{ whiteSpace: "pre-wrap", fontSize: 12, background: "rgba(0,0,0,.25)", border: "1px solid var(--border)", borderRadius: 10, padding: 10, margin: 0 }}>
{curl}
          </pre>
          <div className="toolbar" style={{ marginTop: 10 }}>
            <button onClick={() => copy(curl, "示例命令")}>复制命令</button>
          </div>
        </div>
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>局域网访问</h3>
          <span className={"tag " + (lanOn ? "green" : "")}>{lanOn ? "已开启" : "未开启"}</span>
          <span className="spacer" />
          <button className={lanOn ? "danger" : "primary"} disabled={busy} onClick={toggleLan}>
            {lanOn ? "关闭局域网访问" : "开启局域网访问"}
          </button>
        </div>
        {!lanOn ? (
          <div className="field-note" style={{ lineHeight: 1.9 }}>
            默认只监听 <span className="mono">127.0.0.1:8800</span>。开启后监听 <span className="mono">0.0.0.0:8800</span>，
            局域网设备可用；<b>非本机请求必须带访问 Key</b>，本机仍可直接访问。
            <div>建议只在专用网络临时开启；同一局域网内拿到 Key 的设备都能消耗号池额度。</div>
          </div>
        ) : (
          <>
            <div style={{ color: "#fbbf24", fontSize: 12, marginBottom: 10 }}>
              安全提示：访问 Key 等同于号池使用权；局域网内是 HTTP 明文，建议只在可信网络使用，不用时点右上角关闭。
            </div>
            <div className="kv" style={{ marginBottom: 12 }}>
              <span className="k">访问 Key</span>
              <span className="v" style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                <span className="mono">{keyText}</span>
                <button style={{ padding: "2px 8px" }} disabled={busy} onClick={() => setShowKey((v) => !v)}>{showKey ? "隐藏" : "显示"}</button>
                <button style={{ padding: "2px 8px" }} disabled={busy || !lanToken} onClick={() => copy(lanToken, "访问 Key")}>复制 Key</button>
                <button style={{ padding: "2px 8px" }} disabled={busy} onClick={regenLan}>重新生成</button>
              </span>
              <span className="k">局域网 Base URL</span>
              <span className="v">
                {lanURLs.length ? lanURLs.map((u) => (
                  <div key={u} style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 4 }}>
                    <span className="mono" style={{ fontSize: 12 }}>{u}</span>
                    <button style={{ padding: "2px 8px" }} disabled={busy} onClick={() => copy(u, "局域网 Base URL")}>复制</button>
                  </div>
                )) : <span className="muted">未检测到局域网 IPv4 地址（检查网卡后刷新）</span>}
              </span>
            </div>
            <div className="field-note" style={{ marginBottom: 6 }}>
              客户端 Base URL 用上面的地址（已含 /v1）；API Key 填访问 Key。{requireKey ? "已开启本机 Key 校验，127.0.0.1 也要带 Key。" : "本机 127.0.0.1 仍免 Key。"}
            </div>
            <pre className="mono" style={{ whiteSpace: "pre-wrap", fontSize: 12, background: "rgba(0,0,0,.25)", border: "1px solid var(--border)", borderRadius: 10, padding: 10, margin: 0 }}>
{lanCurl}
            </pre>
            <div className="toolbar" style={{ marginTop: 10 }}>
              <button disabled={busy} onClick={() => copy(lanCurl, "局域网调用命令")}>复制调用命令</button>
              <button disabled={busy} onClick={() => copy(fwCmd, "防火墙放行命令")}>复制防火墙放行命令</button>
            </div>
            <div className="field-note" style={{ marginTop: 8 }}>
              其他设备连不上：在管理员 PowerShell 运行防火墙命令（仅专用网络），或到 Windows 防火墙手动允许 TCP 8800。
            </div>
          </>
        )}
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>本机请求 Key 校验</h3>
          <span className={"tag " + (requireKey ? "green" : "")}>{requireKey ? "已开启" : "未开启"}</span>
          <span className="spacer" />
          <button className={requireKey ? "danger" : ""} disabled={busy} onClick={toggleRequireKey}>
            {requireKey ? "关闭本机 Key 校验" : "开启本机 Key 校验"}
          </button>
        </div>
        <div className="field-note" style={{ lineHeight: 1.9 }}>
          默认 127.0.0.1 回环请求免 Key，本机任何程序都能调用号池。开启后，本机请求也必须带访问 Key
          （与局域网共用同一个 Key，`/healthz` 除外），可防止本机脚本误用或盗用额度。
        </div>
        {requireKey ? (
          <div className="kv" style={{ marginTop: 10 }}>
            <span className="k">访问 Key</span>
            <span className="v" style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
              <span className="mono">{keyText}</span>
              <button style={{ padding: "2px 8px" }} disabled={busy} onClick={() => setShowKey((v) => !v)}>{showKey ? "隐藏" : "显示"}</button>
              <button style={{ padding: "2px 8px" }} disabled={busy || !lanToken} onClick={() => copy(lanToken, "访问 Key")}>复制 Key</button>
              <button style={{ padding: "2px 8px" }} disabled={busy} onClick={regenLan}>重新生成</button>
            </span>
            <span className="k">示例</span>
            <span className="v mono" style={{ fontSize: 12 }}>curl {base}/chat/completions -H "Authorization: Bearer &lt;访问 Key&gt;" ...</span>
          </div>
        ) : null}
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 8 }}>
          <h3 style={{ margin: 0 }}>统一可用模型（{unified.length}）</h3>
          <span className="spacer" />
          <button disabled={!unified.length} onClick={() => copy(unified.map((m) => m.id).join("\n"), "全部模型 ID")}>复制全部 ID</button>
        </div>
        <div className="field-note" style={{ marginBottom: 10 }}>
          同名模型跨平台合并为一行；「支持平台」表示哪些平台的账号池能直出该模型。模型 ID 即客户端请求时填的 <span className="mono">model</span>。
        </div>
        <div className="table-wrap" style={{ maxHeight: 320 }}>
          <table className="grid">
            <thead>
              <tr>
                <th>Model ID</th>
                <th>名称</th>
                <th>支持平台</th>
                <th style={{ width: 72 }}>操作</th>
              </tr>
            </thead>
            <tbody>
              {unified.map((m) => (
                <tr key={m.id}>
                  <td className="mono">{m.id}</td>
                  <td>{m.name || "-"}</td>
                  <td>
                    {(m.platforms || []).map((p) => (
                      <span key={p} className={"tag " + (p === "qoder" ? "green" : "blue")} style={{ marginRight: 4 }}>
                        {p === "qoder" ? "Qoder" : p === "trae" ? "Trae" : "WorkBuddy"}
                      </span>
                    ))}
                  </td>
                  <td>
                    <button style={{ padding: "0 8px" }} onClick={() => copy(m.id, "模型 ID")}>复制</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      <div className="card">
        <h3>WorkBuddy 原生模型（{models.length}）</h3>
        <div className="table-wrap" style={{ maxHeight: 380 }}>
          <table className="grid">
            <thead>
              <tr>
                <th>Model ID</th>
                <th>名称</th>
                <th>上下文</th>
                <th>工具</th>
                <th>图片</th>
              </tr>
            </thead>
            <tbody>
              {models.map((m) => (
                <tr key={m.id}>
                  <td>{m.id}</td>
                  <td>{m.name}</td>
                  <td>{fmtCtx(m.maxInput)}</td>
                  <td>{m.supportsTool ? "✓" : "-"}</td>
                  <td>{m.supportsImage ? "✓" : "-"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

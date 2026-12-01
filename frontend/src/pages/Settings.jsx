import { useEffect, useState } from "react";
import { Api } from "../lib/wails.js";
import { copyText } from "../lib/format.js";

const EMPTY_ALIAS = { id: "", name: "", workbuddy: "", qoder: "", trae: "" };

// 原生 select 的弹层在 WebView2 里是浅色的，改成内联暗色列表，跟随主题。
function ModelSelect({ value, options, onChange, disabled }) {
  const [open, setOpen] = useState(false);
  const current = options.find((o) => o.value === value);
  const text = value ? (current ? current.label : value) : "— 不映射 —";
  return (
    <div className="msel">
      <button type="button" className="msel-btn" disabled={disabled || options.length === 0} onClick={() => setOpen((v) => !v)}>
        <span className="msel-text" title={value || ""}>{text}</span>
        <span className="msel-caret">{open ? "▴" : "▾"}</span>
      </button>
      {open ? (
        <div className="msel-list">
          <div className={"msel-opt" + (!value ? " sel" : "")} onClick={() => { onChange(""); setOpen(false); }}>
            — 不映射 —
          </div>
          {options.map((o) => (
            <div
              key={o.value}
              className={"msel-opt" + (o.value === value ? " sel" : "")}
              title={o.value}
              onClick={() => { onChange(o.value); setOpen(false); }}
            >
              {o.label}
            </div>
          ))}
        </div>
      ) : null}
    </div>
  );
}

export default function Settings({ st, refresh, notify }) {
  const [busy, setBusy] = useState(false);
  const [aliases, setAliases] = useState([]);
  const [wbModels, setWbModels] = useState([]);
  const [qdModels, setQdModels] = useState([]);
  const [trModels, setTrModels] = useState([]);
  const [mapBusy, setMapBusy] = useState(false);
  const [modelCount, setModelCount] = useState(0);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const [al, wm, qm, tm, mv] = await Promise.all([
          Api.GetModelAliases(),
          Api.PlatformModels("workbuddy"),
          Api.PlatformModels("qoder"),
          Api.PlatformModels("trae"),
          Api.UnifiedModels(),
        ]);
        if (!alive) return;
        setAliases(Array.isArray(al) ? al : []);
        setWbModels(Array.isArray(wm) ? wm : []);
        setQdModels(Array.isArray(qm) ? qm : []);
        setTrModels(Array.isArray(tm) ? tm : []);
        setModelCount(Array.isArray(mv) ? mv.length : 0);
      } catch (e) {
        console.warn("[settings] 加载模型映射失败:", e);
      }
    })();
    return () => { alive = false; };
  }, []);

  const updAlias = (i, patch) => setAliases((list) => list.map((a, j) => (j === i ? { ...a, ...patch } : a)));
  const addAlias = () => setAliases((list) => [...list, { ...EMPTY_ALIAS }]);
  const delAlias = (i) => setAliases((list) => list.filter((_, j) => j !== i));
  const inp = { background: "transparent", border: "1px solid rgba(255,255,255,.18)", borderRadius: 8, padding: "4px 8px", color: "inherit", width: "100%", fontSize: 12, boxSizing: "border-box" };

  const saveAliases = async () => {
    setMapBusy(true);
    try {
      const clean = aliases
        .map((a) => ({
          id: (a.id || "").trim(),
          name: (a.name || "").trim(),
          workbuddy: (a.workbuddy || "").trim(),
          qoder: (a.qoder || "").trim(),
          trae: (a.trae || "").trim(),
        }))
        .filter((a) => a.id);
      await Api.SetModelAliases(clean);
      notify(clean.length ? `模型映射已保存（${clean.length} 条）` : "模型映射已清空");
      await refresh();
    } catch (e) {
      notify("保存模型映射失败: " + e);
    } finally {
      setMapBusy(false);
    }
  };

  const dir = (st.accountsPath || "").replace(/[\\/][^\\/]+$/, "") || "%APPDATA%\\workbuddy-pool";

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

  const setAuto = (v) => act(() => Api.WorkBuddySetAutoCheckin(v), v ? "已开启每日自动领取" : "已关闭每日自动领取");

  const openDir = () => act(async () => { await Api.WorkBuddyOpenDataDir(); });

  const copyDir = async () => {
    const ok = await copyText(dir);
    notify(ok ? "已复制数据目录" : "复制失败，请手动复制：" + dir);
  };

  return (
    <div className="dash">
      <div className="page-head">
        <h2>设置</h2>
        <span className="page-sub">本客户端的数据、自动领取与运行信息</span>
      </div>

      <div className="split">
        <div className="card">
          <h3>自动化</h3>
          <div className="kv" style={{ marginBottom: 14 }}>
            <span className="k">每日自动领取</span>
            <span className="v">
              <label style={{ display: "flex", alignItems: "center", gap: 8, cursor: "pointer" }}>
                <input type="checkbox" checked={!!st.autoCheckin} disabled={busy} onChange={(e) => setAuto(e.target.checked)} />
                {st.autoCheckin ? "已开启" : "未开启"}
              </label>
            </span>
            <span className="k">检查周期</span>
            <span className="v">每 30 分钟；客户端启动 45 秒后先跑一轮</span>
            <span className="k">凭据续期</span>
            <span className="v">每 6 小时；Access 不足 3 天时按号刷新</span>
            <span className="k">积分刷新</span>
            <span className="v">启动时 + 每 5 分钟后台自动刷新</span>
          </div>
          <div className="toolbar" style={{ marginBottom: 12 }}>
            <button className="primary" disabled={busy} onClick={() => act(() => Api.RefreshWorkBuddyToken(), "已刷新号池凭据")}>续期全部凭据</button>
            <span className="muted" style={{ fontSize: 12 }}>立即为号池里所有账号续期一次</span>
          </div>
          <div className="field-note">
            自动领取会先查签到状态，未领且活动有效才领取；重复领取由服务端幂等处理。
          </div>
        </div>

        <div className="card">
          <h3>数据与路径</h3>
          <div className="kv" style={{ marginBottom: 14 }}>
            <span className="k">数据目录</span><span className="v mono" style={{ fontSize: 12 }}>{dir}</span>
            <span className="k">号池文件</span><span className="v mono" style={{ fontSize: 12 }}>{st.accountsPath || "-"}</span>
            <span className="k">设置文件</span><span className="v mono" style={{ fontSize: 12 }}>settings.json（同目录）</span>
          </div>
          <div className="toolbar">
            <button className="primary" disabled={busy} onClick={openDir}>打开数据目录</button>
            <button disabled={busy} onClick={copyDir}>复制路径</button>
            <button disabled={busy} onClick={() => act(() => Api.WorkBuddyReloadAccounts(), "已从磁盘重新加载号池")}>重新加载号池</button>
          </div>
        </div>
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 6 }}>
          <h3 style={{ margin: 0 }}>模型映射</h3>
          <span className="spacer" />
          <span className="muted" style={{ fontSize: 12 }}>当前合并后可用模型 {modelCount} 个</span>
          <button disabled={mapBusy} onClick={addAlias}>新增映射</button>
          <button className="primary" disabled={mapBusy} onClick={saveAliases}>{mapBusy ? "保存中…" : "保存映射"}</button>
        </div>
        <div className="field-note" style={{ marginBottom: 10, lineHeight: 1.9 }}>
          同名模型跨平台已自动合并，不同名可在这里建别名。客户端请求左侧 <span className="mono">自定义模型 ID</span> 时，
          网关按「当前置顶账号的平台」取对应列的原生模型：置顶 WorkBuddy / Qoder / Trae 账号分别用对应列；
          只配了一边时自动用已配置的平台，都没配会报错。
        </div>
        {aliases.length === 0 ? (
          <div className="field-note">还没有自定义映射。原生模型名已可直接调用；需要统一命名时点「新增映射」。</div>
        ) : (
          <div style={{ display: "grid", gap: 8 }}>
            <div style={{ display: "grid", gridTemplateColumns: "1.2fr 1.1fr 1.5fr 1.5fr 1.5fr 64px", gap: 8, fontSize: 12, color: "rgba(255,255,255,.6)" }}>
              <span>自定义模型 ID</span><span>显示名</span><span>WorkBuddy 模型</span><span>Qoder 模型</span><span>Trae CN 模型</span><span />
            </div>
            {aliases.map((a, i) => (
              <div key={i} style={{ display: "grid", gridTemplateColumns: "1.2fr 1.1fr 1.5fr 1.5fr 1.5fr 64px", gap: 8, alignItems: "start" }}>
                <input style={inp} value={a.id || ""} placeholder="如 deepseek-v4" onChange={(e) => updAlias(i, { id: e.target.value })} />
                <input style={inp} value={a.name || ""} placeholder="显示名（可选）" onChange={(e) => updAlias(i, { name: e.target.value })} />
                <ModelSelect value={a.workbuddy || ""} options={wbModels} onChange={(v) => updAlias(i, { workbuddy: v })} />
                <ModelSelect value={a.qoder || ""} options={qdModels} onChange={(v) => updAlias(i, { qoder: v })} />
                <ModelSelect value={a.trae || ""} options={trModels} onChange={(v) => updAlias(i, { trae: v })} />
                <button disabled={mapBusy} onClick={() => delAlias(i)}>删除</button>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="card">
        <h3>关于</h3>
        <div className="kv">
          <span className="k">客户端</span><span className="v">统一号池客户端 v1.2（WorkBuddy + Qoder + Trae）</span>
          <span className="k">定位</span><span className="v">一个 8800 网关聚合多平台账号池；相同模型合并，不同模型可自定义映射</span>
          <span className="k">网关端口</span><span className="v mono">{st.addr || "127.0.0.1:8800"}</span>
          <span className="k">上游</span><span className="v mono">WorkBuddy / Qoder / Trae 各自内网网关，按置顶账号平台自动路由</span>
        </div>
      </div>
    </div>
  );
}

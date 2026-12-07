import { useEffect, useState } from "react";
import { Api, openExternal } from "../lib/wails.js";
import { copyText } from "../lib/format.js";
import { motion, AnimatePresence } from "../lib/motion.jsx";

const EMPTY_ALIAS = { id: "", name: "", workbuddy: "", qoder: "", trae: "", platform: "" };

// 原生 select 的弹层在 WebView2 里是浅色的，改成内联暗色列表，跟随主题。
function ModelSelect({ value, options, onChange, disabled, emptyLabel = "— 不映射 —" }) {
  const [open, setOpen] = useState(false);
  const current = options.find((o) => o.value === value);
  const text = value ? (current ? current.label : value) : emptyLabel;
  return (
    <div className="msel">
      <button type="button" className="msel-btn" disabled={disabled || options.length === 0} onClick={() => setOpen((v) => !v)}>
        <span className="msel-text" title={value || ""}>{text}</span>
        <span className="msel-caret">{open ? "▴" : "▾"}</span>
      </button>
      {open ? (
        <div className="msel-list">
          <div className={"msel-opt" + (!value ? " sel" : "")} onClick={() => { onChange(""); setOpen(false); }}>
            {emptyLabel}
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
  const [prices, setPrices] = useState([]);
  const [priceBusy, setPriceBusy] = useState(false);
  const [autoStart, setAutoStart] = useState(false);
  const [trayOn, setTrayOn] = useState(false);
  const [updBusy, setUpdBusy] = useState(false);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const [al, wm, qm, tm, mv, pr, as, tray] = await Promise.all([
          Api.GetModelAliases(),
          Api.PlatformModels("workbuddy"),
          Api.PlatformModels("qoder"),
          Api.PlatformModels("trae"),
          Api.UnifiedModels(),
          Api.WorkBuddyModelPrices(),
          Api.WorkBuddyAutoStart(),
          Api.WorkBuddyCloseToTray(),
        ]);
        if (!alive) return;
        setAliases(Array.isArray(al) ? al : []);
        setWbModels(Array.isArray(wm) ? wm : []);
        setQdModels(Array.isArray(qm) ? qm : []);
        setTrModels(Array.isArray(tm) ? tm : []);
        setModelCount(Array.isArray(mv) ? mv.length : 0);
        if (pr && typeof pr === "object") {
          const rows = Object.keys(pr).sort().map((k) => ({ model: k, in: String(pr[k].in ?? 0), out: String(pr[k].out ?? 0) }));
          setPrices(rows);
        }
        setAutoStart(!!as);
        setTrayOn(!!tray);
      } catch (e) {
        console.warn("[settings] 加载设置失败:", e);
      }
    })();
    return () => { alive = false; };
  }, []);

  const updAlias = (i, patch) => setAliases((list) => list.map((a, j) => (j === i ? { ...a, ...patch } : a)));
  const addAlias = () => setAliases((list) => [...list, { ...EMPTY_ALIAS }]);
  const delAlias = (i) => setAliases((list) => list.filter((_, j) => j !== i));
  const inp = { background: "transparent", border: "1px solid rgba(255,255,255,.18)", borderRadius: 8, padding: "4px 8px", color: "inherit", width: "100%", fontSize: 12, boxSizing: "border-box" };

  const updPrice = (i, patch) => setPrices((list) => list.map((p, j) => (j === i ? { ...p, ...patch } : p)));
  const addPrice = () => setPrices((list) => [...list, { model: "", in: "0", out: "0" }]);
  const delPrice = (i) => setPrices((list) => list.filter((_, j) => j !== i));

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
          platform: (a.platform || "").trim(),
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

  const savePrices = async () => {
    setPriceBusy(true);
    try {
      const map = {};
      for (const p of prices) {
        const model = (p.model || "").trim();
        if (!model) continue;
        const pin = Number(p.in);
        const pout = Number(p.out);
        map[model] = { in: Number.isFinite(pin) && pin >= 0 ? pin : 0, out: Number.isFinite(pout) && pout >= 0 ? pout : 0 };
      }
      await Api.WorkBuddySetModelPrices(map);
      notify(`模型单价已保存（${Object.keys(map).length} 条）`);
      await refresh();
    } catch (e) {
      notify("保存单价失败: " + e);
    } finally {
      setPriceBusy(false);
    }
  };

  const toggleAutoStart = async (v) => {
    setAutoStart(v);
    setBusy(true);
    try {
      await Api.WorkBuddySetAutoStart(v);
      notify(v ? "已开启开机自启" : "已关闭开机自启");
      await refresh();
    } catch (e) {
      setAutoStart(!v);
      notify("操作失败: " + e);
    } finally {
      setBusy(false);
    }
  };

  const toggleTray = async (v) => {
    setTrayOn(v);
    setBusy(true);
    try {
      await Api.WorkBuddySetCloseToTray(v);
      notify(v ? "已开启：关闭窗口时最小化到托盘" : "已关闭：关闭窗口直接退出");
      await refresh();
    } catch (e) {
      setTrayOn(!v);
      notify("操作失败: " + e);
    } finally {
      setBusy(false);
    }
  };

  const checkUpdate = async () => {
    setUpdBusy(true);
    try {
      const tag = await Api.WorkBuddyCheckUpdate();
      await refresh();
      notify(tag ? `发现新版本 ${tag}，见下方「关于」` : "已是最新版本（或网络不可达）");
    } catch (e) {
      notify("检查更新失败: " + e);
    } finally {
      setUpdBusy(false);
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
            <span className="k">开机自启</span>
            <span className="v">
              <label style={{ display: "flex", alignItems: "center", gap: 8, cursor: "pointer" }}>
                <input type="checkbox" checked={autoStart} disabled={busy} onChange={(e) => toggleAutoStart(e.target.checked)} />
                {autoStart ? "已开启（登录 Windows 后自动运行）" : "未开启"}
              </label>
            </span>
            <span className="k">关闭窗口时</span>
            <span className="v">
              <label style={{ display: "flex", alignItems: "center", gap: 8, cursor: "pointer" }}>
                <input type="checkbox" checked={trayOn} disabled={busy} onChange={(e) => toggleTray(e.target.checked)} />
                {trayOn ? "最小化到托盘（托盘菜单可退出）" : "直接退出程序"}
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
          默认按「当前置顶账号的平台」取对应列的原生模型；<b>平台策略</b>选固定平台后，该模型始终走此平台（与置顶无关），
          可以在同一个客户端里把不同模型分给不同平台。固定平台但该列未填会直接报错，不静默换平台。
        </div>
        {aliases.length === 0 ? (
          <div className="field-note">还没有自定义映射。原生模型名已可直接调用；需要统一命名时点「新增映射」。</div>
        ) : (
          <div style={{ display: "grid", gap: 8 }}>
            <div style={{ display: "grid", gridTemplateColumns: "1.1fr 0.9fr 1.1fr 1.4fr 1.4fr 1.4fr 56px", gap: 8, fontSize: 12, color: "rgba(255,255,255,.6)" }}>
              <span>自定义模型 ID</span><span>显示名</span><span>平台策略</span><span>WorkBuddy 模型</span><span>Qoder 模型</span><span>Trae CN 模型</span><span />
            </div>
            <AnimatePresence initial={false}>
            {aliases.map((a, i) => (
              <motion.div
                key={`${a.id || "new"}-${i}`}
                layout
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, x: -10 }}
                transition={{ duration: 0.22 }}
                style={{ display: "grid", gridTemplateColumns: "1.1fr 0.9fr 1.1fr 1.4fr 1.4fr 1.4fr 56px", gap: 8, alignItems: "start" }}
              >
                <input style={inp} value={a.id || ""} placeholder="如 deepseek-v4" onChange={(e) => updAlias(i, { id: e.target.value })} />
                <input style={inp} value={a.name || ""} placeholder="显示名（可选）" onChange={(e) => updAlias(i, { name: e.target.value })} />
                <ModelSelect
                  value={a.platform || ""}
                  emptyLabel="跟随置顶"
                  options={[
                    { value: "workbuddy", label: "固定 WorkBuddy" },
                    { value: "qoder", label: "固定 Qoder" },
                    { value: "trae", label: "固定 Trae CN" },
                  ]}
                  onChange={(v) => updAlias(i, { platform: v })}
                />
                <ModelSelect value={a.workbuddy || ""} options={wbModels} onChange={(v) => updAlias(i, { workbuddy: v })} />
                <ModelSelect value={a.qoder || ""} options={qdModels} onChange={(v) => updAlias(i, { qoder: v })} />
                <ModelSelect value={a.trae || ""} options={trModels} onChange={(v) => updAlias(i, { trae: v })} />
                <button disabled={mapBusy} onClick={() => delAlias(i)}>删除</button>
              </motion.div>
            ))}
            </AnimatePresence>
          </div>
        )}
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 6 }}>
          <h3 style={{ margin: 0 }}>用量单价</h3>
          <span className="spacer" />
          <span className="muted" style={{ fontSize: 12 }}>每百万 token 单价，用于总览页费用估算</span>
          <button disabled={priceBusy} onClick={addPrice}>新增单价</button>
          <button className="primary" disabled={priceBusy} onClick={savePrices}>{priceBusy ? "保存中…" : "保存单价"}</button>
        </div>
        <div className="field-note" style={{ marginBottom: 10, lineHeight: 1.9 }}>
          按请求里的 <span className="mono">model</span> 名称匹配（不区分大小写）；未配置单价的模型费用按 0 计。
          单价只影响本地估算，不会影响实际扣费。
        </div>
        {prices.length === 0 ? (
          <div className="field-note">还没有配置单价。点「新增单价」添加模型名称与输入/输出单价。</div>
        ) : (
          <div style={{ display: "grid", gap: 8 }}>
            <div style={{ display: "grid", gridTemplateColumns: "2fr 1fr 1fr 56px", gap: 8, fontSize: 12, color: "rgba(255,255,255,.6)" }}>
              <span>模型名（与请求 model 一致）</span><span>输入 / 百万 token</span><span>输出 / 百万 token</span><span />
            </div>
            <AnimatePresence initial={false}>
            {prices.map((p, i) => (
              <motion.div
                key={`${p.model || "new"}-${i}`}
                layout
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, x: -10 }}
                transition={{ duration: 0.22 }}
                style={{ display: "grid", gridTemplateColumns: "2fr 1fr 1fr 56px", gap: 8 }}
              >
                <input style={inp} value={p.model || ""} placeholder="如 glm-5.4" onChange={(e) => updPrice(i, { model: e.target.value })} />
                <input style={inp} value={p.in} placeholder="0" onChange={(e) => updPrice(i, { in: e.target.value })} />
                <input style={inp} value={p.out} placeholder="0" onChange={(e) => updPrice(i, { out: e.target.value })} />
                <button disabled={priceBusy} onClick={() => delPrice(i)}>删除</button>
              </motion.div>
            ))}
            </AnimatePresence>
          </div>
        )}
      </div>

      <div className="card">
        <div className="toolbar" style={{ marginBottom: 8 }}>
          <h3 style={{ margin: 0 }}>关于</h3>
          <span className="spacer" />
          <button disabled={updBusy} onClick={checkUpdate}>{updBusy ? "检查中…" : "检查更新"}</button>
        </div>
        <div className="kv">
          <span className="k">客户端</span><span className="v">统一号池客户端 v{st.version || "1.2.1"}（WorkBuddy + Qoder + Trae）</span>
          <span className="k">更新</span>
          <span className="v">
            {st.updateLatest ? (
              <span>
                发现新版本 <b>{st.updateLatest}</b>
                {st.updateURL ? <button style={{ padding: "0 8px", marginLeft: 8 }} onClick={() => openExternal(st.updateURL)}>去下载</button> : null}
              </span>
            ) : "已是最新版本（启动时自动检查，离线不影响使用）"}
          </span>
          <span className="k">定位</span><span className="v">一个 8800 网关聚合多平台账号池；相同模型合并，不同模型可自定义映射</span>
          <span className="k">网关端口</span><span className="v mono">{st.addr || "127.0.0.1:8800"}</span>
          <span className="k">上游</span><span className="v mono">WorkBuddy / Qoder / Trae 各自内网网关，按置顶账号平台自动路由</span>
        </div>
      </div>
    </div>
  );
}

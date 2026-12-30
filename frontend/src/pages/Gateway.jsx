import { useCallback, useEffect, useMemo, useState } from "react";
import { useApp } from "../lib/app-context.js";
import { Api } from "../lib/wails.js";
import GatewayPanel from "../components/GatewayPanel.jsx";
import { CodeXml, Copy, Eye, EyeOff, Network, Radio } from "lucide-react";
import Modal from "../components/Modal.jsx";
import { copyText, fmtWhen } from "../lib/format.js";

import { PLAT_LABEL, PLATFORMS } from "../lib/metrics.js";
const FW_CMD =
  'netsh advfirewall firewall add rule name="WorkBuddyPool 8800" dir=in action=allow protocol=TCP localport=8800 profile=private';

const TABS = [
  ["access", "接入"],
  ["models", "模型"],
  ["aliases", "映射"],
  ["prices", "单价"],
];

function platTag(platform) {
  return (
    <span className={"plat-tag plat-" + platform}>
      <span className="plat-dot" />
      {PLAT_LABEL[platform] || platform}
    </span>
  );
}

function CopyField({ value, label, onCopy, secret = false }) {
  const [revealed, setRevealed] = useState(false);
  const text = secret && !revealed && value ? "••••••••••••••••" : value;
  return (
    <div className="copy-field">
      <code title={text}>{text || "—"}</code>
      {secret && <button className="btn btn-ghost btn-sm" aria-label={revealed ? "隐藏访问 Key" : "显示访问 Key"}
        onClick={() => setRevealed(!revealed)}>
        {revealed ? <EyeOff size={15}/> : <Eye size={15}/>}
      </button>}
      <button className="btn btn-sm" onClick={() => onCopy(value, label)} disabled={!value}>
        <Copy size={13} />复制
      </button>
    </div>
  );
}

function AccessTab() {
  const { st, refresh, notify, go, gwBusy } = useApp();
  const [busy, setBusy] = useState("");

  const run = async (key, fn) => {
    if (busy) return;
    setBusy(key);
    try {
      await fn();
    } catch (e) {
      notify(e?.message || String(e), "error");
    } finally {
      setBusy("");
    }
  };

  const copy = async (text, label) => {
    const ok = await copyText(text || "");
    notify(ok ? `${label}已复制` : "复制失败", ok ? "success" : "error");
  };

  const setLan = (v) =>
    run("lan", async () => {
      await Api.WorkBuddySetLanAccess(v);
      await refresh();
      notify(v ? "局域网访问已开启" : "局域网访问已关闭", "success");
    });

  const setLoopback = (v) =>
    run("loopback", async () => {
      await Api.WorkBuddySetRequireKeyLoopback(v);
      await refresh();
      notify(v ? "本机请求也需要访问 Key" : "本机请求免访问 Key", "success");
    });

  const regen = () =>
    run("regen", async () => {
      await Api.WorkBuddyRegenerateLanKey();
      await refresh();
      notify("访问 Key 已重新生成", "success");
    });

  const base = st?.baseURL || "—";
  const active = st.accounts?.find((a) => a.id === st.activeAccountId);

  return (
    <div className="stack">
      <div className="grid grid-sidebar">
        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title"><CodeXml size={18} />本机接入</div>
              <div className="card-sub">OpenAI 兼容接口，把客户端的 base_url 指到这里</div>
            </div>
          </div>
          <div className="stack">
            <div className="field">
              <div className="field-label">Base URL</div>
              <CopyField value={st?.baseURL} label="Base URL " onCopy={copy} />
            </div>
            <div className="field">
              <div className="field-label">API Key</div>
              {st.requireKeyLoopback ? <CopyField secret value={st.lanToken} label="访问 Key " onCopy={copy} />
                : <div className="snippet">本机免校验，可填写任意值</div>}
            </div>
            <div className="field">
              <div className="field-label">curl 示例</div>
              <div className="snippet">
                {`curl ${base}/chat/completions \\\n  -H "Content-Type: application/json" \\\n  -H "Authorization: Bearer ${st?.requireKeyLoopback ? "<Key>" : "any"}" \\\n  -d '{"model":"${st?.modelCount ? "deepseek-v4.1-flash" : "model"}","messages":[{"role":"user","content":"hi"}]}'`}
              </div>
            </div>
          </div>
        </div>

        <div className="card">
          <div className="card-head">
            <div>
              <div className="card-title"><Radio size={18} />运行详情</div>
              <div className="card-sub">请求数从本次应用启动时开始累计</div>
            </div>
            <button className="text-link" onClick={() => go("usage", "requests")}>请求记录</button>
          </div>
          <dl className="kv runtime-details">
            <dt>状态</dt>
            <dd>
              <span className={"dot " + (st?.running ? "on" : "off")} /> {st?.running ? "运行中" : "已停止"}
            </dd>
            <dt>监听</dt>
            <dd className="mono">{st.running ? st.addr : "—"}</dd>
            <dt>账号策略</dt>
            <dd>{active ? "固定账号 · " + PLAT_LABEL[active.platform] : "按平台自动轮询"}</dd>
            <dt>启动时间</dt>
            <dd>{st?.startedAt ? fmtWhen(st.startedAt) : "—"}</dd>
            <dt>请求</dt>
            <dd>
              成功 {st?.requests ?? 0} 次 · 失败 {st?.requestErrors ?? 0} 次
            </dd>
            <dt>最近请求</dt>
            <dd>{st?.lastRequestAt ? fmtWhen(st.lastRequestAt) : "—"}</dd>
            <dt>最近错误</dt>
            <dd className="truncate" title={st?.lastChatError || ""}>
              {st?.lastChatError || "—"}
            </dd>
          </dl>
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <div>
            <div className="card-title"><Network size={18} />局域网访问</div>
            <div className="card-sub">让同一局域网的其它设备也能用这个网关</div>
          </div>
          <button
            type="button"
            className={"switch" + (st?.lanAccess ? " on" : "")}
            aria-label="局域网访问" role="switch" aria-checked={!!st.lanAccess}
            disabled={!!busy || gwBusy}
            onClick={() => setLan(!st?.lanAccess)}
          />
        </div>
        <div className="stack">
          {st?.lanAccess ? (
            <>
              <div className="field">
                <div className="field-label">局域网地址</div>
                <div className="stack-tight">
                  {(st.lanURLs || []).map((u) => (
                    <CopyField key={u} value={u} label="局域网地址 " onCopy={copy} />
                  ))}
                  {(st.lanURLs || []).length === 0 ? <div className="mute">未检测到局域网地址</div> : null}
                </div>
              </div>
              <div className="field">
                <div className="field-label">访问 Key</div>
                <div className="row" style={{ gap: "var(--sp-2)" }}>
                  <div className="grow">
                    <CopyField secret value={st?.lanToken} label="访问 Key " onCopy={copy} />
                  </div>
                  <button className="btn" onClick={regen} disabled={!!busy}>
                    {busy === "regen" ? "生成中…" : "重新生成"}
                  </button>
                </div>
                <div className="field-note">非本机请求必须带这个 Key；重新生成后旧 Key 立即失效。</div>
              </div>
              <div className="field">
                <div className="field-label">防火墙放行命令</div>
                <CopyField value={FW_CMD} label="防火墙放行命令 " onCopy={copy} />
                <div className="field-note">其他设备连不上时，在管理员 PowerShell 运行（仅专用网络）。</div>
              </div>
            </>
          ) : (
            <div className="notice">当前仅允许本机访问，局域网内的其他设备无法连接。</div>
          )}
          <div className="list-row" style={{ padding: 0, borderBottom: 0 }}>
            <div className="grow">
              <div>本机请求也校验 Key</div>
              <div className="mute" style={{ fontSize: "var(--fs-xs)" }}>
                开启后本机回环请求同样需要带访问 Key
              </div>
            </div>
            <button
              type="button"
              className={"switch" + (st?.requireKeyLoopback ? " on" : "")}
              aria-label="本机请求也校验 Key" role="switch" aria-checked={!!st.requireKeyLoopback}
              disabled={!!busy}
              onClick={() => setLoopback(!st?.requireKeyLoopback)}
            />
          </div>
        </div>
      </div>
    </div>
  );
}

function ModelsTab() {
  const [models, setModels] = useState([]);
  const [native, setNative] = useState({});
  const [q, setQ] = useState("");
  const [plat, setPlat] = useState("all");
  const { notify } = useApp();

  useEffect(() => {
    Api.UnifiedModels()
      .then((list) => setModels(list || []))
      .catch(() => setModels([]));
    Promise.all(
      PLATFORMS.map((p) =>
        Api.PlatformModels(p)
          .then((list) => [p, list || []])
          .catch(() => [p, []])
      )
    ).then((pairs) => setNative(Object.fromEntries(pairs)));
  }, []);

  const filtered = useMemo(() => {
    const kw = q.trim().toLowerCase();
    return models.filter((m) => {
      if (plat !== "all" && !(m.platforms || []).includes(plat)) return false;
      if (!kw) return true;
      return [m.id, m.name].some((v) => (v || "").toLowerCase().includes(kw));
    });
  }, [models, q, plat]);

  const copy = async (id) => {
    const ok = await copyText(id);
    notify(ok ? "模型名已复制" : "复制失败", ok ? "success" : "error");
  };

  const copyAll = async () => {
    const ok = await copyText(filtered.map((m) => m.id).join("\n"));
    notify(ok ? "全部模型 ID 已复制" : "复制失败", ok ? "success" : "error");
  };

  return (
    <div className="stack">
    <div className="card flush">
      <div className="card-head">
        <div>
          <div className="card-title">模型目录</div>
          <div className="card-sub">
            共 {models.length} 个 · 显示 {filtered.length} 个
          </div>
        </div>
        <div className="row" style={{ gap: "var(--sp-2)" }}>
          <div className="seg">
            {[["all", "全部"], ...PLATFORMS.map((p) => [p, PLAT_LABEL[p]])].map(([id, label]) => (
              <button
                key={id}
                type="button"
                className={"seg-item" + (plat === id ? " on" : "")}
                onClick={() => setPlat(id)}
              >
                {label}
              </button>
            ))}
          </div>
          <input
            className="input"
            style={{ width: 200 }}
            placeholder="搜索模型"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
          <button className="btn" onClick={copyAll} disabled={filtered.length === 0}>
            复制全部 ID
          </button>
        </div>
      </div>
      {filtered.length === 0 ? (
        <div className="empty">
          <div className="empty-title">没有匹配的模型</div>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="grid">
            <thead>
              <tr>
                <th>模型 ID</th>
                <th>名称</th>
                <th>可用平台</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {filtered.map((m) => (
                <tr key={m.id}>
                  <td className="mono">{m.id}</td>
                  <td className="truncate" style={{ maxWidth: 260 }}>
                    {m.name || "—"}
                  </td>
                  <td>
                    <div className="wrap" style={{ gap: 4 }}>
                      {(m.platforms || []).map((p) => (
                        <span key={p}>{platTag(p)}</span>
                      ))}
                      {(m.platforms || []).length === 0 ? <span className="mute">—</span> : null}
                    </div>
                  </td>
                  <td className="row-actions">
                    <button className="btn btn-ghost btn-sm" onClick={() => copy(m.id)}>
                      复制
                    </button>
                  </td>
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
          <div className="card-title">各平台原生模型</div>
          <div className="card-sub">网关实际调用的模型名，配置映射和排查时用</div>
        </div>
      </div>
      <div className="stack">
        {PLATFORMS.filter((p) => plat === "all" || plat === p).map((p) => (
          <div className="field" key={p}>
            <div className="field-label">
              {PLAT_LABEL[p]}（{(native[p] || []).length}）
            </div>
            <div className="snippet">
              {(native[p] || []).map((m) => m.value || m.label).join("\n") || "—"}
            </div>
          </div>
        ))}
      </div>
    </div>
    </div>
  );
}

function AliasModal({ open, value, options, onClose, onSave, busy }) {
  const [form, setForm] = useState(value);
  useEffect(() => setForm(value), [value]);
  if (!form) return null;

  const set = (k, v) => setForm((f) => ({ ...f, [k]: v }));

  const field = (key, platform) => (
    <div className="field">
      <div className="field-label">{PLAT_LABEL[platform]} 原生模型</div>
      <select className="select" value={form[key] || ""} onChange={(e) => set(key, e.target.value)}>
        <option value="">（不映射）</option>
        {(options[platform] || []).map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </div>
  );

  return (
    <Modal
      open={open}
      title={form.__isNew ? "新增映射" : "编辑映射 · " + form.id}
      onClose={onClose}
      footer={
        <>
          <button className="btn" onClick={onClose}>
            取消
          </button>
          <button className="btn btn-primary" onClick={() => onSave(form)} disabled={busy || !form.id.trim()}>
            {busy ? "保存中…" : "保存"}
          </button>
        </>
      }
    >
      <div className="stack">
        <div className="grid grid-2">
          <div className="field">
            <div className="field-label">客户端模型名</div>
            <input
              className="input mono"
              value={form.id}
              placeholder="deepseek-v4"
              onChange={(e) => set("id", e.target.value)}
            />
          </div>
          <div className="field">
            <div className="field-label">显示名（可选）</div>
            <input className="input" value={form.name || ""} onChange={(e) => set("name", e.target.value)} />
          </div>
        </div>
        <div className="field">
          <div className="field-label">固定平台</div>
          <select className="select" value={form.platform || ""} onChange={(e) => set("platform", e.target.value)}>
            <option value="">跟随当前账号</option>
            {PLATFORMS.map((p) => (
              <option key={p} value={p}>
                {PLAT_LABEL[p]}
              </option>
            ))}
          </select>
          <div className="field-note">留空时按账号所属平台选择对应映射；指定后固定走该平台。</div>
        </div>
        <div className="grid grid-3">
          {field("workbuddy", "workbuddy")}
          {field("qoder", "qoder")}
          {field("trae", "trae")}
        </div>
      </div>
    </Modal>
  );
}

function AliasesTab() {
  const { refresh, notify } = useApp();
  const [list, setList] = useState([]);
  const [options, setOptions] = useState({});
  const [editing, setEditing] = useState(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const [aliases, wb, qd, tr] = await Promise.all([
        Api.GetModelAliases(),
        Api.PlatformModels("workbuddy"),
        Api.PlatformModels("qoder"),
        Api.PlatformModels("trae"),
      ]);
      setList(aliases || []);
      setOptions({ workbuddy: wb || [], qoder: qd || [], trae: tr || [] });
    } catch (e) {
      notify("读取映射失败：" + (e?.message || e), "error");
    }
  }, [notify]);

  useEffect(() => {
    load();
  }, [load]);

  const save = async (form) => {
    setBusy(true);
    try {
      const next = list.slice();
      const clean = {
        id: form.id.trim(),
        name: form.name || "",
        workbuddy: form.workbuddy || "",
        qoder: form.qoder || "",
        trae: form.trae || "",
        platform: form.platform || "",
      };
      const idx = next.findIndex((a) => a.id === form.__origId);
      if (idx >= 0) next[idx] = clean;
      else next.push(clean);
      await Api.SetModelAliases(next);
      await refresh();
      await load();
      notify("映射已保存", "success");
      setEditing(null);
    } catch (e) {
      notify("保存映射失败：" + (e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  };

  const remove = async (id) => {
    setBusy(true);
    try {
      await Api.SetModelAliases(list.filter((a) => a.id !== id));
      await refresh();
      await load();
      notify("映射已删除", "success");
    } catch (e) {
      notify("删除映射失败：" + (e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="card flush">
      <div className="card-head">
        <div>
          <div className="card-title">模型映射</div>
          <div className="card-sub">把客户端请求的模型名映射到各平台原生模型</div>
        </div>
        <button
          className="btn btn-primary btn-sm"
          onClick={() =>
            setEditing({
              __isNew: true,
              __origId: "",
              id: "",
              name: "",
              workbuddy: "",
              qoder: "",
              trae: "",
              platform: "",
            })
          }
        >
          新增映射
        </button>
      </div>
      {list.length === 0 ? (
        <div className="empty">
          <div className="empty-title">还没有自定义映射</div>
          <div>不配置也能用：直接请求模型目录里的模型名即可</div>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="grid">
            <thead>
              <tr>
                <th>客户端模型名</th>
                <th>显示名</th>
                <th>固定平台</th>
                <th>WorkBuddy</th>
                <th>Qoder</th>
                <th>Trae CN</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {list.map((a) => (
                <tr key={a.id}>
                  <td className="mono">{a.id}</td>
                  <td className="truncate" style={{ maxWidth: 180 }}>
                    {a.name || "—"}
                  </td>
                  <td>{a.platform ? platTag(a.platform) : <span className="mute">跟随账号</span>}</td>
                  <td className="mono mute truncate" style={{ maxWidth: 160 }} title={a.workbuddy}>
                    {a.workbuddy || "—"}
                  </td>
                  <td className="mono mute truncate" style={{ maxWidth: 160 }} title={a.qoder}>
                    {a.qoder || "—"}
                  </td>
                  <td className="mono mute truncate" style={{ maxWidth: 160 }} title={a.trae}>
                    {a.trae || "—"}
                  </td>
                  <td className="row-actions">
                    <button
                      className="btn btn-ghost btn-sm"
                      onClick={() => setEditing({ ...a, __isNew: false, __origId: a.id })}
                    >
                      编辑
                    </button>
                    <button className="btn btn-ghost btn-sm" onClick={() => remove(a.id)} disabled={busy}>
                      删除
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <AliasModal
        open={!!editing}
        value={editing}
        options={options}
        busy={busy}
        onClose={() => setEditing(null)}
        onSave={save}
      />
    </div>
  );
}

function PricesTab() {
  const { refresh, notify } = useApp();
  const [rows, setRows] = useState([]);
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [suggest, setSuggest] = useState([]);

  const load = useCallback(async () => {
    try {
      const [prices, models, aliases] = await Promise.all([
        Api.WorkBuddyModelPrices(),
        Api.UnifiedModels(),
        Api.GetModelAliases(),
      ]);
      const list = Object.entries(prices || {}).map(([model, p]) => ({ model, in: p.in, out: p.out }));
      list.sort((a, b) => a.model.localeCompare(b.model));
      setRows(list);
      setDirty(false);
      const names = new Set(list.map((r) => r.model));
      const extra = [...(models || []).map((m) => m.id), ...(aliases || []).map((a) => a.id)].filter(
        (n) => n && !names.has(n)
      );
      setSuggest(Array.from(new Set(extra)));
    } catch (e) {
      notify("读取单价失败：" + (e?.message || e), "error");
    }
  }, [notify]);

  useEffect(() => {
    load();
  }, [load]);

  const update = (i, patch) => {
    setRows((list) => list.map((r, idx) => (idx === i ? { ...r, ...patch } : r)));
    setDirty(true);
  };

  const addRow = () => {
    setRows((list) => [...list, { model: "", in: 0, out: 0 }]);
    setDirty(true);
  };

  const removeRow = (i) => {
    setRows((list) => list.filter((_, idx) => idx !== i));
    setDirty(true);
  };

  const save = async () => {
    setBusy(true);
    try {
      const map = {};
      rows.forEach((r) => {
        const model = (r.model || "").trim();
        if (!model) return;
        map[model] = { in: Number(r.in) || 0, out: Number(r.out) || 0 };
      });
      await Api.WorkBuddySetModelPrices(map);
      await refresh();
      await load();
      notify("单价已保存", "success");
    } catch (e) {
      notify("保存单价失败：" + (e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="card flush">
      <div className="card-head">
        <div>
          <div className="card-title">模型单价</div>
          <div className="card-sub">每百万 token，币种自行统一；用于用量页的费用估算</div>
        </div>
        <div className="row" style={{ gap: "var(--sp-2)" }}>
          <button className="btn btn-sm" onClick={addRow}>
            添加一行
          </button>
          <button className="btn btn-primary btn-sm" onClick={save} disabled={busy || !dirty}>
            {busy ? "保存中…" : "保存"}
          </button>
        </div>
      </div>
      {rows.length === 0 ? (
        <div className="empty">
          <div className="empty-title">还没有配置单价</div>
          <div>不填也能统计 token，只是没有费用估算</div>
          <button className="btn btn-sm" onClick={addRow}>
            添加一行
          </button>
        </div>
      ) : (
        <div className="table-wrap">
          <table className="grid">
            <thead>
              <tr>
                <th>模型</th>
                <th className="num">输入单价</th>
                <th className="num">输出单价</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((r, i) => (
                <tr key={i}>
                  <td>
                    <input
                      className="input mono"
                      list="price-models"
                      value={r.model}
                      placeholder="模型名"
                      onChange={(e) => update(i, { model: e.target.value })}
                    />
                  </td>
                  <td className="num">
                    <input
                      className="input num"
                      style={{ width: 110, textAlign: "right" }}
                      type="number"
                      min="0"
                      step="0.01"
                      value={r.in}
                      onChange={(e) => update(i, { in: e.target.value })}
                    />
                  </td>
                  <td className="num">
                    <input
                      className="input num"
                      style={{ width: 110, textAlign: "right" }}
                      type="number"
                      min="0"
                      step="0.01"
                      value={r.out}
                      onChange={(e) => update(i, { out: e.target.value })}
                    />
                  </td>
                  <td className="row-actions">
                    <button className="btn btn-ghost btn-sm" onClick={() => removeRow(i)}>
                      删除
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <datalist id="price-models">
        {suggest.map((n) => (
          <option key={n} value={n} />
        ))}
      </datalist>
    </div>
  );
}

export default function Gateway() {
  const { st } = useApp();
  const [tab, setTabState] = useState(() => {
    const t = new URLSearchParams(window.location.search).get("tab");
    return TABS.some(([id]) => id === t) ? t : "access";
  });

  const setTab = (id) => {
    setTabState(id);
    const url = new URL(window.location.href);
    url.searchParams.set("tab", id);
    window.history.replaceState({}, "", url);
  };

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-title">网关配置</div>
          <div className="page-sub">OpenAI 兼容接口 · {st.modelCount} 个模型</div>
        </div>
        <div className="page-actions">
          <div className="seg">
            {TABS.map(([id, label]) => (
              <button
                key={id}
                type="button"
                className={"seg-item" + (tab === id ? " on" : "")}
                onClick={() => setTab(id)}
              >
                {label}
              </button>
            ))}
          </div>
        </div>
      </div>

      {tab === "access" && <><GatewayPanel onModels={() => setTab("models")} /><AccessTab /></>}
      {tab === "models" ? <ModelsTab /> : null}
      {tab === "aliases" ? <AliasesTab /> : null}
      {tab === "prices" ? <PricesTab /> : null}
    </div>
  );
}

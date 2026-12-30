import { useCallback, useEffect, useMemo, useState } from "react";
import { useApp } from "../lib/app-context.js";
import { Api, openExternal } from "../lib/wails.js";
import { Database, FolderOpen, Gift, Monitor, PanelsTopLeft, Power, ScrollText, ShieldCheck, Sparkles } from "lucide-react";
import { copyText } from "../lib/format.js";

const TABS = [
  ["general", "通用"],
  ["capture", "取号"],
  ["logs", "日志"],
  ["about", "关于"],
];

function SwitchRow({ title, desc, on, busy, onToggle, icon: Icon }) {
  return (
    <div className="list-row setting-row">
      <span className="setting-icon"><Icon size={17} /></span>
      <div className="grow">
        <div>{title}</div>
        {desc ? (
          <div className="mute" style={{ fontSize: "var(--fs-xs)" }}>
            {desc}
          </div>
        ) : null}
      </div>
      <button
        type="button"
        className={"switch" + (on ? " on" : "")}
        aria-label={title} role="switch" aria-checked={!!on}
        disabled={!!busy}
        onClick={onToggle}
      />
    </div>
  );
}

function GeneralTab() {
  const { st, notify, effects, changeEffects, toggleAuto, autoBusy } = useApp();
  const [autoStart, setAutoStart] = useState(false);
  const [closeToTray, setCloseToTray] = useState(false);
  const [dataDir, setDataDir] = useState("");
  const [busy, setBusy] = useState("");

  useEffect(() => {
    Api.WorkBuddyAutoStart().then(setAutoStart).catch(() => {});
    Api.WorkBuddyCloseToTray().then(setCloseToTray).catch(() => {});
    Api.WorkBuddyDataDir().then(setDataDir).catch(() => {});
  }, []);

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

  return (
    <div className="grid grid-2 system-general">
      <div className="card">
        <div className="card-head">
          <div>
            <div className="card-title">启动与后台</div>
          </div>
        </div>
        <div className="stack">
          <SwitchRow
            icon={Power} title="开机自动启动"
            desc="登录 Windows 后自动拉起网关"
            on={autoStart}
            busy={busy}
            onToggle={() =>
              run("autostart", async () => {
                await Api.WorkBuddySetAutoStart(!autoStart);
                setAutoStart(await Api.WorkBuddyAutoStart());
                notify(!autoStart ? "已设置开机自启" : "已取消开机自启", "success");
              })
            }
          />
          <SwitchRow
            icon={PanelsTopLeft} title="关闭窗口时最小化到托盘"
            desc="关闭后网关继续在后台运行"
            on={closeToTray}
            busy={busy}
            onToggle={() =>
              run("tray", async () => {
                await Api.WorkBuddySetCloseToTray(!closeToTray);
                setCloseToTray(await Api.WorkBuddyCloseToTray());
                notify(!closeToTray ? "关闭时将最小化到托盘" : "关闭时将直接退出", "success");
              })
            }
          />
        </div>
      </div>
      <div className="card">
        <div className="card-head"><div className="card-title">自动领取与显示</div></div>
        <div className="stack">
          <SwitchRow icon={Gift} title="每日自动领取积分"
            desc="每天为启用的账号领取签到积分" on={st.autoCheckin}
            busy={autoBusy} onToggle={toggleAuto} />
          <SwitchRow icon={Sparkles} title="网关动态效果"
            desc="显示网关悬浮、流动线路和请求脉冲"
            on={effects} onToggle={() => changeEffects(!effects)} />
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <div>
            <div className="card-title"><Database size={18}/>本地数据</div>
            <div className="card-sub">账号凭据、签到记录与请求日志都只存在本机</div>
          </div>
          <button
            className="btn btn-sm"
            onClick={() =>
              run("open", async () => {
                await Api.WorkBuddyOpenDataDir();
              })
            }
            disabled={!!busy}
          >
            <FolderOpen size={14}/>打开目录
          </button>
        </div>
        <dl className="kv">
          <dt>目录</dt>
          <dd className="mono truncate" title={dataDir}>
            {dataDir || "—"}
          </dd>
          <dt>状态库</dt>
          <dd className="mono truncate" title={st?.storePath || ""}>
            {st?.storePath || "—"}
          </dd>
        </dl>
      </div>
    </div>
  );
}

function CaptureTab() {
  const { notify } = useApp();
  const [cap, setCap] = useState(null);
  const [desk, setDesk] = useState({});
  const [busy, setBusy] = useState("");

  const load = useCallback(async () => {
    try {
      const [c, wb, qd, qdIntl, tr] = await Promise.all([
        Api.WorkBuddyCaptureStatus(),
        Api.WorkBuddyCaptureDesktop(),
        Api.QoderCaptureDesktop("cn"),
        Api.QoderCaptureDesktop("intl"),
        Api.TraeCaptureDesktop(),
      ]);
      setCap(c || null);
      setDesk({ workbuddy: wb, qoder: qd, qoderIntl: qdIntl, trae: tr });
    } catch (e) {
      notify("读取取号状态失败：" + (e?.message || e), "error");
    }
  }, [notify]);

  useEffect(() => {
    load();
  }, [load]);

  const run = async (key, fn) => {
    if (busy) return;
    setBusy(key);
    try {
      const msg = await fn();
      await load();
      if (msg) notify(msg, "success");
    } catch (e) {
      notify(e?.message || String(e), "error");
    } finally {
      setBusy("");
    }
  };

  const desktopRow = (platform, label, launchKey, launch, restartKey, restart) => {
    const info = desk[platform] || {};
    const tagPlat = platform.startsWith("qoder") ? "qoder" : platform;
    return (
      <div className="list-row" key={platform}>
        <span className={"plat-tag plat-" + tagPlat}>
          <span className="plat-dot" />
          {label}
        </span>
        <div className="grow truncate">
          <div className="mono truncate" title={info.path || ""}>
            {info.path || "未找到安装路径"}
          </div>
          <div className="mute" style={{ fontSize: "var(--fs-xs)" }}>
            {info.running ? "运行中" : "未运行"}
          </div>
        </div>
        <button className="btn btn-sm" disabled={!!busy || !info.path} onClick={() => run(launchKey, launch)}>
          {busy === launchKey ? "启动中…" : "带代理启动"}
        </button>
        {restartKey ? (
          <button className="btn btn-sm" disabled={!!busy || !info.path} onClick={() => run(restartKey, restart)}>
            {busy === restartKey ? "重启中…" : "重启"}
          </button>
        ) : null}
      </div>
    );
  };

  return (
    <div className="stack">
      <div className="card">
        <div className="card-head">
          <div>
            <div className="card-title">取号代理</div>
            <div className="card-sub">只代理目标应用，不修改系统代理设置</div>
          </div>
          <div className="row" style={{ gap: "var(--sp-2)" }}>
            {cap?.caInstalled ? (
              <button
                className="btn btn-sm"
                disabled={!!busy}
                onClick={() => {
                  if (!window.confirm("卸载后三平台 HTTPS 抓号会失效，需要重新安装才能继续。确定卸载？")) return;
                  run("uninstall", () => Api.WorkBuddyCaptureUninstallCA().then(() => "证书已卸载"));
                }}
              >
                卸载证书
              </button>
            ) : (
              <button
                className="btn btn-sm"
                disabled={!!busy}
                onClick={() => run("install", () => Api.WorkBuddyCaptureInstallCA().then(() => "证书已安装"))}
              >
                安装证书
              </button>
            )}
            <button
              className="btn btn-sm"
              disabled={!!busy || cap?.running}
              title="先清理旧证书再安装当前这张；换版本后显示「未安装」时用它"
              onClick={() =>
                run("reinstall", async () => {
                  await Api.WorkBuddyCaptureUninstallCA();
                  const s = await Api.WorkBuddyCaptureInstallCA();
                  if (s && !s.caInstalled) throw new Error(s.lastError || "重装未生效");
                  return "根证书已重新安装（旧证书已清理）";
                })
              }
            >
              重新安装证书
            </button>
            <button
              className={"btn btn-sm " + (cap?.running ? "" : "btn-primary")}
              disabled={!!busy}
              onClick={() =>
                run(cap?.running ? "stop" : "start", () =>
                  (cap?.running ? Api.WorkBuddyCaptureStop() : Api.WorkBuddyCaptureStart()).then(() =>
                    cap?.running ? "取号代理已停止" : "取号代理已启动"
                  )
                )
              }
            >
              {busy === "start" || busy === "stop" ? "处理中…" : cap?.running ? "停止取号" : "启动取号"}
            </button>
          </div>
        </div>
        <dl className="kv">
          <dt>状态</dt>
          <dd>
            <span className={"dot " + (cap?.running ? "on" : "off")} /> {cap?.running ? "运行中" : "已停止"}
            {cap?.port ? <span className="mute mono"> · 端口 {cap.port}</span> : null}
          </dd>
          <dt>证书</dt>
          <dd>
            {cap?.caInstalled ? "已安装" : "未安装"}
            {cap?.caPath ? <span className="mute mono"> · {cap.caPath}</span> : null}
          </dd>
          <dt>已抓到</dt>
          <dd>
            {cap?.captured ?? 0} 个账号（WorkBuddy {cap?.capturedWorkBuddy ?? 0} · Qoder {cap?.capturedQoder ?? 0} ·
            Trae {cap?.capturedTrae ?? 0}）
          </dd>
          <dt>最近账号</dt>
          <dd className="truncate">
            {cap?.lastUser || cap?.lastQoder || cap?.lastTrae || "—"}
          </dd>
          <dt>最近错误</dt>
          <dd className="truncate" title={cap?.lastError || ""}>
            {cap?.lastError || "—"}
          </dd>
        </dl>
      </div>

      <div className="card flush">
        <div className="card-head">
          <div>
            <div className="card-title"><Monitor size={18}/>桌面端</div>
            <div className="card-sub">用带代理参数的方式启动，登录一次即可自动入池</div>
          </div>
          <button className="btn btn-ghost btn-sm" onClick={load} disabled={!!busy}>
            刷新
          </button>
        </div>
        {desktopRow(
          "workbuddy",
          "WorkBuddy",
          "wb-launch",
          () => Api.WorkBuddyCaptureLaunchDesktop()
        )}
        {desktopRow(
          "qoder",
          "Qoder CN",
          "qd-launch",
          () => Api.QoderCaptureLaunchDesktop("cn"),
          "qd-restart",
          () => Api.QoderCaptureRestartDesktop("cn")
        )}
        {desktopRow(
          "qoderIntl",
          "Qoder 国际",
          "qdi-launch",
          () => Api.QoderCaptureLaunchDesktop("intl"),
          "qdi-restart",
          () => Api.QoderCaptureRestartDesktop("intl")
        )}
        {desktopRow(
          "trae",
          "Trae CN",
          "tr-launch",
          () => Api.TraeCaptureLaunchDesktop(),
          "tr-restart",
          () => Api.TraeCaptureRestartDesktop()
        )}
      </div>
    </div>
  );
}

function LogsTab() {
  const { logs, setLogs, notify } = useApp();
  const [level, setLevel] = useState("all");
  const [q, setQ] = useState("");
  const [busy, setBusy] = useState(false);

  const reload = async () => {
    setBusy(true);
    try {
      setLogs((await Api.Logs()) || []);
    } catch (e) {
      notify("读取日志失败：" + (e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  };

  const clear = async () => {
    setBusy(true);
    try {
      await Api.ClearLogs();
      setLogs([]);
      notify("日志已清空", "success");
    } catch (e) {
      notify("清空日志失败：" + (e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  };

  const filtered = useMemo(() => {
    const kw = q.trim().toLowerCase();
    return (logs || [])
      .slice()
      .reverse()
      .filter((l) => {
        if (level !== "all" && l.level !== level) return false;
        if (!kw) return true;
        return (l.msg || "").toLowerCase().includes(kw);
      });
  }, [logs, level, q]);

  return (
    <div className="card flush">
      <div className="card-head">
        <div>
          <div className="card-title"><ScrollText size={18} />运行日志</div>
          <div className="card-sub">
            共 {logs?.length || 0} 条 · 显示 {filtered.length} 条（最新在前）
          </div>
        </div>
        <div className="row" style={{ gap: "var(--sp-2)" }}>
          <div className="seg">
            {[
              ["all", "全部"],
              ["info", "信息"],
              ["warn", "警告"],
              ["error", "错误"],
            ].map(([id, label]) => (
              <button
                key={id}
                type="button"
                className={"seg-item" + (level === id ? " on" : "")}
                onClick={() => setLevel(id)}
              >
                {label}
              </button>
            ))}
          </div>
          <input
            className="input"
            style={{ width: 180 }}
            placeholder="搜索日志"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
          <button className="btn btn-sm" onClick={reload} disabled={busy}>
            刷新
          </button>
          <button className="btn btn-ghost btn-sm" onClick={clear} disabled={busy}>
            清空
          </button>
        </div>
      </div>
      {filtered.length === 0 ? (
        <div className="empty">
          <div className="empty-title">没有日志</div>
        </div>
      ) : (
        <div className="modal-body" style={{ maxHeight: 520 }}>
          <div className="log-list">
            {filtered.map((l, i) => (
              <div className="log-line" key={(l.at || "") + "|" + i}>
                <span className="log-at">{l.at}</span>
                <span className={"log-level " + (l.level || "")}>{l.level}</span>
                <span className="log-msg">{l.msg}</span>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function AboutTab() {
  const { st, refresh, notify } = useApp();
  const [busy, setBusy] = useState(false);

  const check = async () => {
    setBusy(true);
    try {
      const latest = await Api.WorkBuddyCheckUpdate();
      await refresh();
      notify(latest ? `发现新版本 v${latest}` : "已经是最新版本", latest ? "success" : "info");
    } catch (e) {
      notify("检查更新失败：" + (e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="stack">
      <div className="card">
        <div className="card-head">
          <div>
            <div className="card-title"><img src="/logo-small.svg" width="24" alt="" />WorkBuddyPool</div>
            <div className="card-sub">当前版本 v{st?.version || "-"}</div>
          </div>
          <button className="btn btn-sm" onClick={check} disabled={busy}>
            {busy ? "检查中…" : "检查更新"}
          </button>
        </div>
        <div className="stack">
          {st?.updateLatest ? (
            <div className="notice notice-info">
              <div className="grow">发现新版本 v{st.updateLatest}</div>
              {st.updateURL ? (
                <button className="btn btn-sm" onClick={() => openExternal(st.updateURL)}>
                  打开下载页
                </button>
              ) : null}
            </div>
          ) : (
            <div className="notice">当前已是最新版本。</div>
          )}
          <dl className="kv">
            <dt>上游</dt>
            <dd className="mono truncate">{st?.upstream || "—"}</dd>
            <dt>网关地址</dt>
            <dd className="mono truncate">{st?.baseURL || "—"}</dd>
          </dl>
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <div>
            <div className="card-title"><ShieldCheck size={18}/>数据与隐私</div>
            <div className="card-sub">凭据只保存在本机，不会同步到任何服务器</div>
          </div>
        </div>
        <div className="stack-tight">
          <div className="notice">
            账号凭据、签到记录、请求日志都写在数据目录下的本地状态库里；导出导入码时才会把凭据交给你自己。
          </div>
          <div className="notice notice-warn">
            导入码等同于账号凭据，只发给你自己的另一台机器，不要贴到公开渠道。
          </div>
        </div>
      </div>
    </div>
  );
}

export default function System() {
  const { st } = useApp();
  const [tab, setTabState] = useState(() => {
    const t = new URLSearchParams(window.location.search).get("tab");
    return TABS.some(([id]) => id === t) ? t : "general";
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
          <div className="page-title">系统设置</div>
          <div className="page-sub">
            v{st?.version || "-"} · {st?.accountCount ?? 0} 个账号 · 网关 {st?.running ? "运行中" : "已停止"}
          </div>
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

      {tab === "general" ? <GeneralTab /> : null}
      {tab === "capture" ? <CaptureTab /> : null}
      {tab === "logs" ? <LogsTab /> : null}
      {tab === "about" ? <AboutTab /> : null}
    </div>
  );
}

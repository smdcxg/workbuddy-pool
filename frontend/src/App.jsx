import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppCtx } from "./lib/app-context.js";
import { AnimatePresence, EASE, motion } from "./lib/motion.jsx";
import { Api, desktopNotify, onEvent, waitForRuntime } from "./lib/wails.js";
import { fmtCredit } from "./lib/format.js";
import IgnitionFx from "./components/IgnitionFx.jsx";
import Overview from "./pages/Overview.jsx";
import Accounts from "./pages/Accounts.jsx";
import Gateway from "./pages/Gateway.jsx";
import Usage from "./pages/Usage.jsx";
import System from "./pages/System.jsx";

const NAV = [
  { id: "overview", label: "总览" },
  { id: "accounts", label: "账号" },
  { id: "gateway", label: "网关" },
  { id: "usage", label: "用量" },
  { id: "system", label: "系统" },
];

function readPage() {
  const p = new URLSearchParams(window.location.search).get("page");
  if (p === "today") return "overview";
  return NAV.some((n) => n.id === p) ? p : "overview";
}

export default function App() {
  const [page, setPage] = useState(readPage);
  const [st, setSt] = useState(null);
  const [fatal, setFatal] = useState("");
  const [gwBusy, setGwBusy] = useState(false);
  const [autoBusy, setAutoBusy] = useState(false);
  const [toasts, setToasts] = useState([]);
  const [logs, setLogs] = useState([]);

  const go = useCallback((id) => {
    setPage(id);
    const url = new URL(window.location.href);
    url.searchParams.set("page", id);
    window.history.replaceState({}, "", url);
  }, []);

  const notify = useCallback((msg, kind = "info") => {
    const id = Date.now() + Math.random();
    setToasts((list) => [...list.slice(-3), { id, msg, kind }]);
    setTimeout(() => setToasts((list) => list.filter((t) => t.id !== id)), 4000);
  }, []);

  const refresh = useCallback(async () => {
    try {
      setSt(await Api.WorkBuddyStatus());
    } catch (e) {
      // 绑定尚未就绪时忽略，下一次轮询会补上
    }
  }, []);

  useEffect(() => {
    const offs = [];
    let timer = 0;
    let cancelled = false;
    (async () => {
      const ok = await waitForRuntime();
      if (cancelled) return;
      if (!ok) {
        setFatal("Wails 运行时未就绪，请重新启动应用");
        return;
      }
      await refresh();
      if (cancelled) return;
      try {
        setLogs((await Api.Logs()) || []);
      } catch (e) {
        // 日志拿不到不影响主流程
      }
      offs.push(onEvent("workbuddy", refresh));
      offs.push(onEvent("log", (entry) => setLogs((list) => [...list.slice(-499), entry])));
      offs.push(
        onEvent("notify", (payload) => {
          const msg = payload?.msg || String(payload || "");
          const kind = payload?.kind || "info";
          if (!msg) return;
          notify(msg, kind);
          desktopNotify("WorkBuddyPool", msg);
        })
      );
      timer = setInterval(refresh, 15000);
    })();
    return () => {
      cancelled = true;
      offs.forEach((off) => off && off());
      clearInterval(timer);
    };
  }, [refresh, notify]);

  const toggleGateway = useCallback(async () => {
    if (gwBusy) return;
    const running = !!st?.running;
    setGwBusy(true);
    try {
      if (running) await Api.StopWorkBuddyBridge();
      else await Api.StartWorkBuddyBridge();
      await refresh();
      notify(running ? "网关已停止" : "网关已启动", "success");
    } catch (e) {
      notify("网关操作失败：" + (e?.message || e), "error");
    } finally {
      setGwBusy(false);
    }
  }, [gwBusy, st?.running, refresh, notify]);

  const toggleAuto = useCallback(async () => {
    if (autoBusy || !st) return;
    const next = !st.autoCheckin;
    setAutoBusy(true);
    try {
      await Api.WorkBuddySetAutoCheckin(next);
      await refresh();
      notify(next ? "已开启每日自动领取" : "已关闭每日自动领取", "success");
    } catch (e) {
      notify("自动领取切换失败：" + (e?.message || e), "error");
    } finally {
      setAutoBusy(false);
    }
  }, [autoBusy, st, refresh, notify]);

  const ctx = useMemo(
    () => ({ st, refresh, go, notify, logs, setLogs }),
    [st, refresh, go, notify, logs]
  );

  const running = !!st?.running;
  const auto = !!st?.autoCheckin;

  // 网关开关的「点火 / 熄止」编排动画：仅在状态真正翻转时播放一次。
  const [gwFx, setGwFx] = useState("");
  const [fxTick, setFxTick] = useState(null);
  const gwPillRef = useRef(null);
  const prevRunning = useRef(null);
  useEffect(() => {
    const prev = prevRunning.current;
    prevRunning.current = running;
    if (prev === null || prev === running) return;
    const mode = running ? "ignite" : "collapse";
    setGwFx(mode);
    setFxTick((t) => ({ seq: (t?.seq || 0) + 1, mode }));
    const t = setTimeout(() => setGwFx(""), 950);
    return () => clearTimeout(t);
  }, [running]);

  return (
    <AppCtx.Provider value={ctx}>
      <div className="app">
        <header className="topbar">
          <div className="brand">
            <img className="brand-mark" src="/logo.svg" alt="WorkBuddyPool" />
            WorkBuddyPool
            <span className="brand-sub">v{st?.version || "-"}</span>
          </div>
          <nav className="topnav">
            {NAV.map((n) => (
              <button
                key={n.id}
                type="button"
                className={"tnav" + (page === n.id ? " on" : "")}
                onClick={() => go(n.id)}
              >
                {n.label}
                {n.id === "accounts" && st ? <span className="tnav-badge">{st.accountCount}</span> : null}
              </button>
            ))}
          </nav>
          <div className="top-actions">
            <button
              ref={gwPillRef}
              type="button"
              className={"pill gw " + (running ? "on" : "off") + (gwBusy ? " busy" : "") + (gwFx ? " " + gwFx : "")}
              onClick={toggleGateway}
              disabled={gwBusy}
              title="启动 / 停止统一网关"
            >
              <span className="gw-aura" aria-hidden="true" />
              <span className="gw-live" aria-hidden="true" />
              <span className="gw-orb" aria-hidden="true">
                <span className="gw-rings">
                  <i />
                  <i />
                </span>
                <b />
              </span>
              <span className="gw-label">
                <span className="gw-text-off">网关已停止</span>
                <span className="gw-text-on">网关运行中</span>
              </span>
              <span className="pill-action">
                <span className="act-off">{gwBusy ? "…" : "启动"}</span>
                <span className="act-on">{gwBusy ? "…" : "停止"}</span>
              </span>
            </button>
            <button
              type="button"
              className={"pill auto " + (auto ? "on" : "off") + (autoBusy ? " busy" : "")}
              onClick={toggleAuto}
              disabled={autoBusy || !st}
              title="开关每日自动领取积分"
            >
              <span className="auto-live" aria-hidden="true" />
              <span className={"dot " + (auto ? "on" : "off")} />
              <span className="auto-label">
                <span className="auto-text-off">自动领取关</span>
                <span className="auto-text-on">自动领取开</span>
              </span>
            </button>
            <span className="top-meta">
              {st ? `${st.enabledCount}/${st.accountCount} 启用 · ${fmtCredit(st.creditsTotal)} 积分` : ""}
            </span>
          </div>
          <IgnitionFx tick={fxTick} anchorRef={gwPillRef} />
        </header>

        <main className="content">
          {fatal ? (
            <div className="page">
              <div className="notice notice-error">{fatal}</div>
            </div>
          ) : null}
          {!fatal && page === "overview" ? <Overview /> : null}
          {!fatal && page === "accounts" ? <Accounts /> : null}
          {!fatal && page === "gateway" ? <Gateway /> : null}
          {!fatal && page === "usage" ? <Usage /> : null}
          {!fatal && page === "system" ? <System /> : null}
        </main>

        <div className="toast-layer">
          <AnimatePresence>
            {toasts.map((t) => (
              <motion.div
                key={t.id}
                className={"toast " + (t.kind || "info")}
                initial={{ opacity: 0, y: 12, scale: 0.97 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                exit={{ opacity: 0, y: 6, scale: 0.98 }}
                transition={{ duration: 0.22, ease: EASE }}
              >
                {t.msg}
              </motion.div>
            ))}
          </AnimatePresence>
        </div>
      </div>
    </AppCtx.Provider>
  );
}

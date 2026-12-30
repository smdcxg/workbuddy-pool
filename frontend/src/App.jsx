import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppCtx } from "./lib/app-context.js";
import { AnimatePresence, EASE, motion } from "./lib/motion.jsx";
import { Api, desktopNotify, onEvent, waitForRuntime } from "./lib/wails.js";
import { ChartNoAxesCombined, Gift, LayoutDashboard, Network, Power, Settings2, UsersRound } from "lucide-react";
import Overview from "./pages/Overview.jsx";
import Accounts from "./pages/Accounts.jsx";
import Gateway from "./pages/Gateway.jsx";
import Usage from "./pages/Usage.jsx";
import System from "./pages/System.jsx";

const NAV = [
  { id: "overview", label: "总览", icon: LayoutDashboard },
  { id: "accounts", label: "账号池", icon: UsersRound },
  { id: "gateway", label: "网关", icon: Network },
  { id: "usage", label: "用量", icon: ChartNoAxesCombined },
  { id: "system", label: "系统", icon: Settings2 },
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
  const [gwAction, setGwAction] = useState(null);
  const gwBusy = gwAction !== null;
  const switchingGateway = useRef(false);
  const [autoBusy, setAutoBusy] = useState(false);
  const [toasts, setToasts] = useState([]);
  const [logs, setLogs] = useState([]);

  const [claimBusy, setClaimBusy] = useState(false);
  const [effects, setEffects] = useState(() => {
    try { return localStorage.getItem("gateway.effects") !== "off"; } catch { return true; }
  });
  const changeEffects = useCallback((enabled) => {
    setEffects(enabled);
    try { localStorage.setItem("gateway.effects", enabled ? "on" : "off"); } catch { /* 当前会话仍有效 */ }
  }, []);
  const [syncError, setSyncError] = useState("");
  const [requestVersion, setRequestVersion] = useState(0);
  const statusSeq = useRef(0);
  const main = useRef(null);

  const go = useCallback((id, tab) => {
    setPage(id);
    const url = new URL(window.location.href);
    url.searchParams.set("page", id);
    if (tab) url.searchParams.set("tab", tab);
    else url.searchParams.delete("tab");
    main.current?.scrollTo(0, 0);
    window.history.replaceState({}, "", url);
  }, []);

  const notify = useCallback((msg, kind = "info", group) => {
    const id = Date.now() + Math.random();
    const next = { id, msg, kind, group };
    setToasts((list) => {
      if (group && list.some((t) => t.group === group)) {
        return list.map((t) => t.group === group ? next : t);
      }
      return [...list.slice(-3), next];
    });
    setTimeout(() => {
      setToasts((list) => list.some((t) => t.id === id) ? list.filter((t) => t.id !== id) : list);
    }, 4000);
  }, []);

  const refresh = useCallback(async () => {
    const seq = ++statusSeq.current;
    try {
      const status = await Api.WorkBuddyStatus();
      if (seq === statusSeq.current) {
        setSt(status);
        setSyncError("");
      }
    } catch (e) {
      if (seq === statusSeq.current) setSyncError("状态更新失败，" + (e?.message || String(e)));
    }
  }, []);

  const claimDaily = useCallback(async () => {
    if (claimBusy) return;
    setClaimBusy(true);
    try {
      const res = (await Api.WorkBuddyClaimDaily()) || [];
      const claimed = res.filter((r) => r.claimed).length;
      const already = res.filter((r) => r.already).length;
      const failed = res.filter((r) => r.error).length;
      await refresh();
      notify(`新领 ${claimed} 个，今日已领 ${already} 个${failed ? `，失败 ${failed} 个` : ""}`, failed ? "error" : "success");
    } catch (e) {
      notify("领取失败，" + (e?.message || e), "error");
    } finally {
      setClaimBusy(false);
    }
  }, [claimBusy, refresh, notify]);

  useEffect(() => {
    const offs = [];
    let timer = 0;
    let cancelled = false;
    let requestTimer = 0;
    (async () => {
      const ok = await waitForRuntime();
      if (cancelled) return;
      if (!ok) {
        setFatal("Wails 运行时未就绪，请重新启动应用");
        return;
      }
      offs.push(onEvent("workbuddy", () => {
        // 本地启停结束后会统一取一次最新状态，托盘和其他来源的操作仍实时刷新。
        if (!switchingGateway.current) refresh();
      }));
      // 高频请求合并为一次刷新，避免频繁读取账号和请求明细。
      offs.push(onEvent("gateway:request", () => {
        if (requestTimer) return;
        requestTimer = setTimeout(() => {
          requestTimer = 0;
          refresh().then(() => {
            if (!cancelled) setRequestVersion((v) => v + 1);
          });
        }, 400);
      }));
      await refresh();
      if (cancelled) return;
      try {
        setLogs((await Api.Logs()) || []);
      } catch (e) {
        // 日志拿不到不影响主流程
      }
      if (cancelled) return;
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
      clearTimeout(requestTimer);
    };
  }, [refresh, notify]);

  const toggleGateway = useCallback(async () => {
    if (gwBusy || switchingGateway.current) return;
    const running = !!st?.running;
    switchingGateway.current = true;
    // 状态事件可能先于接口返回，进行中的操作以点击时的方向为准。
    setGwAction(running ? "stop" : "start");
    try {
      if (running) await Api.StopWorkBuddyBridge();
      else await Api.StartWorkBuddyBridge();
    } catch (e) {
      notify("网关操作失败：" + (e?.message || e), "error", "gateway");
      return;
    } finally {
      switchingGateway.current = false;
      await refresh();
      setGwAction(null);
    }
    notify(running ? "网关已停止" : "网关已启动", "success", "gateway");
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
    () => ({ st, refresh, go, notify, logs, setLogs, toggleGateway, gwBusy, gwAction, requestVersion, toggleAuto, autoBusy, claimBusy, claimDaily, effects, changeEffects }),
    [st, refresh, go, notify, logs, toggleGateway, gwBusy, gwAction, requestVersion, toggleAuto, autoBusy, claimBusy, claimDaily, effects, changeEffects]
  );
  const running = !!st?.running;
  const auto = !!st?.autoCheckin;
  const Page = { overview: Overview, accounts: Accounts, gateway: Gateway, usage: Usage, system: System }[page];

  return (
    <AppCtx.Provider value={ctx}>
      <div className="app">
        <header className="topbar">
          <div className="topbar-inner">
            <div className="brand">
              <img src="/logo.svg" alt="" width="34" height="34" />
              <span>WorkBuddy<span className="brand-accent">Pool</span></span>
              {st?.version && <span className="brand-sub">v{st.version}</span>}
            </div>
            <nav className="topnav" aria-label="主导航">
              {NAV.map(({ id, label, icon: Icon }) => (
                <button key={id} type="button" className={"tnav" + (page === id ? " on" : "")}
                  aria-current={page === id ? "page" : undefined}
                  onClick={() => { if (page !== id) go(id); }}>
                  <Icon size={17} />{label}
                </button>
              ))}
            </nav>
            <div className="top-actions">
              <button className="auto-control" role="switch" aria-checked={auto} onClick={toggleAuto}
                disabled={autoBusy || !st} title="每日自动领取积分">
                自动领取<span className={"switch" + (auto ? " on" : "")} />
              </button>
              <span className="divider" />
              {page === "overview" ? (
                <button className="btn btn-primary" onClick={claimDaily} disabled={claimBusy || !st?.accountCount}>
                  <Gift size={16} />{claimBusy ? "领取中…" : "一键领取"}
                </button>
              ) : (
                <button className={"mini-gateway" + (running ? " online" : "")} onClick={toggleGateway}
                  disabled={gwBusy || !st} title={running ? "停止网关" : "启动网关"}>
                  <Power size={15} />{gwBusy ? "切换中…" : running ? "网关运行中" : "启动网关"}
                </button>
              )}
            </div>
          </div>
        </header>
        <main ref={main} className="content">
          {fatal || syncError ? (
            <div className="page error-banner">
              <div className="notice notice-error" role="alert">
                <span className="grow">{fatal || syncError}</span>
                <button className="btn btn-sm" onClick={() => fatal ? window.location.reload() : refresh()}>重试</button>
              </div>
            </div>
          ) : null}
          {st ? <Page /> : !fatal && !syncError ? <div className="loading"><span className="spinner" />正在同步号池…</div> : null}
        </main>
        <div className="toast-layer" aria-live="polite">
          <AnimatePresence>
            {toasts.map((t) => (
              <motion.div
                key={t.group || t.id}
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

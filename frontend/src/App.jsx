import { useCallback, useEffect, useState } from "react";
import { Api, onEvent, waitForRuntime, desktopNotify } from "./lib/wails.js";
import { fmtCredit } from "./lib/format.js";
import { motion, AnimatePresence, useReducedMotion, pageVariants, pageVariantsReduced, EASE } from "./lib/motion.jsx";
import { Particles } from "./components/effects.jsx";
import Overview from "./pages/Overview.jsx";
import Accounts from "./pages/Accounts.jsx";
import Import from "./pages/Import.jsx";
import Capture from "./pages/Capture.jsx";
import Gateway from "./pages/Gateway.jsx";
import Credits from "./pages/Credits.jsx";
import Settings from "./pages/Settings.jsx";
import Logs from "./pages/Logs.jsx";

const NAV = [
  {
    id: "workbench",
    label: "工作台",
    items: [{ id: "overview", label: "总览", icon: "◈" }],
  },
  {
    id: "accounts",
    label: "账号管理",
    items: [
      { id: "accounts", label: "号池列表", icon: "◉" },
      { id: "capture", label: "新机取号", icon: "◎" },
      { id: "import", label: "导入账号", icon: "⇩" },
    ],
  },
  {
    id: "service",
    label: "服务",
    items: [
      { id: "gateway", label: "网关与接入", icon: "⌁" },
      { id: "credits", label: "积分与签到", icon: "✦" },
    ],
  },
  {
    id: "system",
    label: "系统",
    items: [
      { id: "settings", label: "设置", icon: "⚙" },
      { id: "logs", label: "运行日志", icon: "≡" },
    ],
  },
];

export default function App() {
  const [page, setPage] = useState("overview");
  const [collapsed, setCollapsed] = useState({});
  const [st, setSt] = useState(null);
  const [logList, setLogList] = useState([]);
  const [toast, setToast] = useState("");
  const [fatal, setFatal] = useState("");
  const [gwBusy, setGwBusy] = useState(false);
  const reduceMotion = useReducedMotion();
  const pv = reduceMotion ? pageVariantsReduced : pageVariants;

  const refresh = useCallback(async () => {
    try {
      const s = await Api.WorkBuddyStatus();
      if (s) setSt(s);
    } catch (e) {
      /* 运行时未就绪时忽略 */
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      const ready = await waitForRuntime();
      if (cancelled) return;
      if (!ready) {
        setFatal("Wails 运行时未就绪，请重启应用。若持续出现，请用 wails dev 查看控制台报错。");
        return;
      }
      refresh();
      Api.Logs().then((l) => { if (!cancelled && Array.isArray(l)) setLogList(l); }).catch(() => {});
    })();
    const offs = [
      onEvent("workbuddy", () => refresh()),
      onEvent("log", (e) => {
        if (!e) return;
        setLogList((prev) => [...prev.slice(-499), e]);
      }),
      onEvent("notify", (e) => {
        if (e && e.message) {
          const text = `${e.title ? e.title + "：" : ""}${e.message}`;
          setToast(text);
          desktopNotify(e.title || "统一号池", e.message);
        }
      }),
    ];
    const timer = setInterval(refresh, 15000);
    return () => {
      cancelled = true;
      clearInterval(timer);
      offs.forEach((off) => off && off());
    };
  }, [refresh]);

  useEffect(() => {
    if (!toast) return;
    const t = setTimeout(() => setToast(""), 4000);
    return () => clearTimeout(t);
  }, [toast]);

  const notify = (msg) => setToast(msg);

  // 顶部网关启停：与状态灯联动，操作期间按钮禁用，完成后刷新状态。
  const toggleGateway = async () => {
    if (!st || gwBusy) return;
    const wasRunning = st.running;
    setGwBusy(true);
    try {
      if (wasRunning) await Api.StopWorkBuddyBridge();
      else await Api.StartWorkBuddyBridge();
      await refresh();
      setToast(wasRunning ? "网关已停止" : "网关已启动");
    } catch (e) {
      setToast("网关操作失败: " + e);
    } finally {
      setGwBusy(false);
    }
  };

  if (fatal) {
    return <div className="empty" style={{ marginTop: 80 }}>{fatal}</div>;
  }

  return (
    <div className="app">
      <div className="grid-layer" aria-hidden="true" />
      <Particles />
      <header className="topbar">
        <span className="title">统一号池</span>
        <span className="muted">WorkBuddy + Qoder + Trae · 模型合并与自动切换 · 每日自动领积分</span>
        <span className="spacer" />
        {st && (
          <button
            className={"status-pill gw-toggle " + (st.running ? "live stop" : "start") + (gwBusy ? " busy" : "")}
            disabled={gwBusy}
            onClick={toggleGateway}
            title={st.running ? "点击停止本地网关" : "点击启动本地网关"}
          >
            <span className={"dot " + (st.running ? "on" : "off")} />
            <span>{st.running ? `网关 ${st.addr}` : "网关未启动"}</span>
            <span className="gw-action">{gwBusy ? "处理中…" : st.running ? "停止" : "启动"}</span>
          </button>
        )}
        {st && (
          <span className="status-pill">
            <span className={"dot " + (st.autoCheckin ? "on" : "off")} />
            {st.autoCheckin ? "自动领取开" : "自动领取关"}
          </span>
        )}
        {st && (
          <span className="muted mono">
            {`账号 ${st.enabledCount || 0}/${st.accountCount || 0}`}
            {st.creditsKnown ? ` · 积分 ${fmtCredit(st.creditsTotal)}` : ""}
          </span>
        )}
      </header>

      <div className="main">
        <nav className="sidebar">
          {NAV.map((g) => (
            <div key={g.id} className={"nav-group" + (collapsed[g.id] ? " collapsed" : "")}>
              <div
                className="nav-group-title"
                onClick={() => setCollapsed((c) => ({ ...c, [g.id]: !c[g.id] }))}
              >
                <span className="chev">▾</span>
                {g.label}
              </div>
              <div className="nav-group-items">
                {g.items.map((it) => (
                  <div
                    key={it.id}
                    className={"nav-item sub" + (page === it.id ? " active" : "")}
                    onClick={() => setPage(it.id)}
                  >
                    <span className="nav-icon">{it.icon}</span>
                    {it.label}
                  </div>
                ))}
              </div>
            </div>
          ))}
        </nav>

        <div className="content">
          {!st ? (
            <div className="empty">加载中…</div>
          ) : (
            <AnimatePresence mode="wait" initial={false}>
              <motion.div key={page} variants={pv} initial="initial" animate="animate" exit="exit">
                {page === "overview" && <Overview st={st} logs={logList} refresh={refresh} notify={notify} go={setPage} />}
                {page === "accounts" && <Accounts st={st} refresh={refresh} notify={notify} />}
                {page === "capture" && <Capture st={st} refresh={refresh} notify={notify} go={setPage} />}
                {page === "import" && <Import refresh={refresh} notify={notify} go={setPage} />}
                {page === "gateway" && <Gateway st={st} refresh={refresh} notify={notify} />}
                {page === "credits" && <Credits st={st} refresh={refresh} notify={notify} />}
                {page === "settings" && <Settings st={st} refresh={refresh} notify={notify} />}
                {page === "logs" && <Logs logs={logList} notify={notify} />}
              </motion.div>
            </AnimatePresence>
          )}
        </div>
      </div>

      <AnimatePresence>
        {toast ? (
          <motion.div
            key={toast}
            className="toast"
            initial={{ opacity: 0, y: 18, scale: 0.96 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: 10, scale: 0.97 }}
            transition={{ duration: 0.28, ease: EASE }}
          >
            {toast}
          </motion.div>
        ) : null}
      </AnimatePresence>
    </div>
  );
}

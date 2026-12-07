// Wails 运行时桥接：封装 window.go.main.App 绑定与事件订阅。
// 注意：window.go / window.runtime 由 Wails 注入，时机可能晚于模块求值，
// 因此所有访问都延迟到【调用时】解析，与官方生成的绑定行为一致。

// 浏览器开发预览：`vite dev` 下没有真实 Wails 注入时加载 mock 数据。
// 构建时 import.meta.env.DEV 为 false，整段会被剔除，不影响正式包。
if (import.meta.env.DEV && typeof window !== "undefined" && !window.go) {
  import("./mock.js");
}

function appObj() {
  const g = window.go;
  if (!g) return null;
  // 绑定路径为 window.go.<结构体所在包名>.<结构体名>：
  // 官方模板 App 在 main 包，本项目 App 在 core 包，两者都兼容，其余包名兜底扫描。
  if (g.main && g.main.App) return g.main.App;
  if (g.core && g.core.App) return g.core.App;
  for (const k in g) {
    if (g[k] && g[k].App) return g[k].App;
  }
  return null;
}

function bind(name) {
  return (...args) => {
    const app = appObj();
    if (!app || typeof app[name] !== "function") {
      console.warn(`[wails] 绑定尚未就绪: ${name}`);
      return Promise.reject(new Error("Wails 绑定尚未就绪: " + name));
    }
    return app[name](...args);
  };
}

export const Api = new Proxy(
  {},
  {
    get: (_t, prop) => {
      if (typeof prop !== "string") return undefined;
      return bind(prop);
    },
  }
);

// 等待 Wails 注入完成（最长 timeoutMs），返回是否就绪
export function waitForRuntime(timeoutMs = 8000) {
  return new Promise((resolve) => {
    const t0 = Date.now();
    const tick = () => {
      if (appObj()) return resolve(true);
      if (Date.now() - t0 > timeoutMs) return resolve(false);
      setTimeout(tick, 100);
    };
    tick();
  });
}

// 用系统浏览器打开外链（Wails runtime 提供 BrowserOpenURL）。
export function openExternal(url) {
  const rt = window.runtime;
  if (rt && rt.BrowserOpenURL) {
    rt.BrowserOpenURL(url);
    return;
  }
  window.open(url, "_blank");
}

export function onEvent(name, cb) {
  const rt = window.runtime;
  if (rt && rt.EventsOn) {
    rt.EventsOn(name, cb);
    return () => rt.EventsOff && rt.EventsOff(name);
  }
  console.warn("[wails] runtime 尚未就绪，事件未注册:", name);
  return () => {};
}

// 桌面系统通知（Windows 操作中心，自动消失）。WebView2 支持 Notification API。
// 返回是否发送成功（无权限/不支持时返回 false，调用方可回退到应用内 toast）。
export async function desktopNotify(title, message) {
  try {
    if (!("Notification" in window)) return false;
    let perm = Notification.permission;
    if (perm === "default") perm = await Notification.requestPermission();
    if (perm !== "granted") return false;
    const n = new Notification(title, {
      body: message,
      tag: "qoder-switcher-" + Date.now(), // 避免堆叠
      silent: false,
    });
    n.onclick = () => { try { window.focus(); n.close(); } catch (e) {} };
    // 兑底自动关闭（Windows 通知中心本身会自动消失）
    setTimeout(() => { try { n.close(); } catch (e) {} }, 8000);
    return true;
  } catch (e) {
    console.warn("[wails] 桌面通知失败:", e);
    return false;
  }
}

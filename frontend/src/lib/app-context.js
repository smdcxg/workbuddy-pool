import { createContext, useContext } from "react";

// 全局上下文：状态快照、页面跳转、提示、日志。页面只依赖这里，不自己轮询状态。
export const AppCtx = createContext(null);

export function useApp() {
  const ctx = useContext(AppCtx);
  if (!ctx) throw new Error("useApp 必须在 <App> 内使用");
  return ctx;
}

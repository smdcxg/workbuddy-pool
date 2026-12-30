import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Api } from "./wails.js";
import { localDate, requestStats, usageView } from "./metrics.js";
import { useApp } from "./app-context.js";

// 两个页面使用相同的数据源。一次获取 30 天，切换范围时只做本地聚合。
export function useUsage(days) {
  const { st, requestVersion } = useApp();
  const [data, setData] = useState({ rows: [], recent: [], ready: false });
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState("");
  const seq = useRef(0);
  const today = localDate();
  const load = useCallback(async () => {
    const id = ++seq.current;
    setBusy(true);
    try {
      const [rows, recent] = await Promise.all([Api.WorkBuddyUsage(30), Api.WorkBuddyRecentRequests()]);
      if (seq.current === id) {
        setData({ rows: rows || [], recent: recent || [], ready: true });
        setError("");
      }
    } catch (e) {
      if (seq.current === id) setError("用量同步失败，" + (e?.message || String(e)));
    } finally {
      if (seq.current === id) setBusy(false);
    }
  }, []);

  useEffect(() => {
    load();
    return () => { seq.current++; };
  }, [load, today, st.requests, st.requestErrors, requestVersion]);

  const view = useMemo(() => usageView(data.rows, days, today), [data.rows, days, today]);
  const stats = useMemo(() => requestStats(data.recent), [data.recent]);
  return { ...view, recent: data.recent, ready: data.ready, hasHistory: data.rows.length > 0, stats, busy, error, load };
}

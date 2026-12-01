import { Api } from "../lib/wails.js";

export default function Logs({ logs, notify }) {
  const clear = async () => {
    try {
      await Api.ClearLogs();
      notify("日志已清空");
    } catch (e) {
      notify("清空失败: " + e);
    }
  };

  return (
    <div className="dash">
      <div className="page-head">
        <h2>运行日志</h2>
        <span className="page-sub">最近 {logs.length} 条</span>
        <span className="spacer" />
        <button className="danger" onClick={clear}>清空日志</button>
      </div>

      <div className="card">
        {logs.length === 0 ? (
          <div className="empty">暂无日志。</div>
        ) : (
          <div className="mono" style={{ fontSize: 12.5 }}>
            {logs.slice().reverse().map((l, i) => (
              <div className="log-line" key={i}>
                <span className="muted">{l.at}</span>{" "}
                <span className={"lv-" + l.level}>[{l.level}]</span> {l.msg}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

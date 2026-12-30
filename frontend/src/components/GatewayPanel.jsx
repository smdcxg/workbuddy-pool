import { useEffect, useState } from "react";
import { ArrowUpRight, Box, Clock3, Copy, Gauge, Link2, Power, Radio } from "lucide-react";
import { useApp } from "../lib/app-context.js";
import { copyText, fmtWhen } from "../lib/format.js";
import { prettyNumber, uptime } from "../lib/metrics.js";
import GatewayCore from "./GatewayCore.jsx";

function Timer({ start }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return <time title={fmtWhen(start)}>{uptime(start, now)}</time>;
}

export default function GatewayPanel({ onModels }) {
  const { st, gwBusy, gwAction, toggleGateway, go, notify, requestVersion, effects } = useApp();
  const { running, startedAt, requests = 0, requestErrors = 0, baseURL } = st;
  const status = gwBusy
    ? (gwAction === "start" ? "网关启动中" : "网关停止中")
    : (running ? "网关运行中" : "网关已停止");
  // Hub 的 requests 仅累计成功调用，分母包括失败。
  const count = requests + requestErrors;
  const summary = `本次应用启动以来成功 ${requests} 次，失败 ${requestErrors} 次`;
  const copy = async () => {
    const ok = await copyText(baseURL);
    notify(ok ? "网关地址已复制" : "复制失败", ok ? "success" : "error");
  };
  return (
    <section className={"gateway-panel " + (running ? "online" : "offline") + (effects ? "" : " still")} aria-label="统一网关">
      <GatewayCore running={running} version={requestVersion} effects={effects} />
      <div className="gateway-info">
        <div className="gateway-status">
          <h1 role="status"><i />{status}</h1>
          <button className={"btn power-btn" + (running ? "" : " btn-primary")} disabled={gwBusy} onClick={toggleGateway}>
            <Power size={14} />{running ? "停止网关" : "启动网关"}
          </button>
        </div>
        <div className="endpoint">
          <Link2 size={16} />
          <code>{baseURL || "—"}</code>
          <button aria-label="复制网关地址" title="复制网关地址" onClick={copy} disabled={!baseURL}><Copy size={14} /></button>
          <span className="divider" />
          <button onClick={() => onModels ? onModels() : go("gateway", "access")}>
            {onModels ? "模型目录" : "网关配置"}<ArrowUpRight size={14} />
          </button>
        </div>
        <dl className="gateway-metrics">
          <div><dt><Clock3 />运行时长</dt><dd>{running && startedAt ? <Timer key={startedAt} start={startedAt} /> : "—"}</dd></div>
          <div><dt><Box />模型数量</dt><dd>{prettyNumber(st.modelCount || 0)}</dd></div>
          <div title={summary}><dt><Radio />累计请求</dt><dd>{prettyNumber(count)}</dd></div>
          <div title={summary}><dt><Gauge />成功率</dt><dd>{count ? (100 * requests / count).toFixed(1) + "%" : "—"}</dd></div>
        </dl>
      </div>
    </section>
  );
}

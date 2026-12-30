import { useId } from "react";
import { StaggerItem } from "../lib/motion.jsx";
import AnimatedNumber from "./AnimatedNumber.jsx";
import { prettyNumber } from "../lib/metrics.js";

export function Metric({ icon: Icon, label, value, color, format = prettyNumber, note, action, children, suffix, title }) {
  const formatted = value == null ? "—" : format(value);
  const length = formatted.length + (suffix?.length || 0);
  return (
    <StaggerItem className={"kpi" + (length > 8 ? " wide-number" : "") + (length > 12 ? " long-number" : "")} style={{ "--accent": color }}>
      <div className="kpi-label"><Icon size={17}/>{label}{action}</div>
      <div className="kpi-value" title={title || formatted}>
        <AnimatedNumber value={value} format={format} placeholder="—" duration={.52} />
        {suffix != null && <span className="kpi-unit">{suffix}</span>}
      </div>
      <div className="kpi-foot">{note}</div>
      {children}
    </StaggerItem>
  );
}

export function Sparkline({ values, title }) {
  const id = useId().replace(/:/g, "");
  const max = Math.max(...values) || 1;
  const points = values.map((v, i) => [2 + i * 90 / (values.length - 1), 36 - 32 * v / max]);
  const path = points.reduce((s, [x, y], i) => {
    if (!i) return `M${x} ${y}`;
    const [px, py] = points[i - 1];
    const mid = (x + px) / 2;
    return s + ` C${mid} ${py} ${mid} ${y} ${x} ${y}`;
  }, "");
  return (
    <svg viewBox="0 0 96 42" className="mini-plot" role="img" aria-label={title}>
      <title>{title}</title>
      <defs>
        <linearGradient id={id} x2="0" y2="1">
          <stop stopColor="currentColor" stopOpacity=".36"/><stop offset="1" stopColor="currentColor" stopOpacity="0"/>
        </linearGradient>
      </defs>
      <path d={path + " V42 H2 Z"} fill={`url(#${id})`} />
      <path d={path} stroke="currentColor" fill="none" strokeWidth="2" strokeLinecap="round"/>
      <circle cx="92" cy={points.at(-1)[1]} r="2.6" fill="currentColor"/>
    </svg>
  );
}

export function CreditBars({ accounts }) {
  const values = accounts.filter((a) => a.credits >= 0).map((a) => a.credits).sort((a, b) => b - a).slice(0, 10);
  if (!values.length) return null;
  return (
    <div className="mini-bars" title="按账号剩余积分排序，最多显示前 10 个">
      {values.map((v, i) => <i key={i} style={{ height: Math.max(3, 100 * v / (values[0] || 1)) + "%" }} />)}
    </div>
  );
}

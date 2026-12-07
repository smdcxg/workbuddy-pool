// 总览用轻量 SVG 图表与弹窗，无第三方图表依赖。
import { motion, AnimatePresence, EASE } from "../lib/motion.jsx";

export function Donut({ items, centerTop, centerSub, size = 128, stroke = 14 }) {
  const r = (size - stroke) / 2;
  const C = 2 * Math.PI * r;
  const known = items.filter((i) => i.value > 0);
  const sum = known.reduce((s, i) => s + i.value, 0) || 1;
  let acc = 0;
  return (
    <div className="donut" style={{ width: size, height: size }}>
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="rgba(255,255,255,.06)" strokeWidth={stroke} />
        {known.map((it, i) => {
          const frac = it.value / sum;
          const len = Math.max(0, frac * C - 2);
          const off = -acc * C;
          acc += frac;
          return (
            <circle
              key={i}
              cx={size / 2} cy={size / 2} r={r} fill="none"
              stroke={it.color} strokeWidth={stroke}
              strokeDasharray={`${len} ${C - len}`}
              strokeDashoffset={off}
              transform={`rotate(-90 ${size / 2} ${size / 2})`}
            />
          );
        })}
      </svg>
      <div className="donut-center">
        <div className="donut-top">{centerTop}</div>
        <div className="donut-sub">{centerSub}</div>
      </div>
    </div>
  );
}

export function Ring({ pct, label, size = 72, stroke = 7, color = "#34d399" }) {
  const r = (size - stroke) / 2;
  const C = 2 * Math.PI * r;
  const len = (Math.max(0, Math.min(100, pct || 0)) / 100) * C;
  return (
    <div className="ring" style={{ width: size, height: size }}>
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="rgba(255,255,255,.08)" strokeWidth={stroke} />
        <circle
          cx={size / 2} cy={size / 2} r={r} fill="none"
          stroke={color} strokeWidth={stroke} strokeLinecap="round"
          strokeDasharray={`${len} ${C - len}`}
          transform={`rotate(-90 ${size / 2} ${size / 2})`}
        />
      </svg>
      <span>{label}</span>
    </div>
  );
}

export function Bars({ data, reduce }) {
  const max = Math.max(1, ...data.map((d) => d.totalTokens || 0));
  return (
    <div className="bars">
      {data.map((d, i) => {
        const pct = Math.max(3, Math.round(((d.totalTokens || 0) / max) * 100));
        const total = d.totalTokens || 0;
        const outPct = total > 0 ? Math.min(100, (d.completionTokens || 0) / total * 100) : 0;
        const today = i === data.length - 1;
        const approx = d.estimated ? "≈" : "";
        return (
          <div
            className="bar-col"
            key={d.date}
            title={`${d.date} · ${d.requests} 次 · 输入 ${approx}${d.promptTokens || 0} · 输出 ${approx}${d.completionTokens || 0}`}
          >
            <div className="bar-track">
              <motion.div
                className="bar-stack"
                initial={reduce ? false : { height: 0 }}
                animate={{ height: pct + "%" }}
                transition={{ duration: 0.75, delay: i * 0.03, ease: EASE }}
              >
                <div className="bar-out" style={{ height: outPct + "%" }} />
                <div className="bar-in" style={{ height: 100 - outPct + "%" }} />
              </motion.div>
            </div>
            <div className={"bar-label" + (today ? " today" : "")}>{d.date.slice(5)}</div>
          </div>
        );
      })}
    </div>
  );
}

export function Modal({ title, wide, onClose, children }) {
  return (
    <motion.div
      className="modal-mask"
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.18 }}
      onClick={onClose}
    >
      <motion.div
        className={"modal" + (wide ? " wide" : "")}
        initial={{ opacity: 0, scale: 0.95, y: 12 }}
        animate={{ opacity: 1, scale: 1, y: 0 }}
        exit={{ opacity: 0, scale: 0.97, y: 8 }}
        transition={{ duration: 0.24, ease: EASE }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="toolbar" style={{ marginBottom: 10 }}>
          <h3 style={{ margin: 0 }}>{title}</h3>
          <span className="spacer" />
          <button onClick={onClose}>关闭</button>
        </div>
        {children}
      </motion.div>
    </motion.div>
  );
}

export { AnimatePresence };

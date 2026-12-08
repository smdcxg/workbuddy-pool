// 图表统一封装：Recharts + 全局暗色主题，所有图表共用同一套配色与提示框。
import { useId } from "react";
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { fmtCost, fmtCredit, fmtTokens } from "../lib/format.js";

export const CHART_COLORS = {
  in: "#3b82f6",
  out: "#8b5cf6",
  workbuddy: "#3b82f6",
  qoder: "#8b5cf6",
  trae: "#10b981",
  ok: "#10b981",
  err: "#ef4444",
  used: "rgba(255,255,255,0.14)",
  series: ["#3b82f6", "#8b5cf6", "#10b981", "#06b6d4", "#f59e0b", "#ef4444"],
};

const GRID = "rgba(255,255,255,0.05)";

function Tip({ active, payload, label, fmt }) {
  if (!active || !payload || !payload.length) return null;
  return (
    <div className="chart-tip">
      {label ? <div className="chart-tip-title">{label}</div> : null}
      {payload.map((p) => (
        <div className="chart-tip-row" key={p.dataKey || p.name}>
          <span className="chart-tip-key">
            <span className="chart-tip-dot" style={{ background: p.color || p.payload?.color }} />
            {p.name}
          </span>
          <span>{fmt ? fmt(p.value) : p.value}</span>
        </div>
      ))}
    </div>
  );
}

export function ChartLegend({ items = [] }) {
  if (!items.length) return null;
  return (
    <div className="chart-legend">
      {items.map((it) => (
        <span className="chart-legend-item" key={it.label}>
          <span className="chart-legend-dot" style={{ background: it.color }} />
          {it.label}
          {it.value !== undefined ? <span className="dim">{it.value}</span> : null}
        </span>
      ))}
    </div>
  );
}

const shortDate = (d) => (d || "").slice(5);

// TokensTrend：按天堆叠展示输入/输出 token。
export function TokensTrend({ data = [], height = 200, reduce = false }) {
  const uid = useId().replace(/:/g, "");
  const rows = data
    .slice()
    .reverse()
    .map((d) => ({ date: shortDate(d.date), 输入: d.promptTokens || 0, 输出: d.completionTokens || 0 }));
  if (!rows.length) return <div className="chart-empty">暂无用量数据</div>;
  return (
    <div className="chart" style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={rows} margin={{ top: 6, right: 6, left: -14, bottom: 0 }}>
          <defs>
            <linearGradient id={`in${uid}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={CHART_COLORS.in} stopOpacity={0.5} />
              <stop offset="100%" stopColor={CHART_COLORS.in} stopOpacity={0.03} />
            </linearGradient>
            <linearGradient id={`out${uid}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={CHART_COLORS.out} stopOpacity={0.5} />
              <stop offset="100%" stopColor={CHART_COLORS.out} stopOpacity={0.03} />
            </linearGradient>
          </defs>
          <CartesianGrid vertical={false} stroke={GRID} />
          <XAxis dataKey="date" tickLine={false} axisLine={false} />
          <YAxis tickFormatter={fmtTokens} tickLine={false} axisLine={false} width={48} />
          <Tooltip content={<Tip fmt={fmtTokens} />} cursor={{ stroke: "rgba(255,255,255,0.12)" }} />
          <Area
            type="monotone"
            dataKey="输入"
            stackId="1"
            stroke={CHART_COLORS.in}
            strokeWidth={1.6}
            fill={`url(#in${uid})`}
            isAnimationActive={!reduce}
          />
          <Area
            type="monotone"
            dataKey="输出"
            stackId="1"
            stroke={CHART_COLORS.out}
            strokeWidth={1.6}
            fill={`url(#out${uid})`}
            isAnimationActive={!reduce}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

// UsageBars：按天堆叠柱状图（输入/输出）。
export function UsageBars({ data = [], height = 200, reduce = false }) {
  const rows = data
    .slice()
    .reverse()
    .map((d) => ({ date: shortDate(d.date), 输入: d.promptTokens || 0, 输出: d.completionTokens || 0 }));
  if (!rows.length) return <div className="chart-empty">暂无用量数据</div>;
  return (
    <div className="chart" style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={rows} margin={{ top: 6, right: 6, left: -14, bottom: 0 }}>
          <CartesianGrid vertical={false} stroke={GRID} />
          <XAxis dataKey="date" tickLine={false} axisLine={false} />
          <YAxis tickFormatter={fmtTokens} tickLine={false} axisLine={false} width={48} />
          <Tooltip content={<Tip fmt={fmtTokens} />} cursor={{ fill: "rgba(255,255,255,0.04)" }} />
          <Bar dataKey="输入" stackId="1" fill={CHART_COLORS.in} radius={[0, 0, 0, 0]} isAnimationActive={!reduce} />
          <Bar dataKey="输出" stackId="1" fill={CHART_COLORS.out} radius={[3, 3, 0, 0]} isAnimationActive={!reduce} />
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

// CostBars：按天费用柱状图。
export function CostBars({ data = [], height = 200, reduce = false }) {
  const rows = data
    .slice()
    .reverse()
    .map((d) => ({ date: shortDate(d.date), 费用: Number((d.cost || 0).toFixed(4)) }));
  if (!rows.length) return <div className="chart-empty">暂无费用数据</div>;
  return (
    <div className="chart" style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={rows} margin={{ top: 6, right: 6, left: -14, bottom: 0 }}>
          <CartesianGrid vertical={false} stroke={GRID} />
          <XAxis dataKey="date" tickLine={false} axisLine={false} />
          <YAxis tickFormatter={(v) => fmtCost(v)} tickLine={false} axisLine={false} width={48} />
          <Tooltip content={<Tip fmt={(v) => fmtCost(v)} />} cursor={{ fill: "rgba(255,255,255,0.04)" }} />
          <Bar dataKey="费用" fill={CHART_COLORS.in} radius={[3, 3, 0, 0]} isAnimationActive={!reduce} />
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

// Donut：环形占比图，data 形如 [{ name, value, color }]。
export function Donut({ data = [], height = 180, centerValue, centerLabel, reduce = false, fmt }) {
  const total = data.reduce((s, d) => s + (Number(d.value) || 0), 0);
  if (!data.length || total <= 0) return <div className="chart-empty">暂无数据</div>;
  return (
    <div className="chart" style={{ height, position: "relative" }}>
      <ResponsiveContainer width="100%" height="100%">
        <PieChart>
          <Pie
            data={data}
            dataKey="value"
            nameKey="name"
            innerRadius="62%"
            outerRadius="88%"
            paddingAngle={2}
            stroke="none"
            isAnimationActive={!reduce}
          >
            {data.map((d, i) => (
              <Cell key={d.name || i} fill={d.color || CHART_COLORS.series[i % CHART_COLORS.series.length]} />
            ))}
          </Pie>
          <Tooltip content={<Tip fmt={fmt || fmtTokens} />} />
        </PieChart>
      </ResponsiveContainer>
      {centerValue !== undefined ? (
        <div className="donut-center" style={{ position: "absolute", inset: 0 }}>
          <div className="donut-center-value">{centerValue}</div>
          {centerLabel ? <div className="donut-center-label">{centerLabel}</div> : null}
        </div>
      ) : null}
    </div>
  );
}

// AccountCredits：每个账号一条横向堆叠条（已用 + 剩余），一眼看出消耗进度。
// data 形如 [{ name, used, left, color }]。
export function AccountCredits({ data = [], reduce = false }) {
  const rows = data.map((d) => ({ name: d.name, 已用: d.used || 0, 剩余: d.left || 0, color: d.color }));
  if (!rows.length) return <div className="chart-empty">暂无积分数据</div>;
  const height = Math.max(160, rows.length * 42 + 28);
  return (
    <div className="chart" style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={rows} layout="vertical" margin={{ top: 4, right: 16, left: 0, bottom: 0 }} barSize={14}>
          <CartesianGrid horizontal={false} stroke={GRID} />
          <XAxis type="number" tickFormatter={fmtCredit} tickLine={false} axisLine={false} />
          <YAxis type="category" dataKey="name" width={136} tickLine={false} axisLine={false} />
          <Tooltip content={<Tip fmt={fmtCredit} />} cursor={{ fill: "rgba(255,255,255,0.04)" }} />
          <Bar dataKey="已用" stackId="a" fill={CHART_COLORS.used} isAnimationActive={!reduce} />
          <Bar dataKey="剩余" stackId="a" radius={[0, 3, 3, 0]} isAnimationActive={!reduce}>
            {rows.map((d, i) => (
              <Cell key={d.name || i} fill={d.color || CHART_COLORS.series[i % CHART_COLORS.series.length]} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

// ModelBars：按 token 排序的横向条，data 形如 [{ name, value, color }]。
export function ModelBars({ data = [], reduce = false }) {
  if (!data.length) return <div className="chart-empty">暂无模型数据</div>;
  const height = Math.max(160, data.length * 34 + 28);
  return (
    <div className="chart" style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} layout="vertical" margin={{ top: 4, right: 16, left: 0, bottom: 0 }} barSize={12}>
          <CartesianGrid horizontal={false} stroke={GRID} />
          <XAxis type="number" tickFormatter={fmtTokens} tickLine={false} axisLine={false} />
          <YAxis type="category" dataKey="name" width={150} tickLine={false} axisLine={false} />
          <Tooltip content={<Tip fmt={fmtTokens} />} cursor={{ fill: "rgba(255,255,255,0.04)" }} />
          <Bar dataKey="value" name="tokens" radius={[0, 3, 3, 0]} isAnimationActive={!reduce}>
            {data.map((d, i) => (
              <Cell key={d.name || i} fill={d.color || CHART_COLORS.series[i % CHART_COLORS.series.length]} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

// RequestsTrend：按天请求数柱状图。
export function RequestsTrend({ data = [], height = 200, reduce = false }) {
  const rows = data
    .slice()
    .reverse()
    .map((d) => ({ date: shortDate(d.date), 请求: d.requests || 0 }));
  if (!rows.length) return <div className="chart-empty">暂无请求数据</div>;
  return (
    <div className="chart" style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={rows} margin={{ top: 6, right: 6, left: -18, bottom: 0 }}>
          <CartesianGrid vertical={false} stroke={GRID} />
          <XAxis dataKey="date" tickLine={false} axisLine={false} />
          <YAxis tickLine={false} axisLine={false} width={48} />
          <Tooltip content={<Tip fmt={(v) => `${v} 次`} />} cursor={{ fill: "rgba(255,255,255,0.04)" }} />
          <Bar dataKey="请求" fill={CHART_COLORS.in} radius={[3, 3, 0, 0]} isAnimationActive={!reduce} />
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

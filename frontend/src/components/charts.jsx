import { memo, useId } from "react";
import {
  Area, AreaChart, Bar, BarChart, CartesianGrid, Cell, Pie, PieChart,
  ResponsiveContainer, Tooltip, XAxis, YAxis,
} from "recharts";
import { ChartPie, ChartSpline, TrendingUp } from "lucide-react";
import { useReducedMotion } from "../lib/motion.jsx";
import { COLORS, prettyNumber } from "../lib/metrics.js";
import { fmtCost, fmtTokens } from "../lib/format.js";

export function RangeSwitch({ days, onChange }) {
  return (
    <div className="seg" role="group" aria-label="统计范围">
      {[7, 14, 30].map((n) => (
        <button key={n} className={"seg-item" + (days === n ? " on" : "")}
          aria-pressed={days === n} onClick={() => onChange(n)}>{n} 天</button>
      ))}
    </div>
  );
}

function Tip({ active, payload, fmt }) {
  if (!active || !payload?.length) return null;
  const row = payload[0].payload;
  return (
    <div className="chart-tip">
      <div className="chart-tip-title">{row.date}{row.estimated ? " · 含估算" : ""}</div>
      {payload.map((p) => (
        <div className="chart-tip-row" key={p.dataKey}>
          <span className="chart-tip-key"><i style={{ background: p.color }} />{p.name}</span>
          <b>{fmt(p.value)}</b>
        </div>
      ))}
      {payload.length > 1 && <div className="chart-tip-row">合计<b>{prettyNumber(row.totalTokens)}</b></div>}
    </div>
  );
}

const shortDate = (d) => d.slice(5).replace("-", "/");
const axes = { tickLine: false, axisLine: false, tickMargin: 8 };
// 启停网关及日志更新不改变用量，保留图表实例和已计算好的曲线。
const TokensTrend = memo(function TokensTrend({ calendar }) {
  const uid = useId().replace(/:/g, "");
  const reduce = useReducedMotion();
  const series = [["promptTokens", "输入", COLORS.in], ["completionTokens", "输出", COLORS.out]];
  return (
    <div className="trend-plot">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={[...calendar].reverse()} margin={{ top: 12, right: 18, left: 0, bottom: 2 }}>
          <defs>
            {series.map(([key, , color]) => (
              <linearGradient key={key} id={key + uid} x1="0" y1="0" x2="0" y2="1">
                <stop stopColor={color} stopOpacity=".39" />
                <stop offset="1" stopColor={color} stopOpacity=".015" />
              </linearGradient>
            ))}
          </defs>
          <CartesianGrid vertical={false} strokeDasharray="4 5" />
          <XAxis {...axes} dataKey="date" tickFormatter={shortDate} minTickGap={22} />
          <YAxis {...axes} tickFormatter={fmtTokens} width={47} allowDecimals={false} />
          <Tooltip content={<Tip fmt={prettyNumber} />} cursor={{ stroke: "#5375a3", strokeDasharray: "4 4" }} />
          {series.map(([key, name, color]) => (
            <Area key={key} type="monotone" dataKey={key} name={name} stroke={color} strokeWidth={2.4}
              isAnimationActive={!reduce} animationDuration={540}
              activeDot={{ r: 5, strokeWidth: 2 }}
              dot={calendar.length === 7 ? { r: 3, fill: "#132444", strokeWidth: 2 } : false}
              fill={`url(#${key + uid})`} />
          ))}
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
});

export const DailyBars = memo(function DailyBars({ data, cost = false }) {
  const reduce = useReducedMotion();
  return (
    <div className="daily-bars">
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={[...data].reverse()} margin={{ top: 10, right: 6, left: 0, bottom: 0 }}>
          <CartesianGrid vertical={false} strokeDasharray="4 5" />
          <XAxis dataKey="date" tickFormatter={shortDate} {...axes} minTickGap={14}/>
          <YAxis tickFormatter={cost ? (n) => n ? fmtCost(n) : "0" : fmtTokens} width={53} {...axes} allowDecimals={cost} />
          <Tooltip content={<Tip fmt={cost ? fmtCost : prettyNumber} />} cursor={{ fill: "#ffffff08" }} />
          <Bar dataKey={cost ? "cost" : "requests"} name={cost ? "费用" : "成功请求"}
            fill={cost ? COLORS.out : COLORS.in} radius={[4,4,0,0]} maxBarSize={32}
            animationDuration={400} isAnimationActive={!reduce}/>
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
});

const PlatformMix = memo(function PlatformMix({ data, total }) {
  const reduce = useReducedMotion();
  return (
    <div className="mix">
      <div className="ring">
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Pie data={data} dataKey="value" nameKey="name" innerRadius="74%" outerRadius="95%" paddingAngle={3}
              startAngle={90} endAngle={-270} stroke="none" cornerRadius={3} isAnimationActive={!reduce} animationBegin={0} animationDuration={440}>
              {data.map((d) => <Cell key={d.id} fill={d.color} />)}
            </Pie>
          </PieChart>
        </ResponsiveContainer>
        <div className="ring-value" title={prettyNumber(total)}>
          <strong>{fmtTokens(total)}</strong>总 Token
        </div>
      </div>
      <div className="mix-list">
        {data.map((p) => (
          <div className="mix-entry" key={p.id} title={prettyNumber(p.value) + " Token"}>
            <span className="chart-tip-key"><i style={{ background: p.color }} />{p.name}</span>
            <strong>{(100 * p.value / total).toFixed(1)}%</strong>
          </div>
        ))}
      </div>
    </div>
  );
});

export function UsageCharts({ data, days, onChange }) {
  const { calendar, totals, byPlatform } = data;
  if (!data.ready) return data.busy ? <div className="loading">正在读取用量…</div> : null;
  return (
    <div className="grid grid-sidebar charts-row">
      <section className="card trend-panel">
        <div className="card-head">
          <div className="card-title"><ChartSpline size={18} />Token 趋势</div>
          {onChange && <RangeSwitch days={days} onChange={onChange} />}
        </div>
        <div className="chart-key">
          <span className="chart-tip-key"><i style={{ background: COLORS.in }} />输入 <b>{fmtTokens(totals.prompt)}</b></span>
          <span className="chart-tip-key"><i style={{ background: COLORS.out }} />输出 <b>{fmtTokens(totals.completion)}</b></span>
          {totals.estimated && <span className="mute">含估算</span>}
        </div>
        {totals.total ? <TokensTrend calendar={calendar} /> : <div className="chart-empty">近 {days} 天暂无 Token 用量</div>}
      </section>
      <section className="card mix-panel">
        <div className="card-head">
          <div className="card-title"><ChartPie size={18} />平台用量占比</div>
          <span className="mute">近 {days} 天</span>
        </div>
        {byPlatform.length ? <PlatformMix data={byPlatform} total={totals.total} /> : <div className="chart-empty">暂无平台用量</div>}
      </section>
    </div>
  );
}

export function ModelRanking({ data, days }) {
  return (
    <div className="card">
      <div className="card-head">
        <div className="card-title"><TrendingUp size={18} />模型用量排行</div>
        <span className="mute">近 {days} 天 · Token</span>
      </div>
      {!data.length && <div className="chart-empty">暂无模型用量</div>}
      <ol className="ranking">
        {data.slice(0, 6).map(({ name, value }) => (
          <li key={name} title={name + " · " + prettyNumber(value)}>
            <span className="truncate">{name}</span>
            <div className="bar"><i style={{ width: value / data[0].value * 100 + "%" }} /></div>
            <strong>{fmtTokens(value)}</strong>
          </li>
        ))}
      </ol>
    </div>
  );
}

// 基于 Recharts 的仪表盘图表：环形积分、输入/输出堆叠柱、成功率仪表盘。
import { useState } from "react";
import {
  ResponsiveContainer, PieChart, Pie, Cell, Tooltip,
  BarChart, Bar, XAxis, YAxis, CartesianGrid,
  RadialBarChart, RadialBar, PolarAngleAxis,
  AreaChart, Area,
} from "recharts";
import { fmtCredit, fmtTokens, fmtCost } from "../lib/format.js";

const PLATFORM_COLORS = { WorkBuddy: "#4f8cff", Qoder: "#34d399", "Trae CN": "#fbbf24" };

function Tip({ children }) {
  return <div className="chart-tip">{children}</div>;
}

export function CreditsDonut({ data, centerTop, centerSub }) {
  const [active, setActive] = useState(-1);
  const positive = data.filter((d) => d.value > 0);
  return (
    <div className="cdonut">
      {positive.length === 0 ? (
        <div className="donut-empty" />
      ) : (
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Pie
              data={positive}
              dataKey="value"
              nameKey="name"
              innerRadius={34}
              outerRadius={52}
              paddingAngle={2}
              stroke="none"
              isAnimationActive
              animationDuration={900}
              onMouseEnter={(_, i) => setActive(i)}
              onMouseLeave={() => setActive(-1)}
            >
              {positive.map((d, i) => (
                <Cell
                  key={d.name}
                  fill={PLATFORM_COLORS[d.name] || "#64748b"}
                  opacity={active < 0 || active === i ? 1 : 0.4}
                  style={{ transition: "opacity .2s" }}
                />
              ))}
            </Pie>
            <Tooltip
              content={({ active: on, payload }) => {
                if (!on || !payload || !payload.length) return null;
                const d = payload[0].payload;
                return (
                  <Tip>
                    <b>{d.name}</b>
                    <div>{fmtCredit(d.value)} 剩余积分</div>
                    <div className="dim">{d.enabled}/{d.total} 启用</div>
                  </Tip>
                );
              }}
            />
          </PieChart>
        </ResponsiveContainer>
      )}
      <div className="donut-center">
        <div className="donut-top">{centerTop}</div>
        <div className="donut-sub">{centerSub}</div>
      </div>
    </div>
  );
}

export function UsageBars({ data, reduce, height = 96 }) {
  return (
    <ResponsiveContainer width="100%" height={height}>
      <BarChart data={data} margin={{ top: 8, right: 2, left: 2, bottom: 0 }} barCategoryGap="28%">
        <CartesianGrid vertical={false} stroke="rgba(255,255,255,.06)" />
        <XAxis
          dataKey="date"
          interval={0}
          tickLine={false}
          axisLine={false}
          tick={{ fill: "rgba(255,255,255,.45)", fontSize: 9 }}
        />
        <YAxis hide />
        <Tooltip
          cursor={{ fill: "rgba(255,255,255,.05)" }}
          content={({ active, payload, label }) => {
            if (!active || !payload || !payload.length) return null;
            const d = payload[0].payload;
            const approx = d.estimated ? "≈" : "";
            return (
              <Tip>
                <b>{d.date}</b>
                <div>请求 {d.requests} 次</div>
                <div>输入 {approx}{fmtTokens(d.input)} · 输出 {approx}{fmtTokens(d.output)}</div>
                <div>合计 {approx}{fmtTokens(d.total)} tokens</div>
                {d.cost > 0 ? <div>费用 {approx}{fmtCost(d.cost)}</div> : null}
              </Tip>
            );
          }}
        />
        <Bar dataKey="input" name="输入" stackId="t" fill="#4f8cff" radius={[0, 0, 3, 3]} isAnimationActive={!reduce} animationDuration={750} />
        <Bar dataKey="output" name="输出" stackId="t" fill="#34d399" radius={[3, 3, 0, 0]} isAnimationActive={!reduce} animationDuration={750} />
      </BarChart>
    </ResponsiveContainer>
  );
}

export function SuccessGauge({ pct, success, fail, label, reduce }) {
  const value = Math.max(0, Math.min(100, pct || 0));
  const color = value >= 80 ? "#34d399" : value >= 50 ? "#fbbf24" : "#f87171";
  return (
    <div className="gauge">
      <ResponsiveContainer width="100%" height="100%">
        <RadialBarChart innerRadius="70%" outerRadius="100%" data={[{ name: "成功率", value }]} startAngle={90} endAngle={-270}>
          <PolarAngleAxis type="number" domain={[0, 100]} tick={false} />
          <RadialBar
            dataKey="value"
            cornerRadius={10}
            fill={color}
            background={{ fill: "rgba(255,255,255,.08)" }}
            isAnimationActive={!reduce}
            animationDuration={900}
          />
          <Tooltip
            content={({ active, payload }) => {
              if (!active || !payload || !payload.length) return null;
              return (
                <Tip>
                  <b>成功率 {value.toFixed(1)}%</b>
                  <div>成功 {success} · 失败 {fail}</div>
                </Tip>
              );
            }}
          />
        </RadialBarChart>
      </ResponsiveContainer>
      <div className="gauge-label">{label}</div>
    </div>
  );
}

// TokensTrend 是总览用的轻量趋势图：只画一条渐变面积线，细节放用量明细弹窗。
export function TokensTrend({ data, reduce }) {
  return (
    <ResponsiveContainer width="100%" height={64}>
      <AreaChart data={data} margin={{ top: 4, right: 2, left: 2, bottom: 0 }}>
        <defs>
          <linearGradient id="trendFill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#4f8cff" stopOpacity={0.45} />
            <stop offset="100%" stopColor="#4f8cff" stopOpacity={0.02} />
          </linearGradient>
        </defs>
        <Tooltip
          cursor={{ stroke: "rgba(255,255,255,.18)" }}
          content={({ active, payload }) => {
            if (!active || !payload || !payload.length) return null;
            const d = payload[0].payload;
            const approx = d.estimated ? "≈" : "";
            return (
              <Tip>
                <b>{d.date}</b>
                <div>{d.requests} 次请求</div>
                <div>{approx}{fmtTokens(d.total)} tokens</div>
                {d.cost > 0 ? <div>费用 {approx}{fmtCost(d.cost)}</div> : null}
              </Tip>
            );
          }}
        />
        <Area
          type="monotone"
          dataKey="total"
          stroke="#6ea2ff"
          strokeWidth={2}
          fill="url(#trendFill)"
          isAnimationActive={!reduce}
          animationDuration={900}
          dot={false}
          activeDot={{ r: 4, strokeWidth: 0, fill: "#34d399" }}
        />
      </AreaChart>
    </ResponsiveContainer>
  );
}

// SuccessDonut 用两段环形图展示成功/失败占比，中心是成功率。
export function SuccessDonut({ success, fail, label, reduce }) {
  const total = (success || 0) + (fail || 0);
  const data = total > 0
    ? [
        { name: "成功", value: success || 0, color: "#34d399" },
        { name: "失败", value: fail || 0, color: "#f87171" },
      ].filter((d) => d.value > 0)
    : [];
  return (
    <div className="cdonut small">
      {data.length === 0 ? (
        <div className="donut-empty small" />
      ) : (
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Pie data={data} dataKey="value" nameKey="name" innerRadius={25} outerRadius={38} paddingAngle={2} stroke="none" isAnimationActive={!reduce} animationDuration={900}>
              {data.map((d) => (
                <Cell key={d.name} fill={d.color} />
              ))}
            </Pie>
            <Tooltip
              content={({ active, payload }) => {
                if (!active || !payload || !payload.length) return null;
                const d = payload[0].payload;
                return (
                  <Tip>
                    <b>{d.name}</b>
                    <div>{d.value} 次</div>
                  </Tip>
                );
              }}
            />
          </PieChart>
        </ResponsiveContainer>
      )}
      <div className="donut-center">
        <div className="donut-top small">{label}</div>
      </div>
    </div>
  );
}

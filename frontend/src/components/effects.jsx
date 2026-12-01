// 手写零依赖动效组件：粒子背景、数字滚动、3D 倾斜卡片。
import { useEffect, useRef, useState } from "react";

// Particles：canvas 漂浮微光粒子（约 45 个，缓慢上浮+闪烁），单 rAF 循环低开销。
export function Particles({ count = 45 }) {
  const ref = useRef(null);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    let w = (canvas.width = window.innerWidth);
    let h = (canvas.height = window.innerHeight);
    let raf = 0;

    const colors = ["79,140,255", "139,92,246", "52,211,153", "167,139,250"];
    const pts = Array.from({ length: count }, () => ({
      x: Math.random() * w,
      y: Math.random() * h,
      r: Math.random() * 1.6 + 0.5,
      vy: -(Math.random() * 0.18 + 0.06),
      vx: (Math.random() - 0.5) * 0.08,
      c: colors[(Math.random() * colors.length) | 0],
      tw: Math.random() * Math.PI * 2, // 闪烁相位
      ts: Math.random() * 0.02 + 0.008, // 闪烁速度
    }));

    const onResize = () => {
      w = canvas.width = window.innerWidth;
      h = canvas.height = window.innerHeight;
    };
    window.addEventListener("resize", onResize);

    const tick = () => {
      ctx.clearRect(0, 0, w, h);
      for (const p of pts) {
        p.x += p.vx;
        p.y += p.vy;
        p.tw += p.ts;
        if (p.y < -6) { p.y = h + 6; p.x = Math.random() * w; }
        if (p.x < -6) p.x = w + 6;
        if (p.x > w + 6) p.x = -6;
        const alpha = 0.25 + 0.35 * (0.5 + 0.5 * Math.sin(p.tw));
        ctx.beginPath();
        ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
        ctx.fillStyle = `rgba(${p.c},${alpha})`;
        ctx.fill();
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);

    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener("resize", onResize);
    };
  }, [count]);

  return <canvas ref={ref} className="particles" aria-hidden="true" />;
}

// CountUp：数字变化时滚动过渡（rAF 缓动约 600ms）。非数字值直接显示。
export function CountUp({ value, duration = 600, className = "", style }) {
  const num = typeof value === "number" && Number.isFinite(value) ? value : null;
  const [shown, setShown] = useState(num === null ? 0 : num);
  const prevRef = useRef(num === null ? 0 : num);

  useEffect(() => {
    if (num === null) return;
    const from = prevRef.current;
    const to = num;
    prevRef.current = num;
    if (from === to) { setShown(to); return; }
    const t0 = performance.now();
    let raf = 0;
    const step = (t) => {
      const k = Math.min(1, (t - t0) / duration);
      const ease = 1 - Math.pow(1 - k, 3); // easeOutCubic
      setShown(from + (to - from) * ease);
      if (k < 1) raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  }, [num, duration]);

  if (num === null) return <span className={className} style={style}>{value}</span>;
  return <span className={className} style={style}>{Math.round(shown)}</span>;
}

// TiltCard：面板保持静止（不位移不倾斜），仅提供内部跟随光斑效果。
// 包装在 .card 外层使用，children 为卡片内容。
export function TiltCard({ className = "", children, ...rest }) {
  const ref = useRef(null);
  const spotRef = useRef(null);

  const onMove = (e) => {
    const el = ref.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const px = (e.clientX - rect.left) / rect.width;  // 0..1
    const py = (e.clientY - rect.top) / rect.height;  // 0..1
    if (spotRef.current) {
      spotRef.current.style.background =
        `radial-gradient(240px circle at ${px * 100}% ${py * 100}%, rgba(120,170,255,.12), transparent 65%)`;
      spotRef.current.style.opacity = "1";
    }
  };

  const onLeave = () => {
    if (spotRef.current) spotRef.current.style.opacity = "0";
  };

  return (
    <div
      ref={ref}
      className={"tilt-card " + className}
      onMouseMove={onMove}
      onMouseLeave={onLeave}
      {...rest}
    >
      <div ref={spotRef} className="tilt-spot" />
      {children}
    </div>
  );
}

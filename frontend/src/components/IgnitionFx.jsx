import { useEffect, useRef } from "react";

// 网关开关的等离子点火引擎：canvas 加色粒子层，只在状态翻转时跑一次。
// 点火 = 螺旋粒子汇聚蓄力 → 等离子冲击环 + 色散 bloom + 火星拖尾 → 能量锁环收束；
// 熄止 = 粒子反向吸入 + 内收环 + 冷灰 bloom。全程无白闪。
const TAU = Math.PI * 2;
const CYAN = [103, 232, 249];
const EMERALD = [52, 211, 153];
const ICE = [165, 243, 252];
const VIOLET = [167, 139, 250];
const SLATE = [148, 163, 184];
const IGNITE_DUR = 1.35;
const COLLAPSE_DUR = 0.75;
const IGNITE_AT = 0.24;

const rgba = (c, a) => `rgba(${c[0]},${c[1]},${c[2]},${Math.max(0, Math.min(1, a)).toFixed(3)})`;
const clamp01 = (v) => (v < 0 ? 0 : v > 1 ? 1 : v);
const outQuart = (u) => 1 - Math.pow(1 - u, 4);
const pick = (list) => list[(Math.random() * list.length) | 0];

export default function IgnitionFx({ tick, anchorRef }) {
  const ref = useRef(null);

  useEffect(() => {
    const canvas = ref.current;
    if (!tick || !canvas) return;
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const pill = anchorRef.current;
    const orb = pill?.querySelector(".gw-orb");
    if (!orb) return;

    const ctx = canvas.getContext("2d");
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    const mode = tick.mode;
    const dur = mode === "ignite" ? IGNITE_DUR : COLLAPSE_DUR;
    let w = 0;
    let h = 0;
    let cx = 0;
    let cy = 0;
    let pw = 0;
    let ph = 0;

    const measure = () => {
      const wr = canvas.getBoundingClientRect();
      const nw = Math.round(wr.width * dpr);
      const nh = Math.round(wr.height * dpr);
      if (nw !== canvas.width || nh !== canvas.height) {
        canvas.width = nw;
        canvas.height = nh;
      }
      w = wr.width;
      h = wr.height;
      const ar = orb.getBoundingClientRect();
      cx = ar.left + ar.width / 2 - wr.left;
      cy = ar.top + ar.height / 2 - wr.top;
      const pr = pill.getBoundingClientRect();
      pw = pr.width;
      ph = pr.height;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.lineCap = "round";
    };

    const spiralCols = [CYAN, CYAN, EMERALD, EMERALD, ICE, VIOLET];
    const emberCols = [CYAN, CYAN, EMERALD, EMERALD, ICE, VIOLET];
    const suckCols = [SLATE, SLATE, ICE, CYAN];
    const mkSpiral = (n, rMin, rMax, life, cols, wMin, wMax) =>
      Array.from({ length: n }, () => ({
        a0: Math.random() * TAU,
        r0: rMin + Math.random() * (rMax - rMin),
        w: (Math.random() < 0.5 ? -1 : 1) * (wMin + Math.random() * (wMax - wMin)),
        delay: Math.random() * 0.06,
        life: life * (0.85 + Math.random() * 0.3),
        col: pick(cols),
        size: 0.9 + Math.random() * 1.3,
        trail: [],
      }));
    const spirals = mode === "ignite" ? mkSpiral(46, 62, 158, 0.26, spiralCols, 2.6, 4.8) : mkSpiral(22, 46, 116, 0.3, suckCols, 4, 7);
    const embers =
      mode === "ignite"
        ? Array.from({ length: 32 }, () => {
            const a = Math.random() * TAU;
            const sp = 130 + Math.random() * 300;
            return {
              x: 0,
              y: 0,
              vx: Math.cos(a) * sp * 1.3,
              vy: Math.sin(a) * sp * 0.75 - 14,
              born: IGNITE_AT + Math.random() * 0.05,
              life: 0.4 + Math.random() * 0.45,
              col: pick(emberCols),
              size: 0.8 + Math.random() * 1.5,
              trail: [],
            };
          })
        : [];

    const trail = (pts, col, alpha, size) => {
      for (let i = 1; i < pts.length; i++) {
        const f = i / pts.length;
        ctx.strokeStyle = rgba(col, alpha * f * 0.85);
        ctx.lineWidth = Math.max(0.4, size * f);
        ctx.beginPath();
        ctx.moveTo(pts[i - 1].x, pts[i - 1].y);
        ctx.lineTo(pts[i].x, pts[i].y);
        ctx.stroke();
      }
    };
    const dot = (x, y, r, col, a) => {
      ctx.fillStyle = rgba(col, a);
      ctx.beginPath();
      ctx.arc(x, y, r, 0, TAU);
      ctx.fill();
    };
    const glow = (x, y, r, stops) => {
      if (r <= 0.5) return;
      const g = ctx.createRadialGradient(x, y, 0, x, y, r);
      for (const [o, c] of stops) g.addColorStop(o, c);
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.arc(x, y, r, 0, TAU);
      ctx.fill();
    };
    const ring = (r, alpha, lw, squash, cols) => {
      if (alpha <= 0.01 || r <= 1) return;
      const g = ctx.createLinearGradient(cx - r, cy, cx + r, cy);
      g.addColorStop(0, rgba(cols[0], alpha));
      g.addColorStop(0.5, rgba(cols[1], alpha));
      g.addColorStop(1, rgba(cols[2], alpha * 0.8));
      ctx.strokeStyle = g;
      ctx.lineWidth = lw;
      ctx.save();
      ctx.translate(cx, cy);
      ctx.scale(squash[0], squash[1]);
      ctx.beginPath();
      ctx.arc(0, 0, r, 0, TAU);
      ctx.stroke();
      ctx.restore();
    };
    const pushTrail = (p, x, y, cap) => {
      p.trail.push({ x, y });
      if (p.trail.length > cap) p.trail.shift();
    };

    const drawSpirals = (t, inward) => {
      for (const p of spirals) {
        const lt = t - p.delay;
        if (lt < 0) continue;
        const u = clamp01(lt / p.life);
        if (u >= 1) {
          p.trail.length = 0;
          continue;
        }
        const r = 3 + (p.r0 - 3) * Math.pow(1 - u, inward ? 1.2 : 1.6);
        const a = p.a0 + p.w * lt * (1 + 1.8 * u);
        const x = cx + Math.cos(a) * r * 1.12;
        // 顶栏贴窗口顶：涡心下移，避免上半圈粒子被视口裁掉
        const y = cy + Math.sin(a) * r * 0.5 + r * 0.28;
        pushTrail(p, x, y, 7);
        const alpha = inward ? (1 - u) * 0.7 : 0.35 + 0.6 * u;
        trail(p.trail, p.col, alpha, p.size);
        dot(x, y, p.size * (0.6 + 0.8 * u), p.col, alpha);
      }
    };

    const drawIgnite = (t, dt) => {
      const uc = clamp01(t / IGNITE_AT);
      if (t < IGNITE_AT) {
        glow(cx, cy, 3 + 19 * Math.pow(uc, 1.5), [
          [0, rgba(ICE, 0.8 * uc * uc)],
          [0.4, rgba(CYAN, 0.5 * uc * uc)],
          [1, rgba(EMERALD, 0)],
        ]);
      } else {
        const k = Math.exp(-(t - IGNITE_AT) * 6);
        glow(cx, cy, 8 + 16 * k, [
          [0, rgba(ICE, 0.8 * k)],
          [0.4, rgba(CYAN, 0.5 * k)],
          [1, rgba(EMERALD, 0)],
        ]);
      }
      drawSpirals(t, false);

      const r1 = clamp01((t - IGNITE_AT) / 0.6);
      if (r1 > 0 && r1 < 1) ring(6 + 164 * outQuart(r1), Math.pow(1 - r1, 1.7) * 0.9, 2.6 * (1 - r1) + 0.4, [1.15, 0.8], [CYAN, EMERALD, VIOLET]);
      const r2 = clamp01((t - IGNITE_AT - 0.09) / 0.5);
      if (r2 > 0 && r2 < 1) ring(4 + 106 * outQuart(r2), Math.pow(1 - r2, 1.7) * 0.65, 1.6 * (1 - r2) + 0.3, [1.15, 0.8], [ICE, CYAN, EMERALD]);

      const bu = clamp01((t - IGNITE_AT) / 0.62);
      if (bu > 0 && bu < 1) {
        const a = (bu < 0.18 ? bu / 0.18 : Math.pow(1 - (bu - 0.18) / 0.82, 1.6)) * 0.55;
        glow(cx, cy, 10 + 110 * outQuart(bu), [
          [0, rgba(CYAN, 0.75 * a)],
          [0.4, rgba(EMERALD, 0.38 * a)],
          [0.75, rgba(VIOLET, 0.12 * a)],
          [1, rgba(EMERALD, 0)],
        ]);
      }

      for (const p of embers) {
        const lt = t - p.born;
        if (lt < 0) continue;
        const u = clamp01(lt / p.life);
        if (u >= 1) {
          p.trail.length = 0;
          continue;
        }
        if (p.trail.length === 0) {
          p.x = cx;
          p.y = cy;
        }
        const drag = Math.exp(-2.8 * dt);
        p.vx *= drag;
        p.vy *= drag;
        p.x += p.vx * dt;
        p.y += p.vy * dt;
        pushTrail(p, p.x, p.y, 5);
        const alpha = Math.pow(1 - u, 1.4);
        trail(p.trail, p.col, alpha, p.size);
        dot(p.x, p.y, p.size * (1 - u * 0.6), p.col, alpha);
      }

      const su = clamp01((t - IGNITE_AT) / 0.3);
      if (su > 0 && su < 1) {
        const a = Math.sin(Math.PI * su) * 0.85;
        const L = pw * 2.9;
        const g = ctx.createLinearGradient(cx - L / 2, cy, cx + L / 2, cy);
        g.addColorStop(0, rgba(CYAN, 0));
        g.addColorStop(0.42, rgba(CYAN, a * 0.5));
        g.addColorStop(0.5, rgba(ICE, a));
        g.addColorStop(0.58, rgba(CYAN, a * 0.5));
        g.addColorStop(1, rgba(CYAN, 0));
        ctx.fillStyle = g;
        ctx.fillRect(cx - L / 2, cy - 1.1, L, 2.2);
        const H = ph * 3.4;
        const gv = ctx.createLinearGradient(cx, cy - H / 2, cx, cy + H / 2);
        gv.addColorStop(0, rgba(ICE, 0));
        gv.addColorStop(0.5, rgba(ICE, a * 0.55));
        gv.addColorStop(1, rgba(ICE, 0));
        ctx.fillStyle = gv;
        ctx.fillRect(cx - 0.7, cy - H / 2, 1.4, H);
      }

      const lu = clamp01((t - IGNITE_AT - 0.02) / 0.42);
      if (lu > 0 && lu < 1) {
        const e = outQuart(lu);
        const rx = pw / 2 + 12 - 9 * e;
        const ry = ph / 2 + 9 - 7 * e;
        const rot = 4 * (t - IGNITE_AT) * (1 - lu);
        const g = ctx.createLinearGradient(cx - rx, cy, cx + rx, cy);
        g.addColorStop(0, rgba(CYAN, (1 - lu) * 0.75));
        g.addColorStop(1, rgba(EMERALD, (1 - lu) * 0.75));
        ctx.strokeStyle = g;
        ctx.lineWidth = 1.3;
        for (let k = 0; k < 3; k++) {
          const a0 = rot + (k * TAU) / 3;
          ctx.beginPath();
          ctx.ellipse(cx, cy, rx, ry, 0, a0, a0 + 0.9);
          ctx.stroke();
        }
      }
    };

    const drawCollapse = (t) => {
      const u = clamp01(t / 0.3);
      glow(cx, cy, 14 - 12 * u, [
        [0, rgba(ICE, 0.5 * (1 - u))],
        [0.5, rgba(CYAN, 0.25 * (1 - u))],
        [1, rgba(SLATE, 0)],
      ]);
      drawSpirals(t, true);
      const ru = clamp01(t / 0.42);
      if (ru < 1) ring(120 - 115 * Math.pow(ru, 2.2), 0.5 * (1 - ru), 1.6 * (1 - ru) + 0.3, [1.15, 0.8], [SLATE, CYAN, SLATE]);
      const bu = clamp01((t - 0.02) / 0.48);
      if (bu > 0 && bu < 1) {
        const a = Math.sin(Math.PI * bu) * 0.32;
        glow(cx, cy, 70 - 62 * outQuart(bu), [
          [0, rgba(SLATE, 0.5 * a)],
          [0.55, rgba(CYAN, 0.22 * a)],
          [1, rgba(SLATE, 0)],
        ]);
      }
    };

    let raf = 0;
    const t0 = performance.now();
    let last = t0;
    const frame = (now) => {
      const t = (now - t0) / 1000;
      const dt = Math.min(0.034, (now - last) / 1000);
      last = now;
      measure();
      ctx.clearRect(0, 0, w, h);
      ctx.globalCompositeOperation = "lighter";
      if (mode === "ignite") drawIgnite(t, dt);
      else drawCollapse(t);
      if (t < dur) raf = requestAnimationFrame(frame);
      else {
        ctx.clearRect(0, 0, w, h);
        raf = 0;
      }
    };
    raf = requestAnimationFrame(frame);
    return () => {
      if (raf) cancelAnimationFrame(raf);
      ctx.clearRect(0, 0, canvas.width, canvas.height);
    };
  }, [tick, anchorRef]);

  return <canvas ref={ref} className="gw-fx" aria-hidden="true" />;
}
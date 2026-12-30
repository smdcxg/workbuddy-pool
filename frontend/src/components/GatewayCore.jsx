import { memo, useEffect, useRef } from "react";
import { animate, motion, useMotionValue, useReducedMotion } from "framer-motion";

// 等轴测坐标系，中心为网关顶面的投影。两侧导线按同一斜率引出。
const face = "M-91 -6 L-12 -44 Q0 -50 12 -44 L91 -6 Q103 0 91 6 L12 44 Q0 50 -12 44 L-91 6 Q-103 0 -91 -6Z";
const edge = "M-97 0 Q-97 3 -91 6 L-12 44 Q0 50 12 44 L91 6 Q97 3 97 0 V15 Q97 18 91 21 L12 59 Q0 65 -12 59 L-91 21 Q-97 18 -97 15Z";
const wires = [
  "M62 68l132 -64h91l76 -37h113",
  "M80 73l117 -56h45l49 -24h158",
  "M96 79l104 -50h97l59 -28h168",
  "M80 97l116 -56h120l55 -26h95",
  "M68 108l88 -42h139l59 -28h116",
  "M64 125l78 -38h73l75 36h121l93 -45",
  "M57 141l85 -41h45l104 50h159",
  "M41 151l66 -32h61l92 44h120l86 41",
  "M29 157l60 -29h49l112 54h79l92 44",
  "M14 164l50 -24h48l171 82h164",
  "M62 156l157 76",
];
const pins = [[194,4],[242,17],[297,29],[196,41],[295,66],[215,87],[142,100],[260,163],[138,128],[112,140]];
const stars = Array.from({ length: 94 }, (_, i) => [
  Math.sin(i * 41.5) * 390, (i * 43.32) % 210, i % 7 === 0 ? 1.35 : 0.7,
]);

function Deck({ top = false }) {
  return (
    <>
      <path d={face} transform="translate(0 16)" fill="none" stroke="#54b7ff" strokeWidth="2" filter="url(#haze)" />
      <path d={edge} fill="url(#edge)" stroke="#549aff" strokeWidth=".9" />
      <path d={edge} transform="translate(0 2) scale(1 .96)" fill="none" stroke="#7fcfff" opacity=".46" />
      <path d={face} fill={top ? "url(#glass)" : "url(#deck)"} stroke="url(#rim)" strokeWidth="1.9" />
      <path d={face} transform="scale(.94)" stroke="#b3edff" strokeWidth=".7" strokeOpacity=".52" fill="none" />
      <path d="M-84 16l28 13m7 3 3 1.5m4 2 3 1.5m4 2 3 1.5" stroke="#83f7ff" strokeWidth="2" strokeLinecap="round" />
      <g transform="translate(36 40) skewY(-26)">
        {Array.from({ length: 12 }, (_, i) =>
          <rect key={i} x={i * 4} width="1.7" height="5" rx=".8" fill={i < 7 ? "#61d9ff" : "#2b67dc"} />)}
      </g>
      {top ? (
        <>
          <path d={face} fill="url(#shine)" />
          <path d="M-80 0l24 -12m-16 15 7 -3m125 12 19 -9M-13 36l-21 -10M14 -36l25 12"
            stroke="#e3fdff" opacity=".9" fill="none" />
          <path id="bolt" d="M-1 -25L32 -25 6 -6 33 -6 -22 27 -8 6 -36 6Z"
            fill="#89edff" filter="url(#haze)" />
          <use href="#bolt" transform="translate(0 2)" fill="#57ceff" />
          <path d="M-1 -25L32 -25 6 -6 33 -6 -22 27 -8 6 -36 6Z" fill="white" />
        </>
      ) : (
        <path d={face} transform="scale(.88)" fill="#2adfff" stroke="white" opacity=".8" filter="url(#haze)" />
      )}
    </>
  );
}

// 底图、流光和悬浮层使用相同的投影，流光更新时无需重绘底图与模糊光晕。
const Circuit = memo(function Circuit() {
  return (
    <svg viewBox="-460 0 920 210" className="circuit" fill="none" aria-hidden="true">
      <defs>
        <linearGradient id="glass" x1="0" y1="0" x2=".9" y2="1">
          <stop stopColor="#5ac9ff"/><stop offset=".45" stopColor="#247dff"/><stop offset="1" stopColor="#172bc0"/>
        </linearGradient>
        <linearGradient id="shine" x1=".16" y1="0" x2=".73" y2="1">
          <stop stopColor="#c1fbff" stopOpacity=".65"/><stop offset=".47" stopColor="#82dfff" stopOpacity=".1"/>
          <stop offset=".5" stopColor="#005cff" stopOpacity=".1"/><stop offset="1" stopColor="#54dfff" stopOpacity=".22"/>
        </linearGradient>
        <linearGradient id="deck" x1=".4" y1="0" x2=".6" y2="1">
          <stop stopColor="#197aff"/><stop offset=".48" stopColor="#1227a0"/><stop offset="1" stopColor="#0e54f3"/>
        </linearGradient>
        <linearGradient id="edge">
          <stop stopColor="#3fb8ff"/><stop offset=".06" stopColor="#134add"/><stop offset=".25" stopColor="#09218a"/>
          <stop offset=".46" stopColor="#1e66ff"/><stop offset=".5" stopColor="#74bcff"/><stop offset=".55" stopColor="#1245ca"/>
          <stop offset=".76" stopColor="#050e54"/><stop offset=".96" stopColor="#163dd7"/><stop offset="1" stopColor="#33beff"/>
        </linearGradient>
        <linearGradient id="rim">
          <stop stopColor="#b3ffff"/><stop offset=".3" stopColor="#7ccdff"/><stop offset=".5" stopColor="white"/>
          <stop offset=".75" stopColor="#508eff"/><stop offset="1" stopColor="#c1fbff"/>
        </linearGradient>
        <radialGradient id="aura">
          <stop stopColor="#2475ff" stopOpacity=".87"/><stop offset=".38" stopColor="#0d5dff" stopOpacity=".37"/>
          <stop offset="1" stopColor="#053aff" stopOpacity="0"/>
        </radialGradient>
        <radialGradient id="flare">
          <stop stopColor="#dcffff"/><stop offset=".32" stopColor="#49eaff" stopOpacity=".8"/>
          <stop offset="1" stopColor="#2391ff" stopOpacity="0"/>
        </radialGradient>
        <filter id="haze" x="-50%" y="-80%" width="200%" height="260%">
          <feGaussianBlur stdDeviation="5" />
        </filter>
        <pattern id="mesh" width="64" height="31" patternUnits="userSpaceOnUse">
          <path d="M0 0L64 31M64 0L0 31" stroke="#65adff" strokeOpacity=".15" strokeWidth=".65"/>
          <circle cx="32" cy="15.5" r="1" fill="#7abaff" opacity=".25"/>
        </pattern>
      </defs>
      <ellipse cy="116" rx="366" ry="188" fill="url(#aura)" />
      <rect x="-460" width="920" height="210" fill="url(#mesh)" />
      {stars.map(([x, y, r], i) => <circle key={i} cx={x} cy={y} r={r} fill="#a5e1ff" opacity={.14 + (i % 6) * .13} />)}
      {[1, -1].map((s) => (
        <g key={s} transform={s < 0 ? "translate(0 6) scale(-1 1)" : undefined}>
          {wires.map((d, i) => (
            <path key={i} d={d} stroke={i % 3 === 1 ? "#509fff" : "#2962d9"} strokeOpacity={i % 2 ? ".7" : ".8"} strokeWidth={i % 2 ? ".95" : "1.5"} />
          ))}
          {pins.map(([x,y], i) => (
            <g key={i} transform={`translate(${x} ${y})`}>
              <circle r={i % 3 ? 2 : 3} stroke="#5eb2ff" strokeWidth=".8" fill="#103482"/>
              {(i + s) % 3 === 0 && <><circle r="9" fill="url(#flare)"/><ellipse rx="16" ry="1.7" fill="url(#flare)"/><circle r="1.6" fill="#fff"/></>}
            </g>
          ))}
        </g>
      ))}
      <g transform="translate(0 137) scale(1 .47)">
        <circle r="146" stroke="#458cff" strokeWidth="2" strokeDasharray="1 6" />
        <circle r="138" stroke="#4184ff" opacity=".66"/>
        <circle r="115" fill="url(#aura)" stroke="#4dcdff" strokeWidth="1.3"/>
      </g>
      <g transform="translate(0 131) scale(1.14)">
        <path d={edge} fill="url(#edge)" opacity=".57" stroke="#2461ff"/>
        <path d={face} fill="#0c2796" stroke="#2563ff"/>
        <path d={face} transform="scale(.92)" stroke="#5dbaff" strokeWidth="2"/>
      </g>
      <ellipse cy="144" rx="156" ry="55" fill="url(#aura)" />
    </svg>
  );
});

const Flow = memo(function Flow() {
  return (
    <svg viewBox="-460 0 920 210" className="circuit flow-layer" fill="none">
      {[1, -1].map((s) => (
        <g key={s} transform={s < 0 ? "translate(0 6) scale(-1 1)" : undefined}>
          {wires.map((d, i) => i % 3 !== 0 && (
            <path key={i} d={d} pathLength="400" className="signal"
              style={{ animationDelay: `${-(i + 2 * s) * .73}s`, animationDirection: (i + s) % 3 ? "normal" : "reverse" }}
              stroke={i % 2 ? "#86f6ff" : "#438fff"} strokeWidth="1.9" strokeLinecap="round" />
          ))}
        </g>
      ))}
      <g transform="translate(0 137) scale(1 .47)">
        <circle className="orbit" r="138" stroke="#80edff" strokeWidth="2.5" strokeDasharray="96 84 24 104 78 184 12 285"/>
      </g>
    </svg>
  );
});

const Stack = memo(function Stack() {
  return (
    <svg viewBox="-160 0 320 210" fill="none">
      <g transform="translate(0 117)"><Deck /></g>
      <g transform="translate(0 87)"><Deck /></g>
      <g transform="translate(0 57)"><Deck top /></g>
      <ellipse cx="-62" cy="89" rx="54" ry="5.5" fill="url(#flare)" />
      <ellipse cx="87" cy="97" rx="39" ry="4" fill="url(#flare)" />
      <ellipse cx="1" cy="119" rx="53" ry="5" fill="url(#flare)" />
    </svg>
  );
});

// 每次启动时从当前请求序号开始，避免重播上一次运行的脉冲。
function RequestPulse({ version }) {
  const initialVersion = useRef(version);
  return version === initialVersion.current ? null : <i key={version} className="burst" />;
}

function GatewayCore({ running, version, effects }) {
  const art = useRef(null);
  const reduce = useReducedMotion();
  // 保留换向时的速度。完全停稳后才冻结流光，连点不会重置动画相位。
  const lift = useMotionValue(running ? 1 : 0);
  useEffect(() => {
    const el = art.current;
    const target = running ? 1 : 0;
    if (!effects || reduce || lift.get() === target) {
      lift.jump(target);
      el.classList.toggle("parked", !running);
      return;
    }
    el.classList.remove("parked");
    const controls = animate(lift, target, {
      type: "spring", stiffness: 140, damping: 24, restDelta: .005, restSpeed: .05,
      onComplete: () => el.classList.toggle("parked", !running),
    });
    return () => controls.stop();
  }, [lift, running, effects, reduce]);
  useEffect(() => {
    if (!window.IntersectionObserver) return;
    const observer = new IntersectionObserver(([entry]) => {
      entry.target.classList.toggle("paused", !entry.isIntersecting);
    });
    observer.observe(art.current);
    return () => observer.disconnect();
  }, []);
  return (
    <div className="gateway-art" ref={art} aria-hidden="true">
      <Circuit />
      <Flow />
      <motion.div className="core-lift" style={{ "--core-rise": lift }}>
        <Stack />
      </motion.div>
      {effects && running && <RequestPulse version={version} />}
    </div>
  );
}

export default memo(GatewayCore);

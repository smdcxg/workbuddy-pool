// 数字补间：数值变化时平滑滚动，首次出现从 0 递增；null 显示占位符。
import { useEffect, useRef, useState } from "react";
import { animate, useMotionValue, useReducedMotion } from "framer-motion";
import { EASE } from "../lib/motion.jsx";

export default function AnimatedNumber({ value, format = (v) => String(Math.round(v)), placeholder = "-", duration = 0.6 }) {
  const reduce = useReducedMotion();
  const numeric = typeof value === "number" && Number.isFinite(value);
  const mv = useMotionValue(0);
  const fmtRef = useRef(format);
  fmtRef.current = format;
  const [text, setText] = useState(() => (numeric ? fmtRef.current(0) : placeholder));

  useEffect(() => {
    if (!numeric) {
      setText(placeholder);
      return;
    }
    if (reduce) {
      setText(fmtRef.current(value));
      return;
    }
    const controls = animate(mv, value, {
      duration,
      ease: EASE,
      onUpdate: (v) => setText(fmtRef.current(v)),
    });
    return () => controls.stop();
  }, [value, numeric, reduce, duration, placeholder]);

  return <>{text}</>;
}

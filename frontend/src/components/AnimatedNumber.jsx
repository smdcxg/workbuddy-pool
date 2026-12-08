// 数字补间：数值变化时平滑滚动，首次出现从 0 递增；null 显示占位符。
// delay 只作用于首次出现，之后数值变化立即开始补间。
import { useEffect, useRef, useState } from "react";
import { animate, useMotionValue, useReducedMotion } from "framer-motion";
import { EASE } from "../lib/motion.jsx";

export default function AnimatedNumber({
  value,
  format = (v) => String(Math.round(v)),
  placeholder = "-",
  duration = 0.9,
  delay = 0,
}) {
  const reduce = useReducedMotion();
  const numeric = typeof value === "number" && Number.isFinite(value);
  const mv = useMotionValue(0);
  const fmtRef = useRef(format);
  fmtRef.current = format;
  const first = useRef(true);
  const [text, setText] = useState(() => (numeric ? fmtRef.current(0) : placeholder));

  useEffect(() => {
    if (!numeric) {
      setText(placeholder);
      return;
    }
    if (reduce) {
      setText(fmtRef.current(value));
      first.current = false;
      return;
    }
    const wait = first.current ? delay : 0;
    first.current = false;
    const controls = animate(mv, value, {
      duration,
      delay: wait,
      ease: EASE,
      onUpdate: (v) => setText(fmtRef.current(v)),
    });
    return () => controls.stop();
  }, [value, numeric, reduce, duration, placeholder, delay]);

  return <>{text}</>;
}

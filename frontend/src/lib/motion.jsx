// 动效基元：全局遵循 prefers-reduced-motion（main.jsx 里 MotionConfig reducedMotion="user"）。
// 约定：只有「有信息量」的动效——数值变化、弹窗进出、列表增删、卡片首次出现；
// 不做悬停位移、按钮流光这类纯装饰动效。
import { AnimatePresence, MotionConfig, motion, useReducedMotion } from "framer-motion";

export { AnimatePresence, MotionConfig, motion, useReducedMotion };

export const EASE = [0.22, 1, 0.36, 1];

export const fadeUp = {
  initial: { opacity: 0, y: 8 },
  animate: { opacity: 1, y: 0 },
  exit: { opacity: 0, y: 4 },
  transition: { duration: 0.22, ease: EASE },
};

// Reveal：单块内容出现时淡入上浮。
export function Reveal({ children, delay = 0, className, style }) {
  return (
    <motion.div
      className={className}
      style={style}
      initial={{ opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.22, ease: EASE, delay }}
    >
      {children}
    </motion.div>
  );
}

// Stagger / StaggerItem：一组卡片依次出现，避免整屏同时闪入。
export function Stagger({ children, className, style, gap = 0.05 }) {
  return (
    <motion.div
      className={className}
      style={style}
      initial="hidden"
      animate="show"
      variants={{ hidden: {}, show: { transition: { staggerChildren: gap } } }}
    >
      {children}
    </motion.div>
  );
}

export function StaggerItem({ children, className, style }) {
  return (
    <motion.div
      className={className}
      style={style}
      variants={{
        hidden: { opacity: 0, y: 8 },
        show: { opacity: 1, y: 0, transition: { duration: 0.22, ease: EASE } },
      }}
    >
      {children}
    </motion.div>
  );
}

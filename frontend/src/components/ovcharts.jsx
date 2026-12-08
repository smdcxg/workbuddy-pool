// 总览弹窗（保留动画与遮罩样式）。
import { motion, EASE } from "../lib/motion.jsx";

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

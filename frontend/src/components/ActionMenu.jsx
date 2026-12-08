import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

// WebView2 原生菜单是浅色的，这里统一用 Portal + 自绘暗色菜单。
export default function ActionMenu({ label, items = [], disabled = false, primary = false, danger = false, className = "", title }) {
  const btnRef = useRef(null);
  const popRef = useRef(null);
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState({ top: 0, left: 0 });

  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);

  useEffect(() => {
    if (!open) return;
    const close = () => setOpen(false);
    const onKey = (e) => { if (e.key === "Escape") close(); };
    const onDown = (e) => {
      if (popRef.current && popRef.current.contains(e.target)) return;
      if (btnRef.current && btnRef.current.contains(e.target)) return;
      close();
    };
    document.addEventListener("mousedown", onDown, true);
    window.addEventListener("keydown", onKey);
    window.addEventListener("scroll", close, true);
    window.addEventListener("resize", close);
    return () => {
      document.removeEventListener("mousedown", onDown, true);
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("scroll", close, true);
      window.removeEventListener("resize", close);
    };
  }, [open]);

  useLayoutEffect(() => {
    if (!open || !btnRef.current || !popRef.current) return;
    const r = btnRef.current.getBoundingClientRect();
    const w = popRef.current.offsetWidth;
    const h = popRef.current.offsetHeight;
    let top = r.bottom + 6;
    if (top + h > window.innerHeight - 8) top = Math.max(8, r.top - h - 6);
    const left = Math.max(8, Math.min(window.innerWidth - w - 8, r.right - w));
    setPos((p) => (p.top === top && p.left === left ? p : { top, left }));
  }, [open]);

  const show = (e) => {
    e.stopPropagation();
    if (disabled) return;
    if (open) {
      setOpen(false);
      return;
    }
    const r = btnRef.current.getBoundingClientRect();
    setPos({ top: r.bottom + 6, left: Math.max(8, r.right - 220) });
    setOpen(true);
  };

  const cls = ["btn", primary ? "btn-primary" : "", danger ? "btn-danger" : "", className].filter(Boolean).join(" ");

  return (
    <>
      <button type="button" ref={btnRef} className={cls} disabled={disabled} onClick={show} title={title}>
        <span>{label}</span>
        <span className="caret">▾</span>
      </button>
      {open
        ? createPortal(
            <div
              ref={popRef}
              className="menu-pop"
              style={{ top: pos.top, left: pos.left }}
            >
              {items.filter(Boolean).map((it, i) => {
                if (it.sep) return <div key={"sep" + i} className="menu-sep" />;
                if (it.header) return <div key={"head" + i} className="menu-header">{it.header}</div>;
                return (
                  <button
                    key={(it.label || "") + i}
                    type="button"
                    className={"menu-item" + (it.danger ? " danger" : "")}
                    disabled={it.disabled}
                    onClick={() => {
                      setOpen(false);
                      if (it.onClick) it.onClick();
                    }}
                  >
                    <span>{it.label}</span>
                    {it.hint ? <span className="hint">{it.hint}</span> : null}
                  </button>
                );
              })}
            </div>,
            document.body
          )
        : null}
    </>
  );
}

export function shortId(id, n = 10) {
  if (!id) return "-";
  return id.length > n ? id.slice(0, n) + "…" : id;
}

export function fmtCtx(n) {
  if (!n) return "-";
  if (n >= 1000000) return (n / 1000000) + "M";
  if (n >= 1000) return Math.round(n / 1000) + "K";
  return String(n);
}

export function fmtWhen(iso) {
  if (!iso) return "-";
  try {
    return new Date(iso).toLocaleString();
  } catch (e) {
    return iso;
  }
}

export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch (e) {
    return false;
  }
}

export function sumCredits(list) {
  return (list || []).reduce((s, c) => s + (c && c.credits > 0 ? c.credits : 0), 0);
}

// 积分可能带小数（如 996.95000001），最多显示两位并去掉末尾 0。
export function fmtCredit(v) {
  if (v === undefined || v === null || v < 0) return "-";
  const n = Number(v);
  if (!Number.isFinite(n)) return "-";
  return Number.isInteger(n) ? String(n) : n.toFixed(2).replace(/\.?0+$/, "");
}

// 表格里展示代理时隐藏密码。
export function maskProxy(p) {
  if (!p) return "";
  return String(p).replace(/:\/\/([^:@/]+):([^@/]+)@/, "://$1:***@");
}

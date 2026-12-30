export function shortId(id, n = 10) {
  if (!id) return "-";
  return id.length > n ? id.slice(0, n) + "…" : id;
}

// 导入/服务端自动生成的占位昵称不算真实昵称，避免遮住手机号：
// WorkBuddy 旧迁移昵称「WorkBuddy（…）」、Trae 默认「用户<数字>」。
export function realNick(name, platform) {
  if (!name) return "";
  if (/^WorkBuddy（.*）$/.test(name)) return "";
  if (platform === "trae" && /^用户\d+$/.test(name)) return "";
  return name;
}

// 账号展示名：自定义昵称 > 登录手机号/打码手机号 > 登录用户名/邮箱 > 短 ID。
export function acctLabel(a) {
  if (!a) return "-";
  return realNick(a.nickname, a.platform) || a.phone || a.username || shortId(a.userId || a.id);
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

export function fmtTokens(n) {
  const v = Number(n) || 0;
  if (v >= 1e6) return (v / 1e6).toFixed(2).replace(/\.?0+$/, "") + "M";
  if (v >= 1e3) return (v / 1e3).toFixed(1).replace(/\.?0+$/, "") + "K";
  return String(v);
}

export function fmtCost(v) {
  const n = Number(v) || 0;
  if (n <= 0) return "-";
  return (n >= 1 ? n.toFixed(2) : n.toFixed(4)).replace(/\.?0+$/, "");
}

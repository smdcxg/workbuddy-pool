import { useState } from "react";
import { Api } from "../lib/wails.js";

export default function Import({ refresh, notify, go }) {
  const [busy, setBusy] = useState(false);
  const [text, setText] = useState("");
  const [result, setResult] = useState(null);
  const [platform, setPlatform] = useState("workbuddy");

  const act = async (fn) => {
    setBusy(true);
    try {
      await fn();
      await refresh();
    } catch (e) {
      notify("操作失败: " + e);
    } finally {
      setBusy(false);
    }
  };

  const doPaste = () => act(async () => {
    const content = text.trim();
    if (!content) throw new Error("请先粘贴内容");
    const res = await Api.PasteImportPlatform(platform, content);
    const added = (res && res.added) ? res.added.length : 0;
    const updated = (res && res.updated) ? res.updated.length : 0;
    const notes = (res && res.notes) ? res.notes : [];
    setResult(res || null);
    notify(
      `粘贴导入：新增 ${added} 个` +
      (updated ? `，更新 ${updated} 个（账号已在池中）` : "") +
      (notes.length ? `；${notes.slice(0, 3).join("；")}` : "")
    );
    if (added > 0) setText("");
  });

  const doLocal = () => act(async () => {
    const res = await Api.WorkBuddyImportLocal();
    const added = (res && res.added) ? res.added.length : 0;
    const updated = (res && res.updated) ? res.updated.length : 0;
    const notes = (res && res.notes) ? res.notes : [];
    setResult(res || null);
    notify(
      `本机导入：新增 ${added} 个` +
      (updated ? `，更新 ${updated} 个（账号已在池中）` : "") +
      (notes.length ? `；${notes.slice(0, 3).join("；")}` : "")
    );
  });

  const doTraeLocal = () => act(async () => {
    const res = await Api.TraeImportLocal("cn");
    const added = (res && res.added) ? res.added.length : 0;
    const updated = (res && res.updated) ? res.updated.length : 0;
    const notes = (res && res.notes) ? res.notes : [];
    setResult(res || null);
    notify(
      `Trae CN 本机导入：新增 ${added} 个` +
      (updated ? `，更新 ${updated} 个` : "") +
      (notes.length ? `；${notes.slice(0, 2).join("；")}` : "")
    );
  });

  const doQoderLocal = () => act(async () => {
    const res = await Api.QoderImportLocal("cn");
    const added = (res && res.added) ? res.added.length : 0;
    const updated = (res && res.updated) ? res.updated.length : 0;
    const notes = (res && res.notes) ? res.notes : [];
    setResult(res || null);
    notify(
      `Qoder 本机导入：新增 ${added} 个` +
      (updated ? `，更新 ${updated} 个` : "") +
      (notes.length ? `；${notes.slice(0, 2).join("；")}` : "")
    );
  });

  return (
    <div className="dash">
      <div className="page-head">
        <h2>导入账号</h2>
        <span className="page-sub">WorkBuddy / Qoder / Trae 三平台：本机抓取，或粘贴另一台机器导出的凭据/导入码</span>
        <span className="spacer" />
        <button className="primary" onClick={() => go("capture")}>去新机取号（自动抓包）</button>
        <button onClick={() => go("accounts")}>查看号池</button>
      </div>

      <div className="split">
        <div className="card">
          <h3>粘贴导入</h3>
          <div className="toolbar" style={{ marginBottom: 8 }}>
            <button className={platform === "workbuddy" ? "primary" : ""} disabled={busy} onClick={() => setPlatform("workbuddy")}>WorkBuddy</button>
            <button className={platform === "qoder" ? "primary" : ""} disabled={busy} onClick={() => setPlatform("qoder")}>Qoder</button>
            <button className={platform === "trae" ? "primary" : ""} disabled={busy} onClick={() => setPlatform("trae")}>Trae CN</button>
          </div>
          <p className="field-note" style={{ marginTop: 0 }}>
            {platform === "trae"
              ? <>支持 Trae 导出的账号 JSON、本机 <span className="mono">storage.json</span>、裸 <span className="mono">Cloud-IDE-JWT</span> / eyJ… Token；有 refreshToken 会自动续期。</>
              : platform === "qoder"
              ? <>支持 Qoder 账号 JSON、QoderSwitcher 导出、<span className="mono">邮箱:pt-…</span>（PAT 自动兑换会话凭据）。</>
              : <>支持 <span className="mono">secrets.json</span>、面板/导入码 JSON、F12 请求头
                （<span className="mono">Authorization / X-User-Id / X-Device-Token</span>）、
                <span className="mono">手机号:AT:RT</span>（一行一个，或 {"{\"accounts\":[...]}"}）。</>}
          </p>
          <textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={platform === "trae"
              ? '粘贴 Trae 账号 JSON / storage.json / Cloud-IDE-JWT eyJ…'
              : platform === "qoder"
              ? '粘贴 Qoder 账号 JSON / QoderSwitcher 导出，或一行 邮箱:pt-…'
              : '粘贴 secrets.json / 导入码 JSON / F12 请求头，或一行 手机号:AT:RT'}
            disabled={busy}
            className="mono"
            style={{ width: "100%", minHeight: 180, fontFamily: "monospace", fontSize: 12, background: "transparent", color: "inherit", border: "1px solid rgba(255,255,255,.18)", borderRadius: 10, padding: 10 }}
          />
          <div className="toolbar" style={{ marginTop: 10 }}>
            <button className="primary" disabled={busy || !text.trim()} onClick={doPaste}>解析并导入</button>
            <button disabled={busy || !text} onClick={() => setText("")}>清空</button>
          </div>
          {result ? (
            <div className="field-note" style={{ marginTop: 10, lineHeight: 1.9 }}>
              <div>
                <b>解析结果：</b>
                新增 {result.added ? result.added.length : 0} 个
                {result.updated && result.updated.length
                  ? `，更新 ${result.updated.length} 个（同一 UID，列表不会新增行）`
                  : ""}
              </div>
              {result.added && result.added.length ? (
                <div>新账号：{result.added.map((a) => a.nickname || (a.userId || "").slice(0, 8)).join("、")}</div>
              ) : null}
              {result.updated && result.updated.length ? (
                <div style={{ color: "#fbbf24" }}>
                  已存在：{result.updated.map((a) => a.nickname || (a.userId || "").slice(0, 8)).join("、")}
                  （凭据已更新，可直接在号池里使用）
                </div>
              ) : null}
              {result.notes && result.notes.length ? (
                <div style={{ color: "#fbbf24" }}>未导入/提示：{result.notes.join("；")}</div>
              ) : null}
              {(result.added && result.added.length) || (result.updated && result.updated.length) ? (
                <button className="primary" style={{ marginTop: 6 }} onClick={() => go("accounts")}>
                  去号池列表查看
                </button>
              ) : null}
            </div>
          ) : null}
        </div>

        <div className="card">
          <h3>自动导入 · {platform === "trae" ? "Trae CN" : platform === "qoder" ? "Qoder" : "WorkBuddy"}</h3>
          <div className="field-note" style={{ marginBottom: 12 }}>
            {platform === "trae"
              ? <>读取本机 Trae CN 的登录态（storage.json 的 tc 加密数据），自动解密并补全用户信息，无需抓包。</>
              : platform === "qoder"
              ? <>从本机 Qoder IDE 读取登录态（status.json / machine_token / machineid），无需抓包。</>
              : <>从本机 WorkBuddy 桌面端登录态（新版可能已加密）或旧 secrets.json 抓取。</>}
          </div>
          <div className="toolbar" style={{ marginBottom: 14 }}>
            <button className="primary" disabled={busy} onClick={platform === "trae" ? doTraeLocal : platform === "qoder" ? doQoderLocal : doLocal}>
              {platform === "trae" ? "从本机 Trae CN 导入" : platform === "qoder" ? "从本机 Qoder 导入" : "从本机导入"}
            </button>
          </div>
          {platform === "trae" ? (
            <div className="field-note">
              · 读取 <span className="mono">%APPDATA%\Trae CN\User\globalStorage\storage.json</span> 的 <span className="mono">iCubeAuthInfo://icube.cloudide</span>，CN 版为 tc 加密，客户端会自动解密；<br />
              · 同时读取 <span className="mono">telemetry.machineId</span> 作为设备指纹；<br />
              · 换机或读不到时，可在「新机取号 → Trae CN」用抓号代理启动客户端，登录一次即可自动入库。
            </div>
          ) : platform === "qoder" ? (
            <div className="field-note">
              · 读取 <span className="mono">%APPDATA%\Qoder</span> 下的 IDE 登录态，自动补全邮箱/昵称；<br />
              · 本机读不到可在「账号管理 → Qoder 授权登录」走浏览器设备码登录；<br />
              · 也可粘贴 QoderSwitcher 导出的 JSON，PAT 会自动兑换成会话凭据。
            </div>
          ) : (
            <div className="field-note">
              · 新版桌面端（5.6.2+）把登录态加密成 <span className="mono">$wbEncrypted</span>，本机导入会提示"已加密、无法离线解出"，这时请改用「新机取号」或抓包导出的 secrets.json。<br />
              · 换机搬家：在源机器「号池列表」点该账号「导出」，把导入码粘到本页即可，账号凭据与代理会一起带过来。<br />
              · 导入后可在「号池列表」为每个账号单独配置/修改代理 IP；若源机器的代理绑定了那台机器的 IP，到这里会连不上，需要换成当前机器可用的代理或清空直连。<br />
              · 导入后点「号池列表 → 刷新积分」可验证账号是否可用。
            </div>
          )}
        </div>
      </div>

      <div className="card">
        <h3>新版桌面端取号（推荐用内置「新机取号」）</h3>
        <div className="field-note" style={{ lineHeight: 2 }}>
          <div><b>最简单：左侧「账号管理 → 新机取号」</b>。安装证书后只把 WorkBuddy 桌面端接到本地代理（不改系统代理），
            在桌面端登录或随便发一次对话，凭据会被自动抓出并加入号池，全程不需要 F12。</div>
          <div>桌面端 5.6.2+ 把 token 加密成 <span className="mono">$wbEncrypted</span>（密钥在系统里，离线解不出），
            所以本机导入会提示"已加密 / 缺少 accessToken"，这是正常的，不是没登录。下面的手工方式仅作兜底：</div>
          <div>① <b>浏览器 F12</b>：Edge/Chrome 打开 <span className="mono">workbuddy.cn</span> 登录 → Network →
            点任意接口 → 复制请求头里的 <span className="mono">Authorization</span>、<span className="mono">X-Device-Token</span>、<span className="mono">X-User-Id</span>。</div>
          <div>② <b>Fiddler / Charles</b>：开启 HTTPS 解密，在 <span className="mono">workbuddy.cn</span> 的请求里复制同样三个头。</div>
          <div>③ <b>mitmproxy</b>：用仓库里的 <span className="mono">mitm/addon_wb_watch.py</span>（设置 <span className="mono">WB_CAPTURE_SECRETS=1</span>）抓包，
            会自动写出 <span className="mono">secrets.json</span>，再回来点"从本机导入"或粘贴导入。</div>
          <div>拿到后到「号池列表 → 手动添加」填：用户 ID、Authorization、设备令牌（x-device-token）；
            再点「配置」粘贴四行代理 → 「导出」复制导入码，带回本机粘贴导入即可（代理一起带过去）。</div>
        </div>
      </div>
    </div>
  );
}

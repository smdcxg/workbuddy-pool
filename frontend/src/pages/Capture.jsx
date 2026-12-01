import { useEffect, useState } from "react";
import { Api } from "../lib/wails.js";
import { shortId } from "../lib/format.js";
import ActionMenu from "../components/ActionMenu.jsx";

// 新机取号：只代理本页启动的 WorkBuddy / Qoder / Trae 客户端（不改系统代理），
// 登录或发一次请求即可抓出凭据并入池。
export default function Capture({ st, refresh, notify, go }) {
  const [cs, setCs] = useState(null);
  const [dsk, setDsk] = useState(null);
  const [qdIntl, setQdIntl] = useState(null);
  const [qdCn, setQdCn] = useState(null);
  const [trSk, setTrSk] = useState(null);
  const [busy, setBusy] = useState(false);

  const pull = async () => {
    try {
      const [s, d, qi, qc, ts] = await Promise.all([
        Api.WorkBuddyCaptureStatus(),
        Api.WorkBuddyCaptureDesktop(),
        Api.QoderCaptureDesktop("intl"),
        Api.QoderCaptureDesktop("cn"),
        Api.TraeCaptureDesktop(),
      ]);
      setCs(s);
      setDsk(d);
      setQdIntl(qi);
      setQdCn(qc);
      setTrSk(ts);
    } catch (e) {
      /* 运行时未就绪时忽略 */
    }
  };

  useEffect(() => {
    pull();
    const t = setInterval(pull, 3000);
    return () => clearInterval(t);
  }, []);

  const act = async (fn, ok) => {
    setBusy(true);
    try {
      await fn();
      if (ok) notify(ok);
      await pull();
      await refresh();
    } catch (e) {
      notify("操作失败: " + e);
      await pull();
    } finally {
      setBusy(false);
    }
  };

  const installCA = () => act(async () => {
    const s = await Api.WorkBuddyCaptureInstallCA();
    if (s && !s.caInstalled) throw new Error(s.lastError || "证书安装未生效");
  }, "抓号根证书已安装到当前用户信任库（WorkBuddy / Qoder / Trae 共用）");

  const uninstallCA = async () => {
    if (!window.confirm("卸载抓号根证书后，WorkBuddy / Qoder / Trae 的 HTTPS 抓包会失效，需要重新安装才能继续。确定卸载？")) return;
    await act(async () => {
      const s = await Api.WorkBuddyCaptureUninstallCA();
      if (s && s.caInstalled) throw new Error(s.lastError || "卸载未生效（可能装在本机存储，需要管理员权限）");
    }, "抓号根证书已卸载");
  };

  const reinstallCA = () => act(async () => {
    const u = await Api.WorkBuddyCaptureUninstallCA();
    const s = await Api.WorkBuddyCaptureInstallCA();
    if (s && !s.caInstalled) throw new Error((u && u.lastError) || s.lastError || "重装未生效");
  }, "根证书已重新安装（旧证书已清理）");

  const start = () => act(async () => {
    const s = await Api.WorkBuddyCaptureStart();
    if (s && s.lastError) throw new Error(s.lastError);
  }, "已开启抓号（只代理本页启动的客户端，不改系统代理）");

  const stop = () => act(async () => {
    await Api.WorkBuddyCaptureStop();
  }, "已停止抓号");

  const launchDesktop = () => act(async () => {
    const p = await Api.WorkBuddyCaptureLaunchDesktop();
    notify("已启动 WorkBuddy 桌面端（流量走抓号代理）" + (p ? "：" + p : ""));
  });

  const launchQoderClient = (region) => act(async () => {
    const p = await Api.QoderCaptureLaunchDesktop(region);
    notify(`已启动 ${region === "intl" ? "Qoder 国际版" : "Qoder CN"}（流量走抓号代理）` + (p ? "：" + p : ""));
  });

  const restartQoderClient = async (region) => {
    const label = region === "intl" ? "Qoder 国际版" : "Qoder CN";
    if (!window.confirm(`会强制结束当前 ${label} 进程（未保存的编辑可能丢失），然后以抓号代理重新启动。继续？`)) return;
    await act(async () => {
      const p = await Api.QoderCaptureRestartDesktop(region);
      notify(`${label} 已重启（流量走抓号代理）` + (p ? "：" + p : ""));
    });
  };

  const launchTraeClient = () => act(async () => {
    const p = await Api.TraeCaptureLaunchDesktop();
    notify("已启动 Trae CN（流量走抓号代理）" + (p ? "：" + p : ""));
  });

  const restartTraeClient = async () => {
    if (!window.confirm("会强制结束当前 Trae CN 进程（未保存的编辑可能丢失），然后以抓号代理重新启动。继续？")) return;
    await act(async () => {
      const p = await Api.TraeCaptureRestartDesktop();
      notify("Trae CN 已重启（流量走抓号代理）" + (p ? "：" + p : ""));
    });
  };

  const accounts = Array.isArray(st.accounts) ? st.accounts : [];
  const captured = accounts.filter((a) => {
    const src = a.source || "";
    return src.startsWith("capture:") || src.startsWith("trae-capture:") || src.startsWith("trae-local");
  });
  const caOK = !!(cs && cs.caInstalled);
  const running = !!(cs && cs.running);
  const wbCaught = cs ? cs.capturedWorkBuddy || 0 : 0;
  const qCaught = cs ? cs.capturedQoder || 0 : 0;
  const tCaught = cs ? cs.capturedTrae || 0 : 0;
  const clients = [
    { key: "wb", label: "WorkBuddy", running: !!(dsk && dsk.running), found: !!(dsk && dsk.path), launch: launchDesktop, restart: null },
    { key: "qintl", label: "Qoder 国际", running: !!(qdIntl && qdIntl.running), found: !!(qdIntl && qdIntl.path), launch: () => launchQoderClient("intl"), restart: () => restartQoderClient("intl") },
    { key: "qcn", label: "Qoder CN", running: !!(qdCn && qdCn.running), found: !!(qdCn && qdCn.path), launch: () => launchQoderClient("cn"), restart: () => restartQoderClient("cn") },
    { key: "trae", label: "Trae CN", running: !!(trSk && trSk.running), found: !!(trSk && trSk.path), launch: launchTraeClient, restart: restartTraeClient },
  ];

  return (
    <div className="dash">
      <div className="page-head">
        <h2>新机取号（自动抓包）</h2>
        <span className="page-sub">只代理本页启动的 WorkBuddy / Qoder / Trae 客户端（不改系统代理）</span>
        <span className="spacer" />
        {cs && (
          <span className={"tag " + (running ? "blue" : "")}>
            {running ? `抓号中 · 127.0.0.1:${cs.port} · WB ${wbCaught} / Qoder ${qCaught} / Trae ${tCaught}` : "未抓号"}
          </span>
        )}
        <button disabled={busy} onClick={() => go("accounts")}>去号池配置代理</button>
      </div>

      <div className="card">
        <h3>三步完成（WorkBuddy / Qoder / Trae 共用同一个本地代理）</h3>
        <div className="split" style={{ marginTop: 10 }}>
          <div>
            <div className="field-note" style={{ lineHeight: 2 }}>
              <div>
                <b>① 安装证书（一次性）</b>
                <span className={"tag " + (caOK ? "blue" : "yellow")} style={{ marginLeft: 8 }}>
                  {caOK ? "已安装" : "未安装"}
                </span>
                <div>把本程序的抓号根证书装进当前用户信任库；三平台共用，可在系统「管理用户证书」卸载。</div>
                <div style={{ fontSize: 12 }}>
                  证书按<b>当前程序的指纹</b>校验：之前装过旧版同名证书也会显示「未安装」，点「证书管理 → 重新安装证书」会先清掉旧证书再装当前这张。
                </div>
                {cs && cs.caPath ? (
                  <div className="field-note">证书文件：<span className="mono" style={{ fontSize: 11 }}>{cs.caPath}</span></div>
                ) : null}
              </div>
              <div>
                <b>② 开始抓号</b>
                <span className={"tag " + (running ? "blue" : "yellow")} style={{ marginLeft: 8 }}>
                  {running ? "监听中" : "未抓号"}
                </span>
                <div>只监听 <span className="mono">127.0.0.1:{cs ? cs.port : 39876}</span>，
                  <b>不修改系统代理</b>；只有用右侧卡片启动的 WorkBuddy / Qoder / Trae 会走这个代理，其他程序不受影响。</div>
              </div>
              <div>
                <b>③ 启动客户端，登录或发一次请求</b>
                <span className="tag blue" style={{ marginLeft: 8 }}>已抓 {cs ? cs.captured : 0} 个</span>
                <div>
                  · <b>WorkBuddy</b>：登录或随便发一次对话，抓 Authorization / X-User-Id / 设备令牌。<br />
                  · <b>Qoder 国际 / Qoder CN</b>：分别用右侧对应卡片启动，登录后在 IDE 里发一次对话或刷新额度，抓
                  <span className="mono"> Authorization(jt-)</span> 与 <span className="mono">Cosy-*</span> 机器头，入池时自动拉 userinfo 补全邮箱/UID。<br />
                  · <b>Trae CN</b>：用右侧卡片启动后登录或发一次请求，抓 <span className="mono">Authorization: Cloud-IDE-JWT</span> /
                  <span className="mono">X-Cloudide-Token</span> 与 <span className="mono">x-uid / x-machine-id</span>，入池时自动补全用户信息。
                </div>
                {dsk && dsk.running ? (
                  <div style={{ color: "#fbbf24", fontSize: 12, marginTop: 4 }}>
                    WorkBuddy 正在运行：请先完全退出，再点右侧 WorkBuddy 卡片启动。
                  </div>
                ) : null}
                {dsk && dsk.path ? (
                  <div className="field-note" style={{ marginTop: 4 }}>WorkBuddy 路径：<span className="mono" style={{ fontSize: 11 }}>{dsk.path}</span></div>
                ) : null}
                {trSk && trSk.running ? (
                  <div style={{ color: "#fbbf24", fontSize: 12, marginTop: 4 }}>
                    Trae CN 正在运行（含后台进程）：可点右侧对应客户端卡片重启，或手动完全退出后再启动。
                  </div>
                ) : null}
                {trSk ? (
                  trSk.path ? (
                    <div className="field-note">Trae CN 路径：<span className="mono" style={{ fontSize: 11 }}>{trSk.path}</span></div>
                  ) : (
                    <div className="field-note">未检测到 Trae CN 客户端。</div>
                  )
                ) : null}
                {[["intl", qdIntl, "Qoder 国际版"], ["cn", qdCn, "Qoder CN"]].map(([reg, info, label]) => (
                  <div key={reg} style={{ marginTop: 4 }}>
                    {info && info.running ? (
                      <div style={{ color: "#fbbf24", fontSize: 12 }}>
                        {label} 正在运行（含托盘后台进程）：可点右侧对应客户端卡片重启，或手动完全退出后再启动。
                      </div>
                    ) : null}
                    {info ? (
                      info.path ? (
                        <div className="field-note">{label} 路径：<span className="mono" style={{ fontSize: 11 }}>{info.path}</span></div>
                      ) : (
                        <div className="field-note">未检测到 {label} 客户端。</div>
                      )
                    ) : null}
                  </div>
                ))}
              </div>
            </div>
          </div>
          <div>
            <div className="toolbar" style={{ marginBottom: 10 }}>
              {caOK ? (
                <ActionMenu
                  label="证书管理"
                  disabled={busy || running}
                  title={running ? "请先停止抓号，再管理证书" : "卸载或重新安装抓号根证书"}
                  items={[
                    { label: "重新安装证书", onClick: reinstallCA },
                    { label: "卸载证书", danger: true, onClick: uninstallCA },
                  ]}
                />
              ) : (
                <button className="primary" disabled={busy} onClick={installCA}>安装根证书</button>
              )}
              <button
                className={running ? "danger" : "primary"}
                disabled={busy || (!running && !caOK)}
                onClick={running ? stop : start}
              >
                {running ? "停止抓号" : "开始抓号"}
              </button>
            </div>
            <div className="field-note" style={{ marginBottom: 12 }}>
              {running
                ? `监听 127.0.0.1:${cs.port}，只代理本页启动的客户端`
                : caOK ? "证书已就绪，点「开始抓号」启用本地代理" : "先安装根证书，再开始抓号"}
            </div>
            <div className="launch-grid">
              {clients.map((c) => {
                const canRestart = c.running && !!c.restart;
                return (
                  <button
                    key={c.key}
                    type="button"
                    className={"launch-card" + (c.running ? " running" : "")}
                    disabled={busy || !running || !c.found || (c.running && !canRestart)}
                    onClick={() => { if (!c.running) c.launch(); else if (c.restart) c.restart(); }}
                  >
                    <span className="launch-title">{c.label}</span>
                    <span className="launch-sub">
                      {!c.found
                        ? "未检测到客户端"
                        : !running
                          ? (c.running ? "运行中 · 开始抓号后可重启" : "开始抓号后可启动")
                          : c.running
                            ? (canRestart ? "运行中 · 点击重启" : "运行中 · 请先完全退出")
                            : "未运行 · 点击启动"}
                    </span>
                  </button>
                );
              })}
            </div>
            {cs && cs.lastError ? (
              <div style={{ color: "#f87171", fontSize: 12, marginTop: 10 }}>最近错误：{cs.lastError}</div>
            ) : null}
            {cs && cs.lastUser ? (
              <div className="field-note" style={{ marginTop: 10 }}>最近抓到的 WorkBuddy：<span className="mono">{cs.lastUser}</span></div>
            ) : null}
            {cs && cs.lastQoder ? (
              <div className="field-note" style={{ marginTop: 4 }}>最近抓到的 Qoder：<span className="mono">{cs.lastQoder}</span></div>
            ) : null}
            {cs && cs.lastTrae ? (
              <div className="field-note" style={{ marginTop: 4 }}>最近抓到的 Trae：<span className="mono">{cs.lastTrae}</span></div>
            ) : null}
          </div>
        </div>
      </div>

      <div className="card">
        <h3>本机抓到的账号（{captured.length}）</h3>
        {captured.length === 0 ? (
          <div className="empty" style={{ padding: 22 }}>
            还没有抓到账号。开始抓号后，用本页按钮启动 WorkBuddy / Qoder / Trae，登录或发一次请求即可自动入池；Trae 也可直接在「导入账号」读本机 storage.json。
          </div>
        ) : (
          <div className="table-wrap">
            <table className="grid">
              <thead>
                <tr>
                  <th>平台</th>
                  <th>账号</th>
                  <th>来源</th>
                  <th>凭据</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {captured.map((a) => (
                  <tr key={a.id}>
                    <td>
                      <span className={"tag " + (a.platform === "qoder" ? "green" : a.platform === "trae" ? "yellow" : "blue")}>
                        {a.platform === "qoder" ? (a.region === "intl" ? "Qoder 国际" : "Qoder CN") : a.platform === "trae" ? "Trae CN" : "WorkBuddy"}
                      </span>
                    </td>
                    <td title={a.nickname || a.userId}>{a.nickname || shortId(a.userId)}</td>
                    <td className="mono" style={{ fontSize: 12 }}>{a.source}</td>
                    <td>
                      {a.platform === "qoder"
                        ? (a.invalid ? <span className="tag yellow">待补全</span> : <span className="tag blue">已入库</span>)
                        : a.platform === "trae"
                        ? (a.hasRefreshToken ? <span className="tag blue">可自动续期</span> : <span className="tag yellow">仅 Token（会过期）</span>)
                        : (a.hasDeviceToken ? <span className="tag blue">有设备令牌</span> : <span className="tag yellow">无设备令牌</span>)}
                    </td>
                    <td>
                      <button disabled={busy} onClick={() => go("accounts")}>配置代理 / 导出</button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <div className="field-note" style={{ marginTop: 12 }}>
          下一步：到「号池列表」给该账号点「配置」粘贴四行代理（IP / 端口 / 账号 / 密码）→ 点「导出」复制导入码 →
          回到常用机器「导入账号 → 粘贴导入」。代理会随导入码一起带过去，两台机器都保持隔离出口。
        </div>
      </div>

      <div className="card">
        <h3>注意事项</h3>
        <div className="field-note" style={{ lineHeight: 2 }}>
          <div>· <b>不修改系统代理</b>：只在 127.0.0.1 上监听，由本页启动的客户端通过启动参数走这个代理，其他程序完全不受影响。</div>
          <div>· 只解密 WorkBuddy / CodeBuddy、<span className="mono">*.qoder.sh / *.qoder.com / *.qoder.com.cn / *.qoder.cn</span> 与 <span className="mono">*.trae.cn / *.trae.com.cn / *.mchost.guru</span> 相关域名，其他站点仅做 TCP 隧道，不解密不记录。</div>
          <div>· Qoder CN 版的登录与接口走 <span className="mono">qoder.cn / openapi.qoder.com.cn / api5.qoder.com.cn</span>，抓到的账号会标记为 Qoder CN。</div>
          <div>· Qoder 国际版与 Qoder CN 的登录站、OpenAPI、推理主机不同，授权/启动/本机导入都已分开；模型目录共用（同名模型合并为一行）。</div>
          <div>· Qoder / Trae 都是 Electron 单实例：已在运行时新进程会忽略 <span className="mono">--proxy-server</span>，请先从托盘完全退出再点启动，或直接点右侧对应客户端卡片重启。</div>
          <div>· Trae CN 的 Token 约 14 天有效；通过「本机导入」带入的 refreshToken 会自动续期，只有抓号无 refreshToken 时需要重新抓一次。</div>
          <div>· 证书换过数据目录/版本后指纹会变；卸载/重新安装请先停止抓号，再在「证书管理」里操作。</div>
          <div>· 停止抓号只是关闭本地端口；之后可以正常退出客户端，再按平常方式启动即可。</div>
          <div>· 抓到的凭据只存在本机号池（%APPDATA%\workbuddy-pool），请勿通过聊天工具发送导入码。</div>
        </div>
      </div>
    </div>
  );
}

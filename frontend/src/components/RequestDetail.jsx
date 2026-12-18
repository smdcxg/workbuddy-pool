import { useEffect, useMemo, useState } from "react";
import Modal from "./Modal.jsx";
import { Api } from "../lib/wails.js";
import { copyText, fmtTokens } from "../lib/format.js";

const PLAT_LABEL = { workbuddy: "WorkBuddy", qoder: "Qoder", trae: "Trae CN" };
const ROLE_LABEL = {
  system: "系统",
  developer: "系统",
  user: "用户",
  assistant: "助手",
  tool: "工具",
  function: "工具",
  omitted: "省略",
};
const ROLE_CLASS = {
  system: "sys",
  developer: "sys",
  user: "user",
  assistant: "asst",
  tool: "tool",
  function: "tool",
  omitted: "sys",
};

function tryParse(s) {
  if (typeof s !== "string" || !s) return null;
  try {
    return JSON.parse(s);
  } catch (e) {
    return null;
  }
}

function fmtBytes(n) {
  const v = Number(n) || 0;
  if (v >= 1048576) return (v / 1048576).toFixed(1).replace(/\.0$/, "") + " MB";
  if (v >= 1024) return (v / 1024).toFixed(1).replace(/\.0$/, "") + " KB";
  return v + " B";
}

function prettyJson(v) {
  try {
    return JSON.stringify(v, null, 2);
  } catch (e) {
    return String(v);
  }
}

function prettyArgs(s) {
  if (typeof s !== "string") return prettyJson(s ?? "");
  const j = tryParse(s);
  return j === null ? s : prettyJson(j);
}

// 消息 content：字符串 / 多模态分片数组 / 其它结构
function contentText(content) {
  if (content == null) return "";
  if (typeof content === "string") return content;
  if (Array.isArray(content)) {
    return content
      .map((p) => {
        if (typeof p === "string") return p;
        if (p && typeof p === "object") {
          if (typeof p.text === "string") return p.text;
          if (p.type === "image_url" || p.image_url) return "[图片]";
          if (p.type === "input_audio") return "[音频]";
          return prettyJson(p);
        }
        return String(p);
      })
      .join("\n");
  }
  return prettyJson(content);
}

function usageText(u) {
  if (!u || typeof u !== "object") return "";
  const pick = (...keys) => {
    for (const k of keys) {
      if (typeof u[k] === "number") return u[k];
    }
    return null;
  };
  const p = pick("prompt_tokens", "input_tokens");
  const c = pick("completion_tokens", "output_tokens");
  const t = pick("total_tokens");
  if (p === null && c === null && t === null) return "";
  const parts = [];
  if (p !== null) parts.push("入 " + p);
  if (c !== null) parts.push("出 " + c);
  if (t !== null) parts.push("共 " + t);
  return parts.join(" · ");
}

function statusBadge(r) {
  if (r.error) return <span className="tag tag-danger">失败{r.status ? ` · ${r.status}` : ""}</span>;
  if (r.status >= 200 && r.status < 300) return <span className="tag tag-success">{r.status}</span>;
  if (r.status >= 400 && r.status < 500) return <span className="tag tag-warning">{r.status}</span>;
  return <span className="tag tag-danger">{r.status || "—"}</span>;
}

function platTag(platform) {
  return (
    <span className={"plat-tag plat-" + platform}>
      <span className="plat-dot" />
      {PLAT_LABEL[platform] || platform || "未知"}
    </span>
  );
}

function CopyBtn({ text, label = "复制" }) {
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      className="btn btn-ghost btn-sm"
      disabled={!text}
      onClick={async () => {
        if (!text) return;
        const ok = await copyText(text);
        if (ok) {
          setDone(true);
          setTimeout(() => setDone(false), 1500);
        }
      }}
    >
      {done ? "已复制" : label}
    </button>
  );
}

function ToolCallList({ calls }) {
  return (
    <>
      {(calls || []).map((c, i) => {
        const fn = c?.function || {};
        const name = c?.name || fn.name || "tool";
        const args = c?.arguments !== undefined ? c.arguments : fn.arguments;
        const id = c?.id || "";
        return (
          <div className="rd-msg" key={i}>
            <div className="rd-msg-head">
              <span className="rd-role tool">工具调用</span>
              <span className="mono">{name}</span>
              {id ? <span className="mute mono truncate">{id}</span> : null}
            </div>
            <pre className="rd-code">{prettyArgs(args)}</pre>
          </div>
        );
      })}
    </>
  );
}

function RequestBody({ data }) {
  const parsed = useMemo(() => tryParse(data.reqText), [data.reqText]);
  if (!data.reqText) return <div className="mute rd-empty">没有记录到请求内容</div>;
  const obj = parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : null;
  if (!obj) return <pre className="rd-code">{data.reqText}</pre>;
  const messages = Array.isArray(obj.messages) ? obj.messages : null;
  const rest = {};
  Object.keys(obj).forEach((k) => {
    if (k !== "messages") rest[k] = obj[k];
  });
  return (
    <>
      {Object.keys(rest).length ? <pre className="rd-code rd-params">{prettyJson(rest)}</pre> : null}
      {messages ? (
        <div className="rd-msgs">
          {messages.map((m, i) => {
            const role = (m && m.role) || "unknown";
            const text = contentText(m?.content);
            const toolCalls = Array.isArray(m?.tool_calls) ? m.tool_calls : null;
            const fc = m?.function_call || null;
            const extra = {};
            if (m && typeof m === "object") {
              Object.keys(m).forEach((k) => {
                if (!["role", "content", "tool_calls", "function_call"].includes(k)) extra[k] = m[k];
              });
            }
            return (
              <div className="rd-msg" key={i}>
                <div className="rd-msg-head">
                  <span className={"rd-role " + (ROLE_CLASS[role] || "sys")}>{ROLE_LABEL[role] || role}</span>
                  <span className="rd-idx">#{i + 1}</span>
                  {m?.name ? <span className="mono truncate">{m.name}</span> : null}
                  {typeof m?.content === "string" ? (
                    <span className="mute rd-len">{m.content.length.toLocaleString()} 字</span>
                  ) : null}
                </div>
                {text ? <pre className="rd-code">{text}</pre> : null}
                {toolCalls ? <ToolCallList calls={toolCalls} /> : null}
                {fc ? <pre className="rd-code">{prettyJson(fc)}</pre> : null}
                {Object.keys(extra).length ? (
                  <pre className="rd-code rd-params">{prettyJson(extra)}</pre>
                ) : null}
              </div>
            );
          })}
        </div>
      ) : null}
    </>
  );
}

function ResponseBody({ data }) {
  const text = data.respText;
  const parsed = useMemo(() => tryParse(text), [text]);
  if (!text) {
    return <div className="mute rd-empty">没有捕获到返回内容（请求可能在到达上游前就失败了）</div>;
  }
  if (data.respKind === "error") {
    const msg = data.error || parsed?.error?.message || "";
    return (
      <>
        {msg ? <div className="notice notice-error rd-notice">{msg}</div> : null}
        <pre className="rd-code">{parsed ? prettyJson(parsed) : text}</pre>
      </>
    );
  }
  if (data.respKind === "stream") {
    const r = parsed;
    if (!r) return <pre className="rd-code">{text}</pre>;
    const tc = Array.isArray(r.tool_calls) ? r.tool_calls : [];
    const hasBody = r.content || r.reasoning_content || tc.length || r.error;
    return (
      <>
        {r.error ? <div className="notice notice-error rd-notice">上游错误帧：{r.error}</div> : null}
        <div className="rd-chips">
          {r.model ? <span className="rd-chip">模型 {r.model}</span> : null}
          {r.finish_reason ? <span className="rd-chip">finish_reason {r.finish_reason}</span> : null}
          {r.chunks ? <span className="rd-chip">{r.chunks} 帧</span> : null}
          {usageText(r.usage) ? <span className="rd-chip">usage {usageText(r.usage)}</span> : null}
        </div>
        {r.reasoning_content ? (
          <div className="rd-part">
            <div className="rd-part-title">思考过程</div>
            <pre className="rd-code rd-reason">{r.reasoning_content}</pre>
          </div>
        ) : null}
        {r.content ? (
          <div className="rd-part">
            <div className="rd-part-title">回复内容</div>
            <pre className="rd-code">{r.content}</pre>
          </div>
        ) : null}
        {tc.length ? (
          <div className="rd-part">
            <div className="rd-part-title">工具调用</div>
            <ToolCallList calls={tc} />
          </div>
        ) : null}
        {!hasBody ? <div className="mute rd-empty">流里没有文本内容</div> : null}
      </>
    );
  }
  // 非流式 JSON（或未知形态）：有 choices[0].message 就按消息结构展示，原始 JSON 折叠可查
  const j = parsed;
  const msg = j?.choices?.[0]?.message;
  if (!j || (!msg && !j.usage)) {
    return <pre className="rd-code">{text}</pre>;
  }
  const tc = Array.isArray(msg?.tool_calls) ? msg.tool_calls : [];
  const content = contentText(msg?.content);
  const reasoning = msg?.reasoning_content || msg?.reasoning || "";
  return (
    <>
      <div className="rd-chips">
        {j.model ? <span className="rd-chip">模型 {j.model}</span> : null}
        {j.choices?.[0]?.finish_reason ? (
          <span className="rd-chip">finish_reason {j.choices[0].finish_reason}</span>
        ) : null}
        {usageText(j.usage) ? <span className="rd-chip">usage {usageText(j.usage)}</span> : null}
      </div>
      {reasoning ? (
        <div className="rd-part">
          <div className="rd-part-title">思考过程</div>
          <pre className="rd-code rd-reason">{reasoning}</pre>
        </div>
      ) : null}
      {content ? (
        <div className="rd-part">
          <div className="rd-part-title">回复内容</div>
          <pre className="rd-code">{content}</pre>
        </div>
      ) : null}
      {tc.length ? (
        <div className="rd-part">
          <div className="rd-part-title">工具调用</div>
          <ToolCallList calls={tc} />
        </div>
      ) : null}
      <details className="rd-raw">
        <summary>原始 JSON</summary>
        <pre className="rd-code">{prettyJson(j)}</pre>
      </details>
    </>
  );
}

// 请求详情弹窗：点「最新请求」或「请求记录」里的一行打开。
export default function RequestDetailModal({ id, onClose }) {
  const [data, setData] = useState(null);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState("");
  const open = !!id;

  useEffect(() => {
    if (!id) {
      setData(null);
      setErr("");
      return;
    }
    let alive = true;
    setLoading(true);
    setErr("");
    setData(null);
    Api.WorkBuddyRequestDetail(id)
      .then((d) => {
        if (alive) setData(d || null);
      })
      .catch((e) => {
        if (alive) setErr("读取详情失败：" + (e?.message || e));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [id]);

  return (
    <Modal
      open={open}
      title="请求详情"
      size="wide"
      onClose={onClose}
      footer={
        <>
          <CopyBtn text={data?.reqText || ""} label="复制请求" />
          <CopyBtn text={data?.respText || ""} label="复制返回" />
        </>
      }
    >
      {loading ? (
        <div className="mute rd-empty">加载中…</div>
      ) : err ? (
        <div className="notice notice-error">{err}</div>
      ) : !data ? (
        <div className="mute rd-empty">没有找到这条请求记录（可能已被新的请求挤出保留范围）</div>
      ) : (
        <>
          <div className="rd-meta">
            <div>
              <span className="mute">时间</span>
              <b className="mono">{data.at}</b>
            </div>
            <div>
              <span className="mute">状态</span>
              <b>{statusBadge(data)}</b>
            </div>
            <div>
              <span className="mute">模型</span>
              <b className="mono truncate" title={data.native ? `${data.model} → ${data.native}` : data.model}>
                {data.model}
                {data.native && data.native !== data.model ? ` → ${data.native}` : ""}
              </b>
            </div>
            <div>
              <span className="mute">平台 / 账号</span>
              <b className="rd-plat">
                {data.platform ? platTag(data.platform) : "—"}
                <span className="mono mute truncate">{data.account || "—"}</span>
              </b>
            </div>
            <div>
              <span className="mute">耗时</span>
              <b>{data.durationMs ? `${data.durationMs} ms` : "—"}</b>
            </div>
            <div>
              <span className="mute">模式</span>
              <b>{data.stream ? "流式" : "非流式"}</b>
            </div>
            <div>
              <span className="mute">tokens</span>
              <b>
                {data.totalTokens
                  ? `入 ${fmtTokens(data.promptTokens)} · 出 ${fmtTokens(data.completionTokens)} · 共 ${fmtTokens(data.totalTokens)}${
                      data.estimated ? " ≈" : ""
                    }`
                  : "—"}
              </b>
            </div>
            <div>
              <span className="mute">请求 / 响应体积</span>
              <b>
                {data.reqSize ? fmtBytes(data.reqSize) : "—"} / {data.respSize ? fmtBytes(data.respSize) : "—"}
              </b>
            </div>
          </div>

          {data.error ? <div className="notice notice-error rd-notice">{data.error}</div> : null}

          <div className="rd-sec">
            <div className="rd-sec-head">
              <div className="rd-sec-title">
                请求内容
                {data.reqTrunc ? <span className="rd-trunc">原始 {fmtBytes(data.reqSize)} · 超长已截断</span> : null}
              </div>
            </div>
            <RequestBody data={data} />
          </div>

          <div className="rd-sec">
            <div className="rd-sec-head">
              <div className="rd-sec-title">
                返回内容
                {data.respTrunc ? <span className="rd-trunc">原始 {fmtBytes(data.respSize)} · 超长已截断</span> : null}
              </div>
            </div>
            <ResponseBody data={data} />
          </div>
        </>
      )}
    </Modal>
  );
}

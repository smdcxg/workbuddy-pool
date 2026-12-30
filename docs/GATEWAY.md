# 网关接入指南

> **用途限制**：本网关仅供个人学习、技术研究与本地实验使用，不得用于商业运营、账号交易、批量注册、代充代练或任何违反第三方服务条款的用途。请只接入本人拥有或明确获授权的账号。

WorkBuddyPool 在本机 `8800` 端口提供 OpenAI 兼容接口，把 WorkBuddy、Qoder、Trae CN 三个账号池合并成一个入口。

## 1. 启动与地址

在「总览」或「网关 → 接入」点「启动网关」。默认只监听：

```text
http://127.0.0.1:8800/v1
```

本机请求不需要 API Key，任意值都可以。

启动时程序会按需拉起各平台内部网关：

- WorkBuddy 号池为空：跳过 WorkBuddy；
- Qoder 号池为空：跳过 Qoder；
- Trae 号池为空或未初始化：跳过 Trae。

某个平台不可用不影响其他平台；请求到不可用平台时返回 `503`。

## 2. 支持的接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/v1/models` | 返回合并后的模型列表 |
| POST | `/v1/chat/completions` | 聊天补全，支持流式和非流式 |
| GET | `/healthz` | 健康检查，不需要 Key |

其他路径返回 `404`。网关只做 OpenAI Chat Completions 兼容，不提供 Responses API、Embeddings 或图片生成接口。

每个聊天响应会带两个响应头：

```text
X-WorkBuddy-Platform: workbuddy | qoder | trae
X-WorkBuddy-Model:    实际发给平台的原生模型 ID
```

排查路由问题时可以看这两个头。

## 3. 客户端配置

通用参数：

```text
Provider:  OpenAI Compatible / 自定义
Base URL:  http://127.0.0.1:8800/v1
API Key:   任意（本机回环）
Model:     从 GET /v1/models 或界面「网关 → 模型」里选
```

### Cherry Studio / Chatbox / NextChat 等

1. 供应商选「OpenAI」或「自定义 OpenAI 兼容」。
2. API 地址填 `http://127.0.0.1:8800/v1`（有些客户端要求不带 `/v1`，以客户端提示为准）。
3. API Key 随便填，例如 `local`。
4. 点「获取模型」或手动填模型 ID。

### OpenAI 官方 SDK

```python
from openai import OpenAI

client = OpenAI(base_url="http://127.0.0.1:8800/v1", api_key="local")

resp = client.chat.completions.create(
    model="glm-5.4",
    messages=[{"role": "user", "content": "你好"}],
)
print(resp.choices[0].message.content)
```

```javascript
import OpenAI from "openai";

const client = new OpenAI({ baseURL: "http://127.0.0.1:8800/v1", apiKey: "local" });

const resp = await client.chat.completions.create({
  model: "glm-5.4",
  messages: [{ role: "user", content: "你好" }],
});
console.log(resp.choices[0].message.content);
```

### curl

```bash
curl http://127.0.0.1:8800/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"glm-5.4","stream":true,"messages":[{"role":"user","content":"你好"}]}'
```

### 流式

请求体带 `"stream": true` 即返回 SSE。程序按 OpenAI 的 `data: {...}` 格式逐块转发；客户端断开时会同时取消上游请求。

### 工具调用

请求体按 OpenAI 格式传 `tools` / `tool_choice`，助手历史消息里的 `tool_calls` 也按 OpenAI 格式传。网关会转换到各平台协议，再把结果还原成 OpenAI 的 `tool_calls`：

```json
{
  "model": "glm-5.4",
  "messages": [
    {"role": "user", "content": "北京现在天气怎么样？"}
  ],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "查询城市天气",
        "parameters": {
          "type": "object",
          "properties": {"city": {"type": "string"}},
          "required": ["city"]
        }
      }
    }
  ]
}
```

是否真正支持工具调用取决于所选平台和模型；WorkBuddy 原生模型列表里的 `工具` 列可作为参考。Trae 的工具调用需要模型目录/function 映射可用，程序启动时会刷新。

## 4. 模型解析与路由

请求里的 `model` 按以下顺序解析：

1. 自定义模型映射的 ID 或显示名；
2. 合并后模型的显示名（忽略大小写和空格/符号差异）；
3. 平台原生模型 ID 或显示名。

找到候选平台后：

- 有置顶账号：优先走置顶账号所属平台；
- 置顶平台没有该模型：选唯一可用平台；
- 多个平台都有：优先选当前有启用账号的平台；
- 都没有：返回 `400 模型 ... 没有配置任何平台映射`。

`/v1/models` 返回示例：

```json
{
  "object": "list",
  "data": [
    {
      "id": "GLM-5.4",
      "object": "model",
      "owned_by": "workbuddy-pool",
      "name": "GLM-5.4",
      "platforms": ["workbuddy", "qoder"]
    }
  ]
}
```

`id` 就是客户端填的 `model`；`platforms` 表示哪些平台能直出该模型。

## 5. 模型映射

用于把三个平台不同名的模型统一成一个客户端模型名。

「网关 → 映射 → 新增映射」：

| 列 | 含义 |
| --- | --- |
| 自定义模型 ID | 客户端请求时填的名字，例如 `deepseek-v4` |
| 显示名 | 可选，给人看的名字 |
| 平台策略 | `跟随置顶`（默认）/ 固定 WorkBuddy / 固定 Qoder / 固定 Trae CN |
| WorkBuddy 模型 | 下拉选择该平台原生模型，可留空 |
| Qoder 模型 | 下拉选择该平台原生模型，可留空 |
| Trae CN 模型 | 下拉选择该平台原生模型，可留空 |

保存后：

- 平台策略为「跟随置顶」：请求 `deepseek-v4`，置顶 WorkBuddy 账号 → 使用 WorkBuddy 列；置顶 Qoder → 使用 Qoder 列；置顶 Trae → 使用 Trae 列；置顶平台对应列为空或没有置顶：自动选已配置且当前有账号的平台；
- 平台策略为固定平台：**始终**走该平台，与置顶账号无关，可在同一个客户端里把不同模型分给不同平台；固定平台但该列没配原生模型会直接报 `400`，不会静默换平台；
- 三列都没配：该映射不可用。

映射保存在本机状态库 `pool.db` 里（设置项 `hub`）。

## 6. 局域网访问

默认只监听 `127.0.0.1:8800`。需要在手机、平板或另一台电脑上使用时：

1. 「网关 → 接入 → 局域网访问」打开开关。
2. 程序改为监听 `0.0.0.0:8800`，并自动生成访问 Key（`wbk_` 开头）。
3. 把页面显示的局域网 Base URL 和访问 Key 填到客户端。

鉴权规则：

- 本机回环请求（`127.0.0.1` / `::1`）默认免 Key；开启「本机请求 Key 校验」后也必须带 Key；
- 非回环请求必须带 Key，支持两种头：
  - `Authorization: Bearer <key>`
  - `X-API-Key: <key>`（HTTP 头名不区分大小写，`X-Api-Key` 等价）
- `/healthz` 永远公开；
- 未开启局域网时，非回环请求返回 `403`；
- Key 错误或缺失返回 `401`。

> 「本机请求也校验 Key」在「网关 → 接入 → 局域网访问」卡片里开启，和局域网共用同一个 Key；
> 开启后本机所有调用（含 Cherry Studio 等客户端）都要填这个 Key，适合防止本机其他程序盗用额度。

示例：

```bash
curl http://192.168.1.20:8800/v1/chat/completions \
  -H "Authorization: Bearer wbk_xxxxxxxx" \
  -H "Content-Type: application/json" \
  -d '{"model":"glm-5.4","stream":true,"messages":[{"role":"user","content":"你好"}]}'
```

注意事项：

- 局域网模式是 **HTTP 明文**，Key 和对话内容都可能被同一网络内的设备嗅探。
- 只在可信网络临时开启；不用时关闭。
- 其他设备连不上时，在管理员 PowerShell 执行页面提供的防火墙命令，或手动允许 TCP 8800（仅专用网络）。
- 暴露到公网前请放在 VPN、IP 白名单或 HTTPS 反向代理之后，并重新生成访问 Key。
- 重新生成 Key 会让旧 Key 立即失效，已连接的局域网客户端会断开。

## 7. 错误码

| HTTP | 典型原因 |
| --- | --- |
| 400 | 请求体不是合法 JSON；缺少 `model`；模型未知或没有平台映射 |
| 401 | 局域网请求缺少访问 Key 或 Key 错误 |
| 403 | 未开启局域网，但收到非回环请求 |
| 404 | 路径不存在 |
| 405 | 非 POST 请求 `/v1/chat/completions` |
| 429 | 上游限流。Trae 的平台错误码 `4011` 会转换成 429；Qoder 上游 429 也映射为 429 |
| 502 | 平台内部网关不可达 |
| 503 | 对应平台号池为空或平台网关未启动 |

错误响应格式：

```json
{
  "error": {
    "message": "未知模型: xxx",
    "type": "gateway_error"
  }
}
```

平台返回的错误会尽量保留原始状态码和响应体，便于客户端显示具体原因。

## 8. 运行统计

`/healthz` 返回本次程序运行期间的累计计数（停止再启动网关不会清零，退出程序后才归零）：

```json
{"ok":true,"requests":12,"errors":1,"time":"2026-01-01T12:00:00Z"}
```

请求明细（模型、实际平台、账号、状态码、耗时、输入/输出 tokens、失败原因）保存在本机状态库，保留最近 200 条，退出程序后仍在：「总览」页看最近 12 条，「用量」页看全部并可筛选失败请求。

## 9. 无界面网关（仅 WorkBuddy）

仓库还提供 `cmd/wb-gateway`，用于在服务器上只跑 WorkBuddy 号池、不需要桌面的场景。它不包含 Qoder/Trae 的统一网关。

```bash
go build -o wb-gateway ./cmd/wb-gateway
```

把客户端的数据目录复制到服务器（至少包含 `pool.db`；只有旧版 `accounts.json` 时首次启动会自动导入），然后运行：

```bash
./wb-gateway -data /path/to/workbuddy-pool -listen 0.0.0.0:8800 -api-key "<强随机Key>"
```

参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-data` | `%APPDATA%\workbuddy-pool` 或 `WB_DATA_DIR` | 数据目录，必须存在 `pool.db` 或 `accounts.json` |
| `-listen` | `127.0.0.1:8800` 或 `WB_LISTEN` | 监听地址 |
| `-api-key` | `WB_API_KEY` | 非空时鉴权：支持 `Authorization: Bearer <key>` 或 `X-Api-Key`；`/healthz` 除外 |
| `-auto-checkin` | `false` | 强制开启每日自动领取；不传则读状态库里的设置 |

监听 `0.0.0.0` 时必须设置 `-api-key`，否则启动日志会警告。服务端部署建议见 [SERVER.md](SERVER.md)。

## 10. 与 Qoder 原生 IDE 配置的区别

Qoder IDE 自带的「自定义模型」里填的是 Qoder 自己的网关地址，**不是**本程序的 8800 统一网关。把 8800 配进 Qoder IDE 的自定义模型，可能因协议差异不可用。推荐用支持 OpenAI Compatible 的通用客户端接入 8800；Qoder IDE 本身只作为号池账号来源。

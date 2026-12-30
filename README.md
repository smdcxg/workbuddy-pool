# WorkBuddyPool

[![CI](https://github.com/smdcxg/workbuddy-pool/actions/workflows/ci.yml/badge.svg)](https://github.com/smdcxg/workbuddy-pool/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/smdcxg/workbuddy-pool?display_name=tag)](https://github.com/smdcxg/workbuddy-pool/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

统一号池客户端：把 **WorkBuddy / Qoder / Trae CN** 的账号集中到本机，提供一个合并后的 OpenAI 兼容网关。

> **本项目仅供个人学习、技术研究与本地实验使用。** 请勿用于商业运营、账号交易、批量注册或任何违反第三方服务条款的用途。
>
> 本项目与 WorkBuddy、Qoder、Trae 官方无关。协议实现来自客户端行为分析，可能随官方更新失效；请只使用你本人拥有或明确获授权的账号，并自行确认是否符合对应服务条款、当地法律和第三方许可证。使用风险自负，作者不承担任何责任。

## 亮点

### 一个网关，三个平台

把 WorkBuddy、Qoder（CN / 国际）、Trae CN 的账号放进同一个号池，对外只暴露一个 OpenAI 兼容入口：`http://127.0.0.1:8800/v1`。任意支持「OpenAI Compatible」的客户端（Cherry Studio、Chatbox、NextChat、官方 SDK 等）换掉 Base URL 就能用，不用为每个平台装一套客户端。

### 同名模型自动合并，不同名自动映射

- 三个平台都有的同名模型只显示一行，`platforms` 列出所有可用平台；
- 模型名按忽略大小写、空格和符号的规则归一，`GLM-5.4`、`glm 5.4`、`glm-5.4` 视为同一个；
- 需要统一命名时，在「网关 → 映射」建一个自定义模型 ID（如 `deepseek-v4`），分别指定它在每个平台对应的原生模型。之后客户端只认这一个名字，网关按下面规则挑平台。

### 按置顶账号自动选平台

请求进来后先按 `model` 找模型，再按**当前置顶账号所属平台**决定实际调用哪个平台的原生模型：

| 置顶账号 | 同名模型实际调用 |
| --- | --- |
| WorkBuddy 账号 | 走 WorkBuddy |
| Qoder 账号 | 走 Qoder |
| Trae 账号 | 走 Trae |
| 无置顶（自动轮询） | 优先选有启用账号的平台；某平台没有该模型时选唯一可用平台 |

切换平台只需要「设为当前」换一个置顶账号（账号页或总览页都能直接点），客户端配置完全不用改。每个聊天响应带 `X-WorkBuddy-Platform` / `X-WorkBuddy-Model` 头，方便确认实际路由。

自定义映射还可以给单个模型设置**平台策略**：选「固定 WorkBuddy / Qoder / Trae」后，这个模型始终走该平台，与置顶账号无关——同一个客户端里可以让 `deepseek-v4` 走 Qoder、`glm-5.4` 走 WorkBuddy 同时生效。

### 请求日志与用量费用

- 「总览」页显示最近 12 条请求，「用量」页可查看全部请求记录（最近 200 条，保存在本机状态库，退出程序后仍在）：请求模型、实际平台、账号、状态码、耗时、输入/输出 tokens，失败请求带原因；
- 「用量」页按天累计 token（保留 60 天），上游不返回 usage 时按对应模型分词器实测比例估算（DeepSeek/Qwen/GLM/通用）并标 `≈`；在「网关 → 单价」配置每百万 token 单价后，估算今日与近 7 天费用，并给出分平台/模型明细；
- 只统计 8800 统一网关的请求，数据全在本地。

### 每日自动领取积分

- 三平台统一开关（顶部「自动领取」开关或「系统 → 通用」），开关持久化；
- WorkBuddy 启动约 45 秒先跑一轮，之后每 30 分钟检查一次；
- Qoder 活动领取、Trae 每日签到启动约 90 秒先跑一轮，之后同样每 30 分钟一次；
- 领取前先查签到状态，只有「未领且活动有效」才领；服务端对重复领取做幂等处理，已领会标记为「今日已领」而不是报错；
- 每个账号的查询和领取都走它自己的代理出口；Trae 签到后会回查积分确认到账；
- 积分自动刷新：启动时一次，之后每 5 分钟后台刷新，页面每 15 秒同步显示，不用手动点。

### 号池自动轮询与故障隔离

- 每次请求从启用账号里轮询，遇到限流 / 失效能自动切换下一个账号，避免某个账号把请求卡死；
- 命中限流、额度不足、上游异常时按不同时长把该账号短暂冷却（30 秒 ~ 10 分钟），冷却期内跳过；
- 失效凭据标记为「失效」不再参与轮询；WorkBuddy 每 6 小时自动续期检查，Qoder / Trae 启动时批量续期（Trae 有 refreshToken 会按需自动续期）；
- 置顶账号不可用时回退到轮询，不会直接失败。

### 每账号独立出口代理

每个账号可以配置自己的 HTTP / SOCKS5 / 远程 DNS（socks5h）代理，登录、积分、签到、模型请求全部走该账号的代理。支持粘贴四行（IP / 端口 / 账号 / 密码）、`ip:port:user:pass`、`user:pass@ip:port`、完整 URL 等写法，「测试代理」会自动依次尝试各协议。换机后代理不通，改成直连或换成当前机器可用的代理即可。

### 新机取号：只代理你启动的客户端

用于「客户端已登录但拿不到可复制凭据」的场景。程序只在 `127.0.0.1:39876` 起本地代理，**不修改系统代理**，只有从本页卡片启动的客户端会走它；按应用抓取登录态并自动入池。只解密 WorkBuddy / Qoder / Trae 相关域名，其他站点仅做 TCP 隧道，不解密、不记录。

### 局域网共享（带访问 Key）

需要手机、平板或另一台电脑调用时，开启局域网访问后监听 `0.0.0.0:8800` 并自动生成 `wbk_` 开头的访问 Key：本机回环默认免 Key，非回环请求必须带 `Authorization: Bearer <key>` 或 `X-API-Key`。也可以在「网关 → 接入 → 本机请求也校验 Key」开启后让本机请求同样校验 Key，防止本机其他程序盗用号池。局域网是明文 HTTP，只建议在可信网络临时开启，公网使用请放到 VPN / 白名单 / HTTPS 反向代理之后。

### Trae CN SOLO 通道

Trae 的模型目录和 function 映射在启动时刷新，网关会完成 OpenAI ↔ Trae 的工具调用协议转换；支持流式与非流式，助手历史里的 `tool_calls` 也能按 OpenAI 格式回传。

## 其他能力

- 三平台账号池：本机导入、粘贴导入、浏览器授权、手动添加、导出迁移码（可选不含代理）、启停与删除，同 UID 重复导入只更新不新增；
- 凭据有效期（Access 剩余天数）展示，WorkBuddy 缺设备令牌等异常会明确提示；
- 「总览」页一屏看完：四个 KPI、Token 趋势、平台占比、账号积分、请求状态、模型 Top、每日请求，再加签到明细、网关状态与最近请求；「用量」页看趋势、按天明细与全部请求记录；
- 常驻托盘：左键显示窗口，右键菜单可直接启停网关、勾选每日自动领取、退出；关闭窗口可设为最小化到托盘；
- 开机自启；
- 启动时检查新版本并在「系统 → 关于」提示下载；
- 运行日志（内存保留最多 500 条，不上传）。

## 文档

| 文档 | 内容 |
| --- | --- |
| [功能亮点](#亮点) | 三平台合并网关、模型映射与路由、自动领取、故障隔离等 |
| [使用手册](docs/USAGE.md) | 总览、账号、网关、用量、系统五个页面与数据备份 |
| [网关接入指南](docs/GATEWAY.md) | 客户端配置、模型解析、工具调用、模型映射、局域网、错误码 |
| [服务端部署](docs/SERVER.md) | 无界面 WorkBuddy 网关、systemd、Nginx、Docker 与安全清单 |
| [常见问题](docs/FAQ.md) | 构建、导入、代理、取号、积分、网关、数据安全 |
| [参与贡献](docs/CONTRIBUTING.md) | 开发环境、代码风格、测试与提交流程 |
| [安全说明](SECURITY.md) | 敏感数据位置、使用建议与漏洞上报 |

## 下载与安装

从 [Releases](https://github.com/smdcxg/workbuddy-pool/releases) 下载最新版本：

| 平台 | 文件 | 说明 |
| --- | --- | --- |
| Windows | `WorkBuddyPool-v*-windows-amd64.zip` | 解压后运行 `WorkBuddyPool.exe`，需要 WebView2 Runtime |
| Linux | `wb-gateway-v*-linux-amd64.tar.gz` | 无界面网关，仅支持 WorkBuddy，见 [服务端部署](docs/SERVER.md) |

每个 Release 附带 `SHA256SUMS.txt`，可用 `sha256sum -c` 或 `certutil -hashfile` 校验。

> 仓库不提交二进制文件，正式产物由 GitHub Actions 在打 tag 时构建。

## 快速开始

从源码运行需要：Windows、Go 1.24+、Node.js 20+、[Wails v2](https://wails.io/) 2.10.x。

```bash
git clone https://github.com/smdcxg/workbuddy-pool.git
cd workbuddy-pool
wails dev          # 开发模式（自动安装/构建前端）
wails build        # 产物在 build/bin/WorkBuddyPool.exe
```

首次使用：

1. 启动程序，顶部导航按「总览 / 账号 / 网关 / 用量 / 系统」切换；
2. 加账号：「账号 → 添加账号」本机导入 / 粘贴导入 / 浏览器授权 / 手动添加，或到「系统 → 取号」用抓号代理启动客户端自动入池；
3. 开自动领取：顶部「自动领取」开关直接打开，或到「系统 → 通用」；
4. 起网关：在「总览」或「网关 → 接入」启动 8800 网关，客户端 Base URL 填 `http://127.0.0.1:8800/v1`，API Key 任意；
5. 想换平台：在「账号」或「总览」页把某个账号「设为当前」，客户端不用改配置；需要统一模型名时到「网关 → 映射」。

详细步骤见 [使用手册](docs/USAGE.md) 和 [网关接入指南](docs/GATEWAY.md)。

## 构建与测试

```bash
cd frontend
npm ci
npm run build
cd ..
go test ./...
```

如果只想跑后端测试、不构建前端：

```bash
go test ./core/...
```

`go vet ./...` 和 `go test ./...` 会校验嵌入的 `frontend/dist`，因此需要先构建前端。

## 发布

打 tag 会自动构建并发布 Release：

```bash
git tag v1.0.0
git push origin v1.0.0
```

工作流会生成 Windows 客户端 zip、Linux 网关 tar.gz 和 `SHA256SUMS.txt`，并自动生成 Release Notes。也可以在 Actions 页面手动触发 `Release` 并填写已存在的 tag。

## 运行数据

客户端不会把账号凭据写入仓库。Windows 下数据默认位于：

```text
%APPDATA%\workbuddy-pool\
```

所有状态（账号与代理、签到记录、设置、模型映射与单价、用量、请求记录）都收敛在一个 SQLite 状态库 `pool.db` 里；另有 `ca\` 存放抓号根证书。升级后首次启动会把旧版 JSON 文件自动导入一次，旧文件保留但不再读取。**`pool.db` 含有账号凭据、代理密码和局域网访问 Key，请勿提交、打包上传或通过聊天工具发送**。仓库的 `.gitignore` 已覆盖这些文件。

## 网关概览

```text
Base URL: http://127.0.0.1:8800/v1
API Key:  任意（本机回环）
接口:     GET /v1/models, POST /v1/chat/completions, GET /healthz
```

局域网：在「网关 → 接入 → 局域网访问」开启后，使用页面显示的局域网 Base URL 和访问 Key。局域网模式是 HTTP 明文，只建议在可信网络临时开启。

> 公开部署时务必使用访问 Key，并尽量放在 VPN、白名单或 HTTPS 反向代理之后。账号凭据只应保存在你自己的机器/私有服务器上。

## 目录

```text
core/hub/          8800 统一网关、模型合并与路由
core/wb/           WorkBuddy 号池与网关
core/qoder/        Qoder 号池、设备登录与协议网关
core/trae/         Trae CN 号池、SOLO 通道与工具调用
core/store/        本地 SQLite 状态库（pool.db）与旧版 JSON 一次性导入
core/              Wails App、抓号、桌面端启动
frontend/          React + Vite 界面
cmd/wb-gateway/    无界面 WorkBuddy 网关入口
docs/              用户文档
```

## 合规与免责声明

> **本项目仅供个人学习、技术研究与本地实验使用，不得用于商业运营、批量注册、账号出租/售卖、代充代练、绕过付费或其他违反服务条款的用途。**

- 本仓库不包含任何真实账号、Token、Cookie、代理密码或本机路径。
- 使用者应只导入本人拥有或已获得明确授权的账号，并自行确认使用行为符合 WorkBuddy、Qoder、Trae 的服务条款及当地法律法规。
- 因使用、误用或无法使用本项目导致的账号封禁、额度损失、数据丢失、服务中断、法律纠纷或其他任何直接/间接损失，均由使用者自行承担；作者不提供任何明示或默示担保，也不承担任何责任。
- 本项目按“现状”提供，不承诺持续可用；官方客户端或接口更新可能导致功能失效。
- `core/qoder/gateway/assets/baseprompt.json` 是用于 Qoder 协议兼容的请求模板（已移除真实请求/会话 ID）。该文件中可能包含第三方客户端的协议结构和提示词；公开分发前请自行确认授权与合规性。若不允许分发，请移除该模板并停用/改造 Qoder 网关。
- 第三方依赖、客户端名称、协议与提示词归各自权利人所有。

## License

MIT，见 [LICENSE](LICENSE)。

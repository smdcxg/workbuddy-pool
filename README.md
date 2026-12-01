# WorkBuddyPool

[![CI](https://github.com/smdcxg/workbuddy-pool/actions/workflows/ci.yml/badge.svg)](https://github.com/smdcxg/workbuddy-pool/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/smdcxg/workbuddy-pool?display_name=tag)](https://github.com/smdcxg/workbuddy-pool/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

统一号池客户端：把 **WorkBuddy / Qoder / Trae CN** 的账号集中到本机，提供一个合并后的 OpenAI 兼容网关。

> **本项目仅供个人学习、技术研究与本地实验使用。** 请勿用于商业运营、账号交易、批量注册或任何违反第三方服务条款的用途。
>
> 本项目与 WorkBuddy、Qoder、Trae 官方无关。协议实现来自客户端行为分析，可能随官方更新失效；请只使用你本人拥有或明确获授权的账号，并自行确认是否符合对应服务条款、当地法律和第三方许可证。使用风险自负，作者不承担任何责任。

## 功能

- 三平台账号池：本机导入、粘贴导入、手动添加、导出/迁移、启停与删除
- 每账号独立出口代理，支持 HTTP / SOCKS5 / 远程 DNS
- 积分查询、每日签到/领取、每日自动领取
- 新机取号：只代理本页启动的客户端（不修改系统代理），按应用抓取登录态
- 8800 统一 OpenAI 兼容网关：同名模型跨平台合并，自定义模型别名，按置顶账号平台自动路由
- 局域网访问：可选监听 `0.0.0.0`，局域网请求强制访问 Key；本机回环免 Key
- Trae CN SOLO 通道：模型目录/function 映射、工具调用与流式/非流式兼容

## 文档

| 文档 | 内容 |
| --- | --- |
| [使用手册](docs/USAGE.md) | 总览、号池、导入、新机取号、积分签到、设置、数据备份 |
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

1. 启动程序；
2. 「账号管理 → 新机取号」安装根证书并抓号，或「导入账号」导入已有凭据；
3. 「服务 → 网关与接入」启动 8800 网关；
4. 客户端 Base URL 填 `http://127.0.0.1:8800/v1`，API Key 任意，模型从统一列表选。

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

其中包含 `accounts.json`、`qoder-accounts.json`、`trae-accounts.json`、`hub.json`、`settings.json`、`ca\` 等文件，**含有账号凭据、代理密码和局域网访问 Key，请勿提交、打包上传或通过聊天工具发送**。仓库的 `.gitignore` 已覆盖这些文件。

## 网关概览

```text
Base URL: http://127.0.0.1:8800/v1
API Key:  任意（本机回环）
接口:     GET /v1/models, POST /v1/chat/completions, GET /healthz
```

局域网：在「网关与接入 → 局域网访问」开启后，使用页面显示的局域网 Base URL 和访问 Key。局域网模式是 HTTP 明文，只建议在可信网络临时开启。

> 公开部署时务必使用访问 Key，并尽量放在 VPN、白名单或 HTTPS 反向代理之后。账号凭据只应保存在你自己的机器/私有服务器上。

## 目录

```text
core/hub/          8800 统一网关、模型合并与路由
core/wb/           WorkBuddy 号池与网关
core/qoder/        Qoder 号池、设备登录与协议网关
core/trae/         Trae CN 号池、SOLO 通道与工具调用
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

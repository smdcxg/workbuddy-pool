# WorkBuddyPool

统一号池客户端：把 **WorkBuddy / Qoder / Trae CN** 的账号集中到本机，提供一个合并后的 OpenAI 兼容网关。

> 本项目与 WorkBuddy、Qoder、Trae 官方无关。协议实现来自客户端行为分析，可能随官方更新失效；请只使用你本人拥有或明确获授权的账号，并自行确认是否符合对应服务条款、当地法律和第三方许可证。

## 功能

- 三平台账号池：本机导入、粘贴导入、手动添加、导出/迁移、启停与删除
- 每账号独立出口代理，支持 HTTP / SOCKS5 / 远程 DNS
- 积分查询、每日签到/领取、每日自动领取
- 新机取号：只代理本页启动的客户端（不修改系统代理），按应用抓取登录态
- 8800 统一 OpenAI 兼容网关：同名模型跨平台合并，自定义模型别名，按置顶账号平台自动路由
- 局域网访问：可选监听 `0.0.0.0`，局域网请求强制访问 Key；本机回环免 Key
- Trae CN SOLO 通道：模型目录/function 映射、工具调用与流式/非流式兼容

## 构建

要求：Windows、Go 1.24+、Node.js 20+、[Wails v2](https://wails.io/) 2.10.x。

```bash
git clone <your-repo-url> workbuddy-pool
cd workbuddy-pool
wails dev          # 开发模式（会自动安装/构建前端）
wails build        # 产物在 build/bin/WorkBuddyPool.exe
go test ./...      # Go 测试（需先构建前端，见下）
```

仅构建前端 / 跑全量测试：

```bash
cd frontend
npm ci
npm run build
cd ..
go test ./...
```

如果只想跑后端测试、不构建前端，可用 `go test ./core/...`。

## 运行数据

客户端不会把账号凭据写入仓库。Windows 下数据默认位于：

```text
%APPDATA%\workbuddy-pool\
```

其中包含 `accounts.json`、`qoder-accounts.json`、`trae-accounts.json`、`hub.json`、`settings.json` 等文件，**含有账号凭据和代理密码，请勿提交、打包上传或通过聊天工具发送**。仓库的 `.gitignore` 已覆盖这些文件。

## 网关接入

本机：

```text
Base URL: http://127.0.0.1:8800/v1
API Key:  任意（本机回环）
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
```

## 合规与免责声明

- 本仓库不包含任何真实账号、Token、Cookie、代理密码或本机路径。
- `core/qoder/gateway/assets/baseprompt.json` 是用于 Qoder 协议兼容的请求模板（已移除真实请求/会话 ID）。该文件中可能包含第三方客户端的协议结构和提示词；公开分发前请自行确认授权与合规性。若不允许分发，请移除该模板并停用/改造 Qoder 网关。
- 第三方依赖、客户端名称、协议与提示词归各自权利人所有；使用本项目造成的账号风险、服务封禁或数据损失由使用者自行承担。

## License

MIT，见 [LICENSE](LICENSE)。

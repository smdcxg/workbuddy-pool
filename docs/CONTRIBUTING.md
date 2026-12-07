# 参与贡献

感谢你愿意改进 WorkBuddyPool。提交前请先阅读下面的约定。

## 开始之前

- 本项目涉及第三方客户端的登录与接口行为。**不要**在 Issue、PR、日志或截图中提交真实账号、Token、Cookie、代理密码、本机路径或其他个人信息。
- 只使用你本人拥有或明确获授权的账号进行测试与调试。
- 若改动涉及协议、抓号或凭据处理，请在 PR 描述中说明合规性影响。

## 开发环境

要求：

- Windows（主目标平台）
- Go 1.24+
- Node.js 20+
- Wails v2.10.x
- WebView2 Runtime（Windows 10/11 通常已内置）

```bash
git clone https://github.com/smdcxg/workbuddy-pool.git workbuddy-pool
cd workbuddy-pool
cd frontend && npm ci && cd ..
wails dev
```

## 目录约定

```text
core/hub/          8800 统一网关：模型合并、路由、局域网鉴权
core/wb/           WorkBuddy 号池、网关、积分、签到、代理
core/qoder/        Qoder 号池、设备登录、协议网关
core/trae/         Trae CN 号池、SOLO 通道、工具调用
core/              Wails App、抓号、桌面端进程管理
frontend/src/      React 界面，页面在 pages/，API 封装在 lib/wails.js
cmd/wb-gateway/    WorkBuddy 无界面网关
docs/              用户文档
```

## 代码风格

- Go 使用 `gofmt`；提交前运行 `gofmt -w` 并确保 `go vet ./...` 无新增告警。
- 不使用全局日志；需要输出时通过传入的 `logf`。
- 新增导出方法时，同步更新前端 `frontend/src/lib/wails.js` 的 `Api` 映射。
- 界面文案使用简体中文，保持现有术语（号池、置顶账号、统一网关、新机取号）。
- 不在源码中写死真实域名凭据、代理地址、账号 ID 或本机路径。

## 测试

```bash
cd frontend && npm ci && npm run build && cd ..
go test ./...
```

只跑后端：

```bash
go test ./core/...
```

`go vet ./...` 与 `go test ./...` 会校验嵌入的 `frontend/dist`，未构建前端时会报 `pattern all:frontend/dist: no matching files found`。

### 浏览器预览（调界面/动效）

界面不依赖 Wails 也能在浏览器里调：

```bash
cd frontend
npm run dev      # 打开 http://localhost:5173
```

`vite dev` 下没有 Wails 注入时，`src/lib/mock.js` 会自动提供示例状态、账号、模型与用量数据，可直接调布局和动效；改完执行 `wails build` 再进桌面程序验证。mock 只在 dev 生效，`import.meta.env.DEV` 为 false 时整段会被剔除，不会进入正式包。

动效统一走 `src/lib/motion.jsx`（framer-motion）：页面切换、卡片错峰入场、列表增删和 Toast 都从这里取 variants，新动画请复用同一套 easing 与时长，并保留 `useReducedMotion` 分支。

## CI 与发布

- `.github/workflows/ci.yml`：push 到 `main`、提交 PR 或手动触发时运行。三个任务：Windows 上 `go vet` + `go test ./core/...`，Windows 打包 exe，Linux 构建 `wb-gateway`。
- `.github/workflows/release.yml`：推送 `v*` tag 或手动触发时构建并发布 Release（Windows zip、Linux tar.gz、`SHA256SUMS.txt`）。
- `.github/dependabot.yml`：每月检查 Go、npm 和 Actions 依赖更新。

本地复现 CI 的关键命令：

```bash
cd frontend && npm ci && npm run build && cd ..
go vet ./...
go test ./core/... -count=1
```

新增逻辑请补充对应测试，尤其是：

- 代理规范化与鉴权；
- 模型合并/别名解析；
- Trae 工具调用与流式聚合；
- 账号导入去重与更新；
- 局域网鉴权分支。

测试中使用的凭据、IP、Token 必须是明显的占位值，例如 `203.0.113.10`、`proxyuser`、`example-token`。

## 提交 PR

1. 从 `main` 拉分支：`fix/...`、`feat/...`、`docs/...`。
2. 一个 PR 聚焦一件事，避免混入无关格式化或重构。
3. 描述中写清：
   - 问题背景和复现方式；
   - 改动点；
   - 验证方式（命令、测试结果、手动验证步骤）；
   - 对现有功能的影响面。
4. 涉及界面改动时附截图，但先遮挡账号、UID、代理、Key 等敏感信息。
5. 不提交构建产物、`node_modules`、`frontend/dist`、数据文件或证书。

## 安全与敏感信息

- 发现密钥泄露、任意文件读写、鉴权绕过等问题，请不要公开提 Issue，先私下联系维护者。
- 提交前可自查：

```bash
git diff --cached | grep -nEi "bearer |eyJ|pt-|jt-|dt-|wbk_|password|passwd|proxy"
```

命中后逐条确认是否为占位值。

## 文档

- 用户操作：`docs/USAGE.md`
- 网关接入：`docs/GATEWAY.md`
- 服务端部署：`docs/SERVER.md`
- 常见问题：`docs/FAQ.md`

文档中的命令和接口应与代码一致；改动行为时请同步更新文档。

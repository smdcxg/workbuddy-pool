# 服务端部署（无界面网关）

本程序以 Windows 桌面客户端为主。如果只想把号池放到一台常开的机器上供其他设备调用，可以用 `cmd/wb-gateway` 跑无界面网关。

> 该入口**只支持 WorkBuddy**，不包含 Qoder/Trae 的统一网关、抓号、积分界面和模型映射。需要三平台合并时，请在 Windows 机器上运行桌面客户端并开启局域网访问。

## 1. 构建

在仓库根目录：

```bash
go build -trimpath -ldflags "-s -w" -o wb-gateway ./cmd/wb-gateway
```

已用 `GOOS=linux GOARCH=amd64` 交叉编译验证。Windows 上直接构建会得到 `wb-gateway.exe`。

## 2. 准备数据

桌面客户端的数据目录（Windows）：

```text
%APPDATA%\workbuddy-pool\
```

无界面网关只需要状态库：

```text
pool.db          # SQLite 状态库：WorkBuddy 账号、签到记录、设置
```

把数据目录复制到服务器的私有目录，例如：

```text
/opt/workbuddy-pool/
└── pool.db
```

只复制旧版 `accounts.json`（和可选的 `settings.json`）也可以：首次启动会自动导入到 `pool.db`，之后以 `pool.db` 为准。

权限建议：

```bash
chmod 700 /opt/workbuddy-pool
chmod 600 /opt/workbuddy-pool/pool.db*
```

`pool.db` 含账号凭据和代理密码，不要放在 Web 根目录、代码仓库或可被他人读取的位置。

## 3. 启动

```bash
./wb-gateway \
  -data /opt/workbuddy-pool \
  -listen 0.0.0.0:8800 \
  -api-key "$(openssl rand -hex 24)"
```

参数：

| 参数 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `-data` | `WB_DATA_DIR` | `%APPDATA%\workbuddy-pool` / 用户配置目录 | 数据目录（首次启动会把旧版 `accounts.json` / `settings.json` 导入 `pool.db`） |
| `-listen` | `WB_LISTEN` | `127.0.0.1:8800` | 监听地址 |
| `-api-key` | `WB_API_KEY` | 空 | 非空时启用鉴权 |
| `-auto-checkin` | — | `false` | 强制开启每日自动领取；不传则读状态库里的设置 |

启动后：

```text
WorkBuddy 网关已启动: http://0.0.0.0:8800/v1  账号 N（启用 M）  数据目录 ...
```

监听 `0.0.0.0` 但没有设置 API Key 时，日志会打印明确警告。**不要在这种状态下暴露到公网。**

## 4. 客户端调用

```text
Base URL: http://<服务器IP>:8800/v1
API Key:  启动时设置的 -api-key
Model:    从 GET /v1/models 选
```

鉴权头二选一：

```http
Authorization: Bearer <api-key>
X-Api-Key: <api-key>
```

`/healthz` 不需要 Key：

```bash
curl http://127.0.0.1:8800/healthz
```

## 5. systemd 示例

`/etc/systemd/system/workbuddy-pool.service`：

```ini
[Unit]
Description=WorkBuddyPool gateway
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=workbuddy
Group=workbuddy
WorkingDirectory=/opt/workbuddy-pool
Environment=WB_API_KEY=请替换为强随机值
ExecStart=/opt/workbuddy-pool/wb-gateway -data /opt/workbuddy-pool -listen 127.0.0.1:8800
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/workbuddy-pool

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now workbuddy-pool
sudo systemctl status workbuddy-pool
journalctl -u workbuddy-pool -f
```

监听 `127.0.0.1` 时，请在前面放 Nginx/Caddy 做 HTTPS 和鉴权；不要把明文 8800 直接暴露到公网。

## 6. Nginx 反向代理示例

```nginx
server {
    listen 443 ssl http2;
    server_name pool.example.com;

    ssl_certificate     /etc/letsencrypt/live/pool.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/pool.example.com/privkey.pem;

    client_max_body_size 64m;

    location / {
        proxy_pass http://127.0.0.1:8800;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # 流式输出：关闭缓冲
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 600s;
        proxy_send_timeout 600s;
    }
}
```

即使前面有 HTTPS，也建议保留 `-api-key`，形成双层防护。

## 7. Docker 示例

仓库没有内置 Dockerfile，可按需自建：

```dockerfile
FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/wb-gateway ./cmd/wb-gateway

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /data
COPY --from=build /out/wb-gateway /usr/local/bin/wb-gateway
ENTRYPOINT ["/usr/local/bin/wb-gateway"]
CMD ["-data", "/data", "-listen", "0.0.0.0:8800"]
```

```bash
docker build -t workbuddy-pool-gateway .
docker run -d --name wb-gateway \
  -p 127.0.0.1:8800:8800 \
  -v /opt/workbuddy-pool:/data \
  -e WB_API_KEY="请替换为强随机值" \
  workbuddy-pool-gateway
```

数据目录必须可写：Token 续期、每日领取状态会写回 `pool.db`。如果只想只读运行，请关闭自动领取并接受重启后凭据状态不持久化。

## 8. 运维注意事项

- **凭据会过期**：Access Token 过期后需要回 Windows 客户端续期，再把新的 `pool.db` 同步到服务器。无界面网关没有界面，无法完成需要交互的重新登录。
- **代理依赖**：账号配置了代理时，服务器必须能访问该代理。换机后代理绑定源 IP 的情况要改配置。
- **自动领取**：`-auto-checkin` 或状态库里的设置开启后，进程内每 30 分钟检查一次；进程停止则不会执行。
- **日志**：输出到 stderr，交给 systemd/journald 或容器日志收集。日志不含 Token，但可能包含账号昵称和错误信息。
- **更新**：替换二进制后重启服务。状态库结构向后兼容；升级前建议备份 `pool.db`（连同 `-wal` / `-shm`，或先正常停止服务再复制）。
- **备份**：只备份 `pool.db`（含伴生文件），并加密保管。不要把备份提交到 Git。

## 9. 安全检查清单

- [ ] `-api-key` 已设置为强随机值，未使用示例值
- [ ] 8800 未直接暴露公网；如必须暴露，前面有 HTTPS 和访问控制
- [ ] 数据目录权限为 `700`，数据文件为 `600`
- [ ] 服务器防火墙只放行必要来源
- [ ] 代理密码没有出现在命令行历史、日志或镜像层中
- [ ] 定期轮换 API Key，并同步更新所有客户端

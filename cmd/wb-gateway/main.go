package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"workbuddy-pool/core/wb"
)

func defaultDataDir() string {
	if d := strings.TrimSpace(os.Getenv("WB_DATA_DIR")); d != "" {
		return d
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "workbuddy-pool")
	}
	if base, err := os.UserConfigDir(); err == nil {
		return filepath.Join(base, "workbuddy-pool")
	}
	return "workbuddy-pool"
}

func main() {
	dataDir := flag.String("data", defaultDataDir(), "数据目录（首次启动会把 accounts.json / settings.json 导入 pool.db）")
	listen := flag.String("listen", envOr("WB_LISTEN", "127.0.0.1:8800"), "监听地址，例如 0.0.0.0:8800")
	apiKey := flag.String("api-key", os.Getenv("WB_API_KEY"), "API Key（非空则请求需带 Authorization: Bearer <key> 或 X-Api-Key；/healthz 除外）")
	autoCheckin := flag.Bool("auto-checkin", false, "强制开启每日自动领取；不传则按 settings.json")
	flag.Parse()

	logger := log.New(os.Stderr, "", log.LstdFlags)
	accountsPath := filepath.Join(*dataDir, "accounts.json")
	dbPath := filepath.Join(*dataDir, "pool.db")
	if _, err := os.Stat(accountsPath); err != nil {
		if _, dbErr := os.Stat(dbPath); dbErr != nil {
			logger.Fatalf("找不到号池数据 %s 或 %s（先在客户端里导入账号，再把数据目录复制到服务器）", accountsPath, dbPath)
		}
		logger.Printf("未找到 %s，改用已有的 %s", accountsPath, dbPath)
	}

	b := wb.New(wb.Config{
		ListenAddr:   *listen,
		SecretsPath:  filepath.Join(*dataDir, "secrets.json"),
		AccountsPath: accountsPath,
		UpstreamBase: "https://www.workbuddy.cn",
		APIKey:       strings.TrimSpace(*apiKey),
		Logf: func(format string, args ...any) {
			logger.Printf(format, args...)
		},
	})

	if err := b.Start(); err != nil {
		logger.Fatalf("启动网关失败: %v", err)
	}
	if *autoCheckin {
		if err := b.SetAutoCheckin(true); err != nil {
			logger.Printf("开启自动领取失败: %v", err)
		}
	}

	st := b.Status()
	logger.Printf("WorkBuddy 网关已启动: http://%s/v1  账号 %d（启用 %d）  数据目录 %s",
		*listen, st.AccountCount, st.EnabledCount, *dataDir)
	logger.Printf("自动领取: %v  积分自动刷新: 每 5 分钟", st.AutoCheckin)
	if st.AccountCount == 0 {
		logger.Printf("警告：号池为空，请先导入账号")
	}
	if strings.TrimSpace(*apiKey) != "" {
		logger.Printf("API Key 已启用")
	} else if strings.HasPrefix(*listen, "0.0.0.0") || strings.HasPrefix(*listen, "::") {
		logger.Printf("警告：监听在公网地址但未设置 API Key，请加 -api-key 或环境变量 WB_API_KEY")
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	logger.Printf("收到退出信号，停止网关…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := b.Stop(ctx); err != nil {
		logger.Printf("停止网关出错: %v", err)
	}
	fmt.Println("bye")
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

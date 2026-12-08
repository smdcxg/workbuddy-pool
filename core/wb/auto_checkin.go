package wb

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// bridgeSettings 是桥的本地设置（每日自动领取开关、当前固定账号）。
type bridgeSettings struct {
	AutoCheckin   bool   `json:"autoCheckin"`
	ActiveAccount string `json:"activeAccount,omitempty"`
}

// settingKeyBridge 是桥设置在状态库 settings 表里的键。
const settingKeyBridge = "bridge"

// settingsFile 是旧版设置文件（仅首次导入状态库时读取）。
func (b *Bridge) settingsFile() string {
	return filepath.Join(filepath.Dir(b.cfg.AccountsPath), "settings.json")
}

// importLegacySettings 把旧版 settings.json 导入状态库（只做一次）。
func (b *Bridge) importLegacySettings() {
	st := b.cfg.Store
	if st == nil {
		return
	}
	err := st.ImportOnce("settings:bridge", func() error {
		data, err := os.ReadFile(b.settingsFile())
		if err != nil {
			return nil // 没有旧数据可导
		}
		var s bridgeSettings
		if json.Unmarshal(data, &s) != nil {
			return nil
		}
		if err := st.SetSetting(settingKeyBridge, s); err != nil {
			return err
		}
		b.cfg.Logf("已从旧版 JSON 迁移桥设置")
		return nil
	})
	if err != nil {
		b.cfg.Logf("导入旧版桥设置失败: %v", err)
	}
}

func (b *Bridge) loadSettings() {
	st := b.cfg.Store
	if st == nil {
		return
	}
	b.importLegacySettings()
	var s bridgeSettings
	if ok, err := st.SettingInto(settingKeyBridge, &s); err != nil || !ok {
		return
	}
	b.mu.Lock()
	b.autoCheckin = s.AutoCheckin
	b.mu.Unlock()
	if s.ActiveAccount != "" {
		_ = b.pool.SetPinned(s.ActiveAccount)
	}
}

func (b *Bridge) saveSettings() error {
	b.mu.Lock()
	s := bridgeSettings{AutoCheckin: b.autoCheckin, ActiveAccount: b.pool.PinnedID()}
	b.mu.Unlock()
	if b.cfg.Store == nil {
		return fmt.Errorf("本地状态库未就绪")
	}
	return b.cfg.Store.SetSetting(settingKeyBridge, s)
}

// CheckinStatuses 逐号查询签到状态。
func (b *Bridge) CheckinStatuses(ctx context.Context) []AccountCheckin {
	return b.pool.CheckinStatuses(ctx)
}

// ClaimDaily 逐号领取每日积分，返回每个账号的结果。
func (b *Bridge) ClaimDaily(ctx context.Context) []ClaimResult {
	return b.pool.ClaimDaily(ctx)
}

// AutoCheckinEnabled 每日自动领取是否开启。
func (b *Bridge) AutoCheckinEnabled() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.autoCheckin
}

// SetAutoCheckin 开关每日自动领取（落盘 settings.json），并即时启停轮询。
func (b *Bridge) SetAutoCheckin(enabled bool) error {
	b.mu.Lock()
	b.autoCheckin = enabled
	b.mu.Unlock()
	if err := b.saveSettings(); err != nil {
		return err
	}
	if enabled {
		b.startCheckinLoop()
	} else {
		b.stopCheckinLoop()
	}
	return nil
}

func (b *Bridge) startCheckinLoop() {
	b.mu.Lock()
	if b.checkinStop != nil {
		b.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	b.checkinStop = stop
	b.mu.Unlock()

	go func() {
		// 启动 45 秒后先跑一轮（覆盖 0 点刷新后刚开应用的情况）
		select {
		case <-stop:
			return
		case <-time.After(45 * time.Second):
		}
		b.runAutoCheckin()
		t := time.NewTicker(30 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				b.runAutoCheckin()
			}
		}
	}()
}

func (b *Bridge) stopCheckinLoop() {
	b.mu.Lock()
	stop := b.checkinStop
	b.checkinStop = nil
	b.mu.Unlock()
	if stop != nil {
		close(stop)
	}
}

func (b *Bridge) runAutoCheckin() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res := b.pool.ClaimDaily(ctx)
	claimed, already, failed := 0, 0, 0
	for _, r := range res {
		switch {
		case r.Claimed:
			claimed++
		case r.Already:
			already++
		case r.Error != "":
			failed++
		}
	}
	if claimed > 0 || failed > 0 {
		b.cfg.Logf("WorkBuddy 自动领取：新领 %d，今日已领 %d，失败 %d", claimed, already, failed)
	}
}

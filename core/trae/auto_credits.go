package trae

import (
	"context"
	"time"
)

// 积分自动刷新周期：只读查询，5 分钟一次足够反映消耗与签到入账。
const creditsRefreshInterval = 5 * time.Minute

// StartCreditsLoop 启动后台积分轮询（只读），重复调用安全。
func (m *Manager) StartCreditsLoop() {
	m.mu.Lock()
	if m.creditsStop != nil {
		m.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	m.creditsStop = stop
	m.mu.Unlock()

	go func() {
		t := time.NewTicker(creditsRefreshInterval)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				m.runCreditsRefresh()
			}
		}
	}()
}

func (m *Manager) StopCreditsLoop() {
	m.mu.Lock()
	stop := m.creditsStop
	m.creditsStop = nil
	m.mu.Unlock()
	if stop != nil {
		close(stop)
	}
}

// runCreditsRefresh 后台刷新全池积分；只在合计变化或出现查询失败时记日志，避免刷屏。
func (m *Manager) runCreditsRefresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()
	total := 0.0
	known, errs := 0, 0
	for _, a := range list {
		if a.Disabled || ctx.Err() != nil {
			continue
		}
		rec := m.refreshOne(ctx, a, true)
		if rec.Credits >= 0 {
			known++
			total += rec.Credits
		} else if rec.Error != "" {
			errs++
		}
	}

	m.mu.Lock()
	prev := m.lastCredits
	changed := known > 0 && (prev == 0 || total != prev)
	if known > 0 {
		m.lastCredits = total
	}
	m.mu.Unlock()

	if changed {
		m.logf("Trae 积分自动刷新：%d 个账号合计 %g", known, total)
	} else if errs > 0 {
		m.logf("Trae 积分自动刷新：%d 个账号查询失败", errs)
	}
}

package wb

import (
	"context"
	"time"
)

// 积分自动刷新周期：只读查询，5 分钟一次足够反映消耗与签到入账。
const creditsRefreshInterval = 5 * time.Minute

func (b *Bridge) startCreditsLoop() {
	b.mu.Lock()
	if b.creditsStop != nil {
		b.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	b.creditsStop = stop
	b.mu.Unlock()

	go func() {
		t := time.NewTicker(creditsRefreshInterval)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				b.runCreditsRefresh()
			}
		}
	}()
}

func (b *Bridge) stopCreditsLoop() {
	b.mu.Lock()
	stop := b.creditsStop
	b.creditsStop = nil
	b.mu.Unlock()
	if stop != nil {
		close(stop)
	}
}

// runCreditsRefresh 后台刷新全池积分；只在合计变化或出现查询失败时记日志，避免刷屏。
func (b *Bridge) runCreditsRefresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res := b.pool.RefreshCredits(ctx)
	total := 0.0
	known, errs := 0, 0
	for _, c := range res {
		if c.Credits >= 0 {
			known++
			total += c.Credits
		} else if c.Error != "" {
			errs++
		}
	}

	b.mu.Lock()
	prev := b.lastCreditsTotal
	changed := known > 0 && (prev == 0 || total != prev)
	if known > 0 {
		b.lastCreditsTotal = total
	}
	b.mu.Unlock()

	if changed {
		b.cfg.Logf("WorkBuddy 积分自动刷新：%d 个账号合计 %g", known, total)
	} else if errs > 0 {
		b.cfg.Logf("WorkBuddy 积分自动刷新：%d 个账号查询失败", errs)
	}
}

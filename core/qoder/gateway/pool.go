package gateway

import (
	"sync"
	"time"
)

// Account 是网关视角的号池账号（由上层适配器从凭据库填充）。
type Account struct {
	UID          string
	Email        string
	Name         string
	UserType     string
	AccessToken  string // jt- 会话凭据
	RefreshToken string // jrt- 刷新凭据
	Proxy        string // 每号出口代理（http/https/socks5/socks5h），空=直连
	Region       string // cn / intl（空按 intl 处理）
}

// Pool 抽象号池：Pick 选号（亲和优先，其次轮询，跳过冷却/排除集）。
type Pool interface {
	Size() int
	// Pick 返回一个可用账号；sessionKey 命中亲和时优先返回绑定账号。
	// exclude 为已试过（本轮不再选）的 UID 集合。
	Pick(sessionKey string, exclude map[string]bool) *Account
	// Cooldown 令账号冷却指定时长。
	Cooldown(uid string, d time.Duration)
	// Invalidate 标记账号凭据失效（停用，需要重新登录）。
	Invalidate(uid string)
}

// ---------------------------------------------------------------------------
// 内存号池（单机客户端场景：从凭据库快照加载，冷却表在内存）
// ---------------------------------------------------------------------------

type poolEntry struct {
	acct      *Account
	coolUntil time.Time
	disabled  bool
}

// MemPool 是一个简单的内存号池实现。
type MemPool struct {
	mu      sync.Mutex
	entries []*poolEntry
	rr      int
	// sessionKey -> uid 亲和表由 Server 统一持有（affinityTable）
}

// NewMemPool 从账号快照构建内存号池。
func NewMemPool(accounts []*Account) *MemPool {
	p := &MemPool{}
	for _, a := range accounts {
		p.entries = append(p.entries, &poolEntry{acct: a})
	}
	return p
}

func (p *MemPool) Size() int { return len(p.entries) }

func (p *MemPool) Pick(sessionKey string, exclude map[string]bool) *Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	n := len(p.entries)
	if n == 0 {
		return nil
	}
	for i := 0; i < n; i++ {
		idx := (p.rr + i) % n
		e := p.entries[idx]
		if e.disabled || e.acct.AccessToken == "" {
			continue
		}
		if exclude[e.acct.UID] {
			continue
		}
		if now.Before(e.coolUntil) {
			continue
		}
		p.rr = (idx + 1) % n
		return e.acct
	}
	return nil
}

func (p *MemPool) Cooldown(uid string, d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.entries {
		if e.acct.UID == uid {
			e.coolUntil = time.Now().Add(d)
			return
		}
	}
}

func (p *MemPool) Invalidate(uid string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.entries {
		if e.acct.UID == uid {
			e.disabled = true
			return
		}
	}
}

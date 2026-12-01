package gateway

import (
	"sync"
	"time"
)

// Account 是网关视角的 Trae 账号（由上层 Manager 适配）。
type Account struct {
	ID             string // 号池内部 ID（冷却/失效/排除都按它）
	UID            string
	Email          string
	Name           string
	Token          string
	RefreshToken   string
	DeviceID       string
	MachineID      string
	SQMID          string
	DevDeviceID    string
	IDEVersion     string
	IDEVersionCode string
	Proxy          string
}

type Pool interface {
	Size() int
	Pick(sessionKey string, exclude map[string]bool) *Account
	Cooldown(uid string, d time.Duration)
	Invalidate(uid string)
}

type poolEntry struct {
	acct      *Account
	coolUntil time.Time
	disabled  bool
}

type MemPool struct {
	mu      sync.Mutex
	entries []*poolEntry
	rr      int
}

func NewMemPool(accounts []*Account) *MemPool {
	p := &MemPool{}
	for _, a := range accounts {
		p.entries = append(p.entries, &poolEntry{acct: a})
	}
	return p
}

func (p *MemPool) Size() int { return len(p.entries) }

func poolKey(a *Account) string {
	if a == nil {
		return ""
	}
	if a.ID != "" {
		return a.ID
	}
	return a.UID
}

func (p *MemPool) Pick(sessionKey string, exclude map[string]bool) *Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	n := len(p.entries)
	for i := 0; i < n; i++ {
		idx := (p.rr + i) % n
		e := p.entries[idx]
		if e.disabled || e.acct.Token == "" || exclude[poolKey(e.acct)] || now.Before(e.coolUntil) {
			continue
		}
		p.rr = (idx + 1) % n
		return e.acct
	}
	return nil
}

func (p *MemPool) Cooldown(key string, d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.entries {
		if poolKey(e.acct) == key {
			e.coolUntil = time.Now().Add(d)
			return
		}
	}
}

func (p *MemPool) Invalidate(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.entries {
		if poolKey(e.acct) == key {
			e.disabled = true
			return
		}
	}
}

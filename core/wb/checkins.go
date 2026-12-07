package wb

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// checkinDisk 是签到状态的落盘形态，重启后仍能显示当日已签到与连续天数。
type checkinDisk struct {
	Active      bool      `json:"active"`
	Checked     bool      `json:"checked"`
	Streak      int       `json:"streak"`
	DailyCredit int       `json:"dailyCredit"`
	TodayCredit int       `json:"todayCredit"`
	Total       int       `json:"total"`
	At          time.Time `json:"at"`
	Err         string    `json:"err,omitempty"`
}

func (p *Pool) checkinsFile() string {
	return filepath.Join(filepath.Dir(p.path), "wb-checkins.json")
}

func (p *Pool) loadCheckins() {
	raw, err := os.ReadFile(p.checkinsFile())
	if err != nil {
		return
	}
	var d map[string]checkinDisk
	if json.Unmarshal(raw, &d) != nil {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -7)
	p.mu.Lock()
	for id, c := range d {
		if !c.At.IsZero() && c.At.Before(cutoff) {
			continue
		}
		p.checkins[id] = checkinState{
			active:      c.Active,
			checked:     c.Checked,
			streak:      c.Streak,
			dailyCredit: c.DailyCredit,
			todayCredit: c.TodayCredit,
			total:       c.Total,
			at:          c.At,
			err:         c.Err,
		}
	}
	p.mu.Unlock()
}

func (p *Pool) setCheckin(id string, st checkinState) {
	p.mu.Lock()
	p.checkins[id] = st
	p.mu.Unlock()
	p.saveCheckins()
}

func (p *Pool) saveCheckins() {
	p.mu.Lock()
	cp := make(map[string]checkinDisk, len(p.checkins))
	for k, v := range p.checkins {
		cp[k] = checkinDisk{
			Active:      v.active,
			Checked:     v.checked,
			Streak:      v.streak,
			DailyCredit: v.dailyCredit,
			TodayCredit: v.todayCredit,
			Total:       v.total,
			At:          v.at,
			Err:         v.err,
		}
	}
	p.mu.Unlock()
	raw, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return
	}
	dir := filepath.Dir(p.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	tmp := p.checkinsFile() + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, p.checkinsFile())
	}
}

// checkedToday 判断签到时间是否是今天（跨天后旧记录不再算已签）。
func checkedToday(st checkinState) bool {
	if !st.checked {
		return false
	}
	if st.at.IsZero() {
		return true
	}
	now := time.Now()
	y1, m1, d1 := st.at.Date()
	y2, m2, d2 := now.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

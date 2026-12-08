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

// checkinsFile 是旧版签到文件（仅首次导入状态库时读取）。
func (p *Pool) checkinsFile() string {
	return filepath.Join(filepath.Dir(p.path), "wb-checkins.json")
}

// importLegacyCheckins 把旧版 wb-checkins.json 导入状态库（只做一次）。
func (p *Pool) importLegacyCheckins() {
	if p.st == nil {
		return
	}
	err := p.st.ImportOnce("checkins:wb", func() error {
		raw, err := os.ReadFile(p.checkinsFile())
		if err != nil {
			return nil // 没有旧数据可导
		}
		var d map[string]checkinDisk
		if json.Unmarshal(raw, &d) != nil {
			return nil
		}
		if len(d) == 0 {
			return nil
		}
		rows := make(map[string][]byte, len(d))
		for id, c := range d {
			b, err := json.Marshal(c)
			if err != nil {
				return err
			}
			rows[id] = b
		}
		if err := p.st.SaveClaims(platformWB, rows); err != nil {
			return err
		}
		p.logf("已从旧版 JSON 迁移 %d 条签到记录", len(rows))
		return nil
	})
	if err != nil {
		p.logf("导入旧版签到记录失败: %v", err)
	}
}

func (p *Pool) loadCheckins() {
	if p.st == nil {
		return
	}
	p.importLegacyCheckins()
	stored, err := p.st.Claims(platformWB)
	if err != nil {
		p.logf("读取签到记录失败: %v", err)
		return
	}
	cutoff := time.Now().AddDate(0, 0, -7)
	p.mu.Lock()
	for id, raw := range stored {
		var c checkinDisk
		if json.Unmarshal(raw, &c) != nil {
			continue
		}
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
	if p.st == nil {
		return
	}
	p.mu.Lock()
	rows := make(map[string][]byte, len(p.checkins))
	for k, v := range p.checkins {
		raw, err := json.Marshal(checkinDisk{
			Active:      v.active,
			Checked:     v.checked,
			Streak:      v.streak,
			DailyCredit: v.dailyCredit,
			TodayCredit: v.todayCredit,
			Total:       v.total,
			At:          v.at,
			Err:         v.err,
		})
		if err != nil {
			continue
		}
		rows[k] = raw
	}
	p.mu.Unlock()
	if err := p.st.SaveClaims(platformWB, rows); err != nil {
		p.logf("保存签到记录失败: %v", err)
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

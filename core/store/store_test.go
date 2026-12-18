package store

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAccountsRoundTripKeepsOrder(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SaveAccounts("wb", []Row{
		{ID: "b", Data: []byte(`{"id":"b"}`)},
		{ID: "a", Data: []byte(`{"id":"a"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccounts("trae", []Row{{ID: "t1", Data: []byte(`{}`)}}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Accounts("wb")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].ID != "b" || rows[1].ID != "a" {
		t.Fatalf("顺序或内容不对: %+v", rows)
	}
	if err := s.SaveAccounts("wb", []Row{{ID: "c", Data: []byte(`{}`)}}); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.Accounts("wb")
	if len(rows) != 1 || rows[0].ID != "c" {
		t.Fatalf("覆盖写失败: %+v", rows)
	}
	if rows, _ = s.Accounts("trae"); len(rows) != 1 {
		t.Fatalf("其它平台被误删: %+v", rows)
	}
}

func TestClaimsAndDeleteAccount(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SaveAccounts("qoder", []Row{{ID: "q1", Data: []byte(`{}`)}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveClaims("qoder", map[string][]byte{"q1": []byte(`{"streak":3}`)}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Claims("qoder")
	if err != nil {
		t.Fatal(err)
	}
	if string(got["q1"]) != `{"streak":3}` {
		t.Fatalf("claims 内容不对: %v", got)
	}
	if err := s.DeleteAccount("qoder", "q1"); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.Accounts("qoder"); len(rows) != 0 {
		t.Fatalf("账号未删除: %+v", rows)
	}
	if c, _ := s.Claims("qoder"); len(c) != 0 {
		t.Fatalf("领取记录未一并删除: %+v", c)
	}
}

func TestSettings(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	type cfg struct {
		Auto bool `json:"auto"`
	}
	if ok, err := s.SettingInto("bridge", &cfg{}); err != nil || ok {
		t.Fatalf("不存在的设置应当返回 false: ok=%v err=%v", ok, err)
	}
	if err := s.SetSetting("bridge", cfg{Auto: true}); err != nil {
		t.Fatal(err)
	}
	var c cfg
	ok, err := s.SettingInto("bridge", &c)
	if err != nil || !ok || !c.Auto {
		t.Fatalf("读取失败: ok=%v err=%v cfg=%+v", ok, err, c)
	}
}

func TestUsageAccumulateAndPrune(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	day := "2026-12-08"
	if err := s.AddUsage(day, "wb|fast", Bucket{Requests: 1, Prompt: 10, Completion: 5}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddUsage(day, "wb|fast", Bucket{Requests: 1, Prompt: 2, Completion: 1, Estimated: true}); err != nil {
		t.Fatal(err)
	}
	days, err := s.Usage("2026-12-01")
	if err != nil {
		t.Fatal(err)
	}
	b := days[day]["wb|fast"]
	if b.Requests != 2 || b.Prompt != 12 || b.Completion != 6 || !b.Estimated {
		t.Fatalf("累加结果不对: %+v", b)
	}
	if err := s.AddUsage("2026-11-01", "wb|old", Bucket{Requests: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneUsage("2026-12-01"); err != nil {
		t.Fatal(err)
	}
	days, _ = s.Usage("2000-01-01")
	if _, ok := days["2026-11-01"]; ok {
		t.Fatalf("过期用量未清理: %+v", days)
	}
}

func TestRequestsCappedAndOrdered(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	base := time.Now()
	for i := 0; i < 5; i++ {
		if err := s.AddRequest(Request{
			At: base.Add(time.Duration(i) * time.Second), Model: "m", Platform: "wb",
			Status: 200, Prompt: i, Total: i, Estimated: i%2 == 0,
		}, 3); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.RecentRequests(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("应当只保留最近 3 条: %d", len(list))
	}
	if list[0].Total != 4 || list[2].Total != 2 {
		t.Fatalf("应当按时间倒序: %+v", list)
	}
	if !list[0].Estimated || list[0].Status != 200 || list[0].Platform != "wb" {
		t.Fatalf("字段还原不对: %+v", list[0])
	}
	if err := s.ClearRequests(); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.RecentRequests(10); len(list) != 0 {
		t.Fatalf("清空失败: %+v", list)
	}
}

func TestRequestDetailRoundTripAndPrune(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	base := time.Now()
	for i := 0; i < 4; i++ {
		if err := s.AddRequest(Request{
			At: base.Add(time.Duration(i) * time.Second), Model: "m", Platform: "wb", Status: 200,
			ReqText: `{"model":"m"}`, ReqSize: 4096, ReqTrunc: i == 3,
			RespText: `{"content":"hi"}`, RespSize: 15, RespKind: "json",
		}, 2); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.RecentRequests(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID == 0 || list[1].ID == 0 {
		t.Fatalf("列表应带 ID 且只留 2 条: %+v", list)
	}
	d, err := s.RequestDetail(list[0].ID)
	if err != nil || d == nil {
		t.Fatalf("RequestDetail: %v %v", d, err)
	}
	if d.ReqText != `{"model":"m"}` || d.ReqSize != 4096 || !d.ReqTrunc || d.RespText != `{"content":"hi"}` || d.RespKind != "json" {
		t.Fatalf("详情字段还原不对: %+v", d)
	}
	// 旧记录的正文随日志一起被清理
	old := list[1].ID - 1
	if old > 0 {
		if gone, err := s.RequestDetail(old); err != nil || gone != nil {
			t.Fatalf("被裁剪的日志不应再查到: %+v %v", gone, err)
		}
	}
	var orphan int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM request_details WHERE request_id NOT IN (SELECT id FROM requests)`).Scan(&orphan); err != nil {
		t.Fatal(err)
	}
	if orphan != 0 {
		t.Fatalf("裁剪后仍有孤儿正文 %d 条", orphan)
	}
	if err := s.ClearRequests(); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM request_details`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("清空后正文表应无数据，剩 %d", left)
	}
	// 老日志没有正文行：详情仍可读出，正文为空
	if err := s.AddRequest(Request{At: time.Now(), Model: "old", Status: 200}, 2); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.RecentRequests(1); len(list) != 1 {
		t.Fatalf("应写入 1 条: %+v", list)
	} else if old, err := s.RequestDetail(list[0].ID); err != nil || old == nil || old.Model != "old" || old.ReqText != "" || old.RespText != "" || old.RespKind != "" {
		t.Fatalf("无正文的日志详情不对: %+v %v", old, err)
	}
}

func TestImportOnceRunsOnlyFirstTime(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	runs := 0
	imp := func() error {
		runs++
		return s.SaveAccounts("wb", []Row{{ID: "legacy", Data: []byte(`{}`)}})
	}
	if err := s.ImportOnce("accounts:wb", imp); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportOnce("accounts:wb", imp); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("应当只导入一次，实际 %d 次", runs)
	}
	if rows, _ := s.Accounts("wb"); len(rows) != 1 {
		t.Fatalf("导入数据丢失: %+v", rows)
	}
}

func TestReopenPersists(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccounts("trae", []Row{{ID: "t1", Data: []byte(`{"id":"t1"}`)}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("ui", map[string]bool{"closeToTray": true}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	rows, _ := s2.Accounts("trae")
	if len(rows) != 1 || rows[0].ID != "t1" {
		t.Fatalf("重开后账号丢失: %+v", rows)
	}
	var ui map[string]bool
	if ok, err := s2.SettingInto("ui", &ui); err != nil || !ok || !ui["closeToTray"] {
		t.Fatalf("重开后设置丢失: ok=%v err=%v %+v", ok, err, ui)
	}
	if !json.Valid(rows[0].Data) {
		t.Fatalf("数据不是合法 JSON: %s", rows[0].Data)
	}
}

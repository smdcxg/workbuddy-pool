package wb

import "testing"

func TestParseCreditSummaryDecimalAndGroups(t *testing.T) {
	raw := []byte(`{"code":0,"msg":"OK","data":{"TotalCredits":"996.95000001","IsPaidUser":false,
		"SubscriptionPackageName":"体验版","CreditGroups":[
		{"Kind":"plan_base","Name":"套餐基础积分","CycleRemainCapacity":"496.95000001","CycleTotalCapacity":"500"},
		{"Kind":"plan_bonus","Name":"套餐赠送积分","CycleRemainCapacity":"0","CycleTotalCapacity":"0"},
		{"Kind":"addon","Name":"加购积分","CycleRemainCapacity":"0","CycleTotalCapacity":"0"},
		{"Kind":"benefit","Name":"平台奖励积分","CycleRemainCapacity":"500","CycleTotalCapacity":"500"}],
		"Packages":[{"CycleRemainCapacity":"500","CycleTotalCapacity":"500"},{"CycleRemainCapacity":"496.95000001","CycleTotalCapacity":"500"}]}}`)
	amt, paid, plan, err := parseCreditSummary(raw)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if amt.credits < 996.94 || amt.credits > 996.96 {
		t.Fatalf("credits=%v want ~996.95", amt.credits)
	}
	if amt.base < 496.94 || amt.base > 496.96 || amt.benefit != 500 || amt.bonus != 0 || amt.addon != 0 {
		t.Fatalf("breakdown base=%v bonus=%v addon=%v benefit=%v", amt.base, amt.bonus, amt.addon, amt.benefit)
	}
	if amt.total != 1000 || paid || plan != "体验版" {
		t.Fatalf("total=%v paid=%v plan=%q", amt.total, paid, plan)
	}
}

func TestParseCreditSummaryFallbackGroupSum(t *testing.T) {
	raw := []byte(`{"code":0,"data":{"CreditGroups":[
		{"Kind":"plan_base","CycleRemainCapacity":"120","CycleTotalCapacity":"200"},
		{"Kind":"benefit","CycleRemainCapacity":"30.5","CycleTotalCapacity":"50"}]}}`)
	amt, _, _, err := parseCreditSummary(raw)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if amt.credits != 150.5 || amt.total != 250 {
		t.Fatalf("got credits=%v total=%v", amt.credits, amt.total)
	}
}

func TestParseCreditSummaryFallbackPackages(t *testing.T) {
	raw := []byte(`{"code":0,"data":{"Packages":[
		{"CycleRemainCapacity":"120.25","CycleTotalCapacity":"200"},
		{"CycleRemainCapacity":"30","CycleTotalCapacity":"50"}]}}`)
	amt, _, _, err := parseCreditSummary(raw)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if amt.credits != 150.25 || amt.total != 250 {
		t.Fatalf("got credits=%v total=%v", amt.credits, amt.total)
	}
}

func TestParseCreditSummaryError(t *testing.T) {
	if _, _, _, err := parseCreditSummary([]byte(`{"code":401,"msg":"unauthorized"}`)); err == nil {
		t.Fatal("want error for non-zero code")
	}
}

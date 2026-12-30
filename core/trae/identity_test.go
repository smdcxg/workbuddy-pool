package trae

import "testing"

func TestContactFromUserInfo(t *testing.T) {
	raw := `{"UserID":"1523284074303291","ScreenName":"用户614631203220","NonPlainTextMobile":"182******05","NonPlainTextEmail":""}`
	phone, username := contactFromUserInfo(raw)
	if phone != "182******05" || username != "" {
		t.Fatalf("phone=%q username=%q", phone, username)
	}
	if p, u := contactFromUserInfo("not-json"); p != "" || u != "" {
		t.Fatalf("bad json leaked: %q %q", p, u)
	}
	if p, u := contactFromUserInfo(""); p != "" || u != "" {
		t.Fatalf("empty leaked: %q %q", p, u)
	}
}

func TestViewLockedExposesTraeContact(t *testing.T) {
	m := &Manager{}
	raw := `{"UserID":"1523284074303291","ScreenName":"用户614631203220","NonPlainTextMobile":"182******05","NonPlainTextEmail":""}`
	v := m.viewLocked(Account{ID: "t1", UID: "1523284074303291", Name: "用户614631203220", UserInfoJSON: raw})
	if v.Phone != "182******05" {
		t.Fatalf("view phone=%q", v.Phone)
	}
	if v.Nickname != "用户614631203220" || v.UserID != "1523284074303291" {
		t.Fatalf("view lost name/uid: %+v", v)
	}
	v2 := m.viewLocked(Account{ID: "t2", UID: "u2", Email: "a@b.com"})
	if v2.Username != "a@b.com" || v2.Phone != "" {
		t.Fatalf("email fallback failed: %+v", v2)
	}
}

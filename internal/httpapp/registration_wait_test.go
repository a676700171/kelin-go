package httpapp

import "testing"

func TestRegistrationWaitingMatchesOriginalComparison(t *testing.T) {
	for _, c := range []struct {
		limit, elapsed int64
		want           bool
	}{
		{0, 0, false},
		{0, -1, false},
		{30, 29, true},
		{30, 30, false},
		{30, 31, false},
		{-1, -2, true},
		{-1, 0, false},
	} {
		if got := registrationWaiting(c.limit, c.elapsed); got != c.want {
			t.Fatalf("registrationWaiting(%d,%d)=%t want=%t", c.limit, c.elapsed, got, c.want)
		}
	}
}

func TestRegistrationEmailMatchesOriginalASPX(t *testing.T) {
	title, content := registrationEmail("member01", 1001, "pass123", "测试站", "http://wap.example.test/")
	if title != "恭喜您注册会员成功！" {
		t.Fatalf("title=%q", title)
	}
	want := "我的用户名：member01\n我的会员ID：1001\n我的密码：pass123\n请保管好以上帐号信息！\n测试站欢迎您 http://wap.example.test/\n"
	if content != want {
		t.Fatalf("content=%q want=%q", content, want)
	}
}

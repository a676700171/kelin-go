package httpapp

import (
	"html"
	"net/url"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLinkAdminListNativePagination(t *testing.T) {
	x := legacy.TextFromString
	for _, path := range []string{nativeWAPLinkAdminListPath, nativeWAPLinkAdminList00Path} {
		for _, ver := range []string{"1", "2", "3", "4", "5"} {
			t.Run(path+"/"+ver, func(t *testing.T) {
				calls := 0
				secret := "fixture-session"
				build := nativeLinkAdminPagination(path, func(v, l legacy.Text, total, size, page int64, base legacy.Text) (legacy.Text, error) {
					calls++
					u, err := url.Parse(html.UnescapeString(base.String()))
					if err != nil {
						t.Fatal(err)
					}
					q := u.Query()
					if q.Has("csrf") || q.Has("needpassword") {
						t.Fatal("private field reached pager")
					}
					if (q.Get("sid") == secret) != (ver == "1") {
						t.Fatal("SID policy differs")
					}
					if q.Get("classid") != "8" || q.Get("key") != "a&b=\u4e2d" || total != 21 || size != 10 || page != 2 {
						t.Fatal("lost pagination state")
					}
					return base, nil
				})
				q := url.Values{"sid": {secret}, "csrf": {"token"}, "needpassword": {"fixture"}, "classid": {"8"}, "key": {"a&b=\u4e2d"}}
				_, err := build(x(ver), x("0"), 21, 10, 2, x(html.EscapeString(path+"?"+q.Encode())))
				if err != nil || calls != 1 {
					t.Fatal("pager", err, calls)
				}
			})
		}
	}
}

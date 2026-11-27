package httpapp

import (
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkAdminList00ReviewForm(t *testing.T) {
	token := strings.Repeat("e", 64)
	root := "siteid=1000&classid=0&csrf=" + token + "&"
	const single = "action=gocheck&ishidden=0&id=12"
	const bulk = "action=gocheckall&ishidden=1"
	const oneSQL = "update wap_link set ishidden=0 where id=12"
	const allSQL = "update wap_link set ishidden=1 where ishidden <>1"
	for _, c := range []struct {
		name, method, query, form, sql string
		ok                             bool
	}{
		{"single", "POST", "", root + single, oneSQL, true}, {"bulk", "POST", "", root + bulk, allSQL, true},
		{"method", "GET", "", root + single, oneSQL, false}, {"query", "POST", "action=gocheckall", root + single, oneSQL, false},
		{"wrong-token", "POST", "", strings.Replace(root, token, "expired", 1) + single, oneSQL, false},
		{"missing-token", "POST", "", "siteid=1000&classid=0&" + single, oneSQL, false},
		{"wrong-site", "POST", "", strings.Replace(root, "1000", "1001", 1) + single, oneSQL, false},
		{"extra-id", "POST", "", root + single + "&id=15", oneSQL, false}, {"wrong-id", "POST", "", root + single, allSQL, false},
		{"extra-field", "POST", "", root + single + "&needpassword=example", oneSQL, false},
		{"id-on-bulk", "POST", "", root + bulk + "&id=12", allSQL, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, err := legacy.ParseRequestValues(c.query, []byte(c.form), "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			if err := checkLinkReviewForm(c.method, v, "1000", "0", token, c.sql); (err == nil) != c.ok {
				t.Fatalf("admission mismatch: %v", err)
			}
		})
	}
}

func TestWAPLinkAdminList00ReviewTokenScope(t *testing.T) {
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	x := legacy.TextFromString
	s := auth.NewWAPLinkAdminList00State(x("fixture"))
	s.LinkPaths.AdminList00 = "/link/admin_userlistwap00.html"
	s.SiteID, s.ClassID, s.UserID, s.SID1 = x("1000"), x("0"), x("3"), x("test-member")
	if _, err := linkReviewToken(session, s, false); err == nil {
		t.Fatal("no form issued")
	}
	token, err := linkReviewToken(session, s, true)
	if err != nil || len(token) != 64 {
		t.Fatal("issue", err)
	}
	if read, err := linkReviewToken(session, s, false); err != nil || read != token {
		t.Fatal("read", err)
	}
	s.SID1 = x("new-member-session")
	if _, err := linkReviewToken(session, s, false); err == nil {
		t.Fatal("old form survived new SID")
	}
	if next, err := linkReviewToken(session, s, true); err != nil || next == token {
		t.Fatal("rotate", err)
	}
}

func TestWAPLinkAdminListNativeReviewForm(t *testing.T) {
	token := strings.Repeat("a", 64)
	base := "siteid=1000&classid=8&csrf=" + token + "&ishidden=1&"
	for _, tc := range []struct{ action, id, sql string }{
		{"gocheck", "&id=12", "update wap_link set ishidden=1 where userid=1000 and id=12"},
		{"gocheckall", "", "update wap_link set ishidden=1 where userid=1000 and ishidden <>1"},
		{"gotop", "&id=12", "update wap_link set book_top=1 where userid=1000 and id=12"},
		{"gogood", "&id=12", "update wap_link set book_good=1 where userid=1000 and id=12"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			v, err := legacy.ParseRequestValues("", []byte(base+"action="+tc.action+tc.id), "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			if err := checkNativeLinkReviewForm("POST", v, "1000", "8", token, tc.sql, false); err != nil {
				t.Fatal(err)
			}
			for _, bad := range []string{
				strings.Replace(tc.sql, "userid=1000", "userid=2000", 1),
				strings.Replace(tc.sql, "=1", "=0", 1),
				tc.sql + " OR 1=1",
			} {
				if err := checkNativeLinkReviewForm("POST", v, "1000", "8", token, bad, false); err == nil {
					t.Fatal("accepted changed SQL")
				}
			}
			if err := checkNativeLinkReviewForm("POST", v, "1000", "9", token, tc.sql, false); err == nil {
				t.Fatal("accepted another column")
			}
			if err := checkNativeLinkReviewForm("POST", v, "1000", "8", token, tc.sql, true); err == nil {
				t.Fatal("accepted ordinary command as super-admin command")
			}
		})
	}
}

func TestWAPLinkAdminListNativeReviewRequestShape(t *testing.T) {
	root := "siteid=1000&classid=8&csrf=" + strings.Repeat("a", 64) + "&"
	one := "action=gocheck&ishidden=1&id=12"
	for _, tc := range []struct {
		name, method, query, form string
		ok                        bool
	}{
		{"read", "GET", "siteid=1000&classid=8&action=class", "", true},
		{"password", "POST", "", "siteid=1000&classid=8&needpassword=fixture", true},
		{"valid", "POST", "", root + one, true},
		{"get", "GET", root + one, "", false},
		{"query-shadow", "POST", "action=gocheck", root + one, false},
		{"duplicate", "POST", "", root + one + "&id=15", false},
		{"case-duplicate", "POST", "", root + one + "&ID=15", false},
		{"extra-state", "POST", "", root + one + "&state=0", false},
		{"leading-zero", "POST", "", root + "action=gocheck&ishidden=1&id=012", false},
		{"negative", "POST", "", root + "action=gocheck&ishidden=1&id=-12", false},
		{"bulk-id", "POST", "", root + "action=gocheckall&ishidden=1&id=12", false},
		{"missing-csrf", "POST", "", "siteid=1000&classid=8&" + one, false},
		{"query-only-action", "POST", "action=gocheckall", root + "ishidden=1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, err := legacy.ParseRequestValues(tc.query, []byte(tc.form), "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			if err := nativeLinkReviewRequestShape(tc.method, v, false); (err == nil) != tc.ok {
				t.Fatalf("shape validation: %v", err)
			}
		})
	}
}

func TestWAPLinkAdminListNativeReviewTokenIsolation(t *testing.T) {
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	x := legacy.TextFromString
	frame := auth.NewWAPLinkAdminListState(x("fixture")).WAPLoadBodyState
	frame.SiteID, frame.ClassID, frame.UserID, frame.SID1 = x("1000"), x("8"), x("3"), x("member-session")
	const ordinary = "/link/admin_userlistwap.html"
	token, err := nativeLinkReviewToken(session, frame, ordinary, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func()
	}{
		{"site", func() { frame.SiteID = x("2000") }},
		{"column", func() { frame.ClassID = x("9") }},
		{"user", func() { frame.UserID = x("4") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			beforeSite, beforeClass, beforeUser := frame.SiteID, frame.ClassID, frame.UserID
			tc.change()
			if _, err := nativeLinkReviewToken(session, frame, ordinary, false); err == nil {
				t.Fatal("form survived scope change")
			}
			frame.SiteID, frame.ClassID, frame.UserID = beforeSite, beforeClass, beforeUser
		})
	}
	if _, err := nativeLinkReviewToken(session, frame, nativeWAPLinkAdminList00Path, false); err == nil {
		t.Fatal("form survived role path change")
	}
	if got, err := nativeLinkReviewToken(session, frame, ordinary, false); err != nil || got != token {
		t.Fatal("ordinary form lost", err)
	}
}

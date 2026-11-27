package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeMemberProfileRemainingOriginalRequestWhitelists(t *testing.T) {
	for _, kind := range []string{"nickname", "avatar", "card", "friends"} {
		body := "siteid=1000&classid=0&sid=s&csrf=t&action=gomod&submit=Update"
		switch kind {
		case "nickname":
			body += "&tonickname=n&backurl=%2Fbbs%2Fmodifyuserinfo.html%3Fsiteid%3D1000"
		case "avatar":
			body += "&sysimg=1&toheadimg=abc"
		case "card":
			for _, name := range nativeMemberProfileCardInputNames {
				body += "&" + name + "="
			}
		case "friends":
			for _, name := range nativeMemberProfileFriendsInputNames {
				body += "&" + name + "="
			}
		}
		values, err := legacy.ParseRequestValues("", []byte(body), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		if err := nativeMemberProfileRequestShape(values, http.MethodPost, kind); err != nil {
			t.Fatal("original fields rejected", kind, err)
		}
		for _, field := range []string{"userid", "money", "HangBiaoShi", "bgimage", "ding"} {
			values, err := legacy.ParseRequestValues("", []byte(body+"&"+field+"=forged"), "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			if err := nativeMemberProfileRequestShape(values, http.MethodPost, kind); err == nil {
				t.Fatal("unrelated mutation admitted", kind, field)
			}
		}
	}
}

func TestNativeMemberProfileRemainingRejectsCrossSourceSelectorsAndBack(t *testing.T) {
	for _, test := range []struct{ kind, query, body string }{
		{"avatar", "sysimg=1", "siteid=1000&classid=0&sid=s&csrf=t&sysimg=63"},
		{"nickname", "backurl=x", "siteid=1000&classid=0&sid=s&csrf=t&backurl=y"},
		{"card", "ltd=query-write", "siteid=1000&classid=0&sid=s&csrf=t"},
		{"friends", "Y=2000", "siteid=1000&classid=0&sid=s&csrf=t"},
	} {
		values, err := legacy.ParseRequestValues(test.query, []byte(test.body), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		if err := nativeMemberProfileRequestShape(values, http.MethodPost, test.kind); err == nil {
			t.Fatal("ambiguous/query mutation accepted", test.kind)
		}
	}
}

func TestNativeMemberProfileLatestNicknameAndSignatureLimitDefaults(t *testing.T) {
	for _, test := range []struct {
		index    int32
		fallback string
		expected int
	}{{48, "16", 16}, {49, "50", 50}} {
		for _, value := range []string{"", "0", "invalid"} {
			version := make([]string, 55)
			version[test.index] = value
			limit, err := nativeMemberProfileLimit(strings.Join(version, "|"), test.index, test.fallback)
			if err != nil || limit != test.expected {
				t.Fatal("latest configured fallback altered", err)
			}
		}
		version := make([]string, 55)
		version[test.index] = "23"
		if limit, err := nativeMemberProfileLimit(strings.Join(version, "|"), test.index, test.fallback); err != nil || limit != 23 {
			t.Fatal("actual configured limit ignored", err)
		}
	}
}

func TestNativeMemberProfileHeadSourceRetainsExactOriginalBranchesAndStyle(t *testing.T) {
	for _, test := range []struct{ head, src string }{{"", "/bbs/head/64.gif"}, {"1.gif", "/bbs/head/1.gif"}, {"bbs/upload/p.gif", "/bbs/upload/p.gif"}, {"http://qzapp.qlogo.cn/a", "http://qzapp.qlogo.cn/a"}} {
		content, err := nativeMemberProfileHeadImageSource("/", test.head)
		if err != nil || !strings.Contains(content.HTML, `src="`+test.src+`"`) {
			t.Fatal("latest original image branch changed", err)
		}
		if strings.Contains(content.HTML, `style="max-width:320;max-height:320;"`) != (test.head != "") {
			t.Fatal("original avatar style removed or fabricated")
		}
	}
	content, err := nativeMemberProfileHeadImageSource("/", `p" onerror="bad`)
	if err != nil || strings.Contains(content.HTML, ` onerror="`) || !strings.Contains(content.HTML, "&#34;") {
		t.Fatal("head attribute was not escaped", err)
	}
	if _, err := nativeMemberProfileHeadImageSource("https://external.test/", "1.gif"); err == nil {
		t.Fatal("unbound HTTP prefix accepted")
	}
}

func TestNativeMemberProfileHeadUsesRealFrontendValidationWithoutStyleBypass(t *testing.T) {
	for _, head := range []string{"", "1.gif", "bbs/upload/a.gif", `p" onerror="bad`} {
		source, err := nativeMemberProfileHeadImageSource("/", head)
		if err != nil {
			t.Fatal(err)
		}
		_, validation := frontend.RenderBookViewContent(&source)
		actual, err := nativeMemberProfileHeadImage("/", head)
		if (err != nil) != (validation != nil) || err == nil && actual.HTML != source.HTML {
			t.Fatal("avatar hid an unsupported style or bypassed real inert validation", err, validation)
		}
	}
}

func TestNativeMemberProfileBackOnlyRetainsNativeSameOwnerContext(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "s"}
	for _, raw := range []string{"", "bbs/modifyuserinfo.aspx?siteid=1000&classid=0", "/bbs/modifyuserinfo.html?siteid=1000"} {
		back, err := nativeMemberProfileBack(raw, page, 0)
		if err != nil || !strings.HasPrefix(back, "/bbs/modifyuserinfo.html?") || strings.Contains(back, ".aspx") {
			t.Fatal("original back conversion lost", raw, back, err)
		}
	}
	for _, raw := range []string{"https://external.test/bbs/modifyuserinfo.html?siteid=1000", "//external.test/bbs/modifyuserinfo.html?siteid=1000", "/bbs/modifyuserinfo.html?siteid=9999", "/bbs/modifyuserinfo.html?siteid=1000&siteid=1000", "/bbs/modifyuserinfo.html?siteid=1000&password=secret", "/bbs/modifyuserinfo.html?siteid=1000&classid=9999", "/bbs/modifyuserinfo.html?siteid=1000&sid=other"} {
		if _, err := nativeMemberProfileBack(raw, page, 0); err == nil {
			t.Fatal("unsafe backURL accepted", raw)
		}
	}
	if _, err := nativeMemberProfileBack("", page, 3); err == nil {
		t.Fatal("recursive backURL depth bypassed")
	}
}

func TestNativeMemberProfileRemainingMissingDependenciesCannotProduceReceipt(t *testing.T) {
	for _, kind := range []frontend.MemberProfileEditorKind{frontend.MemberEditorNickname, frontend.MemberEditorAvatar, frontend.MemberEditorCard, frontend.MemberEditorFriends, frontend.MemberEditorDevice} {
		r := httptest.NewRequest(http.MethodGet, "http://example.test"+nativeMemberProfilePaths[string(kind)]+"?siteid=1000", nil)
		out, err := (NativeMemberProfileService{}).LoadMemberProfileEditorPage(context.Background(), r, kind)
		if err == nil || out.View.Form != nil || out.View.Receipt != nil || out.View.Identity != nil || out.View.Device != nil {
			t.Fatal("missing remaining dependencies fabricated a page", kind)
		}
	}
}

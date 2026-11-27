package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
)

func bookViewNavigationTarget(back string) string {
	return BookViewPath + "?" + url.Values{"siteid": {"1000"}, "classid": {"12"}, "id": {"101"}, "lpage": {"3"}, "return": {back}}.Encode()
}

func TestNativeBookViewReturnKeywordIsDataInDefaultAndCustom(t *testing.T) {
	keywords := []string{"Book_View.aspx", "literal &target=/old.aspx#fragment", "%252Easpx", "\u641c\u7d22 .ASPX"}
	for _, keyword := range keywords {
		back := BookListPath + "?" + url.Values{"siteid": {"1000"}, "classid": {"0"}, "action": {"search"}, "type": {"title"}, "key": {keyword}, "page": {"3"}, "getTotal": {"42"}}.Encode()
		for _, custom := range []bool{false, true} {
			view := bookViewRouteTestView()
			view.BodyLinks = []BookListLink{{Key: "content-next", Label: "Next content", URL: bookViewNavigationTarget(back)}}
			view.PreviousNext = []BookListLink{{Key: "next-post", Label: "Next actual post", URL: bookViewNavigationTarget(back)}}
			view.ReturnLinks = []BookListLink{{Key: "query", Label: "Return to actual query", URL: back}}
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			var body bytes.Buffer
			if err := RenderBookView(&body, view); err != nil {
				t.Fatalf("literal search keyword was treated as a target, custom=%v: %v", custom, err)
			}
			if !strings.Contains(body.String(), "Next content") || !strings.Contains(body.String(), "Return to actual query") || !strings.Contains(body.String(), "return=") {
				t.Fatal("validated return context was removed from the actual document")
			}
		}
	}
}

func TestNativeBookViewTypedReturnRejectsTargetsAndPrivateContext(t *testing.T) {
	valid := BookListPath + "?siteid=1000&classid=0&action=search&type=title&key=literal.aspx&page=3"
	if !bookViewReturnURL(valid, "1000") || layoutURLHasLegacyTarget(bookViewNavigationTarget(valid)) {
		t.Fatal("valid typed query rejected")
	}
	for _, back := range []string{
		"/bbs/book_list.aspx?siteid=1000&action=search&key=text",
		"/bbs/book_list%252Easpx?siteid=1000&action=search&key=text",
		"https://other.example/bbs/book_list.html?siteid=1000&action=search&key=text",
		"//other.example/bbs/book_list.html?siteid=1000&action=search&key=text",
		"/bbs/book_list.html?siteid=1001&action=search&key=literal.aspx",
		"/bbs/book_list.html?siteid=1000&siteid=1000&action=search&key=text",
		"/bbs/book_list.html?siteid=1000&action=search&key=one&key=two",
		"/bbs/book_list.html?siteid=1000&action=search&key=literal.aspx&sid=private",
		"/bbs/book_list.html?siteid=1000&action=search&key=literal.aspx&SiD=",
		"/bbs/book_list.html?siteid=1000&action=search&key=text&backurl=/old.aspx",
		"/bbs/book_list.html?siteid=1000&action=search&key=text&return=/old.html",
		"/bbs/book_list.html?siteid=1000&action=search&key=text&type=/old.aspx",
		"/bbs/book_list.html?siteid=1000&action=class&key=/old.aspx",
		"/bbs/book_list.html?siteid=1000&action=unknown&key=text",
		"/bbs/book_list.html?siteid=1000&action=search&key=%zz",
		"/bbs/book_list.html?siteid=1000&action=search&key=%FF",
		"/bbs/book_list.html?siteid=1000&action=search&key=text#other",
		"/bbs/book_list.html?siteid=1000&action=search&key=%0D%0Atext",
	} {
		if bookViewReturnURL(back, "1000") || !layoutURLHasLegacyTarget(bookViewNavigationTarget(back)) {
			t.Fatalf("unsafe typed return accepted: %s", back)
		}
	}
	for _, target := range []string{
		BookViewPath + "?siteid=1000&return=" + url.QueryEscape(valid) + "&return=" + url.QueryEscape(valid),
		BookViewPath + "?siteid=1000&return=" + url.QueryEscape(valid) + "&backurl=/old.aspx",
		"/other.html?siteid=1000&return=" + url.QueryEscape(valid),
	} {
		if !layoutURLHasLegacyTarget(target) {
			t.Fatal("typed return exemption expanded to an unrelated target")
		}
	}
}

func TestNativeBookViewTypedReturnSupportsLatestMode(t *testing.T) {
	valid := BookListPath + "?siteid=1000&classid=0&action=new&page=2&getTotal=25"
	if !bookViewReturnURL(valid, "1000") {
		t.Fatal("latest list return context rejected")
	}
}

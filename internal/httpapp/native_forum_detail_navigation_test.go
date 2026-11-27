package httpapp

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestNativeForumDetailReturnQueryRoundTrip(t *testing.T) {
	want := NativeForumReturnContext{SiteID: 1000, ClassID: 0, Page: 4, TotalHint: 50, Action: "search", SearchType: "title", SearchKey: "Book_View.aspx & ? = + % _", SID: "opaque+&=token"}
	link, err := NativeForumDetailURL(21, 8, want)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Path != "/bbs/view.html" || u.Query().Get("classid") != "8" || u.Query().Get("id") != "21" || u.Query().Get("lpage") != "4" || u.Query().Get("sid") != want.SID {
		t.Fatal("detail target lost its actual post scope")
	}
	got, err := ParseNativeForumReturnContext(u.Query().Get("return"), 1000)
	want.SID = ""
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("return lost the original root search, reserved keyword or page")
	}
	returnTarget, err := url.Parse(u.Query().Get("return"))
	if err != nil || returnTarget.Query().Has("sid") {
		t.Fatal("return target leaked SID")
	}
}

func TestNativeForumDetailReturnRejectsForeignAndMutatingTargets(t *testing.T) {
	for _, target := range []string{
		"https://fixture.example/bbs/book_list.html?siteid=1000",
		"//fixture.example/bbs/book_list.html?siteid=1000",
		"/bbs/book_list.aspx?siteid=1000", "/bbs/view.html?siteid=1000",
		"/bbs/book_list.html?siteid=2000", "/bbs/book_list.html?siteid=1000&siteid=1000",
		"/bbs/book_list.html?siteid=1000&buy=yes", "/bbs/book_list.html?siteid=1000&state=1",
		"/bbs/book_list.html?siteid=1000&page=1001", "/bbs/book_list.html?siteid=1000&classid=-1",
		"/bbs/book_list.html?siteid=1000&action=delete", "/bbs/book_list.html?siteid=1000#fragment",
		"/bbs/book_list.html?siteid=1000&key=%ZZ", "/bbs/book_list.html?siteid=1000&key=%0A",
		"/bbs/book_list.html?siteid=1000&getTotal=1000001",
	} {
		if _, err := ParseNativeForumReturnContext(target, 1000); err != ErrNativeForumNavigation {
			t.Fatal("invalid return navigation was accepted")
		}
	}
}

func TestNativeForumDetailReturnDefaultsAndMissingScope(t *testing.T) {
	context, err := ParseNativeForumReturnContext("/bbs/book_list.html?siteid=1000&classid=8", 1000)
	if err != nil || context.Page != 1 || context.TotalHint != 0 || context.ClassID != 8 {
		t.Fatal("return pagination defaults changed")
	}
	if _, err := ParseNativeForumReturnContext("/bbs/book_list.html", 1000); err != ErrNativeForumNavigation {
		t.Fatal("return context must explicitly bind the current site")
	}
	if _, err := NativeForumDetailURL(1, 0, context); err != ErrNativeForumNavigation {
		t.Fatal("post class must be supplied by the actual record")
	}
	if _, err := NativeForumDetailURL(0, 8, context); err != ErrNativeForumNavigation {
		t.Fatal("zero post identity was accepted")
	}
}

func TestNativeForumDetailReturnDoesNotActivateKeyword(t *testing.T) {
	context := NativeForumReturnContext{SiteID: 1000, ClassID: 8, Page: 2, Action: "search", SearchType: "content", SearchKey: "https://fixture.example/path.aspx?buy=yes&state=1"}
	link, err := context.URL()
	if err != nil || !strings.HasPrefix(link, "/bbs/book_list.html?") {
		t.Fatal("a literal search value became navigation")
	}
	got, err := ParseNativeForumReturnContext(link, 1000)
	if err != nil || got.SearchKey != context.SearchKey {
		t.Fatal("search value was mistaken for a legacy or mutating target")
	}
}

func TestNativeForumDetailReturnSupportsLatestMode(t *testing.T) {
	context := NativeForumReturnContext{SiteID: 1000, ClassID: 0, Page: 2, TotalHint: 25, Action: "new"}
	link, err := context.URL()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseNativeForumReturnContext(link, 1000)
	if err != nil || got.Action != "new" || got.Page != 2 || got.ClassID != 0 || got.TotalHint != 25 {
		t.Fatalf("latest return context = %+v, %v", got, err)
	}
}

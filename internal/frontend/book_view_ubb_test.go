package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
)

func TestBookViewUBBEditorRoundTrip(t *testing.T) {
	editor := bookViewAddTestView()
	back, help, home, err := BookViewUBBLinks(editor.SiteID, editor.ClassID, editor.Form.Page)
	if err != nil {
		t.Fatal(err)
	}
	editor.Tools[5].URL, editor.Tools[5].PendingReason = help, ""
	var buf bytes.Buffer
	if err := RenderBookViewAdd(&buf, editor); err != nil {
		t.Fatal(err)
	}
	linkCount := func(target string) int {
		t.Helper()
		count := 0
		for _, a := range bookViewAddTestElements(bookViewAddTestDOM(t, buf.String()), "a") {
			if nodeAttr(a, "href") == target {
				count++
			}
		}
		return count
	}
	if linkCount(help) != 1 {
		t.Fatal("editor does not link to guide")
	}
	guide, err := url.ParseRequestURI(help)
	if err != nil || guide.Path != BookViewUBBPath || guide.Query().Get("backurl") != back || strings.Contains(help, editor.SID) || strings.Contains(help, "csrf") {
		t.Fatal("unexpected guide URL", help, err)
	}
	ret, err := url.ParseRequestURI(back)
	if err != nil || ret.Path != BookViewAddPath || ret.Query().Get("classid") != editor.ClassID || ret.Query().Get("siteid") != editor.SiteID || ret.Query().Get("page") != editor.Form.Page {
		t.Fatal("wrong editor return", back, err)
	}
	buf.Reset()
	view := BookViewUBBView{PageContext: editor.PageContext, Back: back, Home: home, Page: editor.Form.Page, Money: "<site-currency>"}
	if err := renderBookViewUBB(&buf, view); err != nil {
		t.Fatal(err)
	}
	if linkCount(back) != 2 || linkCount(home) == 0 || !strings.Contains(buf.String(), "[buy=&lt;site-currency&gt;") || strings.Contains(buf.String(), "<site-currency>") {
		t.Fatal("missing guide navigation or escaped site currency")
	}
}

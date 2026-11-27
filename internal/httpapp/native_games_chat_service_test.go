package httpapp

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func chatWindowRequest(t *testing.T, query string) NativeWaBaoRequest {
	t.Helper()
	values, err := legacy.ParseRequestValues(query, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return NativeWaBaoRequest{Values: values, Filter: legacy.NativeMemberInputFilter{}}
}

func TestNativeGamesChatSitewideSuppliedCountSkipsRead(t *testing.T) {
	p := chatWindowRequest(t, "getTotal=27&page=2")
	calls := 0
	w, err := nativeGamesChatSourceWindow(p, 10, func() (int64, error) { calls++; return 999, nil })
	if err != nil || calls != 0 || w.Size != 10 || w.Total != 27 || w.Page != 2 {
		t.Fatalf("%+v %d %v", w, calls, err)
	}
}

func TestNativeGamesChatWindowPreservesBeforeFailure(t *testing.T) {
	p := chatWindowRequest(t, "getTotal=27&page=bad")
	w, err := nativeGamesChatSourceWindow(p, 7, func() (int64, error) { t.Fatal("unexpected count"); return 0, nil })
	if err == nil || w.Size != 7 || w.Total != 27 || w.Page != 1 {
		t.Fatalf("%+v %v", w, err)
	}
	p = chatWindowRequest(t, "getTotal=2147483648")
	w, err = nativeGamesChatSourceWindow(p, 5, func() (int64, error) { return 0, nil })
	if !errors.Is(err, legacy.ErrCLROverflow) || w.Size != 5 || w.Total != 0 {
		t.Fatalf("%+v %v", w, err)
	}
	w, err = nativeGamesChatSourceWindow(p, 2147483648, func() (int64, error) { return 0, nil })
	if !errors.Is(err, legacy.ErrCLROverflow) || w.Size != 10 {
		t.Fatalf("%+v %v", w, err)
	}
}

func TestNativeGamesChatClassIsModelOverridesBaseClampedSite(t *testing.T) {
	p := chatWindowRequest(t, "getTotal=5")
	p.resolved = &nativeMemberResolvedPage{class: &auth.ClassInfo{IsModel: 3}}
	w, err := nativeGamesChatSourceWindow(p, 0, func() (int64, error) { return 0, nil })
	if err != nil || w.Size != 3 {
		t.Fatalf("%+v %v", w, err)
	}
	p.resolved.class.IsModel = 0
	for _, size := range []int64{0, -1, -2147483649} {
		w, err = nativeGamesChatSourceWindow(p, size, func() (int64, error) { return 0, nil })
		if err != nil || w.Size != 1 {
			t.Fatalf("original base clamp size=%d: %+v %v", size, w, err)
		}
	}
}

func TestNativeGamesChatBackURLPreservesActoinAndDoubleEncoding(t *testing.T) {
	modern, err := nativeGamesChatEncodedBack("2", "1000", "0", "waBao")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := url.QueryUnescape(modern)
	if err != nil || raw != "/games/chat/book_re.html?actoin=class&siteid=1000&classid=0&id=waBao" || !strings.Contains(modern, "%2f") {
		t.Fatal(modern, raw, err)
	}
	form := url.Values{"backurl": {modern}}
	values, err := legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
	if err != nil || values.Form.Get("backurl").String() != modern {
		t.Fatal(values, err)
	}
	text, err := nativeGamesChatEncodedBack("1", "1000", "0", "waBao")
	raw, decode := url.QueryUnescape(text)
	if err != nil || decode != nil || !strings.Contains(raw, "?action=class&") || strings.Contains(raw, "nid=") {
		t.Fatal(text, raw, err, decode)
	}
}

func TestNativeGamesChatPaginationUsesNidNotId(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET(nativeGamesChatConversationPath, func(*gin.Context) {})
	service := &NativeGamesChatService{Bindings: NativeWaBaoBindings{Engine: engine}}
	q := url.Values{"action": {"class"}, "siteid": {"1000"}, "classid": {"0"}, "nid": {"waBao"}, "lpage": {""}, "getTotal": {"25"}}
	pager := nativeGamesChatPagination(service, NativeWaBaoRequest{Version: "2"}, auth.NativeWaBaoListWindow{Size: 10, Total: 25, Page: 2}, q)
	if pager == nil || !strings.Contains(pager.Template, `name="nid"`) || strings.Contains(pager.Template, `name="id"`) || pager.Values["parameter-nid"] != "waBao" || pager.Values["parameter-lpage"] != "" {
		t.Fatal(pager)
	}
	modern := nativeGamesChatPagination(service, NativeWaBaoRequest{Version: "3"}, auth.NativeWaBaoListWindow{Size: 10, Total: 25, Page: 2}, q)
	if modern == nil || len(modern.Lists["pages"]) != 3 || modern.Lists["pages"][1].Detail != "current" || strings.Contains(modern.Template, "onkeydown") || !strings.Contains(modern.Template, `style="display:inline"`) || !strings.Contains(modern.Template, `name="page"`) {
		t.Fatal(modern)
	}
}

func TestNativeGamesChatZeroCountKeepsDALPageAndSecondPagerClamp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET(nativeGamesChatConversationPath, func(*gin.Context) {})
	service := &NativeGamesChatService{Bindings: NativeWaBaoBindings{Engine: engine}}
	w, err := nativeGamesChatSourceWindow(chatWindowRequest(t, ""), 10, func() (int64, error) { return 0, nil })
	if err != nil || w.Page != 0 {
		t.Fatal(w, err)
	}
	pager := nativeGamesChatPagination(service, NativeWaBaoRequest{Version: "3"}, w, url.Values{"action": {"class"}, "siteid": {"1000"}, "classid": {"0"}, "nid": {"waBao"}, "lpage": {""}, "getTotal": {"0"}})
	if pager == nil || pager.Values["current"] != "1" || pager.Values["pages"] != "0" || pager.Values["next-value"] != "2" || len(pager.Lists["pages"]) != 0 || w.Page != 0 {
		t.Fatal(w, pager)
	}
}

func TestNativeGamesChatRawCommandDoesNotDecodeAgain(t *testing.T) {
	back, _ := nativeGamesChatEncodedBack("2", "1000", "0", "waBao")
	command := frontend.GamesChatPostCommand{SiteID: "1000", ClassID: "0", SID: "token", Action: "add", GameID: "waBao", Content: "  x  ", LPage: "", EncodedBackURL: back, SubmitName: "go", SubmitValue: "submit", Detailed: true, SubmitPresent: true}
	form := url.Values{"siteid": {"1000"}, "classid": {"0"}, "sid": {"token"}, "action": {"add"}, "nid": {"waBao"}, "content": {"  x  "}, "lpage": {""}, "backurl": {back}, "go": {"submit"}}
	values, err := legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if err = nativeGamesChatRawCommand(values.Form, command); err != nil {
		t.Fatal(err)
	}
	command.EncodedBackURL, _ = url.QueryUnescape(back)
	if err = nativeGamesChatRawCommand(values.Form, command); err == nil {
		t.Fatal("accepted second backurl decode")
	}
}

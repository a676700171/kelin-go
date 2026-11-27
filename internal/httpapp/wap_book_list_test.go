package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestBookListNewHTTPBindingUsesLiveRequestAndBaseFrame(t *testing.T) {
	s, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return legacy.TextFromString("one"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID = legacy.TextFromString("1000")
	contextGin, _ := gin.CreateTestContext(httptest.NewRecorder())
	contextGin.Request = httptest.NewRequest("POST", "/bbs/Book_List.aspx?siteid=1000&getTotal=77&sid=old", strings.NewReader("getTotal=19&page=2"))
	contextGin.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	filters, resolves, visits := 0, 0, 0
	h := NewWAPHomepageHTTP(contextGin, WAPHomepageHTTPOptions{RequestValue: func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
		filters++
		return auth.ReadWAPRequestValue(name, auth.WAPRequestValueFromValues(values, auth.WAPRequestValueSteps{
			Lower: legacy.CLRLowerZhCN, Numeric: auth.WAPRequestNumeric,
			ToHtm: func(value legacy.Text) (legacy.Text, error) { return value, nil },
		}))
	}})
	base := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	base.Page.Visit = func(value legacy.Text) error { visits++; return nil }
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return &repository.WAPBLLConnection{}, nil
	}}}
	p := f.bindBookListNew(context.Background(), s, h, base, auth.WAPBookListNewSteps{})
	if resolves != 0 || filters != 0 || visits != 0 {
		t.Fatal("binding invoked an original dependency")
	}
	for range 2 {
		value, err := p.RequestValue(legacy.TextFromString("getTotal"))
		if err != nil || value.String() != "19" {
			t.Fatalf("original form precedence: %v/%v", value, err)
		}
	}
	if filters != 2 {
		t.Fatal("repeated original request reads were memoized")
	}
	query, err := p.Query()
	if err != nil || query.String() != "bbs/book_list.aspx?siteid=1000&amp;getTotal=77&amp;getTotal=19&amp;page=2" {
		t.Fatalf("original URL: %v/%v", query, err)
	}
	s.SiteID = legacy.TextFromString("1001")
	query, err = p.Query()
	if err != nil || query.String() != "bbs/book_list.aspx?siteid=1000&amp;getTotal=77&amp;getTotal=19&amp;page=2" {
		t.Fatalf("query rewrote the original submitted site: %v/%v", query, err)
	}
	emptyContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	emptyContext.Request = httptest.NewRequest("GET", "/bbs/Book_List.aspx", nil)
	empty := f.bindBookListNew(context.Background(), s, NewWAPHomepageHTTP(emptyContext, WAPHomepageHTTPOptions{}), base, auth.WAPBookListNewSteps{})
	query, err = empty.Query()
	if err != nil || query.String() != "wapindex.aspx?siteid=1001" {
		t.Fatalf("empty query did not read the live site: %v/%v", query, err)
	}
	if err := p.Visit(legacy.TextFromString("original action")); err != nil || visits != 1 {
		t.Fatal("base visit callback not retained")
	}
	if p.ExceptionString != nil {
		t.Fatal("binding fabricated CLR exception serialization")
	}
}

func TestBookListPageHTTPBindingGuestClosedUsesOriginalTipAndNoProvider(t *testing.T) {
	s, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return legacy.TextFromString("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.ClassID = legacy.TextFromString("1000"), legacy.TextFromString("0")
	s.Class.SmallImg, s.Class.ParentID = legacy.TextFromString("1"), 19
	s.User = nil
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/bbs/book_list.aspx?action=new&siteid=1000&classid=0", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(_ legacy.RequestValues, _ legacy.Text) (legacy.Text, error) {
		return legacy.TextFromString("new"), nil
	}})
	stop, resolves, tips := errors.New("original tip terminates"), 0, 0
	base := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	base.Body.ShowTip = func(message, url legacy.Text) error {
		tips++
		if message.String() != "\u6b64\u680f\u76ee\u5df2\u5173\u95ed\uff01\u3010\u7248\u52a1\u3011\u2192\u3010\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u3011\u4e2d\u8bbe\u7f6e\u3002" || url.String() != "wapindex.aspx?siteid=1000&amp;classid=19" {
			t.Fatalf("changed original closed tip: %v/%v", message, url)
		}
		return stop
	}
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return &repository.WAPBLLConnection{}, nil
	}}}
	p := f.bindBookListPage(context.Background(), s, h, base, auth.WAPBookListPageSteps{})
	if err := auth.LoadWAPBookListPage(s, p); !errors.Is(err, stop) || tips != 1 || resolves != 0 {
		t.Fatalf("tip did not stop derived IO: %v/%d/%d", err, tips, resolves)
	}
	if s.Class.Introduce == nil || s.Class.DownTip == nil {
		t.Fatal("root clearing was skipped before the manager gate")
	}
	s.UserID = legacy.TextFromString("42")
	if _, err := p.IsManager(legacy.TextFromString("|00|01|"), legacy.TextFromString("")); err == nil {
		t.Fatal("unavailable culture adapter became manager success")
	}
}

func TestBookListNewBindingPropagatesRealResponseEndFromRequest(t *testing.T) {
	s, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return legacy.TextFromString("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.ClassID, s.Site = legacy.TextFromString("1000"), legacy.TextFromString("0"), auth.NewWAPUserModel()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/bbs/Book_List.aspx?action=new&siteid=1000", nil)
	var h *WAPHomepageHTTP
	h = NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(_ legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
		if name.String() != "getTotal" {
			t.Fatal("terminal getTotal read continued to a later request field", name)
		}
		return nil, h.End()
	}})
	if err := h.Write(legacy.TextFromString("original terminal output")); err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		return &repository.WAPBLLConnection{}, nil
	}}}
	p := f.bindBookListNew(context.Background(), s, h, auth.WAPHomepageSteps{}.WithUserModelAccessors(), auth.WAPBookListNewSteps{
		ExceptionString: func(error) (legacy.Text, error) {
			t.Fatal("Response.End was converted to a normal CLR error")
			return nil, nil
		},
	})
	p.Count = func(any, legacy.Text) (int32, error) { t.Fatal("forum Count followed Response.End"); return 0, nil }
	if err := auth.ShowWAPBookListNew(s, p); !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || s.ERROR.String() != "" || w.Body.String() != "original terminal output" {
		t.Fatal("terminal request was swallowed, serialized or appended to", err, s.ERROR, w.Body.String())
	}
}

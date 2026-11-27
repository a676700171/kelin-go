package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeGroupViewFixture struct {
	small        *auth.WAPSmallTypeList
	rows         *auth.WAPClassList
	total        int32
	constructors []string
	where        []string
}

func (f *nativeGroupViewFixture) GroupViewPageSteps(_ context.Context, instance legacy.Text) (auth.WAPToGroupViewPageSteps, error) {
	if instance.String() != "saved" {
		return auth.WAPToGroupViewPageSteps{}, auth.ErrWAPToGroupViewPending
	}
	owner := &struct{}{}
	return auth.WAPToGroupViewPageSteps{
		NewSmallTypeBLL: func(legacy.Text) (any, error) { f.constructors = append(f.constructors, "small"); return owner, nil },
		NewClassBLL:     func(legacy.Text) (any, error) { f.constructors = append(f.constructors, "class"); return owner, nil },
		GetSmallTypes: func(receiver any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
			if receiver != owner || size != 100 || page != 1 || total != 100 || direction != 0 || fields.String() != "*" || order.String() != "id" || where.String() != " siteid = 1000 and systype='card'" {
				return nil, auth.ErrWAPToGroupViewPending
			}
			return f.small, nil
		},
		GetListCount: func(receiver any, where legacy.Text) (int32, error) {
			if receiver != owner {
				return 0, auth.ErrWAPToGroupViewPending
			}
			f.where = append(f.where, where.String())
			return f.total, nil
		},
		GetListVo: func(receiver any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPClassList, error) {
			if receiver != owner || fields.String() != "*" || order.String() != "classid" || direction != 1 || total != int64(f.total) {
				return nil, auth.ErrWAPToGroupViewPending
			}
			f.where = append(f.where, where.String())
			return f.rows, nil
		},
	}, nil
}

func TestNativeGroupViewOriginalPageRereadsEmptyToIDAfterDefault(t *testing.T) {
	state, err := auth.NewWAPToGroupViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	state.SiteID, state.ClassID, state.Ver, state.Lang = legacy.TextFromString("1000"), legacy.TextFromString("0"), legacy.TextFromString("2"), legacy.TextFromString("0")
	state.Site = &auth.WAPUserModel{MaxPerPageDefault: 10}
	f := &nativeGroupViewFixture{}
	steps, err := f.GroupViewPageSteps(context.Background(), state.InstanceName)
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	steps.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		if key.String() == "toid" {
			reads++
		}
		return legacy.Text{}, nil
	}
	if err := auth.LoadWAPToGroupViewPage(state, steps); err != nil {
		t.Fatal(err)
	}
	if reads != 2 || state.ToID.String() != "" || state.ToIDName.String() != "\u6240\u6709\u8eab\u4efd(\u9664\u666e\u901a)" || !reflect.DeepEqual(f.constructors, []string{"small", "class"}) || f.where[0] != " userid=1000 and allowuser is not null and allowuser<>'' " {
		t.Fatal("source default or saved BLL order was normalized", state.ToIDName.String(), state.ToID.String(), f)
	}
}

func TestNativeGroupViewAuthOnlyFixtureUsesOriginalUserModelPageSize(t *testing.T) {
	state, err := auth.NewWAPToGroupViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	state.SiteID, state.ClassID, state.Ver, state.Lang = legacy.TextFromString("1000"), legacy.TextFromString("0"), legacy.TextFromString("2"), legacy.TextFromString("0")
	state.Site = &auth.WAPUserModel{MaxPerPageDefault: 17}
	f := &nativeGroupViewFixture{}
	steps, err := f.GroupViewPageSteps(context.Background(), state.InstanceName)
	if err != nil {
		t.Fatal(err)
	}
	if steps.SiteNumber != nil {
		t.Fatal("auth-only fixture replaced the original model accessor")
	}
	steps.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }
	getList := steps.GetListVo
	var queriedSize int64
	steps.GetListVo = func(receiver any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPClassList, error) {
		queriedSize = size
		return getList(receiver, size, page, where, fields, order, total, direction)
	}
	if err := auth.LoadWAPToGroupViewPage(state, steps); err != nil {
		t.Fatal(err)
	}
	if state.PageSize != 17 || queriedSize != 17 || !reflect.DeepEqual(f.constructors, []string{"small", "class"}) ||
		len(f.where) != 2 || f.where[0] != " userid=1000 and allowuser is not null and allowuser<>'' " {
		t.Fatal("original model paging was replaced by the constructor default", state.PageSize, queriedSize, f)
	}
}

func TestNativeGroupViewPagerUsesActualWMLResultThenNativeGETForm(t *testing.T) {
	state, err := auth.NewWAPToGroupViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	state.Ver, state.ToID = legacy.TextFromString("1"), legacy.TextFromString("7")
	state.Total, state.PageSize, state.CurrentPage = 30, 10, 2
	page := frontend.PageContext{SiteID: "1000", ClassID: "9"}
	markup, err := auth.WAPGetPageLink(state.Ver, legacy.TextFromString("0"), state.Total, state.PageSize, state.CurrentPage, nativeGroupViewPagerURL(state, page))
	if err != nil {
		t.Fatal(err)
	}
	content, err := nativeGroupViewPagerContent(markup, state, page, true)
	if err != nil || content == nil || !strings.Contains(content.Template, "<form") || strings.Contains(content.Template, "<anchor") || strings.Contains(content.Template, "<go") {
		t.Fatal("TEXT paging did not become independent native GET form", content, err)
	}
	found := map[string]bool{}
	for _, value := range content.Values {
		found[value] = true
	}
	for _, value := range []string{"1000", "9", "7", "30", "page", "getTotal", frontend.GroupViewPermissionPath} {
		if !found[value] {
			t.Fatal("actual paging field was lost", value, content.Values)
		}
	}
}

func TestNativeGroupViewModernPagingDoesNotEvaluateBraces(t *testing.T) {
	state, _ := auth.NewWAPToGroupViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	state.Ver = legacy.TextFromString("2")
	content, err := nativeGroupViewPagerContent(legacy.TextFromString(`<div class="showpage">{{bad}}<br/></div>`), state, frontend.PageContext{}, true)
	if err != nil || strings.Contains(content.Template, "{{bad}}") || content.Values["v1"] != "{{bad}}" {
		t.Fatal("formatter data became executable definition", content, err)
	}
}

func TestNativeGroupViewNameProjectionPreservesOrderedTextAndImages(t *testing.T) {
	out, err := NativeGroupViewClassNameDisplay(legacy.TextFromString(`A&amp;B<img src="/UploadFiles/1000/x.png" alt="icon"/>C`))
	if err != nil || len(out.Parts) != 3 || out.Parts[0].Text != "A&B" || out.Parts[1].Image == nil || out.Parts[1].Image.URL != "/UploadFiles/1000/x.png" || out.Parts[2].Text != "C" {
		t.Fatal("original display order was flattened", out, err)
	}
	if _, err := NativeGroupViewClassNameDisplay(legacy.TextFromString(`<script>bad</script>`)); err == nil {
		t.Fatal("unsupported raw class content was accepted")
	}
}

func TestNativeGroupViewUnknownErrorsAreNotRenderedAsOriginalSuccess(t *testing.T) {
	if _, err := nativeGroupViewExceptionText(errors.New("unqualified SQL failure")); !errors.Is(err, auth.ErrWAPToGroupViewPending) {
		t.Fatal("unknown SQL text was invented as CLR ERROR", err)
	}
	text, err := nativeGroupViewExceptionText(&nativeGroupViewInt32Overflow{})
	if err != nil || !strings.Contains(text.String(), "Int32") || strings.Contains(text.String(), "Int64") {
		t.Fatal("original site Convert.Int32 error was misattributed", text.String(), err)
	}
}

func TestNativeGroupViewFormPrecedenceAndDuplicateSearchValuesRemainOriginal(t *testing.T) {
	r := &http.Request{Method: http.MethodPost, URL: &url.URL{RawQuery: "toid=7&toid=8"}, Body: io.NopCloser(strings.NewReader("toid=9&toid=10")), Header: http.Header{"Content-Type": []string{"application/x-www-form-urlencoded"}}}
	values, err := nativeGroupViewValues(r)
	if err != nil {
		t.Fatal(err)
	}
	out, err := legacy.NativeMemberRequestValue(values, "toid", legacy.NativeMemberInputFilter{})
	if err != nil || out.String() != "9,10" {
		t.Fatal("source Form-first/comma-joining changed", out.String(), err)
	}
}

func TestNativeGroupViewLatestTEXTTailUsesActualSelectedLeaf(t *testing.T) {
	if out := NativeGroupViewLatestTextTail(); out == nil || len(out.Parts) != 0 {
		t.Fatal("latest empty GetVS leaf was replaced by old language/SID links", out)
	}
}

func TestNativeGroupViewProviderPreservesNativePageOnceAndNullState(t *testing.T) {
	pages, fixture, sessions, session := nativePageTestSource(t)
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_DelOnlineTime": "0", "InstanceName": "saved", "KL_ShowAllError": "0"})
	fixture.envelope.site.MaxPerPageDefault = 2
	fixture.class = &auth.ClassInfo{UserID: 1000, ClassID: 9, Name: "Actual column"}
	store := &nativeGroupViewFixture{small: &auth.WAPSmallTypeList{Rows: []*auth.WAPSmallTypeModel{{ID: 7, SubclassName: legacy.TextFromString("VIP")}, {ID: 7, SubclassName: legacy.TextFromString("VIP")}}}}
	service := NativeGroupViewPermissionService{Pages: pages, Sessions: sessions, Store: store, ClassName: NativeGroupViewClassNameDisplay, TextTail: NativeGroupViewLatestTextTail,
		ShowImg: func(value string) (*frontend.MyFileDisplayContent, error) {
			return &frontend.MyFileDisplayContent{Parts: []frontend.MyFileDisplayPart{{Text: value}}}, nil
		},
		Navigation: NativeIdentityDefinitionsNavigation{Installed: func(context.Context, string) (bool, error) { return true, nil }}}
	r, _ := nativePageRequest(t, frontend.GroupViewPermissionPath, true, "&classid=9&toid=7")
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	out, err := service.LoadGroupViewPermissionPage(context.Background(), r)
	if err != nil || out.Status != http.StatusOK || out.View.List == nil || fixture.profileReads != 1 || fixture.classReads != 1 || len(out.View.List.Definitions) != 2 || !out.View.List.RowsNull || out.View.List.Rows != nil || !reflect.DeepEqual(store.constructors, []string{"small", "class"}) {
		t.Fatal("provider reran base lifecycle or collapsed duplicate/null lists", out, err, fixture.profileReads, fixture.classReads)
	}
	if out.View.List.Search.Method != http.MethodPost || out.View.List.Search.ActionURL != r.URL.RequestURI() || len(out.View.List.Search.HiddenFields) != 4 {
		t.Fatal("modern typo current-URL POST search changed", out.View.List.Search)
	}
}

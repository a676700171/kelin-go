package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func expectedSitePreview(t *testing.T, list []*auth.WAP2StyleModel, site, sid, domain, enabled legacy.Text) legacy.Text {
	t.Helper()
	raw := readAdminPreviewOriginal(t, "SitePreview")
	blocks := regexp.MustCompile(`(?s)<%.*?%>`).FindAllIndex(raw, -1)
	if len(blocks) != 14 {
		t.Fatal("original SitePreview server block count changed")
	}
	out := legacy.Text{}
	appendBytes := func(start, end int) {
		text, err := legacy.DecodeBytes(raw[start:end], "cp936")
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, text...)
	}
	appendBytes(blocks[1][1], blocks[2][0])
	for i, value := range []legacy.Text{nil, site, sid, domain, domain} {
		out = append(out, value...)
		appendBytes(blocks[i+2][1], blocks[i+3][0])
	}
	cache := legacy.TextFromString("\u5173\u95ed\u4e2d")
	if enabled.String() == "1" {
		cache = legacy.TextFromString("\u5f00\u542f\u4e2d")
	}
	out = append(out, cache...)
	appendBytes(blocks[7][1], blocks[8][0])
	for _, model := range list {
		appendBytes(blocks[8][1], blocks[9][0])
		id, err := legacy.FormatCLRMembershipInt64ZhCN(model.ID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, id...)
		appendBytes(blocks[9][1], blocks[10][0])
		if model.StyleType == 1 {
			out = append(out, legacy.TextFromString("selected")...)
		}
		appendBytes(blocks[10][1], blocks[11][0])
		name := model.StyleName
		if len(name) > 6 {
			name = name[:6]
		}
		out = append(out, name...)
		appendBytes(blocks[11][1], blocks[12][0])
		if model.StyleType == 1 {
			out = append(out, legacy.TextFromString("\u221a")...)
		}
		appendBytes(blocks[12][1], blocks[13][0])
	}
	appendBytes(blocks[13][1], len(raw))
	return out
}

func TestSitePreviewOriginalRawTemplateAndOptions(t *testing.T) {
	page, err := originalSitePreviewTemplate()
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range [][]*auth.WAP2StyleModel{nil, {}, {
		{ID: 10, StyleType: 1, StyleName: legacy.TextFromString("\u4e00\u4e8c\u4e09\u56db\u4e94\u516d\u4e03")},
		{ID: -10, StyleType: 0, StyleName: append(legacy.TextFromString("12345"), 0xd83d, 0xde42)},
		{ID: 0, StyleType: -1, StyleName: legacy.TextFromString("<%raw%>")},
	}} {
		for _, enabled := range []legacy.Text{nil, legacy.TextFromString("1"), legacy.TextFromString("0")} {
			out := legacy.Text{}
			var trace []string
			site, sid, domain := legacy.TextFromString("1000"), legacy.TextFromString("raw'&<%SID%>"), legacy.TextFromString("raw&<%Domain%>")
			err := page.Render(list, SitePreviewRenderSteps{
				SetReflashJump: func(value legacy.Text) error { trace = append(trace, "session:"+value.String()); return nil },
				SiteID:         func() (legacy.Text, error) { trace = append(trace, "site"); return site, nil },
				SID:            func() (legacy.Text, error) { trace = append(trace, "sid"); return sid, nil },
				MyDomain:       func() (legacy.Text, error) { trace = append(trace, "domain"); return domain, nil },
				CacheEnabled:   func() (legacy.Text, error) { trace = append(trace, "cache"); return enabled, nil },
				Write:          func(value legacy.Text) error { out = append(out, value...); return nil },
			})
			if err != nil || !reflect.DeepEqual(out, expectedSitePreview(t, list, site, sid, domain, enabled)) || !reflect.DeepEqual(trace, []string{"session:eidt", "site", "sid", "domain", "domain", "cache"}) {
				t.Fatal("SitePreview original static bytes/options/evaluation order differ", err, trace)
			}
		}
	}
}

func TestSitePreviewOriginalNullStyleNameStopsDuringRender(t *testing.T) {
	page, err := originalSitePreviewTemplate()
	if err != nil {
		t.Fatal(err)
	}
	out := legacy.Text{}
	empty := func() (legacy.Text, error) { return legacy.Text{}, nil }
	err = page.Render([]*auth.WAP2StyleModel{{ID: 5, StyleType: 1}}, SitePreviewRenderSteps{
		SetReflashJump: func(legacy.Text) error { return nil }, SiteID: empty, SID: empty, MyDomain: empty, CacheEnabled: empty,
		Write: func(value legacy.Text) error { out = append(out, value...); return nil },
	})
	if !errors.Is(err, legacy.ErrCLRNullString) || !strings.Contains(out.String(), `<option value ="5" selected>`) || strings.Contains(out.String(), `name="preview1"`) {
		t.Fatal("null style_name was clamped or failed at a different prefix", err)
	}
}

func TestSitePreviewHTTPManagerAndSavedStyleOwner(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	runtime.WAPCache = NewWAPCacheRuntime(runtime.WAPSettings, runtime.WAPBLL, runtime.Now, runtime.Culture)
	session, _, err := runtime.Sessions.Open(nil)
	if err != nil || !session.SetString("Cache:ManagerLvl", "00") || !session.SetString("Cache:Domain", "raw.example") || !session.SetString("Cache:SID", "original-sid") {
		t.Fatal(err)
	}
	query := "SELECT `ID`,`siteid`,`style`,`style_type`,`style_name`,`create_user`,`create_time`,`rank`,`style_color`,`isSystem` FROM `wap2_style` WHERE 1=1 AND `siteid`=? AND `isSystem`<>1 ORDER BY `rank` ASC"
	mock.ExpectQuery(query).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"ID", "siteid", "style", "style_type", "style_name", "create_user", "create_time", "rank", "style_color", "isSystem"}).AddRow(7, 1000, "raw-css", 1, "\u4e2d\u6587\u6837\u5f0f", 1000, "2011-05-01 00:00:00", 3, "yellow", 0))
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/Admin/SitePreview.aspx?siteid=9999", nil)
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	h, recorder := homepageHTTPForTest(request, WAPHomepageHTTPOptions{})
	err = runtime.ServeSitePreview(h.context)
	if err != nil || recorder.Code != 200 || !strings.Contains(recorder.Body.String(), `<option value ="7" selected>`) || !strings.Contains(recorder.Body.String(), "http://raw.example") {
		t.Fatal("SitePreview original flow/render failed", err, recorder.Code)
	}
	if jump, ok := session.GetString("reflashJump"); !ok || jump != "eidt" {
		t.Fatal("original render-time reflashJump write missing")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

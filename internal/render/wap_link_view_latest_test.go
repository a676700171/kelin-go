package render

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type linkViewLatestResponse struct {
	body   strings.Builder
	events *[]string
}

func (r *linkViewLatestResponse) WriteObject(b *auth.WAPTextBuffer) error {
	*r.events = append(*r.events, "object:"+b.Text.String())
	r.body.WriteString(b.Text.String())
	return nil
}
func (r *linkViewLatestResponse) WriteString(v legacy.Text) error {
	*r.events = append(*r.events, "write:"+v.String())
	r.body.WriteString(v.String())
	return nil
}
func (r *linkViewLatestResponse) End() error { *r.events = append(*r.events, "end"); return nil }

func linkViewLatestFixture() (*auth.WAPLinkViewState, WAPLinkViewRenderSteps, *linkViewLatestResponse, *[]string) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkViewState(x("saved"))
	s.Ver = x("2")
	s.SiteID, s.ClassID, s.ID, s.SID = x("1000"), x("8"), x("73"), x("sid")
	s.Action, s.LPage, s.HTTPStart = x("class"), x("3"), x("/native/")
	s.LinkPaths = auth.WAPLinkPagePaths{List: "link/list.html", View: "link/view.html", Go: "link/go.html", Vote: "link/vote.html", Home: "/"}
	s.Class = &auth.WAPClassModel{Position: x("left"), SmallImg: x("||||||||||||0")}
	s.Book = &auth.WAPLinkModel{ID: 73, Title: x("A site"), Pub: x("https://example.test"), Content: x("intro"), Click: 7, Re: 9, SmallType: 2, File: x("a.png||b.jpg|")}
	s.Ad = &auth.WAPAdShowModel{ThreeShowTop: x("TOP-AD"), ThreeShowDown: x("DOWN-AD")}
	s.ERROR = x("ERROR")
	events := []string{}
	response := &linkViewLatestResponse{events: &events}
	p := WAPLinkViewRenderSteps{LatestHTML: true, LatestConfig: func(classID legacy.Text) (WAPLinkViewLatestConfig, error) {
		if classID.String() != "8" {
			return WAPLinkViewLatestConfig{}, errors.New("wrong class")
		}
		return WAPLinkViewLatestConfig{Buju2: x("0")}, nil
	},
		WAPBookLockRenderSteps: WAPBookLockRenderSteps{GetLang: func(v legacy.Text) (legacy.Text, error) { return v, nil }, Response: func() (func(legacy.Text) error, error) {
			*response.events = append(*response.events, "response")
			return response.WriteString, nil
		}, Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
			*response.events = append(*response.events, "convert")
			return v, nil
		}, WEB: func(legacy.Text) (legacy.Text, error) {
			*response.events = append(*response.events, "web")
			return x(""), nil
		}, Clear: func() error { *response.events = append(*response.events, "clear"); response.body.Reset(); return nil }, End: func() error { return response.End() }},
		TopObject: func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			*response.events = append(*response.events, "top")
			return &auth.WAPTextBuffer{Text: x("TOP|")}, nil
		},
		DownObject: func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			*response.events = append(*response.events, "down")
			return &auth.WAPTextBuffer{Text: x("|DOWN")}, nil
		},
		ObjectResponse: func() (auth.WAPMessageResponse, error) { return response, nil },
		Manager:        func() (bool, error) { *response.events = append(*response.events, "manager"); return false, nil },
		ArrayPart: func(_ legacy.Text, index int64) (legacy.Text, error) {
			if index == 3 {
				return x("0"), nil
			}
			if index == 11 {
				return x("0"), nil
			}
			return nil, nil
		},
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN, VS: func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil },
		IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
	return s, p, response, &events
}

func TestRenderWAPLinkViewLatestNormalGalleryFullPage(t *testing.T) {
	s, p, response, _ := linkViewLatestFixture()
	s.ShowLink = legacy.TextFromString("1")
	ended, err := RenderWAPLinkView(s, p)
	if ended || err != nil {
		t.Fatal(ended, err)
	}
	got := response.body.String()
	ordered := []string{"TOP|", "TOP-AD<!--web--><div class=\"subtitle\">A site</div><div class=\"content\">", "slideBox", "/link/a.png", "/link/b.jpg", "<b>网站地址</b>:https://example.test<br/><b>网站简介</b>:intro", "<br/><b>点击次数</b>:7<br/><b>链入次数</b>:9<br/>", "得票数", "<form name=\"gt\"", "<div class=\"bt1\">", "</div></div>", "DOWN-AD", "<div class=\"btBox\"><div class=\"bt2\">", "&amp;page=3\">返回上级", "&amp;classid=0\">返回首页", "ERROR|DOWN"}
	cursor := 0
	for _, part := range ordered {
		i := strings.Index(got[cursor:], part)
		if i < 0 {
			t.Fatalf("full HTML order missing/out of order %q at %d: %s", part, i, got)
		}
		cursor += i + len(part)
	}
	if strings.Contains(got, "/link//") || strings.Contains(got, "<li></li>") {
		t.Fatal("empty gallery items were not omitted", got)
	}
	if strings.Contains(got, "&amp;sid=") || !strings.Contains(got, `name="sid" value="sid"`) {
		t.Fatal("navigation adds SID or vote form lost its original SID field", got)
	}
}

func TestRenderWAPLinkViewLatestVoteBreakIsConditional(t *testing.T) {
	for _, show := range []bool{false, true} {
		s, p, response, _ := linkViewLatestFixture()
		p.ArrayPart = func(legacy.Text, int64) (legacy.Text, error) {
			if show {
				return legacy.TextFromString("0"), nil
			}
			return legacy.TextFromString("1"), nil
		}
		if _, err := RenderWAPLinkView(s, p); err != nil {
			t.Fatal(err)
		}
		body := response.body.String()
		if show {
			if !strings.Contains(body, "<b>网站简介</b>:intro<br/><b>得票数</b>") || !strings.Contains(body, "\"/><br/><br/><div class=\"bt1\">") {
				t.Fatal(body)
			}
		} else if !strings.Contains(body, "<b>网站简介</b>:intro<div class=\"bt1\">") || strings.Contains(body, "<form") {
			t.Fatal("hidden vote emitted a break or form", body)
		}
	}
}

func TestRenderWAPLinkViewLatestNilWEBClearsBeforeNullReplace(t *testing.T) {
	s, p, response, events := linkViewLatestFixture()
	p.WEB = func(legacy.Text) (legacy.Text, error) { *events = append(*events, "web-nil"); return nil, nil }
	ended, err := RenderWAPLinkView(s, p)
	if ended || !errors.Is(err, legacy.ErrCLRNullString) || response.body.Len() != 0 {
		t.Fatal(ended, err, response.body.String())
	}
	joined := strings.Join(*events, "|")
	if !strings.Contains(joined, "web-nil|response|clear|response") || strings.Contains(joined, "convert") || strings.Contains(joined, "|end") || strings.Contains(joined, "|down") {
		t.Fatal("nil WEB order differs from Clear -> Replace(null)", *events)
	}
}

func TestRenderWAPLinkViewLatestWechatAndEmptyFileEdge(t *testing.T) {
	s, p, response, _ := linkViewLatestFixture()
	p.LatestConfig = func(legacy.Text) (WAPLinkViewLatestConfig, error) {
		return WAPLinkViewLatestConfig{Buju2: legacy.TextFromString("1")}, nil
	}
	s.Book.File = legacy.TextFromString(" qr.png ||x.jpg|")
	s.Book.Content = legacy.TextFromString("desc→wx-9→tail")
	ended, err := RenderWAPLinkView(s, p)
	if ended || err != nil {
		t.Fatal(ended, err)
	}
	got := response.body.String()
	for _, want := range []string{`href="/link/qr.png"`, `href="/link/x.jpg"`, `<b>微信号</b>:<b>wx-9</b><br/>`, `<b>微信地址</b>:<a href="https://example.test">点击</a>`, `<b>网站简介</b>:desc`, `<div class="bt1">`} {
		if !strings.Contains(got, want) {
			t.Fatalf("wechat page missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "slideBox") || strings.Contains(got, "<li>") {
		t.Fatal("wechat branch entered TouchSlide", got)
	}
	s, p, response, _ = linkViewLatestFixture()
	p.LatestConfig = func(legacy.Text) (WAPLinkViewLatestConfig, error) {
		return WAPLinkViewLatestConfig{Buju2: legacy.TextFromString("1")}, nil
	}
	s.Book.File = legacy.Text{}
	s.Book.Content = legacy.TextFromString("desc")
	if _, err := RenderWAPLinkView(s, p); err != nil {
		t.Fatal(err)
	}
	got = response.body.String()
	if !strings.Contains(got, "<b>微信号</b>:<b></b>") || !strings.Contains(got, "<b>网站简介</b>:desc") {
		t.Fatal("empty file/content split differs", got)
	}
}

func TestRenderWAPLinkViewLatestWEBReplacementClearWriteEndOrder(t *testing.T) {
	s, p, response, events := linkViewLatestFixture()
	p.LatestConfig = func(legacy.Text) (WAPLinkViewLatestConfig, error) {
		return WAPLinkViewLatestConfig{Buju2: legacy.TextFromString("0")}, nil
	}
	p.WEB = func(legacy.Text) (legacy.Text, error) {
		*events = append(*events, "web")
		return legacy.TextFromString("<web>[view]</web>"), nil
	}
	p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		*events = append(*events, "WEB-CONVERT")
		return legacy.TextFromString("C{" + v.String() + "}"), nil
	}
	ended, err := RenderWAPLinkView(s, p)
	if err != nil || !ended {
		t.Fatal(ended, err)
	}
	// Response.Clear drops the buffered top object before WEB output.
	if !strings.HasPrefix(response.body.String(), "C{<web><!--web--><div class=\"subtitle\">A site</div><div class=\"content\">") || !strings.HasSuffix(response.body.String(), "</div></div></web>}") || strings.Contains(response.body.String(), "DOWN-AD") || strings.Contains(response.body.String(), "TOP|") {
		t.Fatal(response.body.String())
	}
	wantTail := []string{"web", "response", "clear", "response", "WEB-CONVERT", "write:C{", "response", "end"}
	cursor := 0
	for _, event := range *events {
		if cursor >= len(wantTail) {
			break
		}
		if event == wantTail[cursor] || wantTail[cursor] == "write:C{" && strings.HasPrefix(event, "write:C{") {
			cursor++
		}
	}
	if cursor != len(wantTail) {
		t.Fatal("WEB response/clear/end order", *events)
	}
}

func TestRenderWAPLinkViewLatestEmptyModeAndCustomDownLink(t *testing.T) {
	for _, value := range []legacy.Text{nil, legacy.Text{}} {
		s, p, response, _ := linkViewLatestFixture()
		p.LatestConfig = func(legacy.Text) (WAPLinkViewLatestConfig, error) {
			return WAPLinkViewLatestConfig{Buju2: value}, nil
		}
		s.DownLink = legacy.TextFromString("<custom-down/>")
		ended, err := RenderWAPLinkView(s, p)
		if ended || err != nil {
			t.Fatal(ended, err)
		}
		got := response.body.String()
		if !strings.Contains(got, "slideBox") || !strings.Contains(got, "DOWN-AD<custom-down/>ERROR") || strings.Contains(got, "class=\"btBox\"") {
			t.Fatal("empty slot 11 or custom downLink changed source default", got)
		}
	}
}

func TestRenderWAPLinkViewLatestMissingConfigAndNilFileErrors(t *testing.T) {
	s, p, response, _ := linkViewLatestFixture()
	p.LatestConfig = nil
	if ended, err := RenderWAPLinkView(s, p); ended || !errors.Is(err, auth.ErrWAPLinkPending) || response.body.Len() != 0 {
		t.Fatal(ended, err, response.body.String())
	}
	s, p, response, _ = linkViewLatestFixture()
	s.Book.File = nil
	if ended, err := RenderWAPLinkView(s, p); ended || !errors.Is(err, legacy.ErrCLRNullString) || response.body.String() != "TOP|" {
		t.Fatal(ended, err, response.body.String())
	}
	s, p, response, _ = linkViewLatestFixture()
	fault := errors.New("slot helper failed")
	p.LatestConfig = func(legacy.Text) (WAPLinkViewLatestConfig, error) { return WAPLinkViewLatestConfig{}, fault }
	if _, err := RenderWAPLinkView(s, p); err != fault {
		t.Fatal(err)
	}
}

func TestRenderWAPLinkViewLatestDefaultAndWMLOptOut(t *testing.T) {
	s, p, response, _ := linkViewLatestFixture()
	p.LatestHTML = false
	if ended, err := RenderWAPLinkView(s, p); ended || err != nil {
		t.Fatal(ended, err)
	}
	got := response.body.String()
	if !strings.Contains(got, `<div class="title">A site</div>`) || strings.Contains(got, "<!--web-->") || strings.Contains(got, "slideBox") {
		t.Fatal("latest branch leaked into default legacy renderer", got)
	}
	s, p, response, _ = linkViewLatestFixture()
	s.Ver = legacy.TextFromString("1")
	p.LatestHTML = true
	p.LatestConfig = nil
	s.Class.SmallImg = legacy.TextFromString("|||1")
	p.ArrayPart = func(legacy.Text, int64) (legacy.Text, error) { return legacy.TextFromString("1"), nil }
	if ended, err := RenderWAPLinkView(s, p); ended || err != nil {
		t.Fatal(ended, err)
	}
	got = response.body.String()
	if !strings.Contains(got, "<p align=\"left\">") || !strings.Contains(got, "<b>网站简介</b>") || strings.Contains(got, "<!--web-->") || strings.Contains(got, "slideBox") {
		t.Fatal("HTML opt-in entered WML branch", got)
	}
}

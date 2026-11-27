package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookListTemplateBLL struct {
	get func(int64, int64) (*auth.WAPWebTemplateModel, error)
}

func (b *bookListTemplateBLL) GetModel(site, column int64) (*auth.WAPWebTemplateModel, error) {
	return b.get(site, column)
}

func TestBookListRenderBindingRetainsLiveBaseTemplateAndWML(t *testing.T) {
	text := legacy.TextFromString
	s := &auth.WAPBookListState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.Ver, s.SiteID, s.CS, s.ClassID = text("3"), text("1000"), text("web"), text("0")
	ctx := context.WithValue(context.Background(), struct{}{}, "request-owner")
	model := &auth.WAPWebTemplateModel{HTML3View: text("early"), Config3View: text("<head></head>"), HTML4View: text("WRONG-VERSION")}
	owner := &bookListTemplateBLL{}
	events := []string{}
	owner.get = func(site, column int64) (*auth.WAPWebTemplateModel, error) {
		events = append(events, "lookup")
		if site != 2000 || column != 0 || ctx.Value(struct{}{}) != "request-owner" {
			t.Fatal("base provider/context or captured column changed", site, column)
		}
		s.ClassID = text("99")
		return model, nil
	}
	base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPUserModelAccessors()}, Page: auth.WAPLiveIndexSteps{
		WebTemplate: &auth.WAPLiveIndexWebSteps{
			OpenWeb: func() (legacy.Text, error) { events = append(events, "open"); return text("1"), nil },
			Template: auth.WAPWebTemplateSteps{
				Config: func(name legacy.Text) (legacy.Text, error) {
					events = append(events, "config")
					if name.String() != "InstanceName" {
						t.Fatal("wrong base setting")
					}
					s.SiteID = text("2000")
					return text("saved-provider"), nil
				},
				NewBLL: func(instance legacy.Text) (auth.WAPWebTemplateBLL, error) {
					events = append(events, "factory")
					if instance.String() != "saved-provider" {
						t.Fatal("provider changed")
					}
					return owner, nil
				},
				Factory: func(legacy.Text) error { t.Fatal("base NewBLL downgraded to old factory"); return nil },
				Lookup: func(int64, int64) (*auth.WAPWebTemplateModel, error) {
					t.Fatal("base BLL owner replaced by global lookup")
					return nil, nil
				},
				CSS: func(site, css legacy.Text) (legacy.Text, error) {
					events = append(events, "css")
					if site.String() != "2000" || css.String() != "web" {
						t.Fatal("CSS frame snapshot")
					}
					s.Ver = text("4")
					model.Config3View, model.HTML3View = text("<head>late</head>"), text("late3")
					return text("<style>original</style>"), nil
				},
				IndexOf: func(source, value legacy.Text) (int, error) {
					events = append(events, "index")
					return strings.Index(source.String(), value.String()), nil
				},
			},
			Charge: func(legacy.Text, legacy.Text, legacy.Text) error {
				t.Fatal("base list entered derived charge")
				return nil
			},
			Query: func() (legacy.Text, error) { t.Fatal("base list entered derived Query"); return nil, nil },
			Path:  func(legacy.Text) error { t.Fatal("base list entered derived Path"); return nil },
		},
	}}
	w := s.WML
	base.Page.Top = func(title legacy.Text, got *auth.WAPWMLContext) (legacy.Text, error) {
		if got != w || title.String() != "title" {
			t.Fatal("Top copied WML")
		}
		return nil, nil
	}
	base.Page.Down = func(got *auth.WAPWMLContext) (legacy.Text, error) {
		if got != w {
			t.Fatal("Down copied WML")
		}
		return text("tail"), nil
	}
	base.Page.Convert = func(value legacy.Text, got *auth.WAPWMLContext) (legacy.Text, error) {
		if got != w {
			t.Fatal("ToWML copied WML")
		}
		return append(value, text("[converted]")...), nil
	}
	p := (LegacyFlow{}).bindBookListRender(ctx, s, nil, base, auth.WAPBookListRenderSteps{})
	if len(events) != 0 || s.SiteID.String() != "1000" || s.WML != w {
		t.Fatal("binder executed dependencies")
	}
	got, err := p.WebList(text("0"))
	if err != nil || got.String() != "<head>late<style>original</style></head>late3</body></html>" || !reflect.DeepEqual(events, []string{"open", "config", "factory", "lookup", "css", "index"}) {
		t.Fatal("live base list changed", got, err, events)
	}
	if head, err := p.Top(text("title"), w); err != nil || head == nil || *head == nil || len(*head) != 0 {
		t.Fatal("empty successful Top became null builder", head, err)
	}
	if tail, err := p.Down(w); err != nil || tail == nil || tail.String() != "tail" {
		t.Fatal("Down owner/output", tail, err)
	}
	if result, err := p.Convert(text("body"), w); err != nil || result.String() != "body[converted]" {
		t.Fatal("ToWML owner/output", result, err)
	}
}

func TestBookListRenderBindingPendingAndTerminalDoNotBecomeSuccess(t *testing.T) {
	text := legacy.TextFromString
	s := &auth.WAPBookListState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.Ver, s.SiteID, s.ClassID = text("3"), text("1000"), text("7")
	p := (LegacyFlow{}).bindBookListRender(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookListRenderSteps{})
	if got, err := p.WebList(text("7")); got != nil || !errors.Is(err, auth.ErrWAPWebTemplatePending) {
		t.Fatal("missing template invented", got, err)
	}
	if response, err := p.Response(); response != nil || !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("missing Response invented", response, err)
	}
	if err := p.LiteralWrite(text("tail")); !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("missing literal transport invented", err)
	}
	for _, failure := range []error{auth.ErrWAPWebTemplatePending, ErrWAPHomepageResponseEnded, errors.New("original failure")} {
		base := auth.WAPHomepageSteps{Page: auth.WAPLiveIndexSteps{WebTemplate: &auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return nil, failure }},
			Top:     func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, failure },
			Down:    func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, failure },
			Convert: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, failure },
		}}
		p := (LegacyFlow{}).bindBookListRender(context.Background(), s, nil, base, auth.WAPBookListRenderSteps{})
		if value, err := p.WebList(text("7")); value != nil || err != failure {
			t.Fatal("template swallowed failure", value, err)
		}
		if value, err := p.Top(text(""), s.WML); value != nil || err != failure {
			t.Fatal("Top swallowed failure", value, err)
		}
		if value, err := p.Down(s.WML); value != nil || err != failure {
			t.Fatal("Down swallowed failure", value, err)
		}
		if value, err := p.Convert(text(""), s.WML); value != nil || err != failure {
			t.Fatal("ToWML swallowed failure", value, err)
		}
	}
}

func TestBookListRenderBindingPreservesExplicitOverridesAndTransport(t *testing.T) {
	text := legacy.TextFromString
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "http://site.test/bbs/book_list.aspx?siteid=1000", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := &auth.WAPBookListState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	marker := errors.New("explicit-bound-owner")
	p := auth.WAPBookListRenderSteps{
		WebList:     func(legacy.Text) (legacy.Text, error) { return nil, marker },
		Top:         func(legacy.Text, *auth.WAPWMLContext) (*legacy.Text, error) { return nil, marker },
		Down:        func(*auth.WAPWMLContext) (*legacy.Text, error) { return nil, marker },
		Convert:     func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, marker },
		VS:          func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, marker },
		WMLManager:  func(legacy.Text, legacy.Text) (bool, error) { return false, marker },
		HTMLManager: func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, marker },
		Model:       auth.WAPBodyUserSteps{UserText: func(any, string) (legacy.Text, error) { return nil, marker }},
	}
	p = (LegacyFlow{}).bindBookListRender(context.Background(), s, h, auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPUserModelAccessors()}}, p)
	if _, err := p.WebList(nil); err != marker {
		t.Fatal("WebList override lost")
	}
	if _, err := p.Top(nil, nil); err != marker {
		t.Fatal("Top override lost")
	}
	if _, err := p.Down(nil); err != marker {
		t.Fatal("Down override lost")
	}
	if _, err := p.Convert(nil, nil); err != marker {
		t.Fatal("Convert override lost")
	}
	if _, err := p.VS(nil); err != marker {
		t.Fatal("VS override lost")
	}
	if _, err := p.WMLManager(nil, nil); err != marker {
		t.Fatal("WML manager override lost")
	}
	if _, err := p.HTMLManager(nil, nil, nil); err != marker {
		t.Fatal("HTML manager override lost")
	}
	if _, err := p.Model.UserText(nil, "managerlvl"); err != marker {
		t.Fatal("model override lost")
	}
	r, err := p.Response()
	if err != nil || r == nil || h.committed || h.ended {
		t.Fatal("Response getter committed output", r, err)
	}
	if r2, _ := p.Response(); r2 != r {
		t.Fatal("Response owner changed")
	}
	if err := r.Write(text("discarded")); err != nil {
		t.Fatal(err)
	}
	if err := r.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteBuilder(nil); err != nil {
		t.Fatal(err)
	}
	body := text("body")
	if err := r.WriteBuilder(&body); err != nil {
		t.Fatal(err)
	}
	if err := p.LiteralWrite(text("\r\n")); err != nil {
		t.Fatal(err)
	}
	if err := r.End(); !errors.Is(err, ErrWAPHomepageResponseEnded) || recorder.Body.String() != "body\r\n" {
		t.Fatal("transport clear/object/literal/end differs", err, recorder.Body.String())
	}
	if err := p.LiteralWrite(text("later")); !errors.Is(err, ErrWAPHomepageResponseEnded) {
		t.Fatal("terminal accepted literal", err)
	}
}

package httpapp

import (
	"context"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type registrationBindingBody struct{ reads int }

func (b *registrationBindingBody) Read([]byte) (int, error) { b.reads++; return 0, io.EOF }
func (b *registrationBindingBody) Close() error             { return nil }

func registrationBindingFrame(ver string) *auth.WAPLoadBodyState {
	text := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.Ver, s.Lang, s.SiteID, s.ClassID = text(ver), text("0"), text("1000"), text("42")
	s.CS, s.SID, s.SID1, s.HTTPStart = text("266"), text("identity-"+ver+"-266-0-0-320"), text("identity"), text("/root/")
	s.WML = &auth.WAPWMLContext{
		Ver: s.Ver, Lang: s.Lang, SiteID: s.SiteID, ClassID: s.ClassID, CS: s.CS,
		SID: s.SID, SID1: s.SID1, HTTPStart: s.HTTPStart, MyUA: text("0"), Width: text("320"),
		Timer: text(""), URL: text("wapreg.aspx?siteid=1000"), ShowLink: text("1"), ManagerLevel: text("99"),
	}
	return s
}

func TestWAPRegistrationBindingDoesNotExecuteDependencies(t *testing.T) {
	h, w := bookAdminTransportHTTP()
	body := &registrationBindingBody{}
	h.context.Request.Body = body
	frame := registrationBindingFrame("5")
	before := *frame.SIDReadState
	called, mails := 0, 0
	base := auth.WAPHomepageSteps{Page: auth.WAPLiveIndexSteps{
		Top:     func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { called++; return nil, nil },
		Down:    func(*auth.WAPWMLContext) (legacy.Text, error) { called++; return nil, nil },
		Convert: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { called++; return nil, nil },
		WebTemplate: &auth.WAPLiveIndexWebSteps{
			OpenWeb: func() (legacy.Text, error) { called++; return nil, nil },
		},
	}}
	raw := legacy.Text{0xd800, 0, 0xdc00}
	mail := func() (legacy.Text, error) { mails++; return raw, nil }
	p := (LegacyFlow{}).bindRegistrationRender(context.Background(), frame, h, base, mail)
	if called != 0 || mails != 0 || body.reads != 0 || len(h.buffer) != 0 || w.Body.Len() != 0 || !reflect.DeepEqual(before, *frame.SIDReadState) {
		t.Fatal("acquiring the binder executed a request, page, mail or response")
	}
	if p.Top == nil || p.Down == nil || p.Convert == nil || p.WEB == nil || p.GetVS == nil || p.Response == nil || p.Clear == nil || p.End == nil {
		t.Fatal("original presentation callbacks were not forwarded")
	}
	got, err := p.SendEmail()
	if err != nil || !slices.Equal(got, raw) || mails != 1 || called != 0 || body.reads != 0 {
		t.Fatal("binder changed the explicit mail callback or its raw result", got, err)
	}
	nilSteps := (LegacyFlow{}).bindRegistrationRender(context.Background(), nil, nil, auth.WAPHomepageSteps{}, nil)
	if nilSteps.SendEmail != nil {
		t.Fatal("missing mail was replaced with fabricated success")
	}
}

// The real base WEB-view gate/lookup renderer is exercised with controlled
// original-shaped models. This is not a live database or full Load test.
func TestWAPRegistrationBindingRetainsOriginalWEBGateAndOwner(t *testing.T) {
	for _, ver := range []string{"1", "2", "3", "4", "5"} {
		for _, open := range []string{"0", "1"} {
			t.Run(ver+"/"+open, func(t *testing.T) {
				f := runtimeWAPRender(t)
				frame := registrationBindingFrame(ver)
				before := *frame.SIDReadState
				var events []string
				model := &auth.WAPWebTemplateModel{
					Config3View: legacy.TextFromString("<head></head>"), HTML3View: legacy.TextFromString("<view3>[view]</view3>"),
					Config4View: legacy.TextFromString("<head></head>"), HTML4View: legacy.TextFromString("<view4>[view]</view4>"),
				}
				owner := &bookListTemplateBLL{get: func(site, column int64) (*auth.WAPWebTemplateModel, error) {
					events = append(events, "lookup")
					if site != 1000 || column != 42 {
						t.Fatal("original site or captured column changed", site, column)
					}
					return model, nil
				}}
				base := auth.WAPHomepageSteps{Page: auth.WAPLiveIndexSteps{WebTemplate: &auth.WAPLiveIndexWebSteps{
					OpenWeb: func() (legacy.Text, error) { events = append(events, "open"); return legacy.TextFromString(open), nil },
					Template: auth.WAPWebTemplateSteps{
						Config: func(name legacy.Text) (legacy.Text, error) {
							events = append(events, "config")
							if name.String() != "InstanceName" {
								t.Fatal("wrong template setting", name)
							}
							return legacy.TextFromString("saved-original-provider"), nil
						},
						NewBLL: func(instance legacy.Text) (auth.WAPWebTemplateBLL, error) {
							events = append(events, "factory")
							if instance.String() != "saved-original-provider" {
								t.Fatal("saved template owner changed")
							}
							return owner, nil
						},
						Lookup: func(int64, int64) (*auth.WAPWebTemplateModel, error) {
							t.Fatal("global lookup replaced the original BLL owner")
							return nil, nil
						},
						CSS: func(site, css legacy.Text) (legacy.Text, error) {
							events = append(events, "css")
							if site.String() != "1000" || css.String() != "266" {
								t.Fatal("selected database CSS input changed")
							}
							return legacy.TextFromString("<style>database CSS</style>"), nil
						},
					},
				}}}
				p := f.bindRegistrationRender(context.Background(), frame, nil, base, nil)
				if len(events) != 0 {
					t.Fatal("WEB dependency ran while binding")
				}
				got, err := p.WEB(frame.ClassID)
				want, wantEvents := "", []string{"open"}
				if open == "1" && (ver == "3" || ver == "4") {
					want = "<head><style>database CSS</style></head><view" + ver + ">[view]</view" + ver + "></body></html>"
					wantEvents = append(wantEvents, "config", "factory", "lookup", "css")
				}
				if err != nil || got == nil || got.String() != want || !slices.Equal(events, wantEvents) || !reflect.DeepEqual(before, *frame.SIDReadState) {
					t.Fatal("base WEB gate/model/CSS path changed", got, err, events, wantEvents)
				}
			})
		}
	}
}

func TestWAPRegistrationBindingLatestVSRetainsIdentityAndPermissions(t *testing.T) {
	for _, latest := range []bool{false, true} {
		f := runtimeWAPRender(t)
		f.LatestLayoutOnly = latest
		frame := registrationBindingFrame("5")
		frame.WML.ManagerLevel = legacy.TextFromString("03")
		before, wml := *frame.SIDReadState, *frame.WML
		p := f.bindRegistrationRender(context.Background(), frame, nil, auth.WAPHomepageSteps{}, nil)
		got, err := p.GetVS(frame.WML)
		if err != nil || strings.Contains(got.String(), "wapstyle/skin.aspx") == latest || !strings.Contains(got.String(), "wapstyle/lang.aspx") || !strings.Contains(got.String(), "admin/loginwap.aspx") {
			t.Fatal("retired chooser, language or original manager permission changed", latest, got, err)
		}
		if !reflect.DeepEqual(before, *frame.SIDReadState) || !reflect.DeepEqual(wml, *frame.WML) {
			t.Fatal("GetVS binding changed the prepared version/SID/CSS")
		}
	}
}

func TestWAPRegistrationBindingRendersPreparedChromeAndDefersMail(t *testing.T) {
	for _, info := range []string{"", "OK"} {
		t.Run(info, func(t *testing.T) {
			f := runtimeWAPRender(t)
			f.LatestLayoutOnly = true
			frame := registrationBindingFrame("5")
			text := legacy.TextFromString
			frame.WML.CSS = text(`<link rel="stylesheet" href="/selected-database-skin.css"/>`)
			frame.WML.GlobalTop, frame.WML.GlobalDown = text("<header>database header</header>"), text("<footer>database footer</footer>")
			layout := f.wapRendering(context.Background()).ForLayout()
			base := auth.WAPHomepageSteps{}
			base.Page.Top, base.Page.Down, base.Page.Convert = layout.Top, layout.Down, layout.Convert
			lookups := 0
			base.Page.WebTemplate = &auth.WAPLiveIndexWebSteps{
				OpenWeb: func() (legacy.Text, error) { return text("1"), nil },
				Template: auth.WAPWebTemplateSteps{Config: func(legacy.Text) (legacy.Text, error) {
					lookups++
					t.Fatal("Ver5 must stop before template configuration/lookup")
					return nil, nil
				}},
			}
			h, w := bookAdminTransportHTTP()
			body := &registrationBindingBody{}
			h.context.Request.Body = body
			mailCalls := 0
			p := f.bindRegistrationRender(context.Background(), frame, h, base, func() (legacy.Text, error) {
				mailCalls++
				if !strings.Contains(h.buffer.String(), "<header>database header</header>") {
					t.Fatal("mail preceded the original Top Write")
				}
				return text("MAIL-RECEIPT"), nil
			})
			if mailCalls != 0 {
				t.Fatal("binding sent mail")
			}
			page := render.RegistrationPage{Ver: "1", Lang: "0", Info: info, Touch: true, IsClose: "0", HTTPStart: "/root/",
				SiteID: "1000", ClassID: "42", SID: frame.SID.String(), R: "23456", SiteName: "site", UserID: 1001}
			before := *frame.SIDReadState
			ended, err := render.RenderWAPRegistration(frame, page, p)
			if err != nil || ended {
				t.Fatal("prepared registration render", ended, err)
			}
			if err := h.Complete(); err != nil {
				t.Fatal(err)
			}
			out := w.Body.String()
			for _, want := range []string{"/selected-database-skin.css", "<header>database header</header>", "<footer>database footer</footer>", `class="title"`, `class="mylink"`} {
				if !strings.Contains(out, want) {
					t.Error("prepared original chrome missing", want)
				}
			}
			for _, forbidden := range []string{"/modern/", "kl-modern-", "<wml>", "wapstyle/skin.aspx", "mobileua.aspx"} {
				if strings.Contains(out, forbidden) {
					t.Error("new shell or retired display choice returned", forbidden)
				}
			}
			wantMail := 0
			if info == "OK" {
				wantMail = 1
			}
			if mailCalls != wantMail || strings.Contains(out, "MAIL-RECEIPT") != (info == "OK") || body.reads != 0 || lookups != 0 || !reflect.DeepEqual(before, *frame.SIDReadState) {
				t.Fatal("rendering reloaded the request/page or changed mail/identity", mailCalls, body.reads, lookups)
			}
		})
	}
}

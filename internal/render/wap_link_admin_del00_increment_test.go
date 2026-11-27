package render

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const (
	linkAdminDel00TopResource     = "\u53cb\u94fe\u5185\u5bb9|\u53cb\u94fe\u5167\u5bb9|Content of the link"
	linkAdminDel00TitleResource   = "\u5220\u9664\u64cd\u4f5c|\u522a\u9664\u64cd\u4f5c|delete"
	linkAdminDel00ConfirmResource = "\u786e\u5b9a\u8981\u5220\u9664\u6b64\u6761\u8bb0\u5f55\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u6b64\u689d\u8a18\u9304\u55ce\uff1f\u662f\uff01|Are you sure? YES"
	linkAdminDel00SuccessResource = "\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!"
	linkAdminDel00BackResource    = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
)

type linkAdminDel00Response struct {
	writeString func(legacy.Text) error
	writeObject func(*auth.WAPTextBuffer) error
}

func (r *linkAdminDel00Response) WriteString(v legacy.Text) error         { return r.writeString(v) }
func (r *linkAdminDel00Response) WriteObject(v *auth.WAPTextBuffer) error { return r.writeObject(v) }
func (*linkAdminDel00Response) End() error                                { panic("Delete00 has no Response.End") }

type linkAdminDel00RenderFixture struct {
	s                 *auth.WAPLinkAdminDel00State
	p                 WAPLinkAdminDel00RenderSteps
	events, resources []string
	body              legacy.Text
	strings           []legacy.Text
	objects           []*auth.WAPTextBuffer
	response          *linkAdminDel00Response
	top, down         *auth.WAPTextBuffer
}

func newLinkAdminDel00RenderFixture(t *testing.T) *linkAdminDel00RenderFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := auth.NewWAPLinkAdminDel00State(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &linkAdminDel00RenderFixture{s: s, body: x("")}
	f.s.Ver, f.s.Lang = x("2"), x("3")
	f.s.HTTPStart, f.s.ID, f.s.SiteID, f.s.ClassID = x("http://fixture/"), x("9\"<raw>"), x("1000"), x("41")
	f.s.ToSiteID, f.s.Page, f.s.SID = x("raw+destination"), x("raw+page"), x("raw&sid")
	f.s.Class = nil
	f.top, f.down = &auth.WAPTextBuffer{Text: x("TOP")}, &auth.WAPTextBuffer{Text: x("DOWN")}
	f.response = &linkAdminDel00Response{
		writeString: func(value legacy.Text) error {
			f.events = append(f.events, "string")
			f.strings = append(f.strings, value)
			f.body = append(f.body, value...)
			return nil
		},
		writeObject: func(value *auth.WAPTextBuffer) error {
			if value != f.top && value != f.down {
				t.Fatal("lost original Top/Down object identity", value)
			}
			f.events = append(f.events, "object:"+value.Text.String())
			f.objects = append(f.objects, value)
			f.body = append(f.body, value.Text...)
			return nil
		},
	}
	f.p = WAPLinkAdminDel00RenderSteps{
		Response: func() (auth.WAPMessageResponse, error) {
			f.events = append(f.events, "response")
			return f.response, nil
		},
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "lang:"+value.String())
			f.resources = append(f.resources, value.String())
			parts := strings.Split(value.String(), "|")
			if len(parts) != 3 {
				t.Fatal(value)
			}
			return x(parts[2]), nil
		},
		Top: func(title legacy.Text, context *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if title.String() != "Content of the link" || context != f.s.WML {
				t.Fatal(title, context)
			}
			f.events = append(f.events, "top")
			return f.top, nil
		},
		Down: func(context *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if context != f.s.WML {
				t.Fatal(context)
			}
			f.events = append(f.events, "down")
			return f.down, nil
		},
	}
	return f
}

func TestWAPLinkAdminDel00TypedNilResponseIncrement(t *testing.T) {
	for _, position := range []string{"object", "string"} {
		t.Run(position, func(t *testing.T) {
			f := newLinkAdminDel00RenderFixture(t)
			calls := 0
			f.p.Response = func() (auth.WAPMessageResponse, error) {
				calls++
				if position == "object" || calls == 2 {
					var response *linkAdminDel00Response
					return response, nil
				}
				return f.response, nil
			}
			ended, err := RenderWAPLinkAdminDel00(f.s, f.p)
			var clr *WAPPersonalRenderError
			if ended || !errors.As(err, &clr) || clr.CLRType() != "System.NullReferenceException" {
				t.Fatal(ended, err)
			}
			if position == "object" && (!slices.Contains(f.events, "top") || len(f.body) != 0) {
				t.Fatal("object RHS must precede null receiver check", f.events, f.body)
			}
			if position == "string" && (!slices.Contains(f.events, "lang:"+linkAdminDel00TitleResource) || f.body.String() != "TOP") {
				t.Fatal("string RHS must precede null receiver check", f.events, f.body)
			}
		})
	}
}

func linkAdminDel00ExpectedBody(ver, info string) string {
	confirm := "<a href=\"http://fixture/link/admin_WAPdel00.aspx?action=godel&amp;id=9\"<raw>&amp;siteid=1000&amp;classid=41&amp;tositeid=raw+destination&amp;page=raw+page&amp;sid=raw&sid\">Are you sure? YES</a>"
	back := "<a href=\"http://fixture/link/admin_userlistWAP00.aspx?siteid=1000&amp;classid=41&amp;tositeid=raw+destination&amp;page=raw+page&amp;sid=raw&sid\">Back to list</a>"
	if ver == "1" {
		middle := info
		if info == "" {
			middle = confirm + "<br/>"
		} else if info == "OK" {
			middle = "<b>Deleted successfully!</b><br/>"
		}
		return "TOP<p>" + middle + "<br/>" + back + "</p>DOWN"
	}
	middle := "<div class=\"tip\">" + info + "</div>"
	if info == "" {
		middle = "<div class=\"content\">" + confirm + "</div>"
	} else if info == "OK" {
		middle = "<div class=\"tip\"><b>Deleted successfully!</b></div>"
	}
	return "TOP<div class=\"title\">delete</div>" + middle + "<div class=\"mylink\">" + back + "</div>DOWN"
}

func TestWAPLinkAdminDel00RenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("exact-version-info-write-shapes-and-00-anchor-order", func(t *testing.T) {
		for _, ver := range []string{"1", "2", "3", "", " 1"} {
			for _, info := range []string{"", "OK", "<raw>&\r\n", "ok", "OK "} {
				f := newLinkAdminDel00RenderFixture(t)
				f.s.Ver, f.s.INFO = x(ver), x(info)
				ended, err := RenderWAPLinkAdminDel00(f.s, f.p)
				wantWrites := 3
				if ver == "1" {
					wantWrites = 4
				}
				if err != nil || ended || f.body.String() != linkAdminDel00ExpectedBody(ver, info) || len(f.strings) != wantWrites ||
					!slices.Equal(f.objects, []*auth.WAPTextBuffer{f.top, f.down}) {
					t.Fatal(ver, info, ended, err, f.body.String(), f.events)
				}
				if !slices.Equal(f.events[:4], []string{"response", "lang:" + linkAdminDel00TopResource, "top", "object:TOP"}) ||
					!slices.Equal(f.events[len(f.events)-3:], []string{"response", "down", "object:DOWN"}) {
					t.Fatal(f.events)
				}
				wantResources := []string{linkAdminDel00TopResource}
				if ver != "1" {
					wantResources = append(wantResources, linkAdminDel00TitleResource)
				}
				if info == "" {
					wantResources = append(wantResources, linkAdminDel00ConfirmResource)
				} else if info == "OK" {
					wantResources = append(wantResources, linkAdminDel00SuccessResource)
				}
				wantResources = append(wantResources, linkAdminDel00BackResource)
				if !slices.Equal(f.resources, wantResources) {
					t.Fatal(f.resources, wantResources)
				}
			}
		}
	})
	t.Run("null-version-is-modern-without-new-class-guard", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		f.s.Ver = nil
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); err != nil || ended || f.body.String() != linkAdminDel00ExpectedBody("2", "") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("null-info-is-raw-string-write-not-confirmation", func(t *testing.T) {
		for _, ver := range []string{"1", "2"} {
			f := newLinkAdminDel00RenderFixture(t)
			f.s.Ver, f.s.INFO = x(ver), nil
			if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); err != nil || ended || strings.Contains(f.body.String(), "Are you sure?") {
				t.Fatal(ended, err, f.body.String())
			}
			if ver == "1" && f.strings[1] != nil || ver != "1" && f.strings[1].String() != "<div class=\"tip\"></div>" {
				t.Fatal(ver, f.strings)
			}
		}
	})
	t.Run("unpaired-utf16-info-is-not-escaped-or-localized", func(t *testing.T) {
		for _, ver := range []string{"1", "2"} {
			f := newLinkAdminDel00RenderFixture(t)
			info := legacy.Text{0xde00, '<', '&', '\r', '\n'}
			f.s.Ver, f.s.INFO = x(ver), info
			if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); err != nil || ended {
				t.Fatal(ended, err)
			}
			value := f.strings[1]
			if ver != "1" {
				value = value[len(x("<div class=\"tip\">")) : len(value)-len(x("</div>"))]
			}
			if !slices.Equal(value, info) || slices.Contains(f.resources, linkAdminDel00ConfirmResource) || slices.Contains(f.resources, linkAdminDel00SuccessResource) {
				t.Fatal(ver, value, f.resources)
			}
		}
	})
	t.Run("url-fields-null-concat-remains-empty-not-default-zero", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		f.s.ToSiteID = nil
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); err != nil || ended || !strings.Contains(f.body.String(), "&amp;tositeid=&amp;page=") || strings.Contains(f.body.String(), "tositeid=0") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("confirmation-prefix-captured-before-localization-backlink-is-later-live", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		original := f.p.GetLang
		f.p.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if value.String() == linkAdminDel00ConfirmResource {
				f.s.HTTPStart, f.s.ID, f.s.SiteID, f.s.ClassID = x("new/"), x("new-id"), x("new-site"), x("new-class")
				f.s.ToSiteID, f.s.Page, f.s.SID = x("new-destination"), x("new-page"), x("new-sid")
			}
			return original(value)
		}
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); err != nil || ended ||
			!strings.Contains(f.strings[1].String(), "http://fixture/link/admin_WAPdel00.aspx?action=godel&amp;id=9\"<raw>&amp;siteid=1000&amp;classid=41&amp;tositeid=raw+destination&amp;page=raw+page&amp;sid=raw&sid") ||
			!strings.Contains(f.strings[2].String(), "new/link/admin_userlistWAP00.aspx?siteid=new-site&amp;classid=new-class&amp;tositeid=new-destination&amp;page=new-page&amp;sid=new-sid") {
			t.Fatal(ended, err, f.strings)
		}
	})
	t.Run("backlink-prefix-captured-before-its-own-label-callback", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		original := f.p.GetLang
		f.p.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if value.String() == linkAdminDel00BackResource {
				f.s.HTTPStart, f.s.SiteID, f.s.ClassID, f.s.ToSiteID, f.s.Page, f.s.SID = x("new/"), x("new-site"), x("new-class"), x("new-destination"), x("new-page"), x("new-sid")
			}
			return original(value)
		}
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); err != nil || ended || f.body.String() != linkAdminDel00ExpectedBody("2", "") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("raw-info-read-follows-response-acquisition", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		f.s.Ver, f.s.INFO = x("1"), x("before")
		original, n := f.p.Response, 0
		f.p.Response = func() (auth.WAPMessageResponse, error) {
			n++
			if n == 3 {
				f.s.INFO = x("after<raw>&")
			}
			return original()
		}
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); err != nil || ended || f.strings[1].String() != "after<raw>&" {
			t.Fatal(ended, err, f.strings)
		}
	})
	t.Run("receiver-acquired-before-top-and-null-check-after-rhs", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		f.p.Response = func() (auth.WAPMessageResponse, error) { f.events = append(f.events, "response"); return nil, nil }
		ended, err := RenderWAPLinkAdminDel00(f.s, f.p)
		var clr *WAPPersonalRenderError
		if ended || !errors.As(err, &clr) || clr.CLRType() != "System.NullReferenceException" || len(f.body) != 0 ||
			!slices.Equal(f.events, []string{"response", "lang:" + linkAdminDel00TopResource, "top"}) {
			t.Fatal(ended, err, f.events)
		}
	})
	t.Run("top-rhs-exception-wins-over-null-response", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		failure := errors.New("Top title failed")
		f.p.Response = func() (auth.WAPMessageResponse, error) { return nil, nil }
		f.p.GetLang = func(legacy.Text) (legacy.Text, error) { return x("not-written"), failure }
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); ended || err != failure || len(f.body) != 0 || slices.Contains(f.events, "top") {
			t.Fatal(ended, err, f.events)
		}
	})
	t.Run("top-reads-current-context-after-title-callback", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		context := &auth.WAPWMLContext{}
		original := f.p.GetLang
		f.p.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if value.String() == linkAdminDel00TopResource {
				f.s.WML = context
			}
			return original(value)
		}
		f.p.Top = func(title legacy.Text, actual *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if actual != context || title.String() != "Content of the link" {
				t.Fatal(title, actual)
			}
			return f.top, nil
		}
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); err != nil || ended {
			t.Fatal(ended, err)
		}
	})
	t.Run("saved-write-receiver-not-replaced-by-language-callback", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		original := f.p.GetLang
		replacement := &linkAdminDel00Response{writeObject: func(*auth.WAPTextBuffer) error { t.Fatal("replacement used for saved Top Write"); return nil }}
		currentReceiver := f.response
		f.p.Response = func() (auth.WAPMessageResponse, error) { return currentReceiver, nil }
		f.p.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if value.String() == linkAdminDel00TopResource {
				currentReceiver = replacement
			}
			return original(value)
		}
		failure := errors.New("stop next receiver")
		replacement.writeString = func(legacy.Text) error { return failure }
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); ended || err != failure || f.body.String() != "TOP" || !slices.Equal(f.objects, []*auth.WAPTextBuffer{f.top}) {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("confirmation-write-failure-keeps-prior-title-and-no-down", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		failure, original, n := errors.New("confirmation Write failed"), f.response.writeString, 0
		f.response.writeString = func(value legacy.Text) error {
			n++
			if n == 2 {
				return failure
			}
			return original(value)
		}
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); ended || err != failure || f.body.String() != "TOP<div class=\"title\">delete</div>" || slices.Contains(f.events, "down") {
			t.Fatal(ended, err, f.body.String(), f.events)
		}
	})
	t.Run("back-label-failure-keeps-already-written-content", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		failure, original := errors.New("back label failed"), f.p.GetLang
		f.p.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if value.String() == linkAdminDel00BackResource {
				return x("not-written"), failure
			}
			return original(value)
		}
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); ended || err != failure || len(f.strings) != 2 || !strings.HasSuffix(f.body.String(), "Are you sure? YES</a></div>") || slices.Contains(f.events, "down") {
			t.Fatal(ended, err, f.body.String(), f.events)
		}
	})
	t.Run("down-failure-after-complete-body-no-extra-modern-close-write", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		failure := errors.New("Down failed")
		f.p.Down = func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return f.down, failure }
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); ended || err != failure || f.body.String() != strings.TrimSuffix(linkAdminDel00ExpectedBody("2", ""), "DOWN") || len(f.strings) != 3 || len(f.objects) != 1 {
			t.Fatal(ended, err, f.body.String(), f.events)
		}
	})
	t.Run("wml-close-write-failure-retains-backlink-and-skips-down", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		f.s.Ver = x("1")
		failure, original := errors.New("closing p Write failed"), f.response.writeString
		f.response.writeString = func(value legacy.Text) error {
			if value.String() == "</p>" {
				return failure
			}
			return original(value)
		}
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); ended || err != failure || f.body.String() != strings.TrimSuffix(linkAdminDel00ExpectedBody("1", ""), "</p>DOWN") || slices.Contains(f.events, "down") {
			t.Fatal(ended, err, f.body.String(), f.events)
		}
	})
	t.Run("missing-top-capability-after-localized-title-stays-pending", func(t *testing.T) {
		f := newLinkAdminDel00RenderFixture(t)
		f.p.Top = nil
		if ended, err := RenderWAPLinkAdminDel00(f.s, f.p); ended || !errors.Is(err, auth.ErrWAPLinkPending) || len(f.body) != 0 || !slices.Equal(f.resources, []string{linkAdminDel00TopResource}) {
			t.Fatal(ended, err, f.events)
		}
	})
	t.Run("invalid-frame-does-not-acquire-response", func(t *testing.T) {
		for _, s := range []*auth.WAPLinkAdminDel00State{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
			f := newLinkAdminDel00RenderFixture(t)
			ended, err := RenderWAPLinkAdminDel00(s, f.p)
			var clr *WAPPersonalRenderError
			if ended || !errors.As(err, &clr) || clr.CLRType() != "System.NullReferenceException" || len(f.events) != 0 {
				t.Fatal(ended, err, f.events)
			}
		}
	})
}
